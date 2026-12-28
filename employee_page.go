package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
)

// Halaman satu karyawan: foto profil, gaji, dan dokumennya. Gaji dan dokumen dipisah dari daftar karyawan,
// supaya hanya terkirim ke yang boleh membukanya.

// fileFree: file yang belum dipakai karyawan mana pun. Satu file hanya untuk satu tempat.
const fileFree = `NOT EXISTS (SELECT 1 FROM employee_documents WHERE file_id = candidate_files.id) AND NOT EXISTS (SELECT 1 FROM employees WHERE photo_id = candidate_files.id)`

type EmployeePay struct {
	Pay           *int64 `json:"pay"`
	PayPer        string `json:"payPer"`
	Bank          string `json:"bank"`
	AccountNumber string `json:"accountNumber"`
	AccountHolder string `json:"accountHolder"`
	Version       int    `json:"version"`
}

type EmployeeDocuments struct {
	CV        []int64           `json:"cv"`
	KTP       []int64           `json:"ktp"`
	Contract  []int64           `json:"contract"`
	FileNames map[string]string `json:"fileNames"` // nama asli untuk file PDF, hanya dibaca
	Version   int               `json:"version"`
}

func (d *EmployeeDocuments) lists() map[string]*[]int64 {
	return map[string]*[]int64{"cv": &d.CV, "ktp": &d.KTP, "contract": &d.Contract}
}

func (v *Villas) EmployeePay(ctx context.Context, id int64) (p EmployeePay, err error) {
	err = v.db.QueryRowContext(ctx, `SELECT pay, COALESCE(pay_per, ''), COALESCE(bank, ''), COALESCE(account_number, ''), COALESCE(account_holder, ''), version FROM employees WHERE id = $1`, id).
		Scan(&p.Pay, &p.PayPer, &p.Bank, &p.AccountNumber, &p.AccountHolder, &p.Version)
	if errors.Is(err, sql.ErrNoRows) {
		err = errNotFound
	}
	return p, err
}

func (v *Villas) SaveEmployeePay(ctx context.Context, user User, id int64, p EmployeePay) error {
	// Aturan isiannya sama dengan di rekrutmen.
	c := Candidate{Name: "-", Pay: p.Pay, PayPer: p.PayPer, Bank: p.Bank, AccountNumber: p.AccountNumber, AccountHolder: p.AccountHolder}
	errs := c.clean()
	if c.Pay != nil && c.PayPer == "" {
		errs["payPer"] = "Pilih satuannya."
	}
	if c.Pay == nil {
		c.PayPer = ""
	}
	if c.AccountNumber == "" && (c.Bank != "" || c.AccountHolder != "") {
		errs["accountNumber"] = "Nomor rekening wajib diisi."
	}
	if c.AccountNumber != "" && c.Bank == "" && errs["bank"] == "" {
		errs["bank"] = "Pilih bank."
	}
	if len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		return updateOne(ctx, tx, `UPDATE employees SET pay = $3, pay_per = $4, bank = $5, account_number = $6, account_holder = $7, version = version + 1, updated_at = now(), updated_by = $8
			WHERE id = $1 AND version = $2`, id, p.Version, c.Pay, null(c.PayPer), null(c.Bank), null(c.AccountNumber), null(c.AccountHolder), user.ID)
	})
}

func (v *Villas) EmployeeDocuments(ctx context.Context, id int64) (EmployeeDocuments, error) {
	d := EmployeeDocuments{CV: []int64{}, KTP: []int64{}, Contract: []int64{}, FileNames: map[string]string{}}
	err := v.db.QueryRowContext(ctx, `SELECT version FROM employees WHERE id = $1`, id).Scan(&d.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return d, errNotFound
	}
	if err != nil {
		return d, err
	}
	lists := d.lists()
	return d, v.each(ctx, `SELECT d.kind, f.id, COALESCE(f.original_name, '') FROM employee_documents d JOIN candidate_files f ON f.id = d.file_id
		WHERE d.employee_id = $1 ORDER BY d.kind, d.pos`, id, func(rows *sql.Rows) error {
		var kind, name string
		var file int64
		if err := rows.Scan(&kind, &file, &name); err != nil {
			return err
		}
		*lists[kind] = append(*lists[kind], file)
		if name != "" {
			d.FileNames[fmt.Sprint(file)] = name
		}
		return nil
	})
}

