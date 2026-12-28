package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const ownPayer = "Kas Operasional Property" // satu-satunya penanggung yang dihitung sebagai OPEX property

var (
	expenseCategories = []string{"Gaji", "Listrik", "Internet", "Laundry", "Perlengkapan Tamu", "Kebersihan", "Maintenance", "Biaya Transfer", "Lainnya"}
	depositCategories = []string{"Deposit Tamu", "Dana Pemilik"}                         // yang dikembalikan atau dipakai
	incomingDeposits  = []string{"Deposit Tamu", "Investasi Awal", "Investasi Tambahan"} // yang diterima
	shareCategories   = []string{"Pemilik", "Manajemen"}
)

// Pocket adalah satu dompet: rekening, e-wallet, uang tunai, atau uang yang masih tertahan di OTA. Diatur di tab Profile.
type Pocket struct {
	ID         int64  `json:"id"`
	Version    int    `json:"version"`
	Party      string `json:"party"` // manajemen, ota
	Kind       string `json:"kind"`  // bank, kas, ewallet, ota
	Name       string `json:"name"`
	OTA        string `json:"ota"`
	Bank       string `json:"bank"` // atau nama e-wallet
	Number     string `json:"number"`
	Holder     string `json:"holder"`
	Opening    *int64 `json:"opening"` // kosong berarti belum diisi
	Active     bool   `json:"active"`
	ForShare   bool   `json:"forShare"`   // khusus menampung jatah bagi hasil manajemen, bukan untuk operasional
	Balance    int64  `json:"balance"`    // sampai hari ini, hanya dibaca
	Used       bool   `json:"used"`       // sudah punya transaksi, hanya dibaca
	Listed     bool   `json:"listed"`     // OTA-nya punya listing aktif, hanya dibaca
	SharedWith string `json:"sharedWith"` // property lain yang memakai rekening manajemen yang sama, hanya dibaca
}

var ewallets = []string{"GoPay", "OVO", "DANA", "ShopeePay", "LinkAja"} // yang lain diketik sendiri

// CashRow adalah satu baris arus kas. Baris dari booking dan kegiatan dihitung otomatis, jadi tidak pernah dobel.
type CashRow struct {
	Source      string `json:"source"` // catatan, booking, kegiatan
	ID          int64  `json:"id"`
	Version     int    `json:"version"`
	DoneOn      string `json:"doneOn"`
	Kind        string `json:"kind"`
	Category    string `json:"category"`
	Description string `json:"description"`
	Amount      int64  `json:"amount"`
	Fee         int64  `json:"fee"`      // yang diterima = amount - fee - cut
	FeeAdded    bool   `json:"feeAdded"` // biaya ditambahkan di atas nominal, jadi sudah termasuk di amount
	Cut         int64  `json:"cut"`
	FromID      *int64 `json:"fromId"`
	ToID        *int64 `json:"toId"`
	Payer       string `json:"payer"`
	OwnerSide   bool   `json:"ownerSide"` // uangnya diterima atau dibayar pemilik, jadi mengubah tagihan dan bukan saldo dompet
	AccountID   *int64 `json:"accountId"` // rekening pemilik yang dituju, hanya informasi
	Account     string `json:"account"`
	Sender      string `json:"sender"` // hanya tambahan investasi pemilik
	Proof       *int64 `json:"proof"`
	ProofName   string `json:"proofName"`
	BookingID   *int64 `json:"bookingId"`
	Guest       string `json:"guest"`
	Gross       int64  `json:"gross"`  // booking OTA sebelum komisi
	NoRate      bool   `json:"noRate"` // komisi booking belum diisi, jadi dihitung penuh
	Counted     bool   `json:"counted"`
	Future      bool   `json:"future"`
	Paid        []Paid `json:"paid,omitempty"` // booking yang ikut cair di pencairan ini, hanya dibaca

	// Hanya untuk isian.
	BookingIDs []int64 `json:"bookingIds,omitempty"` // yang dicairkan
	Other      int64   `json:"other,omitempty"`      // dicairkan di luar booking, misalnya saldo awal
	Received   int64   `json:"received,omitempty"`
	Actual     *int64  `json:"actual,omitempty"` // saldo sebenarnya, untuk penyesuaian
}

// Paid adalah satu booking di dalam pencairan OTA.
type Paid struct {
	Guest   string `json:"guest"`
	StartOn string `json:"startOn"`
	Code    string `json:"code"`
	Total   int64  `json:"total"`  // sebelum komisi
	Amount  int64  `json:"amount"` // yang cair, setelah komisi
}

// CashBooking adalah booking yang uangnya masih ditunggu: OTA yang belum cair, atau tamu langsung yang belum lunas.
type CashBooking struct {
	ID      int64  `json:"id"`
	Guest   string `json:"guest"`
	StartOn string `json:"startOn"`
	OTA     string `json:"ota"`
	Amount  int64  `json:"amount"` // yang belum cair atau belum dibayar
	Total   int64  `json:"total"`
	Early   bool   `json:"early"` // sebelum tanggal mulai pencatatan
}

// Share adalah bagi hasil menurut satu PKS, dipakai di tab Intisari.
type Share struct {
	From  string  `json:"from"`
	Until string  `json:"until"`
	Owner float64 `json:"owner"` // persen untuk pemilik
}

// OwnerTarget adalah rekening pemilik yang bisa dipilih sebagai tujuan transfer. Saldonya tidak dicatat.
type OwnerTarget struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Main bool   `json:"main"`
}

type CashBook struct {
	OpeningDue int64 `json:"openingDue"` // tagihan ke pemilik di tanggal mulai. Minus: manajemen yang harus transfer
	// Untuk kurva balik modal di Intisari. Saldo dan tagihan tidak memakainya.
	Investments   []Investment `json:"investments"`   // modal awal yang dicatat di Profile
	OpeningShared *int64       `json:"openingShared"` // hak bagi hasil pemilik sebelum tanggal mulai
	Capital       int64        `json:"capital"`       // investasi menurut tahap 3, satu pendaftaran. Hanya dibaca
	Siblings      int          `json:"siblings"`      // property lain di pendaftaran yang sama
	SiblingInvest int64        `json:"siblingInvest"` // investasi yang sudah diisi di property lain itu

	Owners     []OwnerTarget `json:"owners"`
	Shares     []Share       `json:"shares"`
	StartedOn  string        `json:"startedOn"` // kosong berarti belum dimulai
	Version    int           `json:"version"`
	Today      string        `json:"today"`
	Pockets    []Pocket      `json:"pockets"`
	Rows       []CashRow     `json:"rows"`
	Pending    []CashBooking `json:"pending"`  // OTA yang belum cair
	Unpaid     []CashBooking `json:"unpaid"`   // booking langsung yang belum lunas
	Accounts   []Pocket      `json:"accounts"` // rekening dan e-wallet manajemen di property lain yang belum dipakai di sini
	Categories []string      `json:"categories"`
	Banks      []string      `json:"banks"`
	Ewallets   []string      `json:"ewallets"`
}

func netOf(total int64, commission *int64) int64 {
	if commission == nil {
		return total
	}
	return total * (10000 - *commission) / 10000
}

