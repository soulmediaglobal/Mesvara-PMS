package main

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"
)

type Room struct {
	Name   string  `json:"name"`
	Photos []int64 `json:"photos"`
}

type Cost struct {
	Name    string `json:"name"`
	Amount  *int64 `json:"amount"` // rupiah
	Receipt *int64 `json:"receipt"`
}

// Visit adalah isian tahap 2, Visit/Negosiasi.
type Visit struct {
	HeldOn     string   `json:"heldOn"`
	OwnerShare string   `json:"ownerShare"` // persen, misalnya "60" atau "62.5"
	Notes      string   `json:"notes"`
	People     []string `json:"people"`
	Rooms      []Room   `json:"rooms"`
	Costs      []Cost   `json:"costs"`
}

func (r Room) empty() bool { return r.Name == "" && len(r.Photos) == 0 }
func (c Cost) empty() bool { return c.Name == "" && c.Amount == nil && c.Receipt == nil }

const (
	maxRows = 50
	maxCost = 1_000_000_000_000
)

var sharePattern = regexp.MustCompile(`^\d{1,2}(\.\d{1,2})?$`)

// clean merapikan isian dan memeriksa bentuknya. Kunci pesan memakai nomor baris dari form.
func (v *Visit) clean() fieldErrors {
	errs := fieldErrors{}
	text := func(key string, value *string, limit int) {
		*value = strings.TrimSpace(*value)
		if utf8.RuneCountInString(*value) > limit || strings.ContainsRune(*value, 0) {
			errs[key] = "Isian terlalu panjang atau berisi karakter yang tidak dikenal."
		}
	}
	text("notes", &v.Notes, 2000)

	v.HeldOn = strings.TrimSpace(v.HeldOn)
	if v.HeldOn != "" {
		if _, err := time.Parse(time.DateOnly, v.HeldOn); err != nil || v.HeldOn < "2000-01-01" || v.HeldOn > "2100-01-01" {
			errs["heldOn"] = "Tanggal belum benar."
		}
	}
	v.OwnerShare = strings.ReplaceAll(strings.TrimSpace(v.OwnerShare), ",", ".")
	if v.OwnerShare != "" {
		if n, err := strconv.ParseFloat(v.OwnerShare, 64); !sharePattern.MatchString(v.OwnerShare) || err != nil || n <= 0 {
			errs["ownerShare"] = "Isi angka antara 0 dan 100, misalnya 60."
		}
	}

	people := []string{}
	for _, name := range v.People {
		name = strings.Join(strings.Fields(name), " ")
		text("people", &name, 80)
		if name != "" && !slices.ContainsFunc(people, func(p string) bool { return strings.EqualFold(p, name) }) {
			people = append(people, name)
		}
	}
	v.People = people

	files := map[int64]bool{}
	once := func(key string, id int64) {
		if files[id] {
			errs[key] = "Foto yang sama dipakai dua kali."
		}
		files[id] = true
	}
	for i := range v.Rooms {
		text(fmt.Sprintf("rooms.%d.name", i), &v.Rooms[i].Name, 80)
		for _, id := range v.Rooms[i].Photos {
			once(fmt.Sprintf("rooms.%d.photos", i), id)
		}
	}
	for i := range v.Costs {
		c := &v.Costs[i]
		text(fmt.Sprintf("costs.%d.name", i), &c.Name, 120)
		if c.Amount != nil && (*c.Amount <= 0 || *c.Amount > maxCost) {
			errs[fmt.Sprintf("costs.%d.amount", i)] = "Nominal belum benar."
		}
		if c.Receipt != nil {
			once(fmt.Sprintf("costs.%d.receipt", i), *c.Receipt)
		}
	}
	if len(v.People) > maxRows || len(v.Rooms) > maxRows || len(v.Costs) > maxRows || len(files) > 500 {
		errs["form"] = "Isian terlalu banyak."
	}
	return errs
}

