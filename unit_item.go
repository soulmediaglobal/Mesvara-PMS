package main

import (
	"context"
	"database/sql"
	"net/http"
	"strings"
	"unicode/utf8"
)

const maxUnitItems = 500

// UnitItem adalah satu barang di daftar fasilitas property. RoomID kosong berarti bisa dipakai di mana saja.
type UnitItem struct {
	ID      int64  `json:"id"`
	Version int    `json:"version"`
	Name    string `json:"name"`
	Brand   string `json:"brand"`
	Qty     int64  `json:"qty"`
	RoomID  *int64 `json:"roomId"`
}

func (i *UnitItem) clean() fieldErrors {
	errs := fieldErrors{}
	for key, field := range map[string]struct {
		value *string
		max   int
	}{"name": {&i.Name, 60}, "brand": {&i.Brand, 120}} {
		*field.value = strings.Join(strings.Fields(*field.value), " ")
		if utf8.RuneCountInString(*field.value) > field.max || strings.ContainsRune(*field.value, 0) {
			errs[key] = "Isian terlalu panjang atau berisi karakter yang tidak dikenal."
		}
	}
	if i.Name == "" {
		errs["name"] = "Pilih fasilitasnya."
	}
	if i.Qty < 1 || i.Qty > 999 {
		errs["qty"] = "Isi jumlah 1 sampai 999."
	}
	return errs
}

func (v *Villas) getItems(ctx context.Context, unitID int64) ([]UnitItem, error) {
	list := []UnitItem{}
	err := v.each(ctx, `SELECT id, version, name, COALESCE(brand, ''), qty, room_id FROM unit_items WHERE unit_id = $1 ORDER BY lower(name), id`, unitID, func(rows *sql.Rows) error {
		var i UnitItem
		err := rows.Scan(&i.ID, &i.Version, &i.Name, &i.Brand, &i.Qty, &i.RoomID)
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
		if in.ID != 0 {
			return updateOne(ctx, tx, `UPDATE unit_items SET name = $4, brand = $5, qty = $6, room_id = $7, version = version + 1, updated_at = now(), updated_by = $8
				WHERE unit_id = $1 AND id = $2 AND version = $3`, unitID, in.ID, in.Version, in.Name, null(in.Brand), in.Qty, in.RoomID, user.ID)
		}
		var total int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM unit_items WHERE unit_id = $1`, unitID).Scan(&total); err != nil {
			return err
		}
		if total >= maxUnitItems {
			return fieldErrors{"form": "Fasilitasnya terlalu banyak."}
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO unit_items (unit_id, room_id, name, brand, qty, updated_by) VALUES ($1, $2, $3, $4, $5, $6)`,
			unitID, in.RoomID, in.Name, null(in.Brand), in.Qty, user.ID)
		return err
	})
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