type querier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func eachRow(ctx context.Context, q querier, query string, scan func(*sql.Rows) error, args ...any) error {
	rows, err := q.QueryContext(ctx, query, args...)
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

// preparePockets membuat dompet untuk tiap OTA yang punya listing atau booking. OTA yang cair ke pemilik tidak punya dompet.
func preparePockets(ctx context.Context, q querier, unitID int64) error {
	_, err := q.ExecContext(ctx, `INSERT INTO pockets (unit_id, party, kind, name, ota)
		SELECT $1, 'ota', 'ota', 'Dompet ' || ota, ota FROM (SELECT ota FROM unit_listings WHERE unit_id = $1 AND NOT pay_owner
			UNION SELECT source FROM bookings WHERE unit_id = $1 AND kind = 'tamu' AND source <> 'Langsung' AND NOT pay_owner) x ORDER BY ota ON CONFLICT DO NOTHING`, unitID)
	return err
}

func (v *Villas) CashBook(ctx context.Context, unitID int64) (CashBook, error) {
	var out CashBook
	err := inTx(ctx, v.db, func(tx *sql.Tx) (err error) {
		if _, err = lockUnit(ctx, tx, unitID); err != nil {
			return err
		}
		if err = preparePockets(ctx, tx, unitID); err != nil {
			return err
		}
		out, err = readCashBook(ctx, tx, unitID)
		return err
	})
	return out, err
}

// readCashBook menyusun semua baris arus kas dan menghitung saldonya.
func readCashBook(ctx context.Context, q querier, unitID int64) (CashBook, error) {
	out := CashBook{Pockets: []Pocket{}, Rows: []CashRow{}, Pending: []CashBooking{}, Unpaid: []CashBooking{}, Accounts: []Pocket{}, Owners: []OwnerTarget{}, Shares: []Share{}, Categories: expenseCategories, Banks: banks, Ewallets: ewallets}
	err := q.QueryRowContext(ctx, `SELECT to_char(now() AT TIME ZONE 'Asia/Jakarta', `+dateSQL+`), COALESCE((SELECT to_char(started_on, `+dateSQL+`) FROM cash_books WHERE unit_id = $1), ''),
		COALESCE((SELECT version FROM cash_books WHERE unit_id = $1), 0), COALESCE((SELECT opening_due FROM cash_books WHERE unit_id = $1), 0)`, unitID).Scan(&out.Today, &out.StartedOn, &out.Version, &out.OpeningDue)
	if err != nil {
		return out, err
	}

	if err = readCapital(ctx, q, unitID, &out); err != nil {
		return out, err
	}

	index, otas := map[int64]int{}, map[string]int64{}
	err = eachRow(ctx, q, `SELECT p.id, p.version, p.party, p.kind, p.name, COALESCE(p.ota, ''),
			COALESCE(p.bank, ''), COALESCE(p.account_number, ''), COALESCE(p.account_holder, ''), p.opening, p.active, p.for_share,
			EXISTS (SELECT 1 FROM cash_entries WHERE from_id = p.id OR to_id = p.id) OR EXISTS (SELECT 1 FROM unit_activities WHERE pocket_id = p.id),
			EXISTS (SELECT 1 FROM unit_listings WHERE unit_id = p.unit_id AND ota = p.ota AND active AND NOT pay_owner),
			COALESCE((SELECT string_agg(o.name, ', ' ORDER BY o.name) FROM pockets x JOIN villa_units o ON o.id = x.unit_id
				WHERE p.party = 'manajemen' AND x.party = 'manajemen' AND x.unit_id <> p.unit_id AND x.kind = p.kind AND x.bank = p.bank AND x.account_number = p.account_number), '')
		FROM pockets p WHERE p.unit_id = $1 ORDER BY p.party, p.id`, func(rows *sql.Rows) error {
		var p Pocket
		err := rows.Scan(&p.ID, &p.Version, &p.Party, &p.Kind, &p.Name, &p.OTA, &p.Bank, &p.Number, &p.Holder, &p.Opening, &p.Active, &p.ForShare, &p.Used, &p.Listed, &p.SharedWith)
		if p.Opening != nil {
			p.Balance = *p.Opening
		}
		index[p.ID] = len(out.Pockets)
		if p.OTA != "" {
			otas[p.OTA] = p.ID
		}
		out.Pockets = append(out.Pockets, p)
		return err
	}, unitID)
	if err != nil {
		return out, err
	}

	err = eachRow(ctx, q, `SELECT a.id, a.bank || ' ' || a.number || ' a.n. ' || a.holder, COALESCE(a.id = c.account_id, FALSE) AS main FROM villa_units u JOIN villas v ON v.id = u.villa_id
		JOIN owner_accounts a ON a.owner_id = v.owner_id AND a.deleted_at IS NULL LEFT JOIN unit_configs c ON c.unit_id = u.id WHERE u.id = $1 ORDER BY main DESC, a.id`, func(rows *sql.Rows) error {
		var a OwnerTarget
		err := rows.Scan(&a.ID, &a.Name, &a.Main)
		out.Owners = append(out.Owners, a)
		return err
	}, unitID)
	if err != nil {
		return out, err
	}

	payouts := map[int64][]Paid{} // per pencairan
	err = eachRow(ctx, q, `SELECT p.entry_id, COALESCE(b.guest_name, ''), to_char(b.start_on, `+dateSQL+`), COALESCE(b.ota_code, ''), COALESCE(b.total, 0), p.amount
		FROM cash_payouts p JOIN bookings b ON b.id = p.booking_id WHERE b.unit_id = $1 ORDER BY b.start_on, b.id`, func(rows *sql.Rows) error {
		var id int64
		var p Paid
		err := rows.Scan(&id, &p.Guest, &p.StartOn, &p.Code, &p.Total, &p.Amount)
		payouts[id] = append(payouts[id], p)
		return err
	}, unitID)
	if err != nil {
		return out, err
	}

	paid, refunds := map[int64]int64{}, map[int64]map[int64]int64{} // per booking: pembayaran, dan pengembalian per pocket
	err = eachRow(ctx, q, `SELECT e.id, e.version, to_char(e.done_on, `+dateSQL+`), e.kind, COALESCE(e.category, ''), COALESCE(e.description, ''), e.amount, e.fee, e.fee_added, e.cut, e.from_id, e.to_id,
			COALESCE(e.payer, ''), e.proof_id, CASE WHEN f.content_type = 'application/pdf' THEN COALESCE(f.original_name, 'Dokumen.pdf') ELSE '' END, e.booking_id, COALESCE(b.guest_name, ''), COALESCE(b.source, 'Langsung'),
			e.owner_side, e.account_id, COALESCE(o.bank || ' ' || o.number, ''), COALESCE(e.sender, '')
		FROM cash_entries e LEFT JOIN owner_accounts o ON o.id = e.account_id LEFT JOIN villa_files f ON f.id = e.proof_id LEFT JOIN bookings b ON b.id = e.booking_id WHERE e.unit_id = $1`, func(rows *sql.Rows) error {
		r := CashRow{Source: "catatan"}
		var source string
		if err := rows.Scan(&r.ID, &r.Version, &r.DoneOn, &r.Kind, &r.Category, &r.Description, &r.Amount, &r.Fee, &r.FeeAdded, &r.Cut, &r.FromID, &r.ToID, &r.Payer, &r.Proof, &r.ProofName, &r.BookingID, &r.Guest, &source, &r.OwnerSide, &r.AccountID, &r.Account, &r.Sender); err != nil {
			return err
		}
		if r.BookingID != nil {
			r.Category = source
		}
		r.Paid = payouts[r.ID]
		if r.Kind == "bayar" {
			paid[*r.BookingID] += r.Amount
		}
		if r.Kind == "kembali" {
			if refunds[*r.BookingID] == nil {
				refunds[*r.BookingID] = map[int64]int64{}
			}
			if r.FromID != nil {
				refunds[*r.BookingID][*r.FromID] += r.Amount
			}
		}
		out.Rows = append(out.Rows, r)
		return nil
	}, unitID)
	if err != nil {
		return out, err
	}

	err = eachRow(ctx, q, `SELECT a.id, a.version, to_char(a.done_on, `+dateSQL+`), COALESCE(a.category, 'Maintenance'), a.description, a.cost + CASE WHEN a.fee_added THEN a.fee ELSE 0 END, a.pocket_id, a.payer, a.proof_id,
			CASE WHEN f.content_type = 'application/pdf' THEN COALESCE(f.original_name, 'Dokumen.pdf') ELSE '' END, a.owner_side, a.fee, a.fee_added
		FROM unit_activities a LEFT JOIN villa_files f ON f.id = a.proof_id WHERE a.unit_id = $1 AND a.cost IS NOT NULL`, func(rows *sql.Rows) error {
		r := CashRow{Source: "kegiatan", Kind: "keluar"}
		err := rows.Scan(&r.ID, &r.Version, &r.DoneOn, &r.Category, &r.Description, &r.Amount, &r.FromID, &r.Payer, &r.Proof, &r.ProofName, &r.OwnerSide, &r.Fee, &r.FeeAdded)
		out.Rows = append(out.Rows, r)
		return err
	}, unitID)
	if err != nil {
		return out, err
	}

	soon := out.StartedOn // booking yang sedikit lebih lama masih ditawarkan untuk dicairkan
	if day, err := time.Parse(time.DateOnly, out.StartedOn); err == nil {
		soon = day.AddDate(0, 0, -60).Format(time.DateOnly)
	}
	err = eachRow(ctx, q, `SELECT b.id, b.version, to_char(b.start_on, `+dateSQL+`), COALESCE(b.guest_name, ''), COALESCE(b.source, 'Langsung'), COALESCE(b.total, 0), b.commission,
			b.cancelled_at IS NOT NULL, COALESCE(b.kept, 0), EXISTS (SELECT 1 FROM cash_payouts WHERE booking_id = b.id), b.pay_owner
		FROM bookings b WHERE b.unit_id = $1 AND b.kind = 'tamu' ORDER BY b.start_on, b.id`, func(rows *sql.Rows) error {
		var id, total, kept int64
		var version int
		var start, guest, source string
		var commission *int64
		var cancelled, out_, payOwner bool
		if err := rows.Scan(&id, &version, &start, &guest, &source, &total, &commission, &cancelled, &kept, &out_, &payOwner); err != nil {
			return err
		}
		if source == "Langsung" {
			if left := total - paid[id]; !cancelled && left > 0 && out.StartedOn != "" && start >= out.StartedOn {
				out.Unpaid = append(out.Unpaid, CashBooking{ID: id, Guest: guest, StartOn: start, Amount: left, Total: total})
			}
			return nil
		}
		amount, gross := netOf(total, commission), total
		if cancelled && refunds[id] == nil { // batal sebelum uangnya masuk: yang dicatat hanya bagian yang tetap diterima
			amount, gross = kept, kept
		}
		if amount <= 0 {
			return nil
		}
		row := CashRow{Source: "booking", ID: id, Version: version, DoneOn: start, Kind: "booking", Category: source, Description: "Booking " + guest, Amount: amount, Gross: gross, BookingID: &id, Guest: guest, NoRate: commission == nil, OwnerSide: payOwner}
		if payOwner {
			out.Rows = append(out.Rows, row)
			return nil
		}
		pocket := otas[source]
		row.ToID = &pocket
		out.Rows = append(out.Rows, row)
		if left := amount - refunds[id][pocket]; !out_ && left > 0 && start <= out.Today && start >= soon && out.StartedOn != "" {
			out.Pending = append(out.Pending, CashBooking{ID: id, Guest: guest, StartOn: start, OTA: source, Amount: left, Total: total, Early: start < out.StartedOn})
		}
		return nil
	}, unitID)
	if err != nil {
		return out, err
	}

	for n := range out.Rows {
		r := &out.Rows[n]
		r.Future = r.DoneOn > out.Today
		r.Counted = out.StartedOn != "" && !r.Future && r.DoneOn >= out.StartedOn
		if !r.Counted {
			continue
		}
		if r.FromID != nil {
			out.Pockets[index[*r.FromID]].Balance -= r.Amount
		}
		if r.ToID != nil {
			out.Pockets[index[*r.ToID]].Balance += r.Amount - r.Fee - r.Cut
		}
	}
	slices.SortStableFunc(out.Rows, func(a, b CashRow) int { return strings.Compare(a.DoneOn, b.DoneOn) })

	err = eachRow(ctx, q, `SELECT to_char(x.valid_from, `+dateSQL+`), to_char(x.valid_until, `+dateSQL+`), x.owner_share::float8 FROM villa_units u JOIN (
			SELECT a.villa_id, a.valid_from, a.valid_until, COALESCE(a.owner_share, v.owner_share) AS owner_share FROM agreements a LEFT JOIN visits v ON v.villa_id = a.villa_id
			UNION ALL SELECT villa_id, valid_from, valid_until, owner_share FROM renewals) x ON x.villa_id = u.villa_id
		WHERE u.id = $1 AND x.valid_from IS NOT NULL AND x.valid_until IS NOT NULL AND x.owner_share IS NOT NULL ORDER BY x.valid_from`, func(rows *sql.Rows) error {
		var s Share
		err := rows.Scan(&s.From, &s.Until, &s.Owner)
		out.Shares = append(out.Shares, s)
		return err
	}, unitID)
	if err != nil {
		return out, err
	}

	err = eachRow(ctx, q, `SELECT DISTINCT kind, bank, account_number, account_holder FROM pockets x WHERE party = 'manajemen' AND account_number IS NOT NULL AND unit_id <> $1
			AND NOT EXISTS (SELECT 1 FROM pockets WHERE unit_id = $1 AND party = 'manajemen' AND kind = x.kind AND bank = x.bank AND account_number = x.account_number) ORDER BY 1, 2, 3, 4`, func(rows *sql.Rows) error {
		var p Pocket
		err := rows.Scan(&p.Kind, &p.Bank, &p.Number, &p.Holder)
		out.Accounts = append(out.Accounts, p)
		return err
	}, unitID)
	return out, err
}

// StartCash menyimpan tanggal mulai, dan saldo awal tiap pocket. Bisa diubah lagi sesudahnya.
func (v *Villas) StartCash(ctx context.Context, user User, unitID int64, startedOn string, openings map[int64]int64, openingDue int64, version int) error {
	errs := fieldErrors{}
	checkDate(errs, "startedOn", &startedOn)
	if openingDue < -maxCost || openingDue > maxCost {
		errs["openingDue"] = "Nominal belum benar."
	}
	for id, amount := range openings {
		if amount < -maxCost || amount > maxCost {
			errs[fmt.Sprintf("opening.%d", id)] = "Nominal belum benar."
		}
	}
	if len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if _, err := lockUnit(ctx, tx, unitID); err != nil {
			return err
		}
		var today string
		if err := tx.QueryRowContext(ctx, `SELECT to_char(now() AT TIME ZONE 'Asia/Jakarta', `+dateSQL+`)`).Scan(&today); err != nil {
			return err
		}
		if startedOn > today {
			return fieldErrors{"startedOn": "Tanggal mulai tidak boleh setelah hari ini."}
		}
		var late bool
		err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM owner_investments WHERE unit_id = $1 AND done_on >= $2::date)`, unitID, startedOn).Scan(&late)
		if err != nil {
			return err
		}
		if late {
			return fieldErrors{"startedOn": "Ada catatan di Modal Pemilik yang bertanggal sama atau sesudahnya. Modal awal harus sebelum tanggal mulai."}
		}
		if version == 0 {
			var res sql.Result
			if res, err = tx.ExecContext(ctx, `INSERT INTO cash_books (unit_id, started_on, updated_by, opening_due) VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`, unitID, startedOn, user.ID, openingDue); err == nil {
				if n, _ := res.RowsAffected(); n == 0 {
					err = errStale
				}
			}
		} else {
			err = updateOne(ctx, tx, `UPDATE cash_books SET started_on = $3, opening_due = $5, version = version + 1, updated_at = now(), updated_by = $4 WHERE unit_id = $1 AND version = $2`, unitID, version, startedOn, user.ID, openingDue)
		}
		if err != nil {
			return err
		}
		for id, amount := range openings {
			if err := updateOne(ctx, tx, `UPDATE pockets SET opening = $3 WHERE unit_id = $1 AND id = $2`, unitID, id, amount); err != nil {
				return err
			}
		}
		return nil
	})
}

// SavePocket menambah dompet (ID 0) atau mengubahnya. Dompet OTA hanya bisa diisi saldo awalnya.
func (v *Villas) SavePocket(ctx context.Context, unitID int64, p Pocket) error {
	errs := fieldErrors{}
	switch {
	case p.Party == "ota":
		if p.ID == 0 {
			errs["form"] = "Dompet OTA dibuat otomatis dari Listing OTA."
		}
	case p.Party != "manajemen":
		errs["form"] = "Dompet hanya untuk uang yang dipegang manajemen."
	default:
		p.clean(errs)
	}
	if p.Opening != nil && (*p.Opening < -maxCost || *p.Opening > maxCost) {
		errs["opening"] = "Nominal belum benar."
	}
	if len(errs) > 0 {
		return errs
	}
	p.Active = p.Active || p.ID == 0
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if _, err := lockUnit(ctx, tx, unitID); err != nil {
			return err
		}
		if err := storePocket(ctx, tx, unitID, &p); err != nil {
			return err
		}
		if p.Active || p.Party == "ota" {
			return nil
		}
		book, err := readCashBook(ctx, tx, unitID)
		if err != nil {
			return err
		}
		x := book.Pockets[slices.IndexFunc(book.Pockets, func(x Pocket) bool { return x.ID == p.ID })]
		if x.Balance != 0 {
			return fieldErrors{"form": "Dompet ini masih ada saldonya. Pindahkan dulu, baru dinonaktifkan."}
		}
		return nil
	})
}

// clean memeriksa dompet manajemen.
func (p *Pocket) clean(errs fieldErrors) {
	cleanText(errs, "name", &p.Name, 60)
	cleanText(errs, "holder", &p.Holder, 120)
	needHolder := true
	switch p.Kind {
	case "bank":
		a := OwnerAccount{Bank: p.Bank, Number: p.Number, Holder: p.Holder}
		for key, message := range a.clean() {
			errs[key] = message
		}
		p.Number = a.Number
	case "ewallet":
		if cleanText(errs, "bank", &p.Bank, 40); p.Bank == "" {
			errs["bank"] = "Pilih e-wallet."
		}
		if cleanPhone(errs, "number", &p.Number); p.Number == "" {
			errs["number"] = "Isi nomor HP yang terdaftar."
		}
	case "kas":
		p.Bank, p.Number, needHolder = "", "", false
		if p.Name == "" {
			errs["name"] = "Nama dompet wajib diisi."
		}
	default:
		errs["kind"] = "Pilih jenis dompet."
		return
	}
	if needHolder && p.Holder == "" {
		errs["holder"] = "Nama pemilik rekening atau akun wajib diisi."
	}
	if p.Name == "" {
		p.Name = p.Bank + " " + p.Number
	}
}

// storePocket menulis dompet yang isiannya sudah diperiksa, dan mengisi p.ID.
func storePocket(ctx context.Context, tx *sql.Tx, unitID int64, p *Pocket) error {
	if p.Party == "ota" {
		return updateOne(ctx, tx, `UPDATE pockets SET opening = $4, version = version + 1 WHERE unit_id = $1 AND id = $2 AND version = $3 AND party = 'ota'`, unitID, p.ID, p.Version, p.Opening)
	}
	var name, number bool
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(bool_or(lower(name) = lower($2)), FALSE), COALESCE(bool_or(party = $4 AND kind = $5 AND bank = $6 AND account_number = $7), FALSE)
		FROM pockets WHERE unit_id = $1 AND id <> $3`, unitID, p.Name, p.ID, p.Party, p.Kind, p.Bank, p.Number).Scan(&name, &number); err != nil {
		return err
	}
	if number {
		return fieldErrors{"number": "Nomor ini sudah jadi dompet di property ini."}
	}
	if name {
		return fieldErrors{"name": "Nama dompet ini sudah ada."}
	}
	if p.ID == 0 {
		return tx.QueryRowContext(ctx, `INSERT INTO pockets (unit_id, party, kind, name, bank, account_number, account_holder, opening, for_share) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
			unitID, p.Party, p.Kind, p.Name, null(p.Bank), null(p.Number), null(p.Holder), p.Opening, p.ForShare).Scan(&p.ID)
	}
	var oldBank, oldNumber string
	err := tx.QueryRowContext(ctx, `SELECT COALESCE(bank, ''), COALESCE(account_number, '') FROM pockets WHERE unit_id = $1 AND id = $2`, unitID, p.ID).Scan(&oldBank, &oldNumber)
	if errors.Is(err, sql.ErrNoRows) {
		return errStale
	}
	if err != nil {
		return err
	}
	if err := updateOne(ctx, tx, `UPDATE pockets SET name = $4, bank = $5, account_number = $6, account_holder = $7, active = $8, opening = $9, for_share = $12, version = version + 1
		WHERE unit_id = $1 AND id = $2 AND version = $3 AND party = $10 AND kind = $11`,
		unitID, p.ID, p.Version, p.Name, null(p.Bank), null(p.Number), null(p.Holder), p.Active, p.Opening, p.Party, p.Kind, p.ForShare); err != nil {
		return err
	}
	if oldNumber == "" {
		return nil
	}
	// Rekening manajemen yang sama di property lain ikut berubah. Nama dan saldonya tetap milik property itu.
	_, err = tx.ExecContext(ctx, `UPDATE pockets SET bank = $5, account_number = $6, account_holder = $7, version = version + 1,
			name = CASE WHEN name = $3 || ' ' || $4 THEN $5 || ' ' || $6 ELSE name END
		WHERE unit_id <> $1 AND party = 'manajemen' AND kind = $2 AND bank = $3 AND account_number = $4 AND (bank, account_number, account_holder) IS DISTINCT FROM ($5, $6, $7)`,
		unitID, p.Kind, oldBank, oldNumber, p.Bank, p.Number, p.Holder)
	return err
}

// DeletePocket menghapus dompet yang belum pernah dipakai.
func (v *Villas) DeletePocket(ctx context.Context, unitID, id int64, version int) error {
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if _, err := lockUnit(ctx, tx, unitID); err != nil {
			return err
		}
		used, err := usedPocket(ctx, tx, id)
		if err != nil {
			return err
		}
		if used {
			return fieldErrors{"form": "Dompet ini sudah punya transaksi, jadi tidak bisa dihapus. Nonaktifkan saja."}
		}
		return updateOne(ctx, tx, `DELETE FROM pockets WHERE unit_id = $1 AND id = $2 AND version = $3 AND party <> 'ota'`, unitID, id, version)
	})
}

func usedPocket(ctx context.Context, tx *sql.Tx, id int64) (used bool, err error) {
	err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pockets p WHERE id = $1 AND (EXISTS (SELECT 1 FROM cash_entries WHERE from_id = p.id OR to_id = p.id) OR EXISTS (SELECT 1 FROM unit_activities WHERE pocket_id = p.id)))`, id).Scan(&used)
	return
}

