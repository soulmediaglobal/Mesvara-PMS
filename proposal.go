package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Bank tujuan hanya bisa dipilih dari daftar ini.
var banks = []string{
	"BCA", "Mandiri", "BRI", "BNI", "BSI", "BTN", "CIMB Niaga", "Danamon", "Permata", "OCBC", "Panin", "Maybank",
	"Mega", "Sinarmas", "Muamalat", "BPD DIY", "Bank Jateng", "BCA Digital (blu)", "Bank Jago", "SeaBank",
	"Allo Bank", "Bank Neo Commerce", "SMBC Indonesia (Jenius)", "UOB", "HSBC",
}

const (
	statusHave    = "ada"
	statusOwner   = "owner"
	statusManager = "manajemen"
	statusCancel  = "batal" // hanya untuk aktual
	maxItems      = 500
	maxQty        = 100_000
)

type Item struct {
	ID     *int64 `json:"id"`
	Name   string `json:"name"`
	Qty    *int64 `json:"qty"`
	Price  *int64 `json:"price"` // estimasi harga satuan, rupiah
	Status string `json:"status"`
	Note   string `json:"note"`
	Extra  bool   `json:"extra"` // barang susulan, tidak punya estimasi

	ActualStatus string `json:"actualStatus"` // kosong: belum diisi
	ActualQty    *int64 `json:"actualQty"`
	ActualPrice  *int64 `json:"actualPrice"`
	Receipt      *int64 `json:"receipt"`
}

type Transfer struct {
	ID            *int64 `json:"id"`
	SentOn        string `json:"sentOn"`
	Amount        *int64 `json:"amount"`
	Sender        string `json:"sender"`
	Bank          string `json:"bank"`
	AccountNumber string `json:"accountNumber"`
	AccountHolder string `json:"accountHolder"`
	Proof         *int64 `json:"proof"`
}

// Proposal adalah isian tahap 3, Proposal Modal Awal.
type Proposal struct {
	Items     []Item     `json:"items"`
	Transfers []Transfer `json:"transfers"`
	LockedAt  *time.Time `json:"lockedAt"` // kapan estimasi disimpan. Isian dari browser diabaikan
}

type proposalOptions struct {
	stageOptions
	Lock   bool // Simpan Estimasi
	Unlock bool // Ubah Estimasi
}

func (i Item) empty() bool {
	return i.Name == "" && i.Qty == nil && i.Price == nil && i.Status == "" && i.Note == "" &&
		i.ActualStatus == "" && i.ActualQty == nil && i.ActualPrice == nil && i.Receipt == nil
}

func (t Transfer) empty() bool {
	return t.SentOn == "" && t.Amount == nil && t.Sender == "" && t.Bank == "" && t.AccountNumber == "" && t.AccountHolder == "" && t.Proof == nil
}

var accountPattern = regexp.MustCompile(`^[0-9]{5,25}$`)

