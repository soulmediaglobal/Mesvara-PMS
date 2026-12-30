package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Keterangan hari: sakit, izin, cuti, dan libur. Diisi Admin. Catatan dan surat dokternya hanya untuk orangnya sendiri dan yang boleh membuka daftar absen.

const (
	maxStatusDays  = 31  // sekali isi
	maxStatusAhead = 366 // hari ke depan, supaya cuti bisa diisi sebelumnya
)

var dayKinds = []string{"sakit", "izin", "cuti", "libur"}

type DayStatus struct {
	ID     int64  `json:"id,omitempty"`
	Kind   string `json:"kind"`
	Note   string `json:"note,omitempty"`
	Letter bool   `json:"letter,omitempty"` // ada surat dokternya
}

type employeeDay struct {
	employee int64
	date     string
	status   DayStatus
}

// dayStatuses membaca keterangan. where memakai d untuk attendance_days.
func (v *Villas) dayStatuses(ctx context.Context, where string, args ...any) ([]employeeDay, error) {
	rows, err := v.db.QueryContext(ctx, `SELECT d.employee_id, to_char(d.work_date, 'YYYY-MM-DD'), d.id, d.kind, COALESCE(d.note, ''), d.letter IS NOT NULL FROM attendance_days d WHERE `+where+` ORDER BY d.work_date DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []employeeDay{}
	for rows.Next() {
		var e employeeDay
		if err := rows.Scan(&e.employee, &e.date, &e.status.ID, &e.status.Kind, &e.status.Note, &e.status.Letter); err != nil {
			return nil, err
		}
		list = append(list, e)
	}
	return list, rows.Err()
}

type statusInput struct {
	EmployeeID int64  `json:"employeeId"`
	Date       string `json:"date"`
	Until      string `json:"until"` // kosong berarti satu hari
	Kind       string `json:"kind"`  // kosong berarti dihapus
	Note       string `json:"note"`
}

func (in *statusInput) check() (from, until time.Time, err error) {
	errs := fieldErrors{}
	in.Date, in.Until = strings.TrimSpace(in.Date), strings.TrimSpace(in.Until)
	if in.Until == "" {
		in.Until = in.Date
	}
	from, err1 := time.Parse(time.DateOnly, in.Date)
	until, err2 := time.Parse(time.DateOnly, in.Until)
	today, _ := time.Parse(time.DateOnly, time.Now().In(wib).Format(time.DateOnly))
	switch {
	case err1 != nil || from.Year() < 2020:
		errs["date"] = "Tanggalnya belum benar."
	case err2 != nil || until.Before(from):
		errs["until"] = "Tanggal selesai tidak boleh sebelum tanggal mulai."
	case until.Sub(from) >= maxStatusDays*24*time.Hour:
		errs["until"] = "Paling banyak 31 hari sekali isi."
	case until.After(today.AddDate(0, 0, maxStatusAhead)):
		errs["until"] = "Paling jauh satu tahun ke depan."
	}
	cleanText(errs, "note", &in.Note, 200)
	if in.Kind != "" && !slices.Contains(dayKinds, in.Kind) {
		errs["kind"] = "Pilih keterangannya."
	}
	if len(errs) > 0 {
		return from, until, errs
	}
	return from, until, nil
}

// saveDays menjalankan perubahan keterangan satu karyawan, lalu mengembalikan surat yang sudah tidak dipakai hari mana pun.
func (v *Villas) saveDays(ctx context.Context, user User, in statusInput, change func(*sql.Tx) error) (unused []string, err error) {
	err = inTx(ctx, v.db, func(tx *sql.Tx) error {
		var id int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM employees WHERE id = $1 AND (NOT super OR $2) FOR UPDATE`, in.EmployeeID, user.Role == superAdminRole).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		letters := []string{}
		rows, err := tx.QueryContext(ctx, `SELECT DISTINCT letter FROM attendance_days WHERE employee_id = $1 AND work_date BETWEEN $2 AND $3 AND letter IS NOT NULL`, id, in.Date, in.Until)
		if err != nil {
			return err
		}
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				rows.Close()
				return err
			}
			letters = append(letters, name)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if err := change(tx); err != nil {
			return err
		}
		for _, name := range letters {
			var used bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM attendance_days WHERE letter = $1)`, name).Scan(&used); err != nil {
				return err
			}
			if !used {
				unused = append(unused, name)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return unused, nil
}

func (s *server) finishDays(w http.ResponseWriter, r *http.Request, user User, date string, unused []string, err error) {
	if err != nil {
		writeFailure(w, err)
		return
	}
	for _, name := range unused {
		s.files.remove(context.WithoutCancel(r.Context()), name)
	}
	s.writeAttendance(w, r, user, date)
}

func (s *server) saveDayStatus(w http.ResponseWriter, r *http.Request, user User) {
	var in statusInput
	if !readJSON(w, r, &in) {
		return
	}
	if _, _, err := in.check(); err != nil {
		writeFailure(w, err)
		return
	}
	ctx := r.Context()
	unused, err := s.villas().saveDays(ctx, user, in, func(tx *sql.Tx) error {
		if in.Kind == "" {
			res, err := tx.ExecContext(ctx, `DELETE FROM attendance_days WHERE employee_id = $1 AND work_date BETWEEN $2 AND $3`, in.EmployeeID, in.Date, in.Until)
			if err != nil {
				return err
			}
			if n, err := res.RowsAffected(); err != nil || n == 0 {
				return errors.Join(err, errNotFound)
			}
			return nil
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO attendance_days AS d (employee_id, work_date, kind, note, updated_by)
			SELECT $1, day, $4, NULLIF($5, ''), $6 FROM generate_series($2::date, $3::date, interval '1 day') day
			ON CONFLICT (employee_id, work_date) DO UPDATE SET kind = excluded.kind, note = excluded.note, updated_at = now(), updated_by = excluded.updated_by,
				letter = CASE WHEN excluded.kind = 'sakit' THEN d.letter END`, in.EmployeeID, in.Date, in.Until, in.Kind, in.Note, user.ID)
		return err
	})
	s.finishDays(w, r, user, in.Date, unused, err)
}

