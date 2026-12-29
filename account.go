package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const superAdminRole, adminRole = "super_admin", "Admin"

// Jenis akses yang bisa dipilih. Sama dengan aturan kolom users.role. Hak aksesnya belum diatur, jadi semuanya bisa membuka semua menu kecuali Manajemen Pengguna.
var accessTypes = []string{adminRole, "Finance", "Operasional", "Cleaning Service", "Staf Lain"}

var usernamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,29}$`)

// UserAccount adalah satu akun login di menu Manajemen Pengguna. Yang dari pegawai memakai nama, nomor HP, dan email pegawainya.
type UserAccount struct {
	ID         int64  `json:"id"`
	Version    int    `json:"version"`
	Username   string `json:"username"`
	Role       string `json:"role"`
	EmployeeID *int64 `json:"employeeId"` // kosong berarti bukan pegawai
	Name       string `json:"name"`
	Phone      string `json:"phone"`
	Email      string `json:"email"`
	Active     bool   `json:"active"`
	MustChange bool   `json:"mustChange"` // password awalnya belum diganti, hanya dibaca
	LastLogin  string `json:"lastLogin"`  // hanya dibaca
	Password   string `json:"password,omitempty"`
}

// StaffOption adalah pegawai aktif yang belum punya akun.
type StaffOption struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Phone string `json:"phone"`
	Email string `json:"email"`
	About string `json:"about"`
}

func (u User) manages() bool { return u.Role == superAdminRole || u.Role == adminRole }

func cleanEmail(errs fieldErrors, key string, value *string) {
	*value = strings.TrimSpace(*value)
	if *value != "" && (!strings.Contains(*value, "@") || utf8.RuneCountInString(*value) > 200 || strings.ContainsAny(*value, " \x00")) {
		errs[key] = "Email belum benar."
	}
}

func checkPassword(errs fieldErrors, password string) {
	if n := utf8.RuneCountInString(password); n < minPassword || n > maxPassword {
		errs["password"] = fmt.Sprintf("Password minimal %d karakter.", minPassword)
	}
}

// emailTaken memeriksa email akun lain. userID 0 berarti akun baru.
func emailTaken(ctx context.Context, tx *sql.Tx, userID int64, email string) error {
	var taken bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE lower(email) = lower($1) AND id <> $2)`, email, userID).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return fieldErrors{"email": "Email ini sudah dipakai akun lain."}
	}
	return nil
}

func logAccountChange(ctx context.Context, tx *sql.Tx, event string, userID, actorID int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO auth_log (event, user_id, actor_id) VALUES ($1, $2, $3)`, event, userID, actorID)
	return err
}

// lockAccounts membuat perubahan akun antre, supaya username dan email tidak kembar.
func lockAccounts(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(724003)`)
	return err
}

