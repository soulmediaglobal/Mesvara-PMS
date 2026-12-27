package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"
)

var contactKinds = []string{"Owner", "Sales", "Teknisi", "Customer Service"}

const maxVendorContacts = 10

// VendorContact adalah satu orang atau nomor yang bisa dihubungi di vendor itu. Semuanya boleh kosong, asal ada nama atau nomor HP.
type VendorContact struct {
	Name  string `json:"name"`
	Phone string `json:"phone"`
	Kind  string `json:"kind"` // salah satu contactKinds
}

// Vendor adalah pihak luar yang dipanggil atau dibayar per layanan, diatur di menu "Konfigurasi". Hanya nama yang wajib.
// Orang yang ditugaskan di tim property tetap di menu Karyawan. Sengaja berdiri sendiri: belum terhubung ke data property.
type Vendor struct {
	ID         int64           `json:"id"`
	CategoryID int64           `json:"categoryId"` // ditentukan sub menunya saat ditambahkan, sesudahnya tetap
	Name       string          `json:"name"`
	Wilayah    string          `json:"wilayah"` // kode provinsi sampai kelurahan, boleh belum lengkap
	Address    string          `json:"address"`
	MapURL     string          `json:"mapUrl"`
	Contacts   []VendorContact `json:"contacts"`
	Note       string          `json:"note"`
	Active     bool            `json:"active"`
	Version    int             `json:"version"`
	UpdatedAt  time.Time       `json:"updatedAt"` // hanya dibaca
	UpdatedBy  string          `json:"updatedBy"` // hanya dibaca, kosong untuk isi awal
}

func (a *Vendor) clean() fieldErrors {
	errs := fieldErrors{}
	if cleanText(errs, "name", &a.Name, 120); a.Name == "" {
		errs["name"] = "Nama vendor wajib diisi."
	}
	cleanPlace(errs, &a.Wilayah, &a.Address, &a.MapURL)
	contacts := []VendorContact{} // yang kosong semua diabaikan
	for i, c := range a.Contacts {
		key := fmt.Sprintf("contacts.%d.", i) // nomor sesuai urutan di form
		cleanText(errs, key+"name", &c.Name, 120)
		if cleanPhone(errs, key+"phone", &c.Phone); errs[key+"phone"] != "" {
			errs[key+"phone"] = "Nomor HP belum benar. Tulis tanpa kode negara, misalnya 81234567890."
		}
		if c.Kind != "" && !slices.Contains(contactKinds, c.Kind) {
			errs[key+"kind"] = "Pilih jenis kontak."
		}
		if c == (VendorContact{}) {
			continue
		}
		if c.Name == "" && c.Phone == "" && errs[key+"phone"] == "" {
			errs[key+"name"] = "Isi nama atau nomor HP-nya."
		}
		contacts = append(contacts, c)
	}
	if a.Contacts = contacts; len(contacts) > maxVendorContacts {
		errs["form"] = fmt.Sprintf("Kontak maksimal %d.", maxVendorContacts)
	}
	cleanText(errs, "note", &a.Note, 500)
	return errs
}

func (v *Villas) Vendors(ctx context.Context) ([]Vendor, error) {
	list, index := []Vendor{}, map[int64]int{}
	err := v.each(ctx, `SELECT a.id, a.category_id, a.name, COALESCE(a.wilayah, ''), COALESCE(a.address, ''), COALESCE(a.map_url, ''), COALESCE(a.note, ''), a.active, a.version, a.updated_at, COALESCE(u.username, '')
		FROM vendors a LEFT JOIN users u ON u.id = a.updated_by WHERE a.id > $1 ORDER BY lower(a.name), a.id`, 0, func(rows *sql.Rows) error {
		a := Vendor{Contacts: []VendorContact{}}
		err := rows.Scan(&a.ID, &a.CategoryID, &a.Name, &a.Wilayah, &a.Address, &a.MapURL, &a.Note, &a.Active, &a.Version, &a.UpdatedAt, &a.UpdatedBy)
		index[a.ID] = len(list)
		list = append(list, a)
		return err
	})
	if err != nil {
		return nil, err
	}
	err = v.each(ctx, `SELECT vendor_id, COALESCE(name, ''), COALESCE(phone, ''), COALESCE(kind, '') FROM vendor_contacts WHERE vendor_id > $1 ORDER BY vendor_id, pos`, 0, func(rows *sql.Rows) error {
		var id int64
		var c VendorContact
		err := rows.Scan(&id, &c.Name, &c.Phone, &c.Kind)
		if i, ok := index[id]; ok { // vendor yang ditambahkan di antara dua pembacaan dilewati
			list[i].Contacts = append(list[i].Contacts, c)
		}
		return err
	})
	return list, err
}