func (p *Proposal) clean() fieldErrors {
	errs := fieldErrors{}
	if len(p.Items) > maxItems || len(p.Transfers) > maxItems {
		return fieldErrors{"form": "Isian terlalu banyak."}
	}
	text := func(key string, value *string, limit int) {
		*value = strings.TrimSpace(*value)
		if utf8.RuneCountInString(*value) > limit || strings.ContainsRune(*value, 0) {
			errs[key] = "Isian terlalu panjang atau berisi karakter yang tidak dikenal."
		}
	}
	proofs := map[int64]bool{}
	for n := range p.Items {
		i, key := &p.Items[n], fmt.Sprintf("items.%d.", n)
		text(key+"name", &i.Name, 200)
		text(key+"note", &i.Note, 500)
		if i.Status != "" && i.Status != statusHave && i.Status != statusOwner && i.Status != statusManager {
			errs[key+"status"] = "Pilih salah satu status."
		}
		if i.Status == statusHave {
			i.Price = nil // tidak perlu dibeli
		}
		if i.Qty != nil && (*i.Qty < 1 || *i.Qty > maxQty) {
			errs[key+"qty"] = "Jumlah belum benar."
		} else if i.Price != nil && (*i.Price < 1 || *i.Price > maxCost || (i.Qty != nil && *i.Price**i.Qty > maxCost)) {
			errs[key+"price"] = "Harga belum benar."
		}

		switch i.ActualStatus {
		case statusOwner, statusManager:
		case "", statusHave, statusCancel: // tidak ada pembelian, jadi tidak ada harga dan nota
			i.ActualQty, i.ActualPrice, i.Receipt = nil, nil, nil
		default:
			errs[key+"actualStatus"] = "Pilih salah satu status."
		}
		if i.ActualQty != nil && (*i.ActualQty < 1 || *i.ActualQty > maxQty) {
			errs[key+"actualQty"] = "Jumlah belum benar."
		} else if i.ActualPrice != nil && (*i.ActualPrice < 1 || *i.ActualPrice > maxCost || (i.ActualQty != nil && *i.ActualPrice**i.ActualQty > maxCost)) {
			errs[key+"actualPrice"] = "Harga belum benar."
		}
		if i.Receipt != nil {
			if proofs[*i.Receipt] {
				errs[key+"receipt"] = "Foto yang sama dipakai dua kali."
			}
			proofs[*i.Receipt] = true
		}
	}
	for n := range p.Transfers {
		t, key := &p.Transfers[n], fmt.Sprintf("transfers.%d.", n)
		t.SentOn = strings.TrimSpace(t.SentOn)
		if t.SentOn != "" {
			if _, err := time.Parse(time.DateOnly, t.SentOn); err != nil || t.SentOn < "2000-01-01" || t.SentOn > "2100-01-01" {
				errs[key+"sentOn"] = "Tanggal belum benar."
			}
		}
		if t.Amount != nil && (*t.Amount < 1 || *t.Amount > maxCost) {
			errs[key+"amount"] = "Nominal belum benar."
		}
		text(key+"sender", &t.Sender, 120)
		text(key+"accountHolder", &t.AccountHolder, 120)
		if t.Bank != "" && !slices.Contains(banks, t.Bank) {
			errs[key+"bank"] = "Pilih salah satu bank."
		}
		t.AccountNumber = strings.NewReplacer(" ", "", "-", "", ".", "").Replace(strings.TrimSpace(t.AccountNumber))
		if t.AccountNumber != "" && !accountPattern.MatchString(t.AccountNumber) {
			errs[key+"accountNumber"] = "Nomor rekening hanya berisi angka."
		}
		if t.Proof != nil {
			if proofs[*t.Proof] {
				errs[key+"proof"] = "Bukti yang sama dipakai dua kali."
			}
			proofs[*t.Proof] = true
		}
	}
	return errs
}

const incomplete = "Lengkapi, atau hapus baris ini."

// missingEstimate memeriksa syarat menyimpan estimasi: minimal satu kebutuhan, dan semua barisnya lengkap.
func (p Proposal) missingEstimate(errs fieldErrors) {
	need := func(key string, ok bool) {
		if !ok {
			errs[key] = incomplete
		}
	}
	filled := 0
	for n, i := range p.Items {
		if i.empty() {
			continue
		}
		key := fmt.Sprintf("items.%d.", n)
		need(key+"name", i.Name != "")
		if i.Extra {
			continue
		}
		filled++
		need(key+"qty", i.Qty != nil)
		need(key+"status", i.Status != "")
		need(key+"price", i.Price != nil || i.Status == statusHave)
	}
	if filled == 0 {
		errs["items"] = "Tambahkan minimal satu kebutuhan."
	}
}

// missingTransfers memeriksa transfer yang sudah mulai diisi. Belum ada transfer, atau dananya kurang, tidak menghalangi.
func (p Proposal) missingTransfers(errs fieldErrors) {
	need := func(key string, ok bool) {
		if !ok {
			errs[key] = incomplete
		}
	}
	for n, t := range p.Transfers {
		if t.empty() {
			continue
		}
		key := fmt.Sprintf("transfers.%d.", n)
		need(key+"sentOn", t.SentOn != "")
		need(key+"amount", t.Amount != nil)
		need(key+"sender", t.Sender != "")
		need(key+"bank", t.Bank != "")
		need(key+"accountNumber", t.AccountNumber != "")
		need(key+"accountHolder", t.AccountHolder != "")
		need(key+"proof", t.Proof != nil)
	}
}

// keepEstimate menjaga kolom estimasi sesuai data tersimpan selama estimasi terkunci.
// Baris baru jadi barang susulan, dan baris estimasi tidak bisa dihapus.
func (p *Proposal) keepEstimate(old map[int64]Item, locked bool) error {
	seen := 0
	for n := range p.Items {
		i := &p.Items[n]
		if i.ID == nil {
			i.Extra = locked
		} else {
			o, ok := old[*i.ID]
			if !ok {
				return errStale
			}
			i.Extra = o.Extra
			if locked && !o.Extra {
				i.Name, i.Qty, i.Price, i.Status = o.Name, o.Qty, o.Price, o.Status
				seen++
			}
		}
		if i.Extra {
			i.Qty, i.Price, i.Status = nil, nil, ""
		}
	}
	if locked {
		for _, o := range old {
			if !o.Extra {
				seen--
			}
		}
		if seen != 0 {
			return errStale
		}
	}
	return nil
}

