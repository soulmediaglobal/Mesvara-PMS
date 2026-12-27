package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
)

const maxUnitItems = 500

// UnitItem adalah satu barang di daftar fasilitas property. RoomID kosong berarti bisa dipakai di mana saja.
type UnitItem struct {
	ID       int64  `json:"id"`
	Version  int    `json:"version"`
	OptionID *int64 `json:"optionId"` // barang di Konfigurasi. Kosong hanya untuk barang lama yang tidak ada di daftar
	Name     string `json:"name"`     // hanya dibaca
	Brand    string `json:"brand"`
	Qty      int64  `json:"qty"`
	RoomID   *int64 `json:"roomId"`
}

func (i *UnitItem) clean() fieldErrors {
	errs := fieldErrors{}
	cleanText(errs, "brand", &i.Brand, 120)
	if i.OptionID == nil && i.ID == 0 {
		errs["optionId"] = "Pilih fasilitasnya."
	}
	if i.Qty < 1 || i.Qty > 999 {
		errs["qty"] = "Isi jumlah 1 sampai 999."
	}
	return errs
}

func (v *Villas) getItems(ctx context.Context, unitID int64) ([]UnitItem, error) {
	list := []UnitItem{}
	err := v.each(ctx, `SELECT i.id, i.version, i.option_id, COALESCE(o.name, i.name) AS shown, COALESCE(i.brand, ''), i.qty, i.room_id
		FROM unit_items i LEFT JOIN property_options o ON o.id = i.option_id WHERE i.unit_id = $1 ORDER BY lower(COALESCE(o.name, i.name)), i.id`, unitID, func(rows *sql.Rows) error {
		var i UnitItem
		err := rows.Scan(&i.ID, &i.Version, &i.OptionID, &i.Name, &i.Brand, &i.Qty, &i.RoomID)
		list = append(list, i)
		return err
	})
	return list, err
}

// SaveItem menambah atau mengubah fasilitas. in.ID 0 berarti fasilitas baru.
func (v *Villas) SaveItem(ctx context.Context, user User, unitID int64, in UnitItem) error {
	if errs := in.clean(); len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if _, err := lockUnit(ctx, tx, unitID); err != nil {
			return err
		}
		if in.RoomID != nil {
			var ok bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM unit_rooms WHERE unit_id = $1 AND id = $2)`, unitID, *in.RoomID).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return errStale
			}
		}
		name, err := itemName(ctx, tx, unitID, in)
		if err != nil {
			return err
		}
		if in.ID != 0 {
			return updateOne(ctx, tx, `UPDATE unit_items SET name = $4, option_id = $9, brand = $5, qty = $6, room_id = $7, version = version + 1, updated_at = now(), updated_by = $8
				WHERE unit_id = $1 AND id = $2 AND version = $3`, unitID, in.ID, in.Version, name, null(in.Brand), in.Qty, in.RoomID, user.ID, in.OptionID)
		}
		var total int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM unit_items WHERE unit_id = $1`, unitID).Scan(&total); err != nil {
			return err
		}
		if total >= maxUnitItems {
			return fieldErrors{"form": "Fasilitasnya terlalu banyak."}
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO unit_items (unit_id, room_id, name, brand, qty, updated_by, option_id) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			unitID, in.RoomID, name, null(in.Brand), in.Qty, user.ID, in.OptionID)
		return err
	})
}

// itemName memastikan barang yang dipilih ada dan aktif, lalu mengembalikan namanya. Yang nonaktif, atau barang lama tanpa pilihan,
// hanya boleh untuk baris yang memang sudah begitu. Pilihannya dikunci supaya tidak terhapus sebelum barangnya tersimpan.
func itemName(ctx context.Context, tx *sql.Tx, unitID int64, in UnitItem) (name string, err error) {
	if in.OptionID == nil {
		err = tx.QueryRowContext(ctx, `SELECT name FROM unit_items WHERE unit_id = $1 AND id = $2 AND option_id IS NULL`, unitID, in.ID).Scan(&name)
	} else {
		err = tx.QueryRowContext(ctx, `SELECT name FROM property_options WHERE id = $1 AND (active AND list = 'barang'
			OR EXISTS (SELECT 1 FROM unit_items WHERE unit_id = $2 AND id = $3 AND option_id = $1)) FOR KEY SHARE`, *in.OptionID, unitID, in.ID).Scan(&name)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return name, err
	}
	if in.OptionID == nil {
		return "", fieldErrors{"optionId": "Pilih fasilitasnya."}
	}
	return "", fieldErrors{"optionId": "Barang ini sudah dinonaktifkan atau dihapus di Konfigurasi. Pilih yang lain."}
}

func (v *Villas) DeleteItem(ctx context.Context, unitID, id int64, version int) error {
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if _, err := lockUnit(ctx, tx, unitID); err != nil {
			return err
		}
		return updateOne(ctx, tx, `DELETE FROM unit_items WHERE unit_id = $1 AND id = $2 AND version = $3`, unitID, id, version)
	})
}

// saveItem dipakai untuk fasilitas baru (POST), mengubah (PUT), dan menghapus (DELETE).
func (s *server) saveItem(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in UnitItem
	if !readJSON(w, r, &in) {
		return
	}
	in.ID = 0
	if r.Method != http.MethodPost {
		if in.ID, ok = pathNumber(w, r, "item"); !ok {
			return
		}
	}
	var err error
	if r.Method == http.MethodDelete {
		err = s.villas().DeleteItem(r.Context(), id, in.ID, in.Version)
	} else {
		err = s.villas().SaveItem(r.Context(), user, id, in)
	}
	s.writeUnit(w, r, user, id, 0, err)
}