// clean memeriksa isian sesuai jenisnya, dan mengosongkan yang tidak dipakai jenis itu.
func (e *CashRow) clean() fieldErrors {
	errs := fieldErrors{}
	checkDate(errs, "doneOn", &e.DoneOn)
	e.Description = strings.TrimSpace(e.Description)
	if utf8.RuneCountInString(e.Description) > 500 || strings.ContainsRune(e.Description, 0) {
		errs["description"] = "Isian terlalu panjang atau berisi karakter yang tidak dikenal."
	}
	use := func(from, to, booking, proof bool) {
		if !from {
			e.FromID = nil
		}
		if !to {
			e.ToID = nil
		}
		if !booking {
			e.BookingID = nil
		}
		if !proof {
			e.Proof = nil
		}
	}
	category := func(choices []string) {
		if !slices.Contains(choices, e.Category) {
			errs["category"] = "Pilih kategorinya."
		}
	}
	payer, ownerSide, account, sender := e.Payer, e.OwnerSide, e.AccountID, strings.Join(strings.Fields(e.Sender), " ")
	e.Cut, e.Payer, e.OwnerSide, e.AccountID, e.Sender = 0, "", false, nil, ""
	needFrom, needTo := false, false
	switch e.Kind {
	case "masuk":
		use(false, !ownerSide, false, true)
		needTo, e.Category, e.OwnerSide = !ownerSide, "", ownerSide
		if e.Description == "" {
			errs["description"] = "Keterangan wajib diisi."
		}
	case "keluar":
		use(true, false, false, true)
		category(expenseCategories)
		if e.Payer = payer; !slices.Contains(payers, payer) {
			errs["payer"] = "Pilih penanggung biaya."
		}
		if e.Category == "Lainnya" && e.Description == "" {
			errs["description"] = "Isi keterangannya, supaya jelas dipakai untuk apa."
		}
		if e.OwnerSide = ownerSide && payer != "Pemilik"; e.OwnerSide { // pemilik membayar dari uang villa yang dia pegang
			e.FromID = nil
		}
		needFrom = payer == ownPayer && !e.OwnerSide // yang ditanggung pemilik atau manajemen boleh dibayar langsung oleh mereka
	case "pindah", "cair":
		use(true, true, false, true)
		needFrom, needTo, e.Category = true, true, ""
	case "bagi":
		use(true, e.Category == "Manajemen", false, true) // jatah manajemen bisa pindah ke dompet penampung
		needFrom = true
		category(shareCategories)
		if e.Category == "Pemilik" {
			e.AccountID = account
		}
	case "setor": // pemilik menyetor uang villa yang dia terima
		use(false, true, false, true)
		needTo, e.Category = true, ""
	case "titip":
		use(false, true, false, true)
		needTo = true
		category(incomingDeposits)
		if e.Category == "Investasi Tambahan" {
			if e.Sender = sender; utf8.RuneCountInString(sender) > 120 || strings.ContainsRune(sender, 0) {
				errs["sender"] = "Isian terlalu panjang atau berisi karakter yang tidak dikenal."
			}
		}
	case "titip_kembali":
		use(true, false, false, true)
		needFrom = true
		category(depositCategories)
		if e.Category == "Dana Pemilik" {
			e.AccountID = account
		}
	case "titip_pakai":
		use(false, false, false, true)
		e.Fee = 0
		category(depositCategories)
	case "bayar":
		use(false, !ownerSide, true, true)
		needTo, e.Category, e.OwnerSide = !ownerSide, "", ownerSide
		if e.BookingID == nil {
			errs["bookingId"] = "Pilih booking."
		}
	default:
		errs["form"] = "Jenis transaksi tidak dikenal."
	}
	if needFrom && e.FromID == nil {
		errs["fromId"] = "Pilih dompet asal."
	}
	if needTo && e.ToID == nil {
		errs["toId"] = "Pilih dompet tujuan."
	}
	if e.FromID != nil && e.ToID != nil && *e.FromID == *e.ToID {
		errs["toId"] = "Tujuan harus berbeda dari asalnya."
	}
	if e.FeeAdded = e.FeeAdded && e.Fee > 0 && e.Kind != "cair" && (e.FromID != nil || e.Kind == "keluar"); e.Fee < 0 || e.Fee > maxCost || (e.Kind != "cair" && e.Fee > 0 && e.Fee >= e.Amount) {
		errs["fee"] = "Biaya harus lebih kecil dari nominalnya."
	}
	if e.Kind != "cair" && (e.Amount <= 0 || e.Amount > maxCost) {
		errs["amount"] = "Isi nominalnya."
	}
	return errs
}

