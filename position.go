package main

import (
	"context"
	"database/sql"
	"net/http"
)

// Position adalah satu posisi karyawan, diatur di halaman "Setting Posisi Karyawan".
// Berbeda dari tugas di tim pengelola, yang berlaku untuk satu property saja.
type Position struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Active   int    `json:"active"`   // jumlah karyawan aktif, hanya dibaca
	Inactive int    `json:"inactive"` // jumlah karyawan nonaktif, hanya dibaca
	Applying int    `json:"applying"` // jumlah calon karyawan, hanya dibaca
}

func (v *Villas) Positions(ctx context.Context) ([]Position, error) {
	list := []Position{}
	err := v.each(ctx, `SELECT p.id, p.name, count(e.id) FILTER (WHERE e.active), count(e.id) FILTER (WHERE NOT e.active),
			(SELECT count(*) FROM candidates WHERE position_id = p.id)
		FROM positions p LEFT JOIN employees e ON e.position_id = p.id AND NOT e.super WHERE p.id > $1 GROUP BY p.id ORDER BY lower(p.name)`, 0, func(rows *sql.Rows) error {
		var p Position
		err := rows.Scan(&p.ID, &p.Name, &p.Active, &p.Inactive, &p.Applying)
		list = append(list, p)
		return err
	})
	return list, err
}

// SavePosition menambah posisi (ID 0) atau mengganti namanya. Karyawan di posisi itu ikut memakai nama baru.
func (v *Villas) SavePosition(ctx context.Context, user User, p Position) error {
	errs := fieldErrors{}
	cleanText(errs, "name", &p.Name, 80)
	if p.Name == "" {
		errs["name"] = "Nama posisi wajib diisi."
	}
	if len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if err := lockPositions(ctx, tx); err != nil {
			return err
		}
		var taken bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM positions WHERE lower(name) = lower($1) AND id <> $2)`, p.Name, p.ID).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return fieldErrors{"name": "Posisi ini sudah ada."}
		}
		if p.ID == 0 {
			_, err := tx.ExecContext(ctx, `INSERT INTO positions (name, updated_by) VALUES ($1, $2)`, p.Name, user.ID)
			return err
		}
		return updateOne(ctx, tx, `UPDATE positions SET name = $2, updated_at = now(), updated_by = $3 WHERE id = $1`, p.ID, p.Name, user.ID)
	})
}

// DeletePosition menghapus posisi yang tidak dipakai karyawan atau calon karyawan mana pun, termasuk yang nonaktif.
func (v *Villas) DeletePosition(ctx context.Context, id int64) error {
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if err := lockPositions(ctx, tx); err != nil {
			return err
		}
		var used bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM employees WHERE position_id = $1) OR EXISTS (SELECT 1 FROM candidates WHERE position_id = $1)`, id).Scan(&used); err != nil {
			return err
		}
		if used {
			return fieldErrors{"form": "Posisi ini masih dipakai karyawan atau calon karyawan, jadi belum bisa dihapus."}
		}
		return updateOne(ctx, tx, `DELETE FROM positions WHERE id = $1`, id)
	})
}

// lockPositions mengurutkan perubahan posisi, termasuk saat posisi dipilih untuk karyawan.
func lockPositions(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(724003)`)
	return err
}

// savePosition dipakai untuk posisi baru (POST), ganti nama (PUT), dan hapus (DELETE). Jawabannya sama dengan daftar karyawan.
func (s *server) savePosition(w http.ResponseWriter, r *http.Request, user User) {
	var in Position
	if r.Method != http.MethodDelete && !readJSON(w, r, &in) {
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
		s.writeEmployees(w, r, s.villas().DeletePosition(r.Context(), in.ID))
		return
	}
	s.writeEmployees(w, r, s.villas().SavePosition(r.Context(), user, in))
}
