package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

// Channel adalah satu pilihan channel. About hanya membantu pencarian. Ikonnya di web/src/assets/sosmed.
type Channel struct {
	Name  string `json:"name"`
	About string `json:"about"`
}

var socialChannels = []Channel{
	{"Instagram", "IG"}, {"TikTok", "TT"}, {"Facebook", "FB, Meta"}, {"YouTube", "YT"}, {"WhatsApp", "WA, WhatsApp Business"}, {"X", "Twitter"}, {"Threads", "Meta"},
	{"LinkedIn", "Jaringan profesional"}, {"Pinterest", "Papan gambar"}, {"Telegram", "TG"}, {"LINE", "LINE Official Account"}, {"Lemon8", "ByteDance"}, {"Snapchat", "Snap"}, {"Discord", "Komunitas"}, {emailChannel, "Alamat email"},
}

const emailChannel = "Email" // tidak punya URL profil, jadi URL-nya mailto dari alamatnya

// SocialAccount adalah satu akun social media manajemen. Password tidak pernah ikut di daftar, hanya lewat ShowSocialPassword.
type SocialAccount struct {
	ID          int64      `json:"id"`
	Channel     string     `json:"channel"`
	URL         string     `json:"url"`
	Username    string     `json:"username"`
	Owner       string     `json:"owner"`              // pemegang akun, dipakai untuk nama sumber permintaan
	Password    string     `json:"password,omitempty"` // hanya diterima. Kosong saat mengubah berarti tidak diganti
	HasPassword bool       `json:"hasPassword"`        // hanya dibaca
	Version     int        `json:"version"`
	UpdatedAt   time.Time  `json:"updatedAt"` // hanya dibaca
	UpdatedBy   string     `json:"updatedBy"` // hanya dibaca
	SeenAt      *time.Time `json:"seenAt"`    // terakhir kali passwordnya dibuka, hanya dibaca
	SeenBy      string     `json:"seenBy"`    // hanya dibaca
}

func (a *SocialAccount) clean() fieldErrors {
	errs := fieldErrors{}
	cleanText(errs, "channel", &a.Channel, 60)
	if a.Channel == "" {
		errs["channel"] = "Pilih channel."
	}
	for _, c := range socialChannels {
		if strings.EqualFold(c.Name, a.Channel) {
			a.Channel = c.Name
		}
	}
	cleanText(errs, "owner", &a.Owner, 60)
	if a.Channel == emailChannel {
		if cleanEmail(errs, "username", &a.Username); a.Username == "" {
			errs["username"] = "Alamat email wajib diisi."
		}
		a.URL = "mailto:" + a.Username
	} else {
		if a.URL = cleanLink(a.URL); a.URL == "" || strings.ContainsRune(a.URL, 0) {
			errs["url"] = "Link belum benar. Salin link profil dari channel-nya."
		}
		cleanText(errs, "username", &a.Username, 200)
		if a.Username = strings.TrimPrefix(a.Username, "@"); a.Username == "" {
			errs["username"] = "Username wajib diisi."
		}
	}
	if utf8.RuneCountInString(a.Password) > 200 || strings.ContainsRune(a.Password, 0) {
		errs["password"] = "Password terlalu panjang atau berisi karakter yang tidak dikenal."
	}
	return errs
}

func (v *Villas) SocialAccounts(ctx context.Context) ([]SocialAccount, error) {
	list := []SocialAccount{}
	err := v.each(ctx, `SELECT a.id, a.channel, a.url, a.username, COALESCE(a.owner_name, ''), a.password IS NOT NULL, a.version, a.updated_at, u.username, s.at, COALESCE(s.username, '')
		FROM social_accounts a JOIN users u ON u.id = a.updated_by
		LEFT JOIN LATERAL (SELECT w.at, su.username FROM social_password_views w JOIN users su ON su.id = w.user_id WHERE w.account_id = a.id ORDER BY w.id DESC LIMIT 1) s ON TRUE
		WHERE a.id > $1 ORDER BY a.id`, 0, func(rows *sql.Rows) error {
		var a SocialAccount
		err := rows.Scan(&a.ID, &a.Channel, &a.URL, &a.Username, &a.Owner, &a.HasPassword, &a.Version, &a.UpdatedAt, &a.UpdatedBy, &a.SeenAt, &a.SeenBy)
		list = append(list, a)
		return err
	})
	return list, err
}

// SaveSocialAccount menambah (ID 0) atau mengubah satu akun. secret nil berarti server belum punya kunci enkripsi.
func (v *Villas) SaveSocialAccount(ctx context.Context, user User, secret *vault, a SocialAccount) error {
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if err := lockAccountsAndOptions(ctx, tx); err != nil {
			return err
		}
		_, err := storeSocialAccount(ctx, tx, user, secret, a)
		return err
	})
}