// SaveEntry menyimpan satu transaksi. ID 0 berarti baru.
func (v *Villas) SaveEntry(ctx context.Context, user User, unitID int64, e CashRow) error {
	if e.Kind == "penyesuaian" {
		return v.adjust(ctx, user, unitID, e)
	}
	if errs := e.clean(); len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		villaID, err := lockUnit(ctx, tx, unitID)
		if err != nil {
			return err
		}
		book, err := readCashBook(ctx, tx, unitID)
		if err != nil {
			return err
		}
		if book.StartedOn == "" {
			return fieldErrors{"form": "Isi tanggal mulai pencatatan dulu di Profile, bagian Dompet."}
		}
		var old CashRow
		if e.ID != 0 {
			n := slices.IndexFunc(book.Rows, func(r CashRow) bool { return r.Source == "catatan" && r.ID == e.ID })
			if n < 0 || book.Rows[n].Version != e.Version || book.Rows[n].Kind != e.Kind || e.Kind == "cair" || e.Kind == "bayar" {
				return errStale
			}
			old = book.Rows[n]
		}
		for key, id := range map[string]*int64{"fromId": e.FromID, "toId": e.ToID} {
			if id == nil {
				continue
			}
			n := slices.IndexFunc(book.Pockets, func(p Pocket) bool { return p.ID == *id })
			if n < 0 {
				return fieldErrors{key: "Dompet ini tidak ditemukan."}
			}
			p := book.Pockets[n]
			if !p.Active && !equal(id, old.FromID) && !equal(id, old.ToID) {
				return fieldErrors{key: "Dompet ini sudah nonaktif."}
			}
			if e.Kind == "bagi" && key == "toId" && !p.ForShare && !equal(id, old.ToID) {
				return fieldErrors{key: "Pilih dompet penampung bagi hasil."}
			}
			if p.Kind == "ota" && key == "toId" {
				return fieldErrors{key: "Dompet OTA hanya terisi dari booking. Pakai \"Sesuaikan saldo\" kalau angkanya beda."}
			}
			if p.Kind == "ota" && e.Kind == "pindah" {
				return fieldErrors{key: "Pencairan dari OTA harus lewat Pindah kas."}
			}
			if p.Kind != "ota" && e.Kind == "cair" && key == "fromId" {
				return fieldErrors{key: "Yang dicairkan harus dari dompet OTA."}
			}
		}
		if old.OwnerSide && strings.HasPrefix(old.Kind, "titip") || old.OwnerSide && old.Kind == "bagi" {
			return fieldErrors{"form": "Catatan lama dari dompet pemilik tidak bisa diubah. Hapus kalau salah catat."}
		}
		if e.Proof != nil {
			if err := checkFilesOf(ctx, tx, villaID, []int64{*e.Proof}, "image/jpeg", "application/pdf"); err != nil {
				return err
			}
			var taken bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM cash_entries WHERE proof_id = $1 AND id <> $2)`, *e.Proof, e.ID).Scan(&taken); err != nil {
				return err
			}
			if taken {
				return fieldErrors{"proof": "Nota ini sudah dipakai di catatan lain."}
			}
		}

		chosen := []CashBooking{}
		switch e.Kind {
		case "bayar":
			n := slices.IndexFunc(book.Unpaid, func(b CashBooking) bool { return b.ID == *e.BookingID })
			if n < 0 {
				return fieldErrors{"form": "Booking ini sudah lunas, dibatalkan, atau check-in-nya sebelum tanggal mulai pencatatan."}
			}
			if e.Amount > book.Unpaid[n].Amount {
				return fieldErrors{"amount": "Melebihi sisa yang belum dibayar."}
			}
		case "cair":
			from := book.Pockets[slices.IndexFunc(book.Pockets, func(p Pocket) bool { return p.ID == *e.FromID })]
			e.Amount = e.Other
			slices.Sort(e.BookingIDs)
			for _, id := range slices.Compact(e.BookingIDs) {
				n := slices.IndexFunc(book.Pending, func(b CashBooking) bool { return b.ID == id && b.OTA == from.OTA })
				if n < 0 {
					return fieldErrors{"form": "Ada booking yang sudah dicairkan atau berubah. Muat data terbaru, lalu pilih lagi."}
				}
				chosen = append(chosen, book.Pending[n])
				e.Amount += book.Pending[n].Amount
			}
			if e.Other < 0 || e.Amount <= 0 || e.Amount > maxCost {
				return fieldErrors{"other": "Pilih minimal satu booking, atau isi nominal di luar booking."}
			}
			if e.Received <= 0 || e.Received > maxCost {
				return fieldErrors{"received": "Isi nominal yang benar-benar diterima."}
			}
			if e.Received > e.Amount {
				return fieldErrors{"received": "Tidak boleh lebih besar dari nominalnya."}
			}
			e.Cut = e.Amount - e.Fee - e.Received
		}
		if err := checkOwnerMoney(book, e, old); err != nil {
			return err
		}
		if err := checkBalance(book, e, old); err != nil {
			return err
		}

		if e.ID == 0 {
			if err := tx.QueryRowContext(ctx, `INSERT INTO cash_entries (unit_id, done_on, kind, category, description, amount, fee, cut, from_id, to_id, payer, booking_id, proof_id, created_by, updated_by, fee_added, owner_side, account_id, sender)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $14, $15, $16, $17, $18) RETURNING id`, unitID, e.DoneOn, e.Kind, null(e.Category), null(e.Description), e.Amount, e.Fee, e.Cut,
				e.FromID, e.ToID, null(e.Payer), e.BookingID, e.Proof, user.ID, e.FeeAdded, e.OwnerSide, e.AccountID, null(e.Sender)).Scan(&e.ID); err != nil {
				return err
			}
		} else if err := updateOne(ctx, tx, `UPDATE cash_entries SET done_on = $4, category = $5, description = $6, amount = $7, fee = $8, from_id = $9, to_id = $10, payer = $11, proof_id = $12, fee_added = $14, owner_side = $15, account_id = $16, sender = $17,
				version = version + 1, updated_at = now(), updated_by = $13 WHERE unit_id = $1 AND id = $2 AND version = $3`, unitID, e.ID, e.Version, e.DoneOn, null(e.Category), null(e.Description),
			e.Amount, e.Fee, e.FromID, e.ToID, null(e.Payer), e.Proof, user.ID, e.FeeAdded, e.OwnerSide, e.AccountID, null(e.Sender)); err != nil {
			return err
		}
		for _, b := range chosen {
			if _, err := tx.ExecContext(ctx, `INSERT INTO cash_payouts (booking_id, entry_id, amount) VALUES ($1, $2, $3)`, b.ID, e.ID, b.Amount); err != nil {
				return err
			}
		}
		return checkDeposits(ctx, tx, unitID)
	})
}

// checkBalance menolak uang yang keluar atau pindah melebihi saldo pocket asalnya. old: isi transaksi sebelum diubah, kosong kalau baru.
// Tanggal sebelum mulai pencatatan tidak diperiksa, karena tidak mengubah saldo.
func checkBalance(book CashBook, e, old CashRow) error {
	if e.FromID == nil || e.DoneOn < book.StartedOn {
		return nil
	}
	p := book.Pockets[slices.IndexFunc(book.Pockets, func(p Pocket) bool { return p.ID == *e.FromID })]
	left := p.Balance
	if old.Counted {
		if equal(e.FromID, old.FromID) {
			if e.Amount <= old.Amount { // memperbaiki keterangan atau mengecilkan nominal selalu boleh
				return nil
			}
			left += old.Amount
		}
		if equal(e.FromID, old.ToID) {
			left -= old.Amount - old.Fee - old.Cut
		}
	}
	if e.Amount <= left {
		return nil
	}
	return fieldErrors{"amount": "Saldo " + p.Name + " cuma " + rupiah(left) + "."}
}

// ownerMoney adalah sisa dana dari pemilik: yang diterima, dikurangi yang dikembalikan dan dibelanjakan untuknya. Sama dengan held di cashStats.js.
func ownerMoney(book CashBook, except int64) (left int64) {
	ours := map[int64]bool{}
	for _, p := range book.Pockets {
		ours[p.ID] = p.Party == "manajemen"
	}
	for _, r := range book.Rows {
		if r.Source == "catatan" && r.ID == except {
			continue
		}
		if r.Kind == "keluar" {
			if r.Payer == "Pemilik" && r.Counted && r.FromID != nil && ours[*r.FromID] {
				left -= r.Amount
			}
			continue
		}
		if r.Category == "Deposit Tamu" {
			continue
		}
		switch r.Kind {
		case "titip":
			left += r.Amount - r.Fee
		case "titip_kembali", "titip_pakai":
			left -= r.main()
		}
	}
	return left
}

// main adalah nominal tanpa biaya yang ditambahkan.
func (r CashRow) main() int64 {
	if r.FeeAdded {
		return r.Amount - r.Fee
	}
	return r.Amount
}

// checkOwnerMoney memeriksa rekening pemilik yang dituju, dan memastikan dana pemilik yang dikembalikan tidak melebihi sisanya.
func checkOwnerMoney(book CashBook, e, old CashRow) error {
	if e.AccountID != nil && !equal(e.AccountID, old.AccountID) && !slices.ContainsFunc(book.Owners, func(a OwnerTarget) bool { return a.ID == *e.AccountID }) {
		return fieldErrors{"accountId": "Rekening ini tidak ditemukan."}
	}
	if e.Kind == "bagi" && e.Category == "Pemilik" && e.AccountID == nil && len(book.Owners) > 0 {
		return fieldErrors{"accountId": "Pilih rekening pemilik yang menerima."}
	}
	if e.Kind == "bagi" && e.Category == "Manajemen" && e.ToID == nil && e.ID == 0 && slices.ContainsFunc(book.Pockets, func(p Pocket) bool { return p.ForShare && p.Active }) {
		return fieldErrors{"toId": "Pilih dompet penampung bagi hasil."}
	}
	if left := ownerMoney(book, e.ID); e.Kind == "titip_kembali" && e.Category == "Dana Pemilik" && e.main() > left {
		return fieldErrors{"amount": "Sisa dana pemilik cuma " + rupiah(left) + "."}
	}
	return nil
}

// rupiah menulis nominal seperti di layar, misalnya Rp 1.250.000.
func rupiah(n int64) string {
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return sign + "Rp " + s
}

// checkDeposits menolak titipan yang dikembalikan atau dipakai melebihi yang dititipkan.
func checkDeposits(ctx context.Context, tx *sql.Tx, unitID int64) error {
	var category string
	err := tx.QueryRowContext(ctx, `SELECT CASE WHEN category = 'Deposit Tamu' THEN category ELSE 'Dana Pemilik' END FROM cash_entries WHERE unit_id = $1 AND kind IN ('titip', 'titip_kembali', 'titip_pakai')
		GROUP BY 1 HAVING sum(CASE WHEN kind <> 'titip' THEN -(amount - CASE WHEN fee_added THEN fee ELSE 0 END) WHEN category <> 'Deposit Tamu' THEN amount - fee ELSE amount END) < 0 LIMIT 1`, unitID).Scan(&category)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return fieldErrors{"amount": "Titipan " + category + " jadi kurang dari yang dikembalikan atau dipakai.", "form": "Belum tersimpan. Titipan " + category + " jadi kurang dari yang dikembalikan atau dipakai."}
}

// adjust menyamakan saldo pocket dengan saldo sebenarnya hari ini. Selisihnya tercatat dan tidak bisa dihapus.
func (v *Villas) adjust(ctx context.Context, user User, unitID int64, e CashRow) error {
	errs := fieldErrors{}
	cleanText(errs, "description", &e.Description, 500)
	if e.Description == "" {
		errs["description"] = "Alasan wajib diisi."
	}
	if e.Actual == nil || *e.Actual < 0 || *e.Actual > maxCost {
		errs["actual"] = "Isi saldo sebenarnya."
	}
	if e.ToID == nil {
		errs["form"] = "Pilih dompet."
	}
	if e.ID != 0 {
		return errStale
	}
	if len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if _, err := lockUnit(ctx, tx, unitID); err != nil {
			return err
		}
		book, err := readCashBook(ctx, tx, unitID)
		if err != nil {
			return err
		}
		n := slices.IndexFunc(book.Pockets, func(p Pocket) bool { return p.ID == *e.ToID })
		if n < 0 || book.StartedOn == "" {
			return errStale
		}
		diff := *e.Actual - book.Pockets[n].Balance
		from, to := (*int64)(nil), e.ToID
		if diff == 0 {
			return fieldErrors{"actual": "Saldonya sudah sama, jadi tidak perlu disesuaikan."}
		}
		if diff < 0 {
			from, to, diff = e.ToID, nil, -diff
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO cash_entries (unit_id, done_on, kind, description, amount, from_id, to_id, created_by, updated_by) VALUES ($1, $2, 'penyesuaian', $3, $4, $5, $6, $7, $7)`,
			unitID, book.Today, e.Description, diff, from, to, user.ID)
		return err
	})
}