// SaveVendor menambah (ID 0) atau mengubah satu vendor. Vendor baru selalu aktif.
func (v *Villas) SaveVendor(ctx context.Context, user User, a Vendor) error {
	if errs := a.clean(); len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if err := checkWilayah(ctx, tx, a.Wilayah); err != nil {
			return err
		}
		if err := lockVendors(ctx, tx); err != nil {
			return err
		}
		if a.ID != 0 {
			err := tx.QueryRowContext(ctx, `SELECT category_id FROM vendors WHERE id = $1 AND version = $2`, a.ID, a.Version).Scan(&a.CategoryID)
			if errors.Is(err, sql.ErrNoRows) {
				return errStale
			}
			if err != nil {
				return err
			}
		}
		var category string
		err := tx.QueryRowContext(ctx, `SELECT name FROM vendor_categories WHERE id = $1`, a.CategoryID).Scan(&category)
		if errors.Is(err, sql.ErrNoRows) {
			return fieldErrors{"form": "Kategori vendor ini sudah dihapus. Muat ulang halamannya."}
		}
		if err != nil {
			return err
		}
		var taken bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM vendors WHERE category_id = $1 AND lower(name) = lower($2) AND id <> $3)`, a.CategoryID, a.Name, a.ID).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return fieldErrors{"name": fmt.Sprintf("Vendor ini sudah terdaftar di %s, termasuk yang nonaktif.", category)}
		}
		args := []any{a.Name, null(a.Wilayah), null(a.Address), null(a.MapURL), null(a.Note), user.ID}
		if a.ID == 0 {
			err = tx.QueryRowContext(ctx, `INSERT INTO vendors (name, wilayah, address, map_url, note, updated_by, category_id) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`, append(args, a.CategoryID)...).Scan(&a.ID)
		} else {
			err = updateOne(ctx, tx, `UPDATE vendors SET name = $1, wilayah = $2, address = $3, map_url = $4, note = $5,
				version = version + 1, updated_at = now(), updated_by = $6, active = $7 WHERE id = $8 AND version = $9`, append(args, a.Active, a.ID, a.Version)...)
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM vendor_contacts WHERE vendor_id = $1`, a.ID); err != nil {
			return err
		}
		for i, c := range a.Contacts {
			if _, err := tx.ExecContext(ctx, `INSERT INTO vendor_contacts (vendor_id, pos, name, phone, kind) VALUES ($1, $2, $3, $4, $5)`, a.ID, i, null(c.Name), null(c.Phone), null(c.Kind)); err != nil {
				return err
			}
		}
		return nil
	})
}

// checkProvider memastikan provider internet yang dipilih ada dan aktif. Yang nonaktif hanya boleh untuk property yang memang sudah memakainya.
// Barisnya dikunci supaya tidak terhapus sebelum property-nya tersimpan.
func checkProvider(ctx context.Context, tx *sql.Tx, unitID int64, vendorID *int64) (ok bool, err error) {
	if vendorID == nil {
		return true, nil
	}
	err = tx.QueryRowContext(ctx, `SELECT active OR EXISTS (SELECT 1 FROM unit_configs WHERE unit_id = $2 AND internet_vendor_id = $1)
		FROM vendors WHERE id = $1 AND category_id = (SELECT id FROM vendor_categories WHERE purpose = 'internet') FOR KEY SHARE`, *vendorID, unitID).Scan(&ok)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return ok, err
}