// SaveProposal menyimpan isian tahap 3.
func (v *Villas) SaveProposal(ctx context.Context, user User, id int64, in Proposal, opt proposalOptions) error {
	if errs := in.clean(); len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		stage, _, err := lockVilla(ctx, tx, id, opt.Version)
		if err != nil {
			return err
		}
		if stage < 3 || (opt.Advance && stage != 3) {
			return errStale
		}
		var locked bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM proposals WHERE villa_id = $1 AND locked_at IS NOT NULL)`, id).Scan(&locked); err != nil {
			return err
		}
		if (opt.Lock && locked) || (opt.Unlock && !locked) {
			return errStale
		}
		rows, err := itemRows(ctx, tx, id)
		if err != nil {
			return err
		}
		old := map[int64]Item{}
		for _, i := range rows {
			old[*i.ID] = i
		}
		if err := in.keepEstimate(old, locked); err != nil {
			return err
		}
		errs := fieldErrors{}
		if locked || opt.Lock {
			in.missingEstimate(errs)
		} else if opt.Advance {
			errs["items"] = "Simpan estimasi dulu sebelum lanjut."
		}
		if opt.Advance || stage > 3 {
			in.missingTransfers(errs)
		}
		// Estimasi boleh ditandai "Belum ada" selama belum disimpan.
		marks := []string{}
		if after := (locked || opt.Lock) && !opt.Unlock; !after {
			if marks, err = allowAbsent(ctx, tx, id, opt.Absent); err != nil {
				return err
			}
			marks = waive(fieldErrors{"items": ""}, 3, marks)
			if len(marks) > 0 && !locked {
				delete(errs, "items")
			}
		}
		if len(errs) > 0 {
			return errs
		}
		files := []int64{}
		for _, i := range in.Items {
			if i.Receipt != nil {
				files = append(files, *i.Receipt)
			}
		}
		for _, t := range in.Transfers {
			if t.Proof != nil {
				files = append(files, *t.Proof)
			}
		}
		if err := checkFiles(ctx, tx, id, files); err != nil {
			return err
		}

		if err := removeOthers(ctx, tx, "proposal_items", id, in.Items, func(i Item) *int64 { return i.ID }); err != nil {
			return err
		}
		if err := removeOthers(ctx, tx, "owner_transfers", id, in.Transfers, func(t Transfer) *int64 { return t.ID }); err != nil {
			return err
		}
		// Bukti dilepas dulu, supaya bisa berpindah antar-transfer.
		if _, err := tx.ExecContext(ctx, `UPDATE owner_transfers SET proof_id = NULL WHERE villa_id = $1`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE proposal_items SET receipt_id = NULL WHERE villa_id = $1`, id); err != nil {
			return err
		}
		for pos, i := range in.Items {
			args := []any{id, pos, null(i.Name), i.Qty, i.Price, null(i.Status), null(i.Note),
				i.Extra, null(i.ActualStatus), i.ActualQty, i.ActualPrice, i.Receipt}
			switch {
			case i.ID != nil && i.empty():
				_, err = tx.ExecContext(ctx, `DELETE FROM proposal_items WHERE villa_id = $1 AND id = $2`, id, *i.ID)
			case i.ID != nil:
				err = updateOne(ctx, tx, `UPDATE proposal_items SET pos = $2, name = $3, qty = $4, price = $5, status = $6, note = $7,
					extra = $8, actual_status = $9, actual_qty = $10, actual_price = $11, receipt_id = $12
					WHERE villa_id = $1 AND id = $13`, append(args, *i.ID)...)
			case !i.empty():
				_, err = tx.ExecContext(ctx, `INSERT INTO proposal_items (villa_id, pos, name, qty, price, status, note,
					extra, actual_status, actual_qty, actual_price, receipt_id)
					VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`, args...)
			}
			if err != nil {
				return err
			}
		}
		for pos, t := range in.Transfers {
			args := []any{id, pos, null(t.SentOn), t.Amount, null(t.Sender), null(t.Bank), null(t.AccountNumber), null(t.AccountHolder), t.Proof}
			switch {
			case t.ID != nil && t.empty():
				_, err = tx.ExecContext(ctx, `DELETE FROM owner_transfers WHERE villa_id = $1 AND id = $2`, id, *t.ID)
			case t.ID != nil:
				err = updateOne(ctx, tx, `UPDATE owner_transfers SET pos = $2, sent_on = $3, amount = $4, sender = $5, bank = $6,
					account_number = $7, account_holder = $8, proof_id = $9 WHERE villa_id = $1 AND id = $10`, append(args, *t.ID)...)
			case !t.empty():
				_, err = tx.ExecContext(ctx, `INSERT INTO owner_transfers (villa_id, pos, sent_on, amount, sender, bank, account_number,
					account_holder, proof_id, created_by) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`, append(args, user.ID)...)
			}
			if err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE villas SET version = version + 1, updated_at = now(), updated_by = $2 WHERE id = $1`, id, user.ID); err != nil {
			return err
		}
		if opt.Lock {
			if _, err := tx.ExecContext(ctx, `INSERT INTO proposals (villa_id, locked_at, locked_by) VALUES ($1, now(), $2)
				ON CONFLICT (villa_id) DO UPDATE SET locked_at = now(), locked_by = $2`, id, user.ID); err != nil {
				return err
			}
		}
		if opt.Unlock {
			if _, err := tx.ExecContext(ctx, `UPDATE proposals SET locked_at = NULL, locked_by = NULL WHERE villa_id = $1`, id); err != nil {
				return err
			}
		}
		if err := saveAbsent(ctx, tx, id, 3, marks); err != nil {
			return err
		}
		if opt.Advance {
			return nextStage(ctx, tx, id, stage, user, opt.FinishedOn)
		}
		return nil
	})
}

// removeOthers menghapus baris villa ini yang tidak ada lagi di form.
func removeOthers[T any](ctx context.Context, tx *sql.Tx, table string, villaID int64, rows []T, id func(T) *int64) error {
	keep := []int64{}
	for _, r := range rows {
		if n := id(r); n != nil {
			keep = append(keep, *n)
		}
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE villa_id = $1 AND NOT id = ANY($2)`, villaID, pqInts(keep))
	return err
}