// DeleteEntry menghapus transaksi yang salah catat. Penyesuaian dan pengembalian tamu tetap tersimpan.
func (v *Villas) DeleteEntry(ctx context.Context, unitID, id int64, version int) error {
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if _, err := lockUnit(ctx, tx, unitID); err != nil {
			return err
		}
		var kind string
		var cancelled bool
		err := tx.QueryRowContext(ctx, `SELECT e.kind, COALESCE(b.cancelled_at IS NOT NULL, FALSE) OR EXISTS (SELECT 1 FROM cash_payouts p JOIN bookings x ON x.id = p.booking_id WHERE p.entry_id = e.id AND x.cancelled_at IS NOT NULL)
			FROM cash_entries e LEFT JOIN bookings b ON b.id = e.booking_id WHERE e.unit_id = $1 AND e.id = $2`, unitID, id).Scan(&kind, &cancelled)
		if errors.Is(err, sql.ErrNoRows) {
			return errStale
		}
		if err != nil {
			return err
		}
		if kind == "penyesuaian" || kind == "kembali" {
			return fieldErrors{"form": "Catatan ini tidak bisa dihapus, supaya riwayatnya tetap jelas."}
		}
		if cancelled {
			return fieldErrors{"form": "Booking-nya sudah dibatalkan, jadi catatan uangnya tidak bisa dihapus."}
		}
		if err := updateOne(ctx, tx, `DELETE FROM cash_entries WHERE unit_id = $1 AND id = $2 AND version = $3`, unitID, id, version); err != nil {
			return err
		}
		return checkDeposits(ctx, tx, unitID)
	})
}

