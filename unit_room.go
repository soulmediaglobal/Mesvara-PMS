package main

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/lib/pq"
)

const (
	maxUnitRooms = 500
	otherArea    = "Area Lain" // satu-satunya kategori yang punya subkategori. Namanya dikunci di Konfigurasi, sama seperti bedroom
)

// UnitRoom adalah satu ruangan di dalam property.
type UnitRoom struct {
	ID      int64   `json:"id"`
	Slug    string  `json:"slug"` // alamat halamannya
	Version int     `json:"version"`
	Name    string  `json:"name"`
	KindID  *int64  `json:"kindId"`  // kategori di Konfigurasi
	Kind    string  `json:"kind"`    // namanya, hanya dibaca
	Subkind string  `json:"subkind"` // hanya untuk Area Lain
	Photos  []int64 `json:"photos"`  // yang pertama jadi sampul
}

// UnitDetail adalah isi halaman konfigurasi satu property.
type UnitDetail struct {
	UnitRow
	Banner         *int64           `json:"banner"`     // foto banner pilihan staf
	VisitPhoto     *int64           `json:"visitPhoto"` // foto visit pertama, cadangan untuk banner
	OwnerPhone     string           `json:"ownerPhone"`
	Location       string           `json:"location"` // kabupaten atau kota
	Version        int              `json:"version"`  // untuk tab selain Kelengkapan data
	Info           UnitInfo         `json:"info"`
	Profile        Profile          `json:"profile"`
	RentMode       string           `json:"rentMode"` // utuh, kamar, dua, atau kosong
	Prices         []UnitPrice      `json:"prices"`
	PriceLog       []PriceLog       `json:"priceLog"`       // terbaru dulu
	LastCommission map[string]int64 `json:"lastCommission"` // per OTA, hanya ditawarkan
	Team           []TeamMember     `json:"team"`
	RoomList       []UnitRoom       `json:"roomList"`
	Items          []UnitItem       `json:"items"`
	ItemChoices    []FacilityOption `json:"itemChoices"` // pilihan untuk Items, dari Konfigurasi
	RoomKinds      []RoomKind       `json:"roomKinds"`
	Facilities     []string         `json:"facilities"` // dari pendaftaran, hanya ditawarkan
	VisitRooms     []Room           `json:"visitRooms"` // foto visit yang belum dipakai ruangan mana pun, hanya ditawarkan
}

// RoomKind adalah satu pilihan kategori ruangan.
type RoomKind struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

// RoomKinds berisi kategori yang aktif, ditambah yang nonaktif tapi masih dipakai ruangan. Urutannya sama dengan di Konfigurasi.
func (v *Villas) RoomKinds(ctx context.Context) ([]RoomKind, error) {
	list := []RoomKind{}
	err := v.each(ctx, `SELECT id, name, active FROM property_options o
		WHERE list = 'ruangan' AND id > $1 AND (active OR EXISTS (SELECT 1 FROM unit_rooms WHERE kind_id = o.id)) ORDER BY id`, 0, func(rows *sql.Rows) error {
		var k RoomKind
		err := rows.Scan(&k.ID, &k.Name, &k.Active)
		list = append(list, k)
		return err
	})
	return list, err
}

// roomKindName mengembalikan nama kategori yang dipilih, atau kosong kalau tidak boleh dipakai. Yang nonaktif hanya boleh untuk ruangan
// yang memang sudah memakainya. Barisnya dikunci supaya tidak terhapus sebelum ruangannya tersimpan.
func roomKindName(ctx context.Context, tx *sql.Tx, unitID, roomID int64, kindID *int64) (name string, err error) {
	err = tx.QueryRowContext(ctx, `SELECT name FROM property_options WHERE id = $1 AND list = 'ruangan'
		AND (active OR EXISTS (SELECT 1 FROM unit_rooms WHERE unit_id = $2 AND id = $3 AND kind_id = $1)) FOR KEY SHARE`, kindID, unitID, roomID).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return name, err
}

