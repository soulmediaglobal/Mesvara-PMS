package main

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/lib/pq"
)

// Pilihan awal fasilitas. Staf bisa menambah sendiri.
var facilities = []string{
	"Kamar mandi dalam", "Kamar mandi luar", "Kolam renang", "Dapur", "Ruang tamu", "AC", "Air panas", "WiFi", "TV", "Taman", "Parkir mobil",
}

// Pilihan jenis property dari Ray. Kalau berubah, aturan kolom kind di villa_units juga harus diubah.
var propertyKinds = []string{"Villa", "Cottage", "Resort", "Guesthouse", "Coliving", "Apartemen"}

// Unit adalah satu property di dalam pendaftaran.
type Unit struct {
	ID         *int64   `json:"id"`
	Name       string   `json:"name"`
	Wilayah    string   `json:"wilayah"` // kode provinsi sampai kelurahan, kodeposnya ikut dari sini
	Address    string   `json:"address"`
	MapURL     string   `json:"mapUrl"`
	Kind       string   `json:"kind"` // jenis property
	Rooms      *int64   `json:"rooms"`
	Facilities []string `json:"facilities"`
}

func (u Unit) empty() bool {
	return u.Name == "" && u.Wilayah == "" && u.Address == "" && u.MapURL == "" && u.Kind == "" && u.Rooms == nil && len(u.Facilities) == 0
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
		if u.Kind != "" && !slices.Contains(propertyKinds, u.Kind) {
			errs[key+"kind"] = "Pilih salah satu jenis."
		}
		if u.Rooms != nil && (*u.Rooms < 1 || *u.Rooms > 500) {
			errs[key+"rooms"] = "Jumlah kamar belum benar."
		}
		list := []string{}
		for _, f := range u.Facilities {
			f = strings.Join(strings.Fields(f), " ")
			same := func(x string) bool { return strings.EqualFold(x, f) }
			if n := slices.IndexFunc(facilities, same); n >= 0 {
				f = facilities[n]
			}
			if f == "" || slices.ContainsFunc(list, same) {
				continue
			}
			list = append(list, f)
			if utf8.RuneCountInString(f) > 60 || strings.ContainsRune(f, 0) || len(list) > maxRows {
				errs[key+"facilities"] = "Fasilitas terlalu panjang atau terlalu banyak."
			}
		}
		u.Facilities = list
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
		need("kind", u.Kind != "")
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
		var err error
		switch {
		case u.ID != nil && u.empty():
			_, err = tx.ExecContext(ctx, `DELETE FROM villa_units WHERE villa_id = $1 AND id = $2`, villaID, *u.ID)
		case u.ID != nil:
			err = updateOne(ctx, tx, `UPDATE villa_units SET pos = $2, name = $3, rooms = $4, facilities = $5, kind = $6,
				wilayah = $7, address = $8, map_url = $9 WHERE villa_id = $1 AND id = $10`,
				villaID, pos, null(u.Name), u.Rooms, pq.Array(u.Facilities), null(u.Kind), null(u.Wilayah), null(u.Address), null(u.MapURL), *u.ID)
		case !u.empty():
			_, err = tx.ExecContext(ctx, `INSERT INTO villa_units (villa_id, pos, name, rooms, facilities, kind, wilayah, address, map_url)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
				villaID, pos, null(u.Name), u.Rooms, pq.Array(u.Facilities), null(u.Kind), null(u.Wilayah), null(u.Address), null(u.MapURL))
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (v *Villas) getUnits(ctx context.Context, id int64) ([]Unit, error) {
	units := []Unit{}
	err := v.each(ctx, `SELECT id, COALESCE(name, ''), COALESCE(kind, ''), rooms, facilities,
			COALESCE(wilayah, ''), COALESCE(address, ''), COALESCE(map_url, '') FROM villa_units WHERE villa_id = $1 ORDER BY pos, id`, id,
		func(rows *sql.Rows) error {
			var u Unit
			err := rows.Scan(&u.ID, &u.Name, &u.Kind, &u.Rooms, pq.Array(&u.Facilities), &u.Wilayah, &u.Address, &u.MapURL)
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
	rows, err := v.db.QueryContext(ctx, `SELECT u.id, u.name, COALESCE(u.kind, ''), u.rooms, COALESCE(o.name, ''), to_char(v.operational_on, `+dateSQL+`), v.id, `+agreementEndsSQL+`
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

// Facilities mengembalikan pilihan awal, lalu tambahan staf yang masih dipakai.
func (v *Villas) Facilities(ctx context.Context) ([]string, error) {
	var used []string
	if err := v.db.QueryRowContext(ctx, `SELECT COALESCE(array_agg(DISTINCT f ORDER BY f), '{}')
		FROM villa_units, unnest(facilities) f`).Scan(pq.Array(&used)); err != nil {
		return nil, err
	}
	list := slices.Clone(facilities)
	for _, f := range used {
		if !slices.ContainsFunc(list, func(x string) bool { return strings.EqualFold(x, f) }) {
			list = append(list, f)
		}
	}
	return list, nil
}