// keepCash menolak perubahan booking yang membuat uang yang sudah tercatat jadi tidak cocok.
func keepCash(ctx context.Context, tx *sql.Tx, b *Booking, old Booking) error {
	if b.ID == 0 || b.Kind != "tamu" {
		return nil
	}
	var out bool
	var paid int64
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM cash_payouts WHERE booking_id = $1), COALESCE((SELECT sum(amount) FROM cash_entries WHERE booking_id = $1 AND kind = 'bayar'), 0)`, b.ID).Scan(&out, &paid); err != nil {
		return err
	}
	if out && (!equal(old.Total, b.Total) || !equal(old.Commission, b.Commission) || old.StartOn != b.StartOn || old.Source != b.Source || old.PayOwner != b.PayOwner) {
		return fieldErrors{"form": "Uang booking ini sudah dicairkan. Hapus pencairannya dulu di Pencatatan Arus Kas sebelum mengubah asal, tujuan cair, check-in, total, atau komisi."}
	}
	if paid > 0 && b.Source != "Langsung" {
		return fieldErrors{"source": "Booking ini sudah punya pembayaran langsung. Hapus pembayarannya dulu di Pencatatan Arus Kas."}
	}
	if paid > 0 && *b.Total < paid {
		return fieldErrors{"total": "Kurang dari yang sudah dibayar tamu."}
	}
	return nil
}

// Cancel adalah isian saat booking dibatalkan.
type Cancel struct {
	Version   int    `json:"version"`
	Reason    string `json:"cancelReason"`
	Kept      *int64 `json:"kept"`      // yang tetap diterima, kosong berarti kembali penuh
	PocketID  *int64 `json:"pocketId"`  // pengembaliannya dibayar dari
	OwnerSide bool   `json:"ownerSide"` // atau dibayar pemilik dari uang villa yang dia pegang
}

// refund mencatat uang tamu yang dikembalikan. Uang OTA yang belum masuk tidak perlu dicatat keluar, cukup kept yang disimpan di booking.
func refund(ctx context.Context, tx *sql.Tx, user User, unitID, id int64, c *Cancel) error {
	var kind, source, start, today, started string
	var total, paid int64
	var commission *int64
	var out, payOwner bool
	err := tx.QueryRowContext(ctx, `SELECT b.kind, COALESCE(b.source, 'Langsung'), to_char(b.start_on, `+dateSQL+`), COALESCE(b.total, 0), b.commission, to_char(now() AT TIME ZONE 'Asia/Jakarta', `+dateSQL+`),
			COALESCE((SELECT to_char(started_on, `+dateSQL+`) FROM cash_books WHERE unit_id = b.unit_id), ''),
			COALESCE((SELECT sum(amount) FROM cash_entries WHERE booking_id = b.id AND kind = 'bayar'), 0), EXISTS (SELECT 1 FROM cash_payouts WHERE booking_id = b.id), b.pay_owner
		FROM bookings b WHERE b.unit_id = $1 AND b.id = $2 AND b.cancelled_at IS NULL`, unitID, id).Scan(&kind, &source, &start, &total, &commission, &today, &started, &paid, &out, &payOwner)
	if errors.Is(err, sql.ErrNoRows) {
		return errStale
	}
	if err != nil {
		return err
	}
	if kind != "tamu" {
		c.Kept, c.Reason = nil, ""
		return nil
	}
	errs := fieldErrors{}
	if cleanText(errs, "cancelReason", &c.Reason, 300); c.Reason == "" {
		errs["cancelReason"] = "Alasan wajib diisi."
	}
	base, arrived := netOf(total, commission), out || start <= today
	if source == "Langsung" {
		base, arrived = paid, paid > 0
	}
	kept := int64(0)
	if c.Kept != nil {
		kept = *c.Kept
	}
	if kept < 0 || kept > base {
		errs["kept"] = "Tidak boleh lebih dari uang yang diterima."
	}
	back := base - kept
	need := arrived && back > 0 && started != "" && !payOwner // yang cair ke pemilik cukup kept, karena pengembaliannya diurus OTA dan pemilik
	if c.OwnerSide = c.OwnerSide && source == "Langsung"; c.OwnerSide {
		c.PocketID = nil
	}
	if need && c.PocketID == nil && !c.OwnerSide && (start >= started || source == "Langsung") {
		errs["pocketId"] = "Pilih dompet yang dipakai mengembalikan uangnya."
	}
	if len(errs) > 0 {
		return errs
	}
	c.Kept = &kept
	if !need || c.PocketID == nil && !c.OwnerSide {
		return nil
	}
	known := c.OwnerSide
	if err := tx.QueryRowContext(ctx, `SELECT $3 OR EXISTS (SELECT 1 FROM pockets WHERE unit_id = $1 AND id = $2)`, unitID, c.PocketID, known).Scan(&known); err != nil {
		return err
	}
	if !known {
		return fieldErrors{"pocketId": "Dompet ini tidak ditemukan."}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO cash_entries (unit_id, done_on, kind, description, amount, from_id, booking_id, created_by, updated_by, owner_side) VALUES ($1, $2, 'kembali', $3, $4, $5, $6, $7, $7, $8)`,
		unitID, today, c.Reason, back, c.PocketID, id, user.ID, c.OwnerSide)
	return err
}

