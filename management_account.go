package main

import (
	"context"
	"database/sql"
	"net/http"
	"strings"
	"time"
)

// ManagementAccount adalah satu rekening bank milik manajemen, diatur di menu "Konfigurasi".
// Sengaja berdiri sendiri: belum terhubung ke dompet (Pocket) dan arus kas.
type ManagementAccount struct {
	ID          int64     `json:"id"`
	Bank        string    `json:"bank"`
	Number      string    `json:"number"`
	Holder      string    `json:"holder"`
	Purpose     string    `json:"purpose"`     // operasional, penampung, atau lainnya
	PurposeNote string    `json:"purposeNote"` // hanya untuk lainnya
	OpenedOn    string    `json:"openedOn"`    // tanggal saldo awal
	Opening     *int64    `json:"opening"`     // saldo awal, rupiah. Kosong berarti belum diisi
	Version     int       `json:"version"`
	UpdatedAt   time.Time `json:"updatedAt"` // hanya dibaca
	UpdatedBy   string    `json:"updatedBy"` // hanya dibaca
}

func (a *ManagementAccount) clean() fieldErrors {
	errs := fieldErrors{}
	cleanText(errs, "bank", &a.Bank, 80)
	if a.Bank == "" {
		errs["bank"] = "Pilih nama bank."
	}
	for _, b := range bankList { // yang diketik "bca" tetap tersimpan "BCA"
		if strings.EqualFold(b.Name, a.Bank) {
			a.Bank = b.Name
		}
	}
	a.Number = strings.NewReplacer(" ", "", "-", "", ".", "").Replace(strings.TrimSpace(a.Number))
	if !accountPattern.MatchString(a.Number) {
		errs["number"] = "Isi nomor rekening, hanya angka."
	}
	cleanText(errs, "holder", &a.Holder, 120)
	if a.Holder == "" {
		errs["holder"] = "Nama pemilik rekening wajib diisi."
	}
	switch a.Purpose {
	case "operasional", "penampung":
		a.PurposeNote = ""
	case "lainnya":
		if cleanText(errs, "purposeNote", &a.PurposeNote, 120); a.PurposeNote == "" {
			errs["purposeNote"] = "Tulis penggunaannya."
		}
	default:
		errs["purpose"] = "Pilih penggunaan rekening."
	}
	checkOptionalDate(errs, "openedOn", &a.OpenedOn)
	switch {
	case a.Opening != nil && (*a.Opening < 0 || *a.Opening > 999_999_999_999):
		errs["opening"] = "Jumlah saldo awal belum benar."
	case a.Opening == nil && a.OpenedOn != "":
		errs["opening"] = "Isi jumlahnya juga, atau kosongkan tanggalnya."
	case a.Opening != nil && a.OpenedOn == "":
		errs["openedOn"] = "Isi tanggalnya juga, atau kosongkan jumlahnya."
	}
	return errs
}

func (v *Villas) ManagementAccounts(ctx context.Context) ([]ManagementAccount, error) {
	list := []ManagementAccount{}
	err := v.each(ctx, `SELECT a.id, a.bank, a.number, a.holder, a.purpose, COALESCE(a.purpose_note, ''), COALESCE(to_char(a.opened_on, `+dateSQL+`), ''), a.opening, a.version, a.updated_at, u.username
		FROM management_accounts a JOIN users u ON u.id = a.updated_by WHERE a.id > $1 ORDER BY a.id`, 0, func(rows *sql.Rows) error {
		var a ManagementAccount
		err := rows.Scan(&a.ID, &a.Bank, &a.Number, &a.Holder, &a.Purpose, &a.PurposeNote, &a.OpenedOn, &a.Opening, &a.Version, &a.UpdatedAt, &a.UpdatedBy)
		list = append(list, a)
		return err
	})
	return list, err
}

// SaveManagementAccount menambah (ID 0) atau mengubah satu rekening.
func (v *Villas) SaveManagementAccount(ctx context.Context, user User, a ManagementAccount) error {
	if errs := a.clean(); len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		// Dua orang mendaftarkan nomor yang sama bersamaan: yang kedua menunggu, lalu ditolak dengan pesan yang jelas.
		if _, err := tx.ExecContext(ctx, `LOCK TABLE management_accounts IN SHARE ROW EXCLUSIVE MODE`); err != nil {
			return err
		}
		var taken bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM management_accounts WHERE lower(bank) = lower($1) AND number = $2 AND id <> $3)`, a.Bank, a.Number, a.ID).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return fieldErrors{"number": "Rekening ini sudah terdaftar."}
		}
		args := []any{a.Bank, a.Number, a.Holder, a.Purpose, null(a.PurposeNote), null(a.OpenedOn), a.Opening, user.ID}
		if a.ID == 0 {
			_, err := tx.ExecContext(ctx, `INSERT INTO management_accounts (bank, number, holder, purpose, purpose_note, opened_on, opening, updated_by) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, args...)
			return err
		}
		return updateOne(ctx, tx, `UPDATE management_accounts SET bank = $1, number = $2, holder = $3, purpose = $4, purpose_note = $5, opened_on = $6, opening = $7,
			version = version + 1, updated_at = now(), updated_by = $8 WHERE id = $9 AND version = $10`, append(args, a.ID, a.Version)...)
	})
}

func (v *Villas) DeleteManagementAccount(ctx context.Context, id int64, version int) error {
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		return updateOne(ctx, tx, `DELETE FROM management_accounts WHERE id = $1 AND version = $2`, id, version)
	})
}

func (s *server) writeManagementAccounts(w http.ResponseWriter, r *http.Request, err error) {
	var list []ManagementAccount
	if err == nil {
		list, err = s.villas().ManagementAccounts(r.Context())
	}
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": list, "banks": bankList})
}

func (s *server) listManagementAccounts(w http.ResponseWriter, r *http.Request, _ User) {
	s.writeManagementAccounts(w, r, nil)
}

// saveManagementAccount dipakai untuk rekening baru (POST), ubah (PUT), dan hapus (DELETE). Jawabannya selalu daftar terbaru.
func (s *server) saveManagementAccount(w http.ResponseWriter, r *http.Request, user User) {
	var in ManagementAccount
	if !readJSON(w, r, &in) {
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
		s.writeManagementAccounts(w, r, s.villas().DeleteManagementAccount(r.Context(), in.ID, in.Version))
		return
	}
	s.writeManagementAccounts(w, r, s.villas().SaveManagementAccount(r.Context(), user, in))
}