// Provider adalah satu pilihan provider internet di Profile. Halaman itu dibuka semua staf, jadi kontak dan catatannya tidak ikut.
type Provider struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

// Providers berisi vendor internet yang aktif, ditambah yang nonaktif tapi masih dipakai property.
func (v *Villas) Providers(ctx context.Context) ([]Provider, error) {
	list := []Provider{}
	err := v.each(ctx, `SELECT a.id, a.name, a.active FROM vendors a JOIN vendor_categories c ON c.id = a.category_id AND c.purpose = 'internet'
		WHERE a.id > $1 AND (a.active OR EXISTS (SELECT 1 FROM unit_configs WHERE internet_vendor_id = a.id)) ORDER BY a.id`, 0, func(rows *sql.Rows) error {
		var p Provider
		err := rows.Scan(&p.ID, &p.Name, &p.Active)
		list = append(list, p)
		return err
	})
	return list, err
}

// VendorChoice adalah satu pilihan vendor di form Kegiatan. Halaman itu dibuka semua staf, jadi kontak dan catatannya tidak ikut.
type VendorChoice struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Active   bool   `json:"active"`
}

// VendorChoices berisi vendor yang aktif, ditambah yang nonaktif tapi masih dipakai kegiatan. Urut per kategori, sama dengan sub menunya.
func (v *Villas) VendorChoices(ctx context.Context) ([]VendorChoice, error) {
	list := []VendorChoice{}
	err := v.each(ctx, `SELECT a.id, a.name, c.name, a.active FROM vendors a JOIN vendor_categories c ON c.id = a.category_id
		WHERE a.id > $1 AND (a.active OR EXISTS (SELECT 1 FROM unit_activities WHERE vendor_id = a.id)) ORDER BY c.id, lower(a.name), a.id`, 0, func(rows *sql.Rows) error {
		var c VendorChoice
		err := rows.Scan(&c.ID, &c.Name, &c.Category, &c.Active)
		list = append(list, c)
		return err
	})
	return list, err
}

// DeleteVendor hanya untuk vendor yang belum dipakai data lain. Setiap sambungan baru ke vendor juga harus diperiksa di sini.
func (v *Villas) DeleteVendor(ctx context.Context, id int64, version int) error {
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		var used, activities int
		if _, err := tx.ExecContext(ctx, `SELECT 1 FROM vendors WHERE id = $1 FOR UPDATE`, id); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM unit_configs WHERE internet_vendor_id = $1), (SELECT count(*) FROM unit_activities WHERE vendor_id = $1)`, id).Scan(&used, &activities); err != nil {
			return err
		}
		if used > 0 {
			return fieldErrors{"form": fmt.Sprintf("Vendor ini jadi provider internet di %d property, jadi tidak bisa dihapus. Cukup dinonaktifkan.", used)}
		}
		if activities > 0 {
			return fieldErrors{"form": fmt.Sprintf("Vendor ini tercatat di %d kegiatan, jadi tidak bisa dihapus. Cukup dinonaktifkan.", activities)}
		}
		return updateOne(ctx, tx, `DELETE FROM vendors WHERE id = $1 AND version = $2`, id, version)
	})
}

func (s *server) writeVendors(w http.ResponseWriter, r *http.Request, err error) {
	var list []Vendor
	var categories []VendorCategory
	if err == nil {
		categories, err = s.villas().VendorCategories(r.Context())
	}
	if err == nil {
		list, err = s.villas().Vendors(r.Context())
	}
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"vendors": list, "categories": categories, "contactKinds": contactKinds})
}

func (s *server) listVendors(w http.ResponseWriter, r *http.Request, _ User) {
	s.writeVendors(w, r, nil)
}

// saveVendor dipakai untuk vendor baru (POST), ubah (PUT), dan hapus (DELETE). Jawabannya selalu daftar terbaru.
func (s *server) saveVendor(w http.ResponseWriter, r *http.Request, user User) {
	var in Vendor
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
		s.writeVendors(w, r, s.villas().DeleteVendor(r.Context(), in.ID, in.Version))
		return
	}
	s.writeVendors(w, r, s.villas().SaveVendor(r.Context(), user, in))
}