func (v *Villas) UserAccounts(ctx context.Context) ([]UserAccount, []StaffOption, error) {
	list, staff := []UserAccount{}, []StaffOption{}
	err := v.each(ctx, `SELECT u.id, u.version, u.username, u.role, e.id, COALESCE(e.name, u.name, ''), COALESCE(CASE WHEN e.id IS NULL THEN u.phone ELSE e.phone END, ''), COALESCE(u.email, ''), u.active, u.must_change,
			COALESCE((SELECT to_char(max(at) AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') FROM auth_log WHERE user_id = u.id AND event = 'login_berhasil'), '')
		FROM users u LEFT JOIN employees e ON e.user_id = u.id WHERE u.role <> 'owner' AND u.id > $1
		ORDER BY u.role <> 'super_admin', u.active DESC, lower(COALESCE(e.name, u.name, u.username)), u.id`, 0, func(rows *sql.Rows) error {
		var a UserAccount
		err := rows.Scan(&a.ID, &a.Version, &a.Username, &a.Role, &a.EmployeeID, &a.Name, &a.Phone, &a.Email, &a.Active, &a.MustChange, &a.LastLogin)
		list = append(list, a)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	err = v.each(ctx, `SELECT e.id, e.name, COALESCE(e.phone, ''), COALESCE(e.email, ''), CASE WHEN e.owner THEN 'Owner Mesvara' ELSE COALESCE(p.name, '') END
		FROM employees e LEFT JOIN positions p ON p.id = e.position_id WHERE e.active AND NOT e.super AND e.user_id IS NULL AND e.id > $1 ORDER BY lower(e.name), e.id`, 0, func(rows *sql.Rows) error {
		var o StaffOption
		err := rows.Scan(&o.ID, &o.Name, &o.Phone, &o.Email, &o.About)
		staff = append(staff, o)
		return err
	})
	return list, staff, err
}

// SaveUserAccount membuat akun (ID 0) atau mengubahnya. Password hanya dipakai untuk akun baru, dan tipe akun tidak bisa diubah sesudahnya.
func (v *Villas) SaveUserAccount(ctx context.Context, actor User, a UserAccount) error {
	errs := fieldErrors{}
	if a.Username = strings.ToLower(strings.TrimSpace(a.Username)); !usernamePattern.MatchString(a.Username) {
		errs["username"] = "Isi 3 sampai 30 karakter: huruf, angka, titik, garis bawah, atau strip."
	}
	if !slices.Contains(accessTypes, a.Role) {
		errs["role"] = "Pilih jenis akses."
	}
	cleanText(errs, "name", &a.Name, 80)
	cleanPhone(errs, "phone", &a.Phone)
	cleanEmail(errs, "email", &a.Email)
	if a.ID == 0 {
		checkPassword(errs, a.Password)
	}
	if a.ID == 0 && a.EmployeeID == nil && a.Name == "" {
		errs["name"] = "Nama wajib diisi."
	}
	if len(errs) > 0 {
		return errs
	}
	hash := ""
	if a.ID == 0 {
		hash = hashPassword(a.Password)
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if err := lockAccounts(ctx, tx); err != nil {
			return err
		}
		if a.ID != 0 {
			role, _, err := findAccount(ctx, tx, a.ID, a.Version)
			if err != nil {
				return err
			}
			if a.ID == actor.ID && a.Role != role {
				return fieldErrors{"role": "Jenis akses akun sendiri tidak bisa diubah."}
			}
			a.EmployeeID = nil
			if err := tx.QueryRowContext(ctx, `SELECT id FROM employees WHERE user_id = $1`, a.ID).Scan(&a.EmployeeID); err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if a.EmployeeID == nil && a.Name == "" {
				return fieldErrors{"name": "Nama wajib diisi."}
			}
		}
		if a.EmployeeID != nil {
			// Yang masih kosong di data pegawai boleh dilengkapi dari sini. Yang sudah terisi mengikuti data pegawai.
			var free bool
			err := tx.QueryRowContext(ctx, `UPDATE employees SET phone = COALESCE(phone, $2), email = COALESCE(email, $3),
					version = version + CASE WHEN (phone IS NULL AND $2::text IS NOT NULL) OR (email IS NULL AND $3::text IS NOT NULL) THEN 1 ELSE 0 END
				WHERE id = $1 RETURNING COALESCE(email, ''), user_id IS NULL AND active`, *a.EmployeeID, null(a.Phone), null(a.Email)).Scan(&a.Email, &free)
			if errors.Is(err, sql.ErrNoRows) || (err == nil && a.ID == 0 && !free) {
				return fieldErrors{"employeeId": "Pegawai ini sudah punya akun atau sudah nonaktif."}
			}
			if err != nil {
				return err
			}
			a.Name, a.Phone = "", ""
		}
		var taken bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE lower(username) = $1 AND id <> $2)`, a.Username, a.ID).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return fieldErrors{"username": "Username ini sudah dipakai."}
		}
		if err := emailTaken(ctx, tx, a.ID, a.Email); err != nil {
			return err
		}
		if a.ID != 0 {
			if err := updateOne(ctx, tx, `UPDATE users SET username = $3, role = $4, name = $5, phone = $6, email = $7, version = version + 1, updated_at = now(), updated_by = $8 WHERE id = $1 AND version = $2`,
				a.ID, a.Version, a.Username, a.Role, null(a.Name), null(a.Phone), null(a.Email), actor.ID); err != nil {
				return err
			}
			return logAccountChange(ctx, tx, "akun_diubah", a.ID, actor.ID)
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO users (username, role, name, phone, email, password_hash, must_change, updated_by) VALUES ($1, $2, $3, $4, $5, $6, TRUE, $7) RETURNING id`,
			a.Username, a.Role, null(a.Name), null(a.Phone), null(a.Email), hash, actor.ID).Scan(&a.ID); err != nil {
			return err
		}
		if a.EmployeeID != nil {
			if _, err := tx.ExecContext(ctx, `UPDATE employees SET user_id = $2 WHERE id = $1`, *a.EmployeeID, a.ID); err != nil {
				return err
			}
		}
		return logAccountChange(ctx, tx, "akun_dibuat", a.ID, actor.ID)
	})
}