// missing memeriksa isian wajib untuk lanjut ke tahap 3. Biaya dan catatan tidak wajib.
func (v Visit) missing() fieldErrors {
	errs := fieldErrors{}
	const required = "Wajib diisi sebelum lanjut."
	if v.HeldOn == "" {
		errs["heldOn"] = required
	}
	if v.OwnerShare == "" {
		errs["ownerShare"] = required
	}
	if len(v.People) == 0 {
		errs["people"] = "Pilih minimal satu peserta."
	}
	filled := 0
	for i, r := range v.Rooms {
		if r.empty() {
			continue
		}
		filled++
		if r.Name == "" {
			errs[fmt.Sprintf("rooms.%d.name", i)] = required
		}
		if len(r.Photos) == 0 {
			errs[fmt.Sprintf("rooms.%d.photos", i)] = "Tambahkan minimal satu foto."
		}
	}
	if filled == 0 {
		errs["rooms"] = "Tambahkan minimal satu ruangan dengan foto."
	}
	for i, c := range v.Costs {
		if c.empty() {
			continue
		}
		if c.Name == "" {
			errs[fmt.Sprintf("costs.%d.name", i)] = "Lengkapi, atau hapus biaya ini."
		}
		if c.Amount == nil {
			errs[fmt.Sprintf("costs.%d.amount", i)] = "Lengkapi, atau hapus biaya ini."
		}
	}
	return errs
}

// SaveVisit menyimpan isian tahap 2.
func (v *Villas) SaveVisit(ctx context.Context, user User, id int64, in Visit, opt stageOptions) error {
	if errs := in.clean(); len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		stage, _, err := lockVilla(ctx, tx, id, opt.Version)
		if err != nil {
			return err
		}
		if stage < 2 || (opt.Advance && stage != 2) {
			return errStale
		}
		if in.HeldOn != "" {
			var early bool
			if err := tx.QueryRowContext(ctx, `SELECT COALESCE($2::date < requested_on, FALSE) FROM villas WHERE id = $1`, id, in.HeldOn).Scan(&early); err != nil {
				return err
			}
			if early {
				return fieldErrors{"heldOn": "Tidak boleh sebelum tanggal permintaan masuk."}
			}
		}
		marks, err := allowAbsent(ctx, tx, id, opt.Absent)
		if err != nil {
			return err
		}
		errs := in.missing()
		marks = waive(errs, 2, marks)
		if (opt.Advance || stage > 2) && len(errs) > 0 {
			return errs
		}

		files := []int64{}
		for _, r := range in.Rooms {
			files = append(files, r.Photos...)
		}
		for _, c := range in.Costs {
			if c.Receipt != nil {
				files = append(files, *c.Receipt)
			}
		}
		if err := checkFiles(ctx, tx, id, files); err != nil {
			return err
		}

		exec := func(query string, args ...any) {
			if err == nil {
				_, err = tx.ExecContext(ctx, query, args...)
			}
		}
		exec(`INSERT INTO visits (villa_id, held_on, owner_share, notes) VALUES ($1, $2, $3, $4)
			ON CONFLICT (villa_id) DO UPDATE SET held_on = $2, owner_share = $3, notes = $4`,
			id, null(in.HeldOn), null(in.OwnerShare), null(in.Notes))
		exec(`DELETE FROM visit_rooms WHERE villa_id = $1`, id)
		exec(`DELETE FROM visit_costs WHERE villa_id = $1`, id)
		exec(`DELETE FROM visit_people WHERE villa_id = $1`, id)
		if err != nil {
			return err
		}
		for _, r := range in.Rooms {
			if r.empty() {
				continue
			}
			var room int64
			if err := tx.QueryRowContext(ctx, `INSERT INTO visit_rooms (villa_id, name) VALUES ($1, $2) RETURNING id`, id, null(r.Name)).Scan(&room); err != nil {
				return err
			}
			for pos, file := range r.Photos {
				exec(`INSERT INTO visit_photos (file_id, room_id, pos) VALUES ($1, $2, $3)`, file, room, pos)
			}
		}
		for _, c := range in.Costs {
			if !c.empty() {
				exec(`INSERT INTO visit_costs (villa_id, name, amount, receipt_id) VALUES ($1, $2, $3, $4)`, id, null(c.Name), c.Amount, c.Receipt)
			}
		}

		savePeople(exec, in.People)
		for pos, name := range in.People {
			exec(`INSERT INTO visit_people (villa_id, person_id, pos) SELECT $1, id, $3 FROM people WHERE lower(name) = lower($2)`, id, name, pos)
		}
		exec(removeUnusedPeople)
		exec(`UPDATE villas SET version = version + 1, updated_at = now(), updated_by = $2 WHERE id = $1`, id, user.ID)
		if err != nil {
			return err
		}
		if err := saveAbsent(ctx, tx, id, 2, marks); err != nil {
			return err
		}
		if opt.Advance {
			return nextStage(ctx, tx, id, stage, user, opt.FinishedOn)
		}
		return nil
	})
}