func (v *Villas) SaveEmployeeDocuments(ctx context.Context, user User, id int64, d EmployeeDocuments) error {
	errs := fieldErrors{}
	kinds := []string{"cv", "ktp", "contract"}
	for _, kind := range kinds {
		if len(*d.lists()[kind]) > documentLimits[kind] {
			errs[kind] = fmt.Sprintf("Maksimal %d file.", documentLimits[kind])
		}
	}
	if len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if err := updateOne(ctx, tx, `UPDATE employees SET version = version + 1, updated_at = now(), updated_by = $3 WHERE id = $1 AND version = $2`, id, d.Version, user.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM employee_documents WHERE employee_id = $1`, id); err != nil {
			return err
		}
		for _, kind := range kinds {
			for pos, file := range *d.lists()[kind] {
				res, err := tx.ExecContext(ctx, `INSERT INTO employee_documents (file_id, employee_id, kind, pos) SELECT id, $2, $3, $4 FROM candidate_files
					WHERE id = $1 AND `+fileFree+` AND NOT EXISTS (SELECT 1 FROM candidate_documents WHERE file_id = candidate_files.id)`, file, id, kind, pos)
				if err != nil {
					return err
				}
				if n, err := res.RowsAffected(); err != nil {
					return err
				} else if n == 0 {
					return fieldErrors{kind: "Filenya tidak ditemukan. Unggah lagi."}
				}
			}
		}
		return nil
	})
}

// SaveEmployeePhoto mengganti foto profil, atau melepasnya kalau photo kosong. Versinya tidak naik, karena form lain tidak menyentuh foto.
func (v *Villas) SaveEmployeePhoto(ctx context.Context, user User, id int64, photo *int64) error {
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if photo != nil {
			var ok bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM candidate_files WHERE id = $1 AND content_type = 'image/jpeg' AND `+fileFree+`
				AND NOT EXISTS (SELECT 1 FROM candidate_documents WHERE file_id = candidate_files.id))`, *photo).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return fieldErrors{"form": "Fotonya tidak ditemukan. Unggah lagi."}
			}
		}
		res, err := tx.ExecContext(ctx, `UPDATE employees SET photo_id = $2, updated_at = now(), updated_by = $3 WHERE id = $1`, id, photo, user.ID)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err == nil && n == 0 {
			err = errNotFound
		}
		return err
	})
}

func (s *server) getEmployeePay(w http.ResponseWriter, r *http.Request, _ User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p, err := s.villas().EmployeePay(r.Context(), id)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"pay": p, "banks": banks})
}

func (s *server) saveEmployeePay(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	var in EmployeePay
	if !ok || !readJSON(w, r, &in) {
		return
	}
	s.writeEmployees(w, r, s.villas().SaveEmployeePay(r.Context(), user, id, in))
}

func (s *server) getEmployeeDocuments(w http.ResponseWriter, r *http.Request, _ User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	d, err := s.villas().EmployeeDocuments(r.Context(), id)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"documents": d})
}

func (s *server) saveEmployeeDocuments(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	var in EmployeeDocuments
	if !ok || !readJSON(w, r, &in) {
		return
	}
	s.writeEmployees(w, r, s.villas().SaveEmployeeDocuments(r.Context(), user, id, in))
}

func (s *server) saveEmployeePhoto(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	var in struct {
		Photo *int64 `json:"photo"`
	}
	if !ok || !readJSON(w, r, &in) {
		return
	}
	s.writeEmployees(w, r, s.villas().SaveEmployeePhoto(r.Context(), user, id, in.Photo))
}

// getEmployeePhoto hanya mengirim foto profil, jadi KTP dan dokumen lain tidak bisa dibuka lewat sini.
func (s *server) getEmployeePhoto(w http.ResponseWriter, r *http.Request, _ User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var file sql.NullInt64
	if err := s.auth.db.QueryRowContext(r.Context(), `SELECT photo_id FROM employees WHERE id = $1`, id).Scan(&file); err != nil && !errors.Is(err, sql.ErrNoRows) {
		serverError(w, err)
		return
	}
	s.sendFileID(w, r, "candidate_files", file.Int64)
}