func (r *UnitRoom) clean() fieldErrors {
	errs := fieldErrors{}
	text := func(key string, value *string, limit int) {
		*value = strings.Join(strings.Fields(*value), " ")
		if utf8.RuneCountInString(*value) > limit || strings.ContainsRune(*value, 0) {
			errs[key] = "Isian terlalu panjang atau berisi karakter yang tidak dikenal."
		}
	}
	text("name", &r.Name, 80)
	if r.Name == "" {
		errs["name"] = "Nama ruangan wajib diisi."
	}
	if r.Kind == "" {
		errs["kind"] = "Pilih kategori ruangan. Yang nonaktif di Konfigurasi tidak bisa dipilih."
	}
	if r.Kind != otherArea {
		r.Subkind = ""
	} else if text("subkind", &r.Subkind, 60); r.Subkind == "" {
		errs["subkind"] = "Pilih subkategorinya."
	}
	seen := map[int64]bool{}
	for _, id := range r.Photos {
		if seen[id] {
			errs["photos"] = "Foto yang sama dipakai dua kali."
		}
		seen[id] = true
	}
	if len(r.Photos) > maxRows {
		errs["form"] = "Fotonya terlalu banyak, maksimal 50."
	}
	return errs
}

// lockUnit mengunci satu property yang siap operasional dan mengembalikan nomor pendaftarannya.
func lockUnit(ctx context.Context, tx *sql.Tx, unitID int64) (villaID int64, err error) {
	err = tx.QueryRowContext(ctx, `SELECT u.villa_id FROM villa_units u JOIN villas v ON v.id = u.villa_id
		WHERE u.id = $1 AND u.name IS NOT NULL AND v.operational_on IS NOT NULL FOR UPDATE OF u`, unitID).Scan(&villaID)
	if errors.Is(err, sql.ErrNoRows) {
		err = errNotFound
	}
	return villaID, err
}

// prepareUnit menyiapkan baris konfigurasi dan kamar tidur awal sesuai jumlah kamar di pendaftaran, satu kali saja per property.
func (v *Villas) prepareUnit(ctx context.Context, user User, unitID int64) error {
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if _, err := lockUnit(ctx, tx, unitID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `WITH fresh AS (
				UPDATE villa_units SET rooms_created = TRUE WHERE id = $1 AND NOT rooms_created AND rooms IS NOT NULL RETURNING id, rooms)
			INSERT INTO unit_rooms (unit_id, name, kind, kind_id, updated_by)
			SELECT id, 'Kamar ' || n, $3, (SELECT id FROM property_options WHERE list = 'ruangan' AND name = $3), $2 FROM fresh, generate_series(1, fresh.rooms) n ORDER BY n`, unitID, user.ID, bedroom)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO unit_configs (unit_id) VALUES ($1) ON CONFLICT DO NOTHING`, unitID)
		return err
	})
}

// GetUnit mengembalikan satu property yang siap operasional, lengkap dengan ruangannya.
func (v *Villas) GetUnit(ctx context.Context, user User, id int64) (UnitDetail, error) {
	out := UnitDetail{RoomList: []UnitRoom{}, Facilities: []string{}, VisitRooms: []Room{}}
	if err := v.prepareUnit(ctx, user, id); err != nil {
		return out, err
	}
	err := v.db.QueryRowContext(ctx, `SELECT u.id, u.name, COALESCE((SELECT name FROM property_options WHERE id = u.kind_id), ''), u.rooms, COALESCE(o.name, ''),
			to_char(v.operational_on, `+dateSQL+`), v.id, ARRAY(SELECT p.name FROM unit_facilities f JOIN property_options p ON p.id = f.option_id WHERE f.unit_id = u.id ORDER BY p.id) || u.facilities, u.banner_id,
			(SELECT p.file_id FROM visit_photos p JOIN visit_rooms r ON r.id = p.room_id WHERE r.villa_id = v.id ORDER BY r.id, p.pos LIMIT 1),
			COALESCE(o.phone, ''), COALESCE((SELECT name FROM wilayah WHERE code = split_part(u.wilayah, '.', 1) || '.' || split_part(u.wilayah, '.', 2)), ''), `+agreementEndsSQL+`
		FROM villa_units u JOIN villas v ON v.id = u.villa_id LEFT JOIN owners o ON o.id = v.owner_id
		WHERE u.id = $1 AND u.name IS NOT NULL AND v.operational_on IS NOT NULL`, id).
		Scan(&out.ID, &out.Name, &out.Kind, &out.Rooms, &out.OwnerName, &out.OperationalOn, &out.VillaID, pq.Array(&out.Facilities), &out.Banner, &out.VisitPhoto, &out.OwnerPhone, &out.Location, &out.AgreementEnds)
	if errors.Is(err, sql.ErrNoRows) {
		return out, errNotFound
	}
	if err != nil {
		return out, err
	}

	if err := v.getConfig(ctx, &out); err != nil {
		return out, err
	}

	if err := v.getPriceLog(ctx, &out); err != nil {
		return out, err
	}

	if out.Profile, err = v.getProfile(ctx, id); err != nil {
		return out, err
	}

	if out.Team, err = v.getTeam(ctx, id); err != nil {
		return out, err
	}

	err = v.each(ctx, `SELECT r.id, r.version, r.name, r.kind_id, (SELECT name FROM property_options WHERE id = r.kind_id), COALESCE(r.subkind, ''),
			(SELECT COALESCE(array_agg(p.file_id ORDER BY p.pos), '{}') FROM unit_room_photos p WHERE p.room_id = r.id)
		FROM unit_rooms r WHERE r.unit_id = $1 ORDER BY r.id`, id, func(rows *sql.Rows) error {
		r := UnitRoom{Photos: []int64{}}
		err := rows.Scan(&r.ID, &r.Version, &r.Name, &r.KindID, &r.Kind, &r.Subkind, pq.Array(&r.Photos))
		out.RoomList = append(out.RoomList, r)
		return err
	})
	if err != nil {
		return out, err
	}
	ids, names := []int64{}, []string{}
	for _, r := range out.RoomList {
		ids, names = append(ids, r.ID), append(names, r.Name)
	}
	roomSlugs := slugs(ids, names)
	for n := range out.RoomList {
		out.RoomList[n].Slug = roomSlugs[out.RoomList[n].ID]
	}
	unitSlugs, err := v.unitSlugs(ctx)
	if err != nil {
		return out, err
	}
	out.Slug = unitSlugs[id]
	if out.RoomKinds, err = v.RoomKinds(ctx); err != nil {
		return out, err
	}
	if out.ItemChoices, err = v.Facilities(ctx); err != nil {
		return out, err
	}
	if out.Items, err = v.getItems(ctx, id); err != nil {
		return out, err
	}
	err = v.each(ctx, `SELECT COALESCE(r.name, ''), array_agg(p.file_id ORDER BY p.pos)
		FROM visit_rooms r JOIN visit_photos p ON p.room_id = r.id
		WHERE r.villa_id = $1 AND NOT EXISTS (SELECT 1 FROM unit_room_photos u WHERE u.file_id = p.file_id)
		GROUP BY r.id ORDER BY r.id`, out.VillaID, func(rows *sql.Rows) error {
		var r Room
		err := rows.Scan(&r.Name, pq.Array(&r.Photos))
		out.VisitRooms = append(out.VisitRooms, r)
		return err
	})
	return out, err
}

// SaveBanner mengganti foto banner property.
func (v *Villas) SaveBanner(ctx context.Context, unitID, photo int64) error {
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		villaID, err := lockUnit(ctx, tx, unitID)
		if err != nil {
			return err
		}
		if err := checkFiles(ctx, tx, villaID, []int64{photo}); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE villa_units SET banner_id = $2 WHERE id = $1`, unitID, photo)
		return err
	})
}