// findAccount mengunci satu akun yang boleh diubah dari menu ini. Super Admin hanya bisa diatur dari Terminal.
func findAccount(ctx context.Context, tx *sql.Tx, id int64, version int) (role string, active bool, err error) {
	var now int
	err = tx.QueryRowContext(ctx, `SELECT role, active, version FROM users WHERE id = $1 FOR UPDATE`, id).Scan(&role, &active, &now)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", false, errNotFound
	case err != nil:
		return "", false, err
	case role == superAdminRole || role == "owner":
		return "", false, fieldErrors{"form": "Akun ini tidak bisa diubah dari sini."}
	case now != version:
		return "", false, errStale
	}
	return role, active, nil
}

// SetAccountActive menonaktifkan atau mengaktifkan akun. Yang dinonaktifkan langsung keluar dari semua perangkat.
func (v *Villas) SetAccountActive(ctx context.Context, actor User, id int64, version int, active bool) error {
	if id == actor.ID {
		return fieldErrors{"form": "Akun sendiri tidak bisa dinonaktifkan."}
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if err := lockAccounts(ctx, tx); err != nil {
			return err
		}
		if _, _, err := findAccount(ctx, tx, id, version); err != nil {
			return err
		}
		var left bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM employees WHERE user_id = $1 AND NOT active)`, id).Scan(&left); err != nil {
			return err
		}
		if active && left {
			return fieldErrors{"form": "Pegawainya nonaktif. Aktifkan dulu di menu Karyawan."}
		}
		return setActive(ctx, tx, id, actor.ID, active)
	})
}

func setActive(ctx context.Context, tx *sql.Tx, id, actorID int64, active bool) error {
	if _, err := tx.ExecContext(ctx, `UPDATE users SET active = $2, version = version + 1, updated_at = now(), updated_by = $3 WHERE id = $1`, id, active, actorID); err != nil {
		return err
	}
	event := "akun_aktif"
	if !active {
		event = "akun_nonaktif"
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = $1`, id); err != nil {
			return err
		}
	}
	return logAccountChange(ctx, tx, event, id, actorID)
}

