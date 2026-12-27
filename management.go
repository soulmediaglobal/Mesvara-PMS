package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

const maxPICs = 10

// PIC adalah satu orang penanggung jawab di data manajemen. Yang pertama kontak utama.
type PIC struct {
	Name  string `json:"name"`
	Phone string `json:"phone"`
	Email string `json:"email"`
}

// Management adalah data perusahaan pengelola, diatur di menu "Konfigurasi". Hanya ada satu untuk seluruh aplikasi.
type Management struct {
	Name      string     `json:"name"`
	Phone     string     `json:"phone"`
	Email     string     `json:"email"`
	Wilayah   string     `json:"wilayah"` // kode provinsi sampai kelurahan, boleh belum lengkap
	Address   string     `json:"address"`
	MapURL    string     `json:"mapUrl"`
	PICs      []PIC      `json:"pics"`
	Version   int        `json:"version"`             // 0 berarti belum pernah disimpan
	UpdatedAt *time.Time `json:"updatedAt,omitempty"` // hanya dibaca
	UpdatedBy string     `json:"updatedBy,omitempty"` // hanya dibaca
}

func (m *Management) clean() fieldErrors {
	errs := fieldErrors{}
	cleanText(errs, "name", &m.Name, 120)
	if m.Name == "" {
		errs["name"] = "Nama manajemen wajib diisi."
	}
	phone := func(key string, value *string) {
		if cleanPhone(errs, key, value); errs[key] != "" {
			errs[key] = "Nomor HP belum benar. Tulis tanpa kode negara, misalnya 81234567890."
		}
	}
	phone("phone", &m.Phone)
	cleanEmail(errs, "email", &m.Email)
	pics := []PIC{} // yang kosong semua diabaikan
	for i, p := range m.PICs {
		key := fmt.Sprintf("pics.%d.", i) // nomor sesuai urutan di form
		cleanText(errs, key+"name", &p.Name, 120)
		phone(key+"phone", &p.Phone)
		cleanEmail(errs, key+"email", &p.Email)
		if p == (PIC{}) {
			continue
		}
		if p.Name == "" {
			errs[key+"name"] = "Nama PIC wajib diisi."
		}
		pics = append(pics, p)
	}
	if m.PICs = pics; len(pics) > maxPICs {
		errs["form"] = fmt.Sprintf("PIC maksimal %d orang.", maxPICs)
	}
	cleanPlace(errs, &m.Wilayah, &m.Address, &m.MapURL)
	return errs
}

// cleanPlace merapikan lokasi, alamat, dan link Google Maps yang boleh kosong. Kode lokasinya diperiksa checkWilayah.
func cleanPlace(errs fieldErrors, wilayah, address, mapURL *string) {
	*wilayah, *address, *mapURL = strings.TrimSpace(*wilayah), strings.TrimSpace(*address), strings.TrimSpace(*mapURL)
	if utf8.RuneCountInString(*address) > 500 || strings.ContainsRune(*address, 0) {
		errs["address"] = "Isian terlalu panjang atau berisi karakter yang tidak dikenal."
	}
	if *mapURL != "" {
		if *mapURL = cleanLink(*mapURL); *mapURL == "" || strings.ContainsRune(*mapURL, 0) {
			errs["mapUrl"] = "Link belum benar. Salin link dari tombol Bagikan di Google Maps."
		}
	}
}

func checkWilayah(ctx context.Context, tx *sql.Tx, code string) error {
	if code == "" {
		return nil
	}
	var ok bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM wilayah WHERE code = $1)`, strings.ReplaceAll(code, "\x00", "")).Scan(&ok); err != nil {
		return err
	}
	if !ok || strings.ContainsRune(code, 0) {
		return fieldErrors{"wilayah": "Lokasi tidak dikenal."}
	}
	return nil
}

// Management membaca data manajemen. Kosong dengan Version 0 kalau belum pernah diisi.
func (v *Villas) Management(ctx context.Context) (Management, error) {
	m := Management{PICs: []PIC{}}
	err := v.db.QueryRowContext(ctx, `SELECT m.name, COALESCE(m.phone, ''), COALESCE(m.email, ''), COALESCE(m.wilayah, ''), COALESCE(m.address, ''), COALESCE(m.map_url, ''), m.version, m.updated_at, u.username
		FROM management m JOIN users u ON u.id = m.updated_by`).
		Scan(&m.Name, &m.Phone, &m.Email, &m.Wilayah, &m.Address, &m.MapURL, &m.Version, &m.UpdatedAt, &m.UpdatedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return m, nil
	}
	if err != nil {
		return m, err
	}
	rows, err := v.db.QueryContext(ctx, `SELECT COALESCE(name, ''), COALESCE(phone, ''), COALESCE(email, '') FROM management_pics ORDER BY pos`)
	if err != nil {
		return m, err
	}
	defer rows.Close()
	for rows.Next() {
		var p PIC
		if err := rows.Scan(&p.Name, &p.Phone, &p.Email); err != nil {
			return m, err
		}
		m.PICs = append(m.PICs, p)
	}
	return m, rows.Err()
}

func (v *Villas) SaveManagement(ctx context.Context, user User, m Management) error {
	if errs := m.clean(); len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if err := checkWilayah(ctx, tx, m.Wilayah); err != nil {
			return err
		}
		args := []any{m.Name, null(m.Phone), null(m.Email), null(m.Wilayah), null(m.Address), null(m.MapURL), user.ID}
		// Dua orang mengisi pertama kali bersamaan: yang kedua diminta memuat data terbaru.
		query := `INSERT INTO management (name, phone, email, wilayah, address, map_url, updated_by) VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT DO NOTHING`
		if m.Version != 0 {
			query = `UPDATE management SET name = $1, phone = $2, email = $3, wilayah = $4, address = $5, map_url = $6,
				version = version + 1, updated_at = now(), updated_by = $7 WHERE version = $8`
			args = append(args, m.Version)
		}
		if err := updateOne(ctx, tx, query, args...); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM management_pics`); err != nil {
			return err
		}
		for i, p := range m.PICs {
			if _, err := tx.ExecContext(ctx, `INSERT INTO management_pics (pos, name, phone, email) VALUES ($1, $2, $3, $4)`, i, p.Name, null(p.Phone), null(p.Email)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *server) writeManagement(w http.ResponseWriter, r *http.Request, err error) {
	var m Management
	if err == nil {
		m, err = s.villas().Management(r.Context())
	}
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]Management{"management": m})
}

func (s *server) getManagement(w http.ResponseWriter, r *http.Request, _ User) {
	s.writeManagement(w, r, nil)
}

func (s *server) saveManagement(w http.ResponseWriter, r *http.Request, user User) {
	var in Management
	if readJSON(w, r, &in) {
		s.writeManagement(w, r, s.villas().SaveManagement(r.Context(), user, in))
	}
}
