package main

import (
	"context"
	"database/sql"
	"net/http"
)

// VendorCategory adalah satu sub menu di tab Vendor. Vendor menunjuk ke ID-nya, jadi mengganti nama langsung berlaku di semua vendornya.
type VendorCategory struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Purpose string `json:"purpose"` // internet: pilihan provider di Profile. Hanya dibaca, dan kategorinya tidak bisa dihapus
	Version int    `json:"version"`
}

func (v *Villas) VendorCategories(ctx context.Context) ([]VendorCategory, error) {
	list := []VendorCategory{}
	err := v.each(ctx, `SELECT id, name, COALESCE(purpose, ''), version FROM vendor_categories WHERE id > $1 ORDER BY id`, 0, func(rows *sql.Rows) error {
		var c VendorCategory
		err := rows.Scan(&c.ID, &c.Name, &c.Purpose, &c.Version)
		list = append(list, c)
		return err
	})
	return list, err
}

// SaveVendorCategory menambah (ID 0) atau mengganti nama satu kategori.
func (v *Villas) SaveVendorCategory(ctx context.Context, user User, c VendorCategory) error {
	errs := fieldErrors{}
	if cleanText(errs, "name", &c.Name, 40); c.Name == "" {
		errs["name"] = "Nama kategori wajib diisi."
	}
	if len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if err := lockVendors(ctx, tx); err != nil {
			return err
		}
		var taken bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM vendor_categories WHERE lower(name) = lower($1) AND id <> $2)`, c.Name, c.ID).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return fieldErrors{"name": "Kategori ini sudah ada."}
		}
		if c.ID == 0 {
			_, err := tx.ExecContext(ctx, `INSERT INTO vendor_categories (name, updated_by) VALUES ($1, $2)`, c.Name, user.ID)
			return err
		}
		return updateOne(ctx, tx, `UPDATE vendor_categories SET name = $1, version = version + 1, updated_at = now(), updated_by = $2 WHERE id = $3 AND version = $4`, c.Name, user.ID, c.ID, c.Version)
	})
}

func (v *Villas) DeleteVendorCategory(ctx context.Context, id int64, version int) error {
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if err := lockVendors(ctx, tx); err != nil {
			return err
		}
		var used, linked bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM vendors WHERE category_id = $1), EXISTS (SELECT 1 FROM vendor_categories WHERE id = $1 AND purpose IS NOT NULL)`, id).Scan(&used, &linked); err != nil {
			return err
		}
		if linked {
			return fieldErrors{"form": "Kategori ini dipakai pilihan provider internet di Profile property, jadi tidak bisa dihapus. Namanya boleh diganti."}
		}
		if used {
			return fieldErrors{"form": "Kategori ini masih berisi vendor, termasuk yang nonaktif, jadi tidak bisa dihapus."}
		}
		return updateOne(ctx, tx, `DELETE FROM vendor_categories WHERE id = $1 AND version = $2`, id, version)
	})
}

// lockVendors menahan perubahan vendor dan kategori lain sampai selesai. Urutannya harus selalu sama.
func lockVendors(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `LOCK TABLE vendor_categories, vendors IN SHARE ROW EXCLUSIVE MODE`)
	return err
}

// saveVendorCategory dipakai untuk kategori baru (POST), ganti nama (PUT), dan hapus (DELETE). Jawabannya sama dengan daftar vendor.
func (s *server) saveVendorCategory(w http.ResponseWriter, r *http.Request, user User) {
	var in VendorCategory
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
		s.writeVendors(w, r, s.villas().DeleteVendorCategory(r.Context(), in.ID, in.Version))
		return
	}
	s.writeVendors(w, r, s.villas().SaveVendorCategory(r.Context(), user, in))
}