// SaveRoom menyimpan satu ruangan. in.ID kosong berarti ruangan baru.
func (v *Villas) SaveRoom(ctx context.Context, user User, unitID int64, in UnitRoom) (int64, error) {
	id := in.ID
	err := inTx(ctx, v.db, func(tx *sql.Tx) error {
		villaID, err := lockUnit(ctx, tx, unitID)
		if err != nil {
			return err
		}
		if in.Kind, err = roomKindName(ctx, tx, unitID, id, in.KindID); err != nil {
			return err
		}
		if errs := in.clean(); len(errs) > 0 {
			return errs
		}
		if id == 0 {
			var total int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM unit_rooms WHERE unit_id = $1`, unitID).Scan(&total); err != nil {
				return err
			}
			if total >= maxUnitRooms {
				return fieldErrors{"form": "Ruangannya terlalu banyak."}
			}
			err = tx.QueryRowContext(ctx, `INSERT INTO unit_rooms (unit_id, name, kind, subkind, updated_by, kind_id) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
				unitID, in.Name, in.Kind, null(in.Subkind), user.ID, in.KindID).Scan(&id)
		} else {
			if in.Kind != bedroom {
				if err := noBookings(ctx, tx, id, "kind", "Kamar ini punya riwayat booking, jadi kategorinya tetap Kamar Tidur."); err != nil {
					return err
				}
				if err := noListings(ctx, tx, id, "kind", "Kamar ini dipakai di listing OTA, jadi kategorinya tetap Kamar Tidur."); err != nil {
					return err
				}
			}
			err = updateOne(ctx, tx, `UPDATE unit_rooms SET name = $4, kind = $5, kind_id = $8, subkind = $6, version = version + 1, updated_at = now(), updated_by = $7
				WHERE unit_id = $1 AND id = $2 AND version = $3`, unitID, id, in.Version, in.Name, in.Kind, null(in.Subkind), user.ID, in.KindID)
		}
		if err != nil {
			return err
		}
		if err := checkFiles(ctx, tx, villaID, in.Photos); err != nil {
			return err
		}
		var taken bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM unit_room_photos WHERE file_id = ANY($1) AND room_id <> $2)`,
			pqInts(in.Photos), id).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return fieldErrors{"photos": "Ada foto yang sudah dipakai di ruangan lain."}
		}

		exec := func(query string, args ...any) {
			if err == nil {
				_, err = tx.ExecContext(ctx, query, args...)
			}
		}
		exec(`DELETE FROM unit_room_photos WHERE room_id = $1`, id)
		for pos, file := range in.Photos {
			exec(`INSERT INTO unit_room_photos (file_id, room_id, pos) VALUES ($1, $2, $3)`, file, id, pos)
		}
		return err
	})
	return id, err
}

// noBookings menolak dengan pesan kalau ruangan pernah dibooking atau diblokir.
func noBookings(ctx context.Context, tx *sql.Tx, roomID int64, key, message string) error {
	var used bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM bookings WHERE room_id = $1)`, roomID).Scan(&used); err != nil {
		return err
	}
	if used {
		return fieldErrors{key: message}
	}
	return nil
}

