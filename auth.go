package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxFailed       = 5
	lockDuration    = 15 * time.Minute
	sessionShort    = 12 * time.Hour
	sessionRemember = 30 * 24 * time.Hour
	minPassword     = 10
	maxPassword     = 128
)

var (
	errBadLogin  = errors.New("email/username atau password salah")
	errNoSession = errors.New("sesi tidak ada atau sudah berakhir")
)

type lockedError struct{ retryAfter time.Duration }

func (e lockedError) Error() string { return "akun terkunci sementara" }

type User struct {
	ID         int64             `json:"id"`
	Username   string            `json:"username"`
	Name       string            `json:"name"`       // nama pegawainya, atau nama di akunnya. Hanya untuk tampilan
	EmployeeID *int64            `json:"employeeId"` // data pegawainya sendiri, kosong kalau belum tersambung
	Photo      *int64            `json:"photo"`      // foto profilnya, dibuka lewat /api/me/foto
	Role       string            `json:"role"`
	MustChange bool              `json:"mustChange"`       // password awal, wajib diganti dulu
	Access     map[string]string `json:"access,omitempty"` // hak aksesnya, hanya untuk tampilan. Yang menjaga tetap access.go
	session    int64             // sesi yang sedang dipakai, untuk Log Aktivitas
}

type Auth struct {
	db *sql.DB
	// Dipakai saat akun tidak ada, supaya lamanya jawaban tidak membocorkan akun yang terdaftar.
	dummyHash string
}

func newAuth(db *sql.DB) *Auth {
	return &Auth{db: db, dummyHash: hashPassword(rand.Text())}
}

type client struct{ ip, userAgent string }

// Login memeriksa akun dan mengembalikan token sesi baru.
func (a *Auth) Login(ctx context.Context, identifier, password string, remember bool, c client) (string, User, error) {
	identifier = strings.ToLower(strings.TrimSpace(identifier))

	var user User
	var hash *string
	err := a.db.QueryRowContext(ctx, `SELECT id, username, role, must_change, password_hash FROM users
		WHERE active AND (lower(username) = $1 OR lower(email) = $1)`, identifier).
		Scan(&user.ID, &user.Username, &user.Role, &user.MustChange, &hash)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", User{}, err
	}

	// Satu hitungan per akun, baik masuk dengan email maupun username.
	var userID *int64
	key := fmt.Sprintf("tak-dikenal:%x", sha256.Sum256([]byte(identifier)))
	if user.ID != 0 {
		userID = &user.ID
		key = fmt.Sprintf("akun:%d", user.ID)
	}

	var token string
	var result error
	err = inTx(ctx, a.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO login_attempts (key) VALUES ($1) ON CONFLICT DO NOTHING`, key); err != nil {
			return err
		}
		// Baris dikunci sampai selesai, jadi tebakan yang bersamaan tetap antre.
		var failed int
		var retryAfter float64
		if err := tx.QueryRowContext(ctx, `SELECT
				CASE WHEN last_at < now() - make_interval(secs => $2) THEN 0 ELSE failed END,
				COALESCE(extract(epoch FROM locked_until - clock_timestamp()), 0)::float8
			FROM login_attempts WHERE key = $1 FOR UPDATE`, key, lockDuration.Seconds()).Scan(&failed, &retryAfter); err != nil {
			return err
		}
		if retryAfter > 0 {
			result = lockedError{time.Duration(retryAfter * float64(time.Second))}
			return writeLog(ctx, tx, "login_ditahan", userID, nil, c)
		}
		if failed >= maxFailed { // masa kunci sudah lewat
			failed = 0
		}

		stored := a.dummyHash
		if hash != nil {
			stored = *hash
		}
		if !verifyPassword(password, stored) || hash == nil {
			failed++
			var lockSecs *float64
			if failed >= maxFailed {
				s := lockDuration.Seconds()
				lockSecs = &s
			}
			if _, err := tx.ExecContext(ctx, `UPDATE login_attempts SET failed = $2, last_at = clock_timestamp(),
				locked_until = clock_timestamp() + make_interval(secs => $3) WHERE key = $1`, key, failed, lockSecs); err != nil {
				return err
			}
			result = errBadLogin
			return writeLog(ctx, tx, "login_gagal", userID, nil, c)
		}

		if _, err := tx.ExecContext(ctx, `UPDATE login_attempts SET failed = 0, locked_until = NULL WHERE key = $1`, key); err != nil {
			return err
		}
		token = rand.Text() + rand.Text()
		life := sessionShort
		if remember {
			life = sessionRemember
		}
		// Dicek ulang: password bisa saja diganti selagi login ini diproses.
		var session int64
		err := tx.QueryRowContext(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at)
			SELECT $1, id, now() + make_interval(secs => $3) FROM users
			WHERE id = $2 AND active AND password_hash = $4 FOR SHARE RETURNING id`, tokenHash(token), user.ID, life.Seconds(), stored).Scan(&session)
		if errors.Is(err, sql.ErrNoRows) {
			result = errBadLogin
			return writeLog(ctx, tx, "login_gagal", userID, nil, c)
		}
		if err != nil {
			return err
		}
		return writeLog(ctx, tx, "login_berhasil", userID, &session, c)
	})
	if err == nil {
		err = result
	}
	if err != nil {
		return "", User{}, err
	}
	return token, user, nil
}

