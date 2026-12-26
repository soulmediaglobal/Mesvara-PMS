package main

import (
	"context"
	"database/sql"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"
)

const maxInvestments = 100

// Investment adalah modal awal pemilik sebelum pencatatan dimulai. Penerimanya hanya informasi, saldo dompet tidak berubah.
type Investment struct {
	ID        int64  `json:"id"`
	Version   int    `json:"version"`
	DoneOn    string `json:"doneOn"` // kosong hanya untuk angka lama yang dipindahkan
	Amount    int64  `json:"amount"`
	Note      string `json:"note"`
	Sender    string `json:"sender"`
	Bank      string `json:"bank"`
	Number    string `json:"number"`
	Holder    string `json:"holder"`
	Proof     *int64 `json:"proof"`
	ProofName string `json:"proofName"` // nama file, hanya untuk PDF
}

// readCapital membaca modal pemilik. Tahap 3 = transfer pemilik + barang yang akhirnya dibeli pemilik sendiri.
// Barang yang dibelikan manajemen tidak dihitung lagi, karena uangnya dari transfer itu.
func readCapital(ctx context.Context, q querier, unitID int64, out *CashBook) error {
	err := q.QueryRowContext(ctx, `SELECT c.opening_shared,
			COALESCE((SELECT sum(amount) FROM owner_transfers WHERE villa_id = u.villa_id), 0)::bigint
				+ COALESCE((SELECT sum(actual_qty * actual_price) FROM proposal_items WHERE villa_id = u.villa_id AND actual_status = 'owner'), 0)::bigint,
			(SELECT count(*) FROM villa_units WHERE villa_id = u.villa_id AND id <> u.id),
			COALESCE((SELECT sum(i.amount) FROM owner_investments i JOIN villa_units x ON x.id = i.unit_id WHERE x.villa_id = u.villa_id AND x.id <> u.id), 0)::bigint
		FROM villa_units u LEFT JOIN cash_books c ON c.unit_id = u.id WHERE u.id = $1`, unitID).Scan(&out.OpeningShared, &out.Capital, &out.Siblings, &out.SiblingInvest)
	if err != nil {
		return err
	}
	out.Investments = []Investment{}
	return eachRow(ctx, q, `SELECT i.id, i.version, COALESCE(to_char(i.done_on, `+dateSQL+`), ''), i.amount, COALESCE(i.note, ''), COALESCE(i.sender, ''), COALESCE(i.bank, ''), COALESCE(i.account_number, ''),
			COALESCE(i.account_holder, ''), i.proof_id, CASE WHEN f.content_type = 'application/pdf' THEN COALESCE(f.original_name, 'Dokumen.pdf') ELSE '' END
		FROM owner_investments i LEFT JOIN villa_files f ON f.id = i.proof_id WHERE i.unit_id = $1 ORDER BY i.done_on NULLS FIRST, i.id`, func(rows *sql.Rows) error {
		var i Investment
		err := rows.Scan(&i.ID, &i.Version, &i.DoneOn, &i.Amount, &i.Note, &i.Sender, &i.Bank, &i.Number, &i.Holder, &i.Proof, &i.ProofName)
		out.Investments = append(out.Investments, i)
		return err
	}, unitID)
}

func (i *Investment) clean() fieldErrors {
	errs := fieldErrors{}
	checkDate(errs, "doneOn", &i.DoneOn)
	if i.Amount <= 0 || i.Amount > maxCost {
		errs["amount"] = "Isi nominalnya."
	}
	i.Number = strings.NewReplacer(" ", "", "-", "", ".", "").Replace(strings.TrimSpace(i.Number))
	if i.Number != "" && !accountPattern.MatchString(i.Number) {
		errs["number"] = "Isi nomor rekening, hanya angka."
	}
	if i.Bank != "" && !slices.Contains(banks, i.Bank) {
		errs["bank"] = "Pilih salah satu bank."
	}
	i.Sender = strings.Join(strings.Fields(i.Sender), " ")
	i.Holder = strings.Join(strings.Fields(i.Holder), " ")
	i.Note = strings.TrimSpace(i.Note)
	for key, f := range map[string]struct {
		text string
		max  int
	}{"sender": {i.Sender, 120}, "holder": {i.Holder, 120}, "note": {i.Note, 500}} {
		if utf8.RuneCountInString(f.text) > f.max || strings.ContainsRune(f.text, 0) {
			errs[key] = "Isian terlalu panjang atau berisi karakter yang tidak dikenal."
		}
	}
	return errs
}