// DeleteRoom menghapus satu ruangan. Fasilitasnya tetap ada tanpa ruangan. Fotonya ikut terlepas, lalu dibuang cleanupPhotos kalau tidak dipakai di tempat lain.
func (v *Villas) DeleteRoom(ctx context.Context, unitID, id int64, version int) error {
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if _, err := lockUnit(ctx, tx, unitID); err != nil {
			return err
		}
		if err := noBookings(ctx, tx, id, "form", "Kamar ini punya riwayat booking, jadi tidak bisa dihapus."); err != nil {
			return err
		}
		if err := noListings(ctx, tx, id, "form", "Kamar ini dipakai di listing OTA. Ubah atau hapus listing-nya dulu di tab Profile."); err != nil {
			return err
		}
		return updateOne(ctx, tx, `DELETE FROM unit_rooms WHERE unit_id = $1 AND id = $2 AND version = $3`, unitID, id, version)
	})
}

// filledUnit bernilai benar kalau property u sudah berisi data di Management Property.
const filledUnit = `(EXISTS (SELECT 1 FROM unit_rooms r WHERE r.unit_id = u.id AND
		EXISTS (SELECT 1 FROM unit_room_photos WHERE room_id = r.id))
	OR EXISTS (SELECT 1 FROM unit_items WHERE unit_id = u.id)
	OR EXISTS (SELECT 1 FROM unit_configs WHERE unit_id = u.id AND version > 1)
	OR EXISTS (SELECT 1 FROM unit_listings WHERE unit_id = u.id)
	OR EXISTS (SELECT 1 FROM unit_activities WHERE unit_id = u.id)
	OR EXISTS (SELECT 1 FROM cash_books WHERE unit_id = u.id)
	OR EXISTS (SELECT 1 FROM owner_investments WHERE unit_id = u.id)
	OR EXISTS (SELECT 1 FROM pockets WHERE unit_id = u.id AND party <> 'ota')
	OR EXISTS (SELECT 1 FROM bookings WHERE unit_id = u.id))`

// keepFilledUnits menolak penghapusan property yang sudah berisi data di Management Property.
func keepFilledUnits(ctx context.Context, tx *sql.Tx, villaID int64, units []Unit) error {
	keep := []int64{}
	for _, u := range units {
		if u.ID != nil && !u.empty() {
			keep = append(keep, *u.ID)
		}
	}
	var name string
	err := tx.QueryRowContext(ctx, `SELECT COALESCE(u.name, 'Property') FROM villa_units u WHERE u.villa_id = $1 AND NOT u.id = ANY($2)
		AND `+filledUnit+` ORDER BY u.pos LIMIT 1`, villaID, pqInts(keep)).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return fieldErrors{"units": name + " tidak bisa dihapus karena datanya sudah diisi di Management Property."}
}