func (a *Auth) UserByToken(ctx context.Context, token string) (User, error) {
	var u User
	err := a.db.QueryRowContext(ctx, `SELECT u.id, u.username, u.role, u.must_change, s.id FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > now() AND u.active`, tokenHash(token)).
		Scan(&u.ID, &u.Username, &u.Role, &u.MustChange, &u.session)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, errNoSession
	}
	return u, err
}

// Logout menghapus satu sesi. Sesi di perangkat lain tidak tersentuh.
func (a *Auth) Logout(ctx context.Context, token string, c client) error {
	return inTx(ctx, a.db, func(tx *sql.Tx) error {
		var userID, session int64
		var live bool
		err := tx.QueryRowContext(ctx, `DELETE FROM sessions WHERE token_hash = $1 RETURNING user_id, id, expires_at > now()`, tokenHash(token)).Scan(&userID, &session, &live)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && !live) { // sesinya sudah berakhir lebih dulu
			return nil
		}
		if err != nil {
			return err
		}
		return logAccess(ctx, tx, tagLogout, "Keluar", false, &userID, &session, c)
	})
}

// SetPassword mengganti password, memutus semua sesi, dan membuka kunci akun.
func (a *Auth) SetPassword(ctx context.Context, username, password string) error {
	if n := utf8.RuneCountInString(password); n < minPassword || n > maxPassword {
		return fmt.Errorf("password harus %d sampai %d karakter", minPassword, maxPassword)
	}
	hash := hashPassword(password)
	return inTx(ctx, a.db, func(tx *sql.Tx) error {
		// Urutan kuncinya sama dengan Login, supaya keduanya tidak saling menunggu.
		if _, err := tx.ExecContext(ctx, `DELETE FROM login_attempts WHERE key =
			(SELECT 'akun:' || id FROM users WHERE lower(username) = lower($1))`, username); err != nil {
			return err
		}
		var id int64
		err := tx.QueryRowContext(ctx, `UPDATE users SET password_hash = $2, must_change = FALSE WHERE lower(username) = lower($1) RETURNING id`, username, hash).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("akun %q tidak ada", username)
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = $1`, id); err != nil {
			return err
		}
		return writeLog(ctx, tx, "password_diatur", &id, nil, client{userAgent: "Terminal"})
	})
}

func (a *Auth) HasPassword(ctx context.Context, username string) (bool, error) {
	var ok bool
	err := a.db.QueryRowContext(ctx, `SELECT password_hash IS NOT NULL FROM users WHERE lower(username) = lower($1)`, username).Scan(&ok)
	return ok, err
}

// Cleanup membuang sesi kedaluwarsa dan hitungan gagal yang sudah lama.
func (a *Auth) Cleanup(ctx context.Context) error {
	if _, err := a.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at < now()`); err != nil {
		return err
	}
	_, err := a.db.ExecContext(ctx, `DELETE FROM login_attempts WHERE last_at < now() - interval '1 day'`)
	return err
}

func writeLog(ctx context.Context, tx *sql.Tx, event string, userID, session *int64, c client) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO auth_log (event, user_id, ip, user_agent) VALUES ($1, $2, $3, $4)`,
		event, userID, c.ip, c.userAgent)
	if err != nil {
		return err
	}
	if event == "password_diatur" {
		_, err := tx.ExecContext(ctx, `INSERT INTO audit_log (tag, important, user_id, username, menu, place, subject)
			SELECT $1, TRUE, id, username, 'Terminal', 'Terminal', 'Password diatur lewat Terminal · ' || username FROM users WHERE id = $2`, tagEdit, userID)
		return err
	}
	subject := map[string]string{"login_berhasil": "Berhasil masuk", "login_gagal": "Password salah", "login_ditahan": "Ditahan, akun sedang terkunci"}[event]
	if userID == nil {
		subject = "Akun tidak dikenal"
	}
	return logAccess(ctx, tx, tagLogin, subject, event != "login_berhasil", userID, session, c)
}

func tokenHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