// SaveInvestment menambah catatan modal awal (ID 0) atau mengubahnya.
func (v *Villas) SaveInvestment(ctx context.Context, user User, unitID int64, in Investment) error {
	if errs := in.clean(); len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		villaID, err := lockUnit(ctx, tx, unitID)
		if err != nil {
			return err
		}
		var today, started string
		if err := tx.QueryRowContext(ctx, `SELECT to_char(now() AT TIME ZONE 'Asia/Jakarta', `+dateSQL+`), COALESCE((SELECT to_char(started_on, `+dateSQL+`) FROM cash_books WHERE unit_id = $1), '')`, unitID).Scan(&today, &started); err != nil {
			return err
		}
		if in.DoneOn > today {
			return fieldErrors{"doneOn": "Tanggalnya tidak boleh setelah hari ini."}
		}
		if started != "" && in.DoneOn >= started {
			return fieldErrors{"doneOn": "Harus sebelum mulai pencatatan. Sesudahnya catat di Arus Kas, \"Tambahan investasi pemilik\"."}
		}
		var book CashBook
		if err := readCapital(ctx, tx, unitID, &book); err != nil {
			return err
		}
		total := in.Amount
		for _, i := range book.Investments {
			if i.ID != in.ID {
				total += i.Amount
			}
		}
		// Tahap 3 hanya punya satu total untuk semua property di pendaftaran itu.
		if book.Siblings > 0 && book.Capital > 0 && total > book.Capital-book.SiblingInvest {
			return fieldErrors{"amount": "Jumlah modal semua property di pendaftaran ini jadi melebihi total di tahap 3."}
		}
		if in.Proof != nil {
			if err := checkFilesOf(ctx, tx, villaID, []int64{*in.Proof}, "image/jpeg", "application/pdf"); err != nil {
				return err
			}
			var taken bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM owner_investments WHERE proof_id = $1 AND id <> $2)`, *in.Proof, in.ID).Scan(&taken); err != nil {
				return err
			}
			if taken {
				return fieldErrors{"proof": "Bukti ini sudah dipakai di catatan lain."}
			}
		}
		if in.ID == 0 {
			if len(book.Investments) >= maxInvestments {
				return fieldErrors{"form": "Catatan modalnya terlalu banyak."}
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO owner_investments (unit_id, done_on, amount, note, sender, bank, account_number, account_holder, proof_id, created_by, updated_by)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)`, unitID, in.DoneOn, in.Amount, null(in.Note), null(in.Sender), null(in.Bank), null(in.Number), null(in.Holder), in.Proof, user.ID)
			return err
		}
		return updateOne(ctx, tx, `UPDATE owner_investments SET done_on = $4, amount = $5, note = $6, sender = $7, bank = $8, account_number = $9, account_holder = $10, proof_id = $11,
			version = version + 1, updated_at = now(), updated_by = $12 WHERE unit_id = $1 AND id = $2 AND version = $3`,
			unitID, in.ID, in.Version, in.DoneOn, in.Amount, null(in.Note), null(in.Sender), null(in.Bank), null(in.Number), null(in.Holder), in.Proof, user.ID)
	})
}

func (v *Villas) DeleteInvestment(ctx context.Context, unitID, id int64, version int) error {
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if _, err := lockUnit(ctx, tx, unitID); err != nil {
			return err
		}
		return updateOne(ctx, tx, `DELETE FROM owner_investments WHERE unit_id = $1 AND id = $2 AND version = $3`, unitID, id, version)
	})
}

// SaveOpeningShared menyimpan total hak bagi hasil pemilik sebelum pencatatan dimulai. Kosong berarti tidak ada.
func (v *Villas) SaveOpeningShared(ctx context.Context, user User, unitID int64, shared *int64, version int) error {
	if shared != nil && (*shared < 0 || *shared > maxCost) {
		return fieldErrors{"openingShared": "Nominal belum benar."}
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if _, err := lockUnit(ctx, tx, unitID); err != nil {
			return err
		}
		return updateOne(ctx, tx, `UPDATE cash_books SET opening_shared = $3, version = version + 1, updated_at = now(), updated_by = $4 WHERE unit_id = $1 AND version = $2`, unitID, version, shared, user.ID)
	})
}

// saveInvestment dipakai untuk catatan baru (POST), mengubah (PUT), dan menghapus (DELETE).
func (s *server) saveInvestment(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in Investment
	if !readJSON(w, r, &in) {
		return
	}
	in.ID = 0
	if r.Method != http.MethodPost {
		if in.ID, ok = pathNumber(w, r, "item"); !ok {
			return
		}
	}
	var err error
	if r.Method == http.MethodDelete {
		err = s.villas().DeleteInvestment(r.Context(), id, in.ID, in.Version)
	} else {
		err = s.villas().SaveInvestment(r.Context(), user, id, in)
	}
	s.writeUnit(w, r, user, id, 0, err)
}

func (s *server) saveOpeningShared(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Shared  *int64 `json:"openingShared"`
		Version int    `json:"version"`
	}
	if readJSON(w, r, &in) {
		s.writeUnit(w, r, user, id, 0, s.villas().SaveOpeningShared(r.Context(), user, id, in.Shared, in.Version))
	}
}