// saveLetter menerima foto surat dokter untuk hari sakit yang sudah tersimpan. Tanggalnya dikirim di header, isinya foto.
func (s *server) saveLetter(w http.ResponseWriter, r *http.Request, user User) {
	var in statusInput
	if err := json.Unmarshal([]byte(r.Header.Get("X-Surat")), &in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "isian tidak valid"})
		return
	}
	if _, _, err := in.check(); err != nil {
		writeFailure(w, err)
		return
	}
	data, ok := readPhoto(w, r)
	if !ok {
		return
	}
	ctx, name := r.Context(), rand.Text()+".jpg"
	if err := s.files.put(ctx, name, data, "image/jpeg"); err != nil {
		serverError(w, err)
		return
	}
	unused, err := s.villas().saveDays(ctx, user, in, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE attendance_days SET letter = $4, updated_at = now(), updated_by = $5 WHERE employee_id = $1 AND work_date BETWEEN $2 AND $3 AND kind = 'sakit'`, in.EmployeeID, in.Date, in.Until, name, user.ID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return errors.Join(err, errNotFound)
		}
		return nil
	})
	if err != nil {
		s.files.remove(context.WithoutCancel(ctx), name)
	}
	s.finishDays(w, r, user, in.Date, unused, err)
}

func (s *server) attendanceLetter(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var name string
	err := s.auth.db.QueryRowContext(r.Context(), `SELECT d.letter FROM attendance_days d JOIN employees e ON e.id = d.employee_id
		WHERE d.id = $1 AND d.letter IS NOT NULL AND (e.user_id = $2 OR ($3 AND (NOT e.super OR $4)))`,
		id, user.ID, user.can(areaAttendance, view), user.Role == superAdminRole).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		writeFailure(w, errNotFound)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	s.sendNamed(w, r, name, "image/jpeg", "")
}
