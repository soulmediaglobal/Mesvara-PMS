package main

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Task adalah satu kegiatan di checklist tahap 5, Persiapan Operasional.
type Task struct {
	Name      string `json:"name"`
	Detail    string `json:"detail"`
	ReadyOn   string `json:"readyOn"`
	ReadyTime string `json:"readyTime"` // WIB, misalnya "14:30"
	Ready     bool   `json:"ready"`
	Person    string `json:"person"` // penanggung jawab
}

func (t Task) empty() bool { return t == Task{} }

const maxTasks = 200

func cleanTasks(tasks []Task) fieldErrors {
	if len(tasks) > maxTasks {
		return fieldErrors{"form": "Kegiatan terlalu banyak."}
	}
	errs := fieldErrors{}
	for n := range tasks {
		t, key := &tasks[n], fmt.Sprintf("tasks.%d.", n)
		text := func(field string, value *string, limit int) {
			*value = strings.TrimSpace(*value)
			if utf8.RuneCountInString(*value) > limit || strings.ContainsRune(*value, 0) {
				errs[key+field] = "Isian terlalu panjang atau berisi karakter yang tidak dikenal."
			}
		}
		text("name", &t.Name, 200)
		text("detail", &t.Detail, 2000)
		t.Person = strings.Join(strings.Fields(t.Person), " ")
		text("person", &t.Person, 80)
		t.ReadyOn, t.ReadyTime = strings.TrimSpace(t.ReadyOn), strings.TrimSpace(t.ReadyTime)
		if t.ReadyOn != "" {
			if _, err := time.Parse(time.DateOnly, t.ReadyOn); err != nil || t.ReadyOn < "2000-01-01" || t.ReadyOn > "2100-01-01" {
				errs[key+"readyOn"] = "Tanggal belum benar."
			}
		}
		if t.ReadyTime != "" {
			if _, err := time.Parse("15:04", t.ReadyTime); err != nil {
				errs[key+"readyTime"] = "Jam belum benar."
			}
		}
	}
	return errs
}

// missingTasks memeriksa syarat LIVE: minimal satu kegiatan, dan semuanya lengkap dan sudah siap.
func missingTasks(tasks []Task) fieldErrors {
	errs := fieldErrors{}
	filled := 0
	for n, t := range tasks {
		if t.empty() {
			continue
		}
		filled++
		need := func(field string, ok bool, message string) {
			if !ok {
				errs[fmt.Sprintf("tasks.%d.%s", n, field)] = message
			}
		}
		const required = "Wajib diisi sebelum lanjut."
		need("name", t.Name != "", required)
		need("readyOn", t.ReadyOn != "", required)
		need("readyTime", t.ReadyTime != "", required)
		need("ready", t.Ready, "Harus sudah siap.")
	}
	if filled == 0 {
		errs["tasks"] = "Tambahkan minimal satu kegiatan."
	}
	return errs
}

// SaveTasks menyimpan checklist tahap 5.
func (v *Villas) SaveTasks(ctx context.Context, user User, id int64, tasks []Task, opt stageOptions) error {
	if errs := cleanTasks(tasks); len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		stage, _, err := lockVilla(ctx, tx, id, opt.Version)
		if err != nil {
			return err
		}
		if stage < 5 || (opt.Advance && stage != 5) {
			return errStale
		}
		marks, err := allowAbsent(ctx, tx, id, opt.Absent)
		if err != nil {
			return err
		}
		errs := missingTasks(tasks)
		marks = waive(errs, 5, marks)
		if (opt.Advance || stage > 5) && len(errs) > 0 {
			return errs
		}

		exec := func(query string, args ...any) {
			if err == nil {
				_, err = tx.ExecContext(ctx, query, args...)
			}
		}
		people := []string{}
		for _, t := range tasks {
			if t.Person != "" {
				people = append(people, t.Person)
			}
		}
		savePeople(exec, people)
		exec(`DELETE FROM readiness_tasks WHERE villa_id = $1`, id)
		for pos, t := range tasks {
			if !t.empty() {
				exec(`INSERT INTO readiness_tasks (villa_id, pos, name, detail, ready_on, ready_time, ready, person_id)
					VALUES ($1, $2, $3, $4, $5, $6, $7, (SELECT id FROM people WHERE lower(name) = lower($8)))`,
					id, pos, null(t.Name), null(t.Detail), null(t.ReadyOn), null(t.ReadyTime), t.Ready, t.Person)
			}
		}
		exec(removeUnusedPeople)
		exec(`UPDATE villas SET version = version + 1, updated_at = now(), updated_by = $2 WHERE id = $1`, id, user.ID)
		if err != nil {
			return err
		}
		if err := saveAbsent(ctx, tx, id, 5, marks); err != nil {
			return err
		}
		if opt.Advance {
			return nextStage(ctx, tx, id, stage, user, opt.FinishedOn)
		}
		return nil
	})
}

// Nama tambahan yang tidak dipakai lagi, misalnya salah ketik, tidak jadi pilihan.
const removeUnusedPeople = `DELETE FROM people p WHERE NOT fixed
	AND NOT EXISTS (SELECT 1 FROM visit_people WHERE person_id = p.id)
	AND NOT EXISTS (SELECT 1 FROM readiness_tasks WHERE person_id = p.id)
	AND NOT EXISTS (SELECT 1 FROM employees WHERE person_id = p.id)`

// savePeople mendaftarkan nama yang belum ada. Diurutkan supaya dua penyimpanan bersamaan mengunci nama dengan urutan yang sama.
func savePeople(exec func(string, ...any), names []string) {
	sorted := slices.Clone(names)
	slices.SortFunc(sorted, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	for _, name := range sorted {
		exec(`INSERT INTO people (name) VALUES ($1) ON CONFLICT (lower(name)) DO UPDATE SET name = people.name`, name)
	}
}

func (v *Villas) getTasks(ctx context.Context, id int64) ([]Task, error) {
	out := []Task{}
	err := v.each(ctx, `SELECT COALESCE(t.name, ''), COALESCE(t.detail, ''), COALESCE(to_char(t.ready_on, `+dateSQL+`), ''),
		COALESCE(to_char(t.ready_time, 'HH24:MI'), ''), t.ready, COALESCE(p.name, '')
		FROM readiness_tasks t LEFT JOIN people p ON p.id = t.person_id WHERE t.villa_id = $1 ORDER BY t.pos`, id,
		func(rows *sql.Rows) error {
			var t Task
			err := rows.Scan(&t.Name, &t.Detail, &t.ReadyOn, &t.ReadyTime, &t.Ready, &t.Person)
			out = append(out, t)
			return err
		})
	return out, err
}
