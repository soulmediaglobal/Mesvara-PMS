package main

import (
	"context"
	"database/sql"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/lib/pq"
)

// absentGroups adalah isian yang boleh ditandai "Belum ada" untuk property yang sudah berjalan.
// keys: awalan kunci pesan salah yang dilewati. Nama dan urutannya sama dengan ABSENT di shared.js.
var absentGroups = []struct {
	key   string
	stage int
	keys  []string
}{
	{"visit", 2, []string{"heldOn", "people"}},
	{"photos", 2, []string{"rooms"}},
	{"share", 2, []string{"ownerShare"}},
	{"estimate", 3, []string{"items"}},
	{"documents", 4, []string{"management", "owner"}},
	{"signed", 4, []string{"signedOn", "signedTime"}},
	{"tasks", 5, []string{"tasks"}},
}

// waive membuang pesan wajib yang ditandai "Belum ada", dan mengembalikan tanda yang memang masih kurang.
// Tanda yang datanya sudah lengkap ikut lepas sendiri.
func waive(errs fieldErrors, stage int, marks []string) []string {
	kept := []string{}
	for _, g := range absentGroups {
		if g.stage != stage || !slices.Contains(marks, g.key) {
			continue
		}
		found := false
		for key := range errs {
			if slices.ContainsFunc(g.keys, func(k string) bool { return key == k || strings.HasPrefix(key, k+".") }) {
				delete(errs, key)
				found = true
			}
		}
		if found {
			kept = append(kept, g.key)
		}
	}
	return kept
}

// allowAbsent mengosongkan tanda kalau pendaftarannya property baru.
func allowAbsent(ctx context.Context, tx *sql.Tx, villaID int64, marks []string) ([]string, error) {
	var running bool
	err := tx.QueryRowContext(ctx, `SELECT running FROM villas WHERE id = $1`, villaID).Scan(&running)
	if !running {
		return nil, err
	}
	return marks, err
}

// saveAbsent mengganti tanda milik satu tahap. Tanda tahap lain tidak berubah.
func saveAbsent(ctx context.Context, tx *sql.Tx, villaID int64, stage int, marks []string) error {
	var own []string
	for _, g := range absentGroups {
		if g.stage == stage {
			own = append(own, g.key)
		}
	}
	_, err := tx.ExecContext(ctx, `UPDATE villas SET absent = ARRAY(SELECT a FROM unnest(absent) a WHERE a <> ALL($2)) || $3::text[] WHERE id = $1`,
		villaID, pq.Array(own), pq.Array(marks))
	return err
}

// checkFinishedOn memeriksa tanggal selesai tahap. Kosong selalu boleh.
func checkFinishedOn(on string, now time.Time) error {
	if on == "" {
		return nil
	}
	if _, err := time.Parse(time.DateOnly, on); err != nil || on < "2000-01-01" {
		return fieldErrors{"finishedOn": "Tanggal selesai belum benar."}
	}
	if on > now.In(wib).Format(time.DateOnly) {
		return fieldErrors{"finishedOn": "Tanggal selesai tidak boleh setelah hari ini."}
	}
	return nil
}

// SaveStageDate mengubah tanggal selesai satu tahap yang sudah ditutup. Boleh dikosongkan kalau property-nya sudah berjalan. Waktu input aslinya tidak berubah.
func (v *Villas) SaveStageDate(ctx context.Context, user User, id int64, stage int, on string, version int) error {
	on = strings.TrimSpace(on)
	if err := checkFinishedOn(on, time.Now()); err != nil {
		return err
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if _, _, err := lockVilla(ctx, tx, id, version); err != nil {
			return err
		}
		var running bool
		if err := tx.QueryRowContext(ctx, `SELECT running FROM villas WHERE id = $1`, id).Scan(&running); err != nil {
			return err
		}
		if on == "" && !running {
			return fieldErrors{"finishedOn": "Isi tanggal selesai."}
		}
		if err := updateOne(ctx, tx, `UPDATE villa_stages SET finished_on = $3 WHERE villa_id = $1 AND stage = $2 AND finished_at IS NOT NULL`, id, stage, null(on)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE villas SET version = version + 1, updated_at = now(), updated_by = $2 WHERE id = $1`, id, user.ID)
		return err
	})
}

func (s *server) saveStageDate(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Stage      int    `json:"stage"`
		FinishedOn string `json:"finishedOn"`
		Version    int    `json:"version"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	s.writeSaved(w, r, id, s.villas().SaveStageDate(r.Context(), user, id, in.Stage, in.FinishedOn, in.Version))
}