// syncEmployee menyamakan akun login dengan data pegawai yang baru disimpan: email, dan akunnya ikut nonaktif.
func syncEmployee(ctx context.Context, tx *sql.Tx, actor User, e Employee) error {
	var userID int64
	var active bool
	err := tx.QueryRowContext(ctx, `SELECT u.id, u.active FROM employees e JOIN users u ON u.id = e.user_id WHERE e.id = $1`, e.ID).Scan(&userID, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := emailTaken(ctx, tx, userID, e.Email); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET email = $2, version = version + 1, updated_at = now(), updated_by = $3 WHERE id = $1 AND COALESCE(email, '') <> COALESCE($2, '')`, userID, null(e.Email), actor.ID); err != nil {
		return err
	}
	if e.Active || !active {
		return nil
	}
	if userID == actor.ID {
		return fieldErrors{"form": "Data pegawai akun sendiri tidak bisa dinonaktifkan."}
	}
	if !actor.manages() {
		return fieldErrors{"form": "Pegawai ini punya akun login, jadi hanya Admin yang bisa menonaktifkannya."}
	}
	return setActive(ctx, tx, userID, actor.ID, false)
}

// ResetPassword memberi password awal baru, membuka kunci akun, dan mengeluarkannya dari semua perangkat.
func (v *Villas) ResetPassword(ctx context.Context, actor User, id int64, version int, password string) error {
	errs := fieldErrors{}
	if checkPassword(errs, password); len(errs) > 0 {
		return errs
	}
	hash := hashPassword(password)
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		// Urutan kuncinya sama dengan Login, supaya keduanya tidak saling menunggu.
		if _, err := tx.ExecContext(ctx, `DELETE FROM login_attempts WHERE key = 'akun:' || $1::bigint`, id); err != nil {
			return err
		}
		if _, _, err := findAccount(ctx, tx, id, version); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = $2, must_change = TRUE, version = version + 1, updated_at = now(), updated_by = $3 WHERE id = $1`, id, hash, actor.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = $1`, id); err != nil {
			return err
		}
		return logAccountChange(ctx, tx, "password_direset", id, actor.ID)
	})
}

// ReplaceInitialPassword mengganti password awal. Sesi yang sedang dipakai tetap jalan, yang lain diputus.
func (a *Auth) ReplaceInitialPassword(ctx context.Context, user User, token, password string) error {
	errs := fieldErrors{}
	if checkPassword(errs, password); len(errs) > 0 {
		return errs
	}
	var old string
	if err := a.db.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id = $1 AND must_change`, user.ID).Scan(&old); errors.Is(err, sql.ErrNoRows) {
		return errStale
	} else if err != nil {
		return err
	}
	if verifyPassword(password, old) {
		return fieldErrors{"password": "Pakai password yang berbeda dari password awal."}
	}
	hash := hashPassword(password)
	return inTx(ctx, a.db, func(tx *sql.Tx) error {
		// password_hash dicek lagi: password awalnya bisa saja baru di-reset.
		if err := updateOne(ctx, tx, `UPDATE users SET password_hash = $2, must_change = FALSE, version = version + 1, updated_at = now(), updated_by = $1 WHERE id = $1 AND must_change AND password_hash = $3`, user.ID, hash, old); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = $1 AND token_hash <> $2`, user.ID, tokenHash(token)); err != nil {
			return err
		}
		return logAccountChange(ctx, tx, "password_diganti", user.ID, user.ID)
	})
}

// managers hanya meneruskan Super Admin dan Admin.
func (s *server) managers(next func(http.ResponseWriter, *http.Request, User)) http.HandlerFunc {
	return s.staff(func(w http.ResponseWriter, r *http.Request, user User) {
		if !user.manages() {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "tidak punya akses"})
			return
		}
		next(w, r, user)
	})
}

func (s *server) writeAccounts(w http.ResponseWriter, r *http.Request, err error) {
	var list []UserAccount
	var staff []StaffOption
	if err == nil {
		list, staff, err = s.villas().UserAccounts(r.Context())
	}
	if err != nil {
		writeFailure(w, err)
		return
	}
	if viewer(r).Role != superAdminRole { // data diri r00t hanya untuk r00t
		for n := range list {
			if list[n].Role == superAdminRole {
				list[n].EmployeeID, list[n].Name, list[n].Phone, list[n].Email = nil, "", "", ""
			}
		}
	}
	access := map[string]map[string]string{}
	for _, role := range accessTypes {
		access[role] = accessOf(role)
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": list, "staff": staff, "types": accessTypes, "areas": accessAreas, "access": access})
}

func (s *server) listAccounts(w http.ResponseWriter, r *http.Request, _ User) {
	s.writeAccounts(w, r, nil)
}

// saveUserAccount dipakai untuk akun baru (POST) dan mengubah akun (PUT).
func (s *server) saveUserAccount(w http.ResponseWriter, r *http.Request, user User) {
	var id int64
	if r.Method == http.MethodPut {
		var ok bool
		if id, ok = pathID(w, r); !ok {
			return
		}
	}
	var in UserAccount
	if readJSON(w, r, &in) {
		in.ID = id
		s.writeAccounts(w, r, s.villas().SaveUserAccount(r.Context(), user, in))
	}
}

func (s *server) setAccountActive(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Active  bool `json:"active"`
		Version int  `json:"version"`
	}
	if readJSON(w, r, &in) {
		s.writeAccounts(w, r, s.villas().SetAccountActive(r.Context(), user, id, in.Version, in.Active))
	}
}

func (s *server) resetPassword(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Password string `json:"password"`
		Version  int    `json:"version"`
	}
	if readJSON(w, r, &in) {
		s.writeAccounts(w, r, s.villas().ResetPassword(r.Context(), user, id, in.Version, in.Password))
	}
}

// changePassword hanya untuk mengganti password awal, jadi tidak lewat staff yang menahannya.
func (s *server) changePassword(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(cookieName)
	var user User
	if err == nil {
		user, err = s.auth.UserByToken(r.Context(), cookie.Value)
	}
	if errors.Is(err, http.ErrNoCookie) || errors.Is(err, errNoSession) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "sesi berakhir"})
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	var in struct {
		Password string `json:"password"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.auth.ReplaceInitialPassword(s.audited(r, user).Context(), user, cookie.Value, in.Password); err != nil {
		writeFailure(w, err)
		return
	}
	user.MustChange = false
	s.writeSelf(w, r, user)
}