// updateOne gagal kalau barisnya tidak ada atau milik villa lain.
func updateOne(ctx context.Context, tx *sql.Tx, query string, args ...any) error {
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return errStale
	}
	return nil
}

func (v *Villas) getProposal(ctx context.Context, id int64) (Proposal, error) {
	out := Proposal{Transfers: []Transfer{}}
	err := v.db.QueryRowContext(ctx, `SELECT locked_at FROM proposals WHERE villa_id = $1`, id).Scan(&out.LockedAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return out, err
	}
	if out.Items, err = itemRows(ctx, v.db, id); err != nil {
		return out, err
	}
	err = v.each(ctx, `SELECT id, COALESCE(to_char(sent_on, `+dateSQL+`), ''), amount, COALESCE(sender, ''), COALESCE(bank, ''),
		COALESCE(account_number, ''), COALESCE(account_holder, ''), proof_id
		FROM owner_transfers WHERE villa_id = $1 ORDER BY pos, id`, id,
		func(rows *sql.Rows) error {
			var t Transfer
			err := rows.Scan(&t.ID, &t.SentOn, &t.Amount, &t.Sender, &t.Bank, &t.AccountNumber, &t.AccountHolder, &t.Proof)
			out.Transfers = append(out.Transfers, t)
			return err
		})
	return out, err
}

func itemRows(ctx context.Context, q queryer, villaID int64) ([]Item, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, COALESCE(name, ''), qty, price, COALESCE(status, ''), COALESCE(note, ''), extra,
		COALESCE(actual_status, ''), actual_qty, actual_price, receipt_id
		FROM proposal_items WHERE villa_id = $1 ORDER BY pos, id`, villaID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Item{}
	for rows.Next() {
		var i Item
		if err := rows.Scan(&i.ID, &i.Name, &i.Qty, &i.Price, &i.Status, &i.Note, &i.Extra,
			&i.ActualStatus, &i.ActualQty, &i.ActualPrice, &i.Receipt); err != nil {
			return nil, err
		}
		items = append(items, i)
	}
	return items, rows.Err()
}

type Account struct {
	Bank   string `json:"bank"`
	Number string `json:"number"`
	Holder string `json:"holder"`
}

// Accounts mengembalikan rekening tujuan yang pernah dipakai, terbaru lebih dulu.
func (v *Villas) Accounts(ctx context.Context) ([]Account, error) {
	list := []Account{}
	rows, err := v.db.QueryContext(ctx, `SELECT bank, account_number, account_holder FROM owner_transfers
		WHERE bank IS NOT NULL AND account_number IS NOT NULL AND account_holder IS NOT NULL
		GROUP BY 1, 2, 3 ORDER BY max(id) DESC LIMIT 50`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a Account
		if err := rows.Scan(&a.Bank, &a.Number, &a.Holder); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}
