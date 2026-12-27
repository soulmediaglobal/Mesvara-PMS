package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/lib/pq"
)

// Unit adalah satu property di dalam pendaftaran.
type Unit struct {
	ID          *int64   `json:"id"`
	Name        string   `json:"name"`
	Wilayah     string   `json:"wilayah"` // kode provinsi sampai kelurahan, kodeposnya ikut dari sini
	Address     string   `json:"address"`
	MapURL      string   `json:"mapUrl"`
	KindID      *int64   `json:"kindId"` // jenis property, pilihannya di Konfigurasi, Pengaturan Property
	Kind        string   `json:"kind"`   // nama jenisnya, hanya dibaca
	Rooms       *int64   `json:"rooms"`
	FacilityIDs []int64  `json:"facilityIds"` // fasilitas dan barang yang dicentang, pilihannya di Konfigurasi
	Facilities  []string `json:"facilities"`  // catatan lama yang tidak ada di daftar. Hanya bisa dilepas
}

func (u Unit) empty() bool {
	return u.Name == "" && u.Wilayah == "" && u.Address == "" && u.MapURL == "" && u.KindID == nil && u.Rooms == nil && len(u.FacilityIDs) == 0 && len(u.Facilities) == 0
}

func cleanUnits(units []Unit, errs fieldErrors) {
	if len(units) > maxRows {
		errs["units"] = "Property-nya terlalu banyak."
		return
	}
	for n := range units {
		u, key := &units[n], fmt.Sprintf("units.%d.", n)
		u.Name = strings.TrimSpace(u.Name)
		if utf8.RuneCountInString(u.Name) > 120 || strings.ContainsRune(u.Name, 0) {
			errs[key+"name"] = "Isian terlalu panjang atau berisi karakter yang tidak dikenal."
		}
		u.Wilayah, u.Address, u.MapURL = strings.TrimSpace(u.Wilayah), strings.TrimSpace(u.Address), strings.TrimSpace(u.MapURL)
		if utf8.RuneCountInString(u.Address) > 500 || strings.ContainsRune(u.Address, 0) {
			errs[key+"address"] = "Isian terlalu panjang atau berisi karakter yang tidak dikenal."
		}
		if u.MapURL != "" {
			link := cleanLink(u.MapURL)
			if link == "" {
				errs[key+"mapUrl"] = "Link belum benar. Salin link dari tombol Bagikan di Google Maps."
			} else {
				u.MapURL = link
			}
		}
		if u.Rooms != nil && (*u.Rooms < 1 || *u.Rooms > 500) {
			errs[key+"rooms"] = "Jumlah kamar belum benar."
		}
		slices.Sort(u.FacilityIDs)
		u.FacilityIDs = slices.Compact(u.FacilityIDs)
		if len(u.FacilityIDs) > maxRows || len(u.Facilities) > maxRows {
			errs[key+"facilities"] = "Fasilitas terlalu banyak."
		}
	}
}

// missingUnits memeriksa syarat lanjut: minimal satu property, semuanya punya nama, lokasi sampai kelurahan, alamat, link map, jenis, dan jumlah kamar.
func missingUnits(units []Unit, errs fieldErrors) {
	filled := 0
	for n, u := range units {
		if u.empty() {
			continue
		}
		filled++
		need := func(field string, ok bool) {
			if !ok {
				errs[fmt.Sprintf("units.%d.%s", n, field)] = "Wajib diisi sebelum lanjut."
			}
		}
		need("name", u.Name != "")
		need("wilayah", strings.Count(u.Wilayah, ".") == 3)
		need("address", u.Address != "")
		need("mapUrl", u.MapURL != "")
		need("kind", u.KindID != nil)
		need("rooms", u.Rooms != nil)
	}
	if filled == 0 {
		errs["units"] = "Tambahkan minimal satu property."
	}
}