// checkFiles memastikan semua foto ada dan milik villa ini.
func checkFiles(ctx context.Context, tx *sql.Tx, villaID int64, files []int64) error {
	return checkFilesOf(ctx, tx, villaID, files, "image/jpeg")
}

// checkFilesOf sama dengan checkFiles, untuk jenis file yang disebutkan.
func checkFilesOf(ctx context.Context, tx *sql.Tx, villaID int64, files []int64, types ...string) error {
	var found int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM (SELECT 1 FROM villa_files WHERE villa_id = $1 AND id = ANY($2) AND content_type = ANY($3) FOR UPDATE) f`,
		villaID, pqInts(files), pq.Array(types)).Scan(&found); err != nil {
		return err
	}
	if found != len(files) {
		return fieldErrors{"form": "Ada file yang sudah tidak tersedia. Muat ulang halaman, lalu unggah lagi."}
	}
	return nil
}

func pqInts(ids []int64) any { return pq.Array(ids) }

func (v *Villas) getVisit(ctx context.Context, id int64) (Visit, error) {
	out := Visit{People: []string{}, Rooms: []Room{}, Costs: []Cost{}}
	err := v.db.QueryRowContext(ctx, `SELECT COALESCE(to_char(held_on, `+dateSQL+`), ''), COALESCE(trim_scale(owner_share)::text, ''),
		COALESCE(notes, '') FROM visits WHERE villa_id = $1`, id).Scan(&out.HeldOn, &out.OwnerShare, &out.Notes)
	if err == sql.ErrNoRows {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	err = v.each(ctx, `SELECT COALESCE(r.name, ''), COALESCE(array_agg(p.file_id ORDER BY p.pos) FILTER (WHERE p.file_id IS NOT NULL), '{}')
		FROM visit_rooms r LEFT JOIN visit_photos p ON p.room_id = r.id WHERE r.villa_id = $1 GROUP BY r.id ORDER BY r.id`, id,
		func(rows *sql.Rows) error {
			r := Room{Photos: []int64{}}
			err := rows.Scan(&r.Name, pq.Array(&r.Photos))
			out.Rooms = append(out.Rooms, r)
			return err
		})
	if err != nil {
		return out, err
	}
	err = v.each(ctx, `SELECT COALESCE(name, ''), amount, receipt_id FROM visit_costs WHERE villa_id = $1 ORDER BY id`, id,
		func(rows *sql.Rows) error {
			var c Cost
			err := rows.Scan(&c.Name, &c.Amount, &c.Receipt)
			out.Costs = append(out.Costs, c)
			return err
		})
	if err != nil {
		return out, err
	}
	err = v.each(ctx, `SELECT p.name FROM visit_people v JOIN people p ON p.id = v.person_id WHERE v.villa_id = $1 ORDER BY v.pos`, id,
		func(rows *sql.Rows) error {
			var name string
			err := rows.Scan(&name)
			out.People = append(out.People, name)
			return err
		})
	return out, err
}

func (v *Villas) each(ctx context.Context, query string, id int64, scan func(*sql.Rows) error) error {
	rows, err := v.db.QueryContext(ctx, query, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}