// storeSocialAccount menyimpan satu akun setelah lockAccountsAndOptions, dan mengembalikan nomornya.
func storeSocialAccount(ctx context.Context, tx *sql.Tx, user User, secret *vault, a SocialAccount) (int64, error) {
	errs := a.clean()
	if a.Password != "" && secret == nil {
		errs["password"] = "Password belum bisa disimpan karena kunci enkripsi (SECRET_KEY) belum diisi di server."
	}
	if len(errs) > 0 {
		return 0, errs
	}
	var sealed []byte // nil disimpan sebagai kosong
	if a.Password != "" {
		sealed = secret.seal(a.Password)
	}
	var taken bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM social_accounts WHERE lower(channel) = lower($1) AND lower(username) = lower($2) AND id <> $3)`, a.Channel, a.Username, a.ID).Scan(&taken); err != nil {
		return 0, err
	}
	if taken {
		return 0, fieldErrors{"username": "Akun ini sudah terdaftar."}
	}
	if a.ID == 0 {
		err := tx.QueryRowContext(ctx, `INSERT INTO social_accounts (channel, url, username, owner_name, password, updated_by) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
			a.Channel, a.URL, a.Username, null(a.Owner), sealed, user.ID).Scan(&a.ID)
		return a.ID, err
	}
	if err := updateOne(ctx, tx, `UPDATE social_accounts SET channel = $1, url = $2, username = $3, owner_name = $4, password = COALESCE($5, password),
		version = version + 1, updated_at = now(), updated_by = $6 WHERE id = $7 AND version = $8`, a.Channel, a.URL, a.Username, null(a.Owner), sealed, user.ID, a.ID, a.Version); err != nil {
		return 0, err
	}
	return a.ID, renameSource(ctx, tx, a)
}

func (v *Villas) DeleteSocialAccount(ctx context.Context, id int64, version int) error {
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if err := lockAccountsAndOptions(ctx, tx); err != nil {
			return err
		}
		var used string
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE((SELECT name FROM property_options WHERE account_id = $1), '')`, id).Scan(&used); err != nil {
			return err
		}
		if used != "" {
			return fieldErrors{"form": "Akun ini dipakai sumber permintaan " + used + ", jadi tidak bisa dihapus. Hapus atau ganti dulu sumbernya di Pengaturan Property."}
		}
		return updateOne(ctx, tx, `DELETE FROM social_accounts WHERE id = $1 AND version = $2`, id, version)
	})
}

// ShowSocialPassword membuka satu password dan mencatat siapa yang melihatnya. Kalau tidak bisa dicatat, passwordnya tidak diberikan.
func (v *Villas) ShowSocialPassword(ctx context.Context, user User, secret *vault, id int64) (string, error) {
	var password string
	err := inTx(ctx, v.db, func(tx *sql.Tx) error {
		var sealed []byte
		var account string
		err := tx.QueryRowContext(ctx, `SELECT password, channel || ' ' || username FROM social_accounts WHERE id = $1 AND password IS NOT NULL`, id).Scan(&sealed, &account)
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if secret == nil {
			return fieldErrors{"form": "Password belum bisa dibuka karena kunci enkripsi (SECRET_KEY) belum diisi di server."}
		}
		if password, err = secret.open(sealed); err != nil {
			return fieldErrors{"form": "Password ini dienkripsi dengan kunci lain, jadi tidak bisa dibuka di sini. Samakan kuncinya, atau isi ulang passwordnya."}
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO social_password_views (account_id, account, user_id) VALUES ($1, $2, $3)`, id, account, user.ID)
		return err
	})
	if err != nil {
		return "", err
	}
	return password, nil
}

func (s *server) writeSocialAccounts(w http.ResponseWriter, r *http.Request, err error) {
	var list []SocialAccount
	if err == nil {
		list, err = s.villas().SocialAccounts(r.Context())
	}
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": list, "channels": socialChannels})
}

func (s *server) listSocialAccounts(w http.ResponseWriter, r *http.Request, _ User) {
	s.writeSocialAccounts(w, r, nil)
}

// saveSocialAccount dipakai untuk akun baru (POST), ubah (PUT), dan hapus (DELETE). Jawabannya selalu daftar terbaru.
func (s *server) saveSocialAccount(w http.ResponseWriter, r *http.Request, user User) {
	var in SocialAccount
	if !readJSON(w, r, &in) {
		return
	}
	in.ID = 0
	if r.Method != http.MethodPost {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		in.ID = id
	}
	if r.Method == http.MethodDelete {
		s.writeSocialAccounts(w, r, s.villas().DeleteSocialAccount(r.Context(), in.ID, in.Version))
		return
	}
	s.writeSocialAccounts(w, r, s.villas().SaveSocialAccount(r.Context(), user, s.secret, in))
}

// showSocialPassword memakai POST karena setiap pembukaan dicatat.
func (s *server) showSocialPassword(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	password, err := s.villas().ShowSocialPassword(r.Context(), user, s.secret, id)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"password": password})
}