// checkPlaces memastikan kode lokasi semua property dikenal.
func checkPlaces(ctx context.Context, tx *sql.Tx, units []Unit) error {
	for n, u := range units {
		if u.Wilayah == "" {
			continue
		}
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM wilayah WHERE code = $1)`, strings.ReplaceAll(u.Wilayah, "\x00", "")).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return fieldErrors{fmt.Sprintf("units.%d.wilayah", n): "Lokasi tidak dikenal."}
		}
	}
	return nil
}

// unitNames menggabungkan nama property untuk judul dan daftar.
func unitNames(units []Unit) string {
	names := []string{}
	for _, u := range units {
		if u.Name != "" {
			names = append(names, u.Name)
		}
	}
	return strings.Join(names, ", ")
}

func saveUnits(ctx context.Context, tx *sql.Tx, villaID int64, units []Unit) error {
	if err := keepFilledUnits(ctx, tx, villaID, units); err != nil {
		return err
	}
	if err := removeOthers(ctx, tx, "villa_units", villaID, units, func(u Unit) *int64 { return u.ID }); err != nil {
		return err
	}
	for pos, u := range units {
		ok, err := checkKind(ctx, tx, u.ID, u.KindID)
		if err != nil {
			return err
		}
		if !ok {
			return fieldErrors{fmt.Sprintf("units.%d.kind", pos): badKind}
		}
		unitID := u.ID
		switch {
		case u.ID != nil && u.empty():
			_, err = tx.ExecContext(ctx, `DELETE FROM villa_units WHERE villa_id = $1 AND id = $2`, villaID, *u.ID)
			unitID = nil
		case u.ID != nil:
			err = updateOne(ctx, tx, `UPDATE villa_units SET pos = $2, name = $3, rooms = $4, facilities = ARRAY(SELECT f FROM unnest(facilities) f WHERE f = ANY($5)), kind_id = $6,
				wilayah = $7, address = $8, map_url = $9 WHERE villa_id = $1 AND id = $10`,
				villaID, pos, null(u.Name), u.Rooms, pq.Array(u.Facilities), u.KindID, null(u.Wilayah), null(u.Address), null(u.MapURL), *u.ID)
		case !u.empty():
			unitID = new(int64)
			err = tx.QueryRowContext(ctx, `INSERT INTO villa_units (villa_id, pos, name, rooms, kind_id, wilayah, address, map_url)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
				villaID, pos, null(u.Name), u.Rooms, u.KindID, null(u.Wilayah), null(u.Address), null(u.MapURL)).Scan(unitID)
		}
		if err != nil {
			return err
		}
		if unitID == nil {
			continue
		}
		if ok, err = saveFacilities(ctx, tx, *unitID, u.FacilityIDs); err != nil {
			return err
		}
		if !ok {
			return fieldErrors{fmt.Sprintf("units.%d.facilities", pos): "Ada fasilitas atau barang yang sudah dinonaktifkan atau dihapus di Konfigurasi. Muat ulang halaman ini."}
		}
	}
	return nil
}

const badKind = "Jenis ini sudah dinonaktifkan atau dihapus di Konfigurasi. Pilih yang lain."

// checkKind memastikan jenis yang dipilih ada dan aktif. Yang nonaktif hanya boleh untuk property yang memang sudah memakainya.
// Barisnya dikunci supaya tidak terhapus sebelum property-nya tersimpan.
func checkKind(ctx context.Context, tx *sql.Tx, unitID, kindID *int64) (ok bool, err error) {
	if kindID == nil {
		return true, nil
	}
	err = tx.QueryRowContext(ctx, `SELECT active OR EXISTS (SELECT 1 FROM villa_units WHERE id = $2 AND kind_id = $1)
		FROM property_options WHERE id = $1 AND list = 'jenis' FOR KEY SHARE`, *kindID, unitID).Scan(&ok)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return ok, err
}

// PropertyKind adalah satu pilihan jenis di Pendaftaran Property dan Profile.
type PropertyKind struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

// PropertyKinds berisi jenis yang aktif, ditambah yang nonaktif tapi masih dipakai property. Urutannya sama dengan di Konfigurasi.
func (v *Villas) PropertyKinds(ctx context.Context) ([]PropertyKind, error) {
	list := []PropertyKind{}
	err := v.each(ctx, `SELECT id, name, active FROM property_options o
		WHERE list = 'jenis' AND id > $1 AND (active OR EXISTS (SELECT 1 FROM villa_units WHERE kind_id = o.id)) ORDER BY id`, 0, func(rows *sql.Rows) error {
		var k PropertyKind
		err := rows.Scan(&k.ID, &k.Name, &k.Active)
		list = append(list, k)
		return err
	})
	return list, err
}

func (v *Villas) getUnits(ctx context.Context, id int64) ([]Unit, error) {
	units := []Unit{}
	err := v.each(ctx, `SELECT id, COALESCE(name, ''), kind_id, COALESCE((SELECT name FROM property_options WHERE id = u.kind_id), ''), rooms, facilities,
			ARRAY(SELECT option_id FROM unit_facilities WHERE unit_id = u.id ORDER BY option_id),
			COALESCE(wilayah, ''), COALESCE(address, ''), COALESCE(map_url, '') FROM villa_units u WHERE villa_id = $1 ORDER BY pos, id`, id,
		func(rows *sql.Rows) error {
			var u Unit
			err := rows.Scan(&u.ID, &u.Name, &u.KindID, &u.Kind, &u.Rooms, pq.Array(&u.Facilities), pq.Array(&u.FacilityIDs), &u.Wilayah, &u.Address, &u.MapURL)
			units = append(units, u)
			return err
		})
	return units, err
}