func (s *server) writeCash(w http.ResponseWriter, r *http.Request, unitID int64, err error) {
	var book CashBook
	if err == nil {
		book, err = s.villas().CashBook(r.Context(), unitID)
	}
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cash": trimCash(viewer(r), book)})
}

func (s *server) getCash(w http.ResponseWriter, r *http.Request, _ User) {
	if id, ok := pathID(w, r); ok {
		s.writeCash(w, r, id, nil)
	}
}

func (s *server) startCash(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		StartedOn  string          `json:"startedOn"`
		Openings   map[int64]int64 `json:"openings"`
		OpeningDue int64           `json:"openingDue"`
		Version    int             `json:"version"`
	}
	if readJSON(w, r, &in) {
		s.writeUnit(w, r, user, id, 0, s.villas().StartCash(r.Context(), user, id, in.StartedOn, in.Openings, in.OpeningDue, in.Version))
	}
}

// savePocket dipakai untuk dompet baru (POST), mengubah (PUT), dan menghapus (DELETE).
func (s *server) savePocket(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in Pocket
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
		err = s.villas().DeletePocket(r.Context(), id, in.ID, in.Version)
	} else {
		err = s.villas().SavePocket(r.Context(), id, in)
	}
	s.writeUnit(w, r, user, id, 0, err)
}

// saveEntry dipakai untuk transaksi baru (POST), mengubah (PUT), dan menghapus (DELETE).
func (s *server) saveEntry(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in CashRow
	if !readJSON(w, r, &in) {
		return
	}
	in.ID = 0
	if r.Method != http.MethodPost {
		if in.ID, ok = pathNumber(w, r, "item"); !ok {
			return
		}
	}
	if r.Method == http.MethodDelete {
		s.writeCash(w, r, id, s.villas().DeleteEntry(r.Context(), id, in.ID, in.Version))
		return
	}
	s.writeCash(w, r, id, s.villas().SaveEntry(r.Context(), user, id, in))
}