// UnitRow adalah satu property di halaman Management Property.
type UnitRow struct {
	ID            int64  `json:"id"`
	Slug          string `json:"slug"` // alamat halamannya
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	Rooms         *int64 `json:"rooms"`
	OwnerName     string `json:"ownerName"`
	OperationalOn string `json:"operationalOn"`
	VillaID       int64  `json:"villaId"`       // pendaftarannya
	AgreementEnds string `json:"agreementEnds"` // berakhirnya PKS terakhir
}

// ListUnits mengembalikan satu baris per property yang tanggal mulai operasionalnya sudah diisi, dengan urutan yang sama seperti List.
func (v *Villas) ListUnits(ctx context.Context) ([]UnitRow, error) {
	addresses, err := v.unitSlugs(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := v.db.QueryContext(ctx, `SELECT u.id, u.name, COALESCE((SELECT name FROM property_options WHERE id = u.kind_id), ''), u.rooms, COALESCE(o.name, ''), to_char(v.operational_on, `+dateSQL+`), v.id, `+agreementEndsSQL+`
		FROM villa_units u
		JOIN villas v ON v.id = u.villa_id
		LEFT JOIN owners o ON o.id = v.owner_id
		WHERE v.operational_on IS NOT NULL AND u.name IS NOT NULL
		ORDER BY COALESCE(v.requested_on, (v.created_at AT TIME ZONE 'Asia/Jakarta')::date) DESC, v.id DESC, u.pos, u.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []UnitRow{}
	for rows.Next() {
		var r UnitRow
		if err := rows.Scan(&r.ID, &r.Name, &r.Kind, &r.Rooms, &r.OwnerName, &r.OperationalOn, &r.VillaID, &r.AgreementEnds); err != nil {
			return nil, err
		}
		r.Slug = addresses[r.ID]
		list = append(list, r)
	}
	return list, rows.Err()
}

// saveFacilities menyimpan fasilitas dan barang yang dicentang. Yang nonaktif hanya boleh untuk property yang memang sudah memakainya.
// Pilihannya dikunci supaya tidak terhapus sebelum property-nya tersimpan.
func saveFacilities(ctx context.Context, tx *sql.Tx, unitID int64, ids []int64) (ok bool, err error) {
	var known int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM (SELECT 1 FROM property_options o WHERE id = ANY($1) AND list = ANY($2)
		AND (active OR EXISTS (SELECT 1 FROM unit_facilities WHERE unit_id = $3 AND option_id = o.id)) FOR KEY SHARE) x`, pq.Array(ids), pq.Array(facilityKinds), unitID).Scan(&known); err != nil {
		return false, err
	}
	if known != len(ids) {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM unit_facilities WHERE unit_id = $1 AND option_id <> ALL($2)`, unitID, pq.Array(ids)); err != nil {
		return false, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO unit_facilities (unit_id, option_id) SELECT $1, unnest($2::bigint[]) ON CONFLICT DO NOTHING`, unitID, pq.Array(ids))
	return true, err
}

// FacilityOption adalah satu pilihan centang di Pendaftaran Property, dan pilihan barang di tab Ruangan dan Fasilitas. Kind berisi fasilitas atau barang.
type FacilityOption struct {
	ID     int64  `json:"id"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

// Facilities berisi fasilitas dan barang yang aktif, ditambah yang nonaktif tapi masih dipakai property. Urutannya sama dengan di Konfigurasi.
func (v *Villas) Facilities(ctx context.Context) ([]FacilityOption, error) {
	list := []FacilityOption{}
	err := v.each(ctx, `SELECT id, list, name, active FROM property_options o WHERE list IN ('fasilitas', 'barang') AND id > $1
		AND (active OR EXISTS (SELECT 1 FROM unit_facilities WHERE option_id = o.id) OR EXISTS (SELECT 1 FROM unit_items WHERE option_id = o.id)) ORDER BY id`, 0, func(rows *sql.Rows) error {
		var f FacilityOption
		err := rows.Scan(&f.ID, &f.Kind, &f.Name, &f.Active)
		list = append(list, f)
		return err
	})
	return list, err
}
