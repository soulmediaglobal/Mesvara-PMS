package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// Harga per OTA di tab Pengaturan Harga Sewa. Semua harga sebelum potongan komisi. Selisih dari base price dan uang bersihnya dihitung di web/src/shared.js.

const maxCommission = 9999 // seperseratus persen

// ListingPrice adalah komisi dan harga satu listing.
type ListingPrice struct {
	Commission *int64 `json:"commission"` // seperseratus persen, 1750 berarti 17,5%. Kosong berarti belum diisi
	SetWeekday *int64 `json:"setWeekday"` // kosong berarti belum diisi
	SetWeekend *int64 `json:"setWeekend"`
}

type ListingPriceInput struct {
	ListingPrice
	ID      int64 `json:"id"`
	Version int   `json:"version"`
}

// PriceLog adalah satu perubahan harga atau komisi. OTA kosong berarti base price.
type PriceLog struct {
	OTA      string    `json:"ota"`
	Sold     string    `json:"sold"`
	Field    string    `json:"field"`
	Previous *int64    `json:"previous"`
	Value    *int64    `json:"value"`
	At       time.Time `json:"at"`
	By       string    `json:"by"`
}

type priceChange struct {
	field    string
	old, new *int64
}

func (p ListingPrice) changes(next ListingPrice) []priceChange {
	return []priceChange{{"commission", p.Commission, next.Commission}, {"setWeekday", p.SetWeekday, next.SetWeekday}, {"setWeekend", p.SetWeekend, next.SetWeekend}}
}

func (p UnitPrice) changes(next UnitPrice) []priceChange {
	return []priceChange{{"weekday", p.Weekday, next.Weekday}, {"weekend", p.Weekend, next.Weekend}, {"weekly", p.Weekly, next.Weekly},
		{"monthly", p.Monthly, next.Monthly}, {"yearly", p.Yearly, next.Yearly}}
}

// logPrices mencatat yang benar-benar berubah.
func logPrices(ctx context.Context, tx *sql.Tx, user User, unitID int64, ota string, roomID *int64, changes []priceChange) error {
	for _, c := range changes {
		if equal(c.old, c.new) {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO unit_price_log (unit_id, ota, sold, field, previous, value, by)
			VALUES ($1, $2, COALESCE((SELECT name FROM unit_rooms WHERE id = $3), 'Utuh'), $4, $5, $6, $7)`,
			unitID, null(ota), roomID, c.field, c.old, c.new, user.ID); err != nil {
			return err
		}
	}
	return nil
}

// lockedListing membaca listing yang akan diubah. Property-nya harus sudah dikunci.
func lockedListing(ctx context.Context, tx *sql.Tx, unitID, id int64, version int) (Listing, error) {
	var l Listing
	err := tx.QueryRowContext(ctx, `SELECT id, ota, room_id, commission, set_weekday, set_weekend FROM unit_listings WHERE unit_id = $1 AND id = $2 AND version = $3`, unitID, id, version).
		Scan(&l.ID, &l.OTA, &l.RoomID, &l.Commission, &l.SetWeekday, &l.SetWeekend)
	if errors.Is(err, sql.ErrNoRows) {
		err = errStale
	}
	return l, err
}

// SaveListingPrices menyimpan komisi dan harga beberapa listing sekaligus. Yang tidak berubah dilewati.
func (v *Villas) SaveListingPrices(ctx context.Context, user User, unitID int64, list []ListingPriceInput) error {
	errs := fieldErrors{}
	if len(list) > maxListings {
		errs["form"] = "Isian terlalu banyak."
	}
	for n, in := range list {
		if in.Commission != nil && (*in.Commission < 0 || *in.Commission > maxCommission) {
			errs[fmt.Sprintf("listings.%d.commission", n)] = "Isi 0 sampai 99,99."
		}
		for key, value := range map[string]*int64{"setWeekday": in.SetWeekday, "setWeekend": in.SetWeekend} {
			if value != nil && (*value <= 0 || *value > maxCost) {
				errs[fmt.Sprintf("listings.%d.%s", n, key)] = "Harga belum benar."
			}
		}
	}
	if len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if _, err := lockUnit(ctx, tx, unitID); err != nil {
			return err
		}
		for _, in := range list {
			old, err := lockedListing(ctx, tx, unitID, in.ID, in.Version)
			if err != nil {
				return err
			}
			if equal(old.Commission, in.Commission) && equal(old.SetWeekday, in.SetWeekday) && equal(old.SetWeekend, in.SetWeekend) {
				continue
			}
			if err := updateOne(ctx, tx, `UPDATE unit_listings SET commission = $4, set_weekday = $5, set_weekend = $6, version = version + 1, updated_at = now(), updated_by = $7
				WHERE unit_id = $1 AND id = $2 AND version = $3`, unitID, in.ID, in.Version, in.Commission, in.SetWeekday, in.SetWeekend, user.ID); err != nil {
				return err
			}
			if err := logPrices(ctx, tx, user, unitID, old.OTA, old.RoomID, old.changes(in.ListingPrice)); err != nil {
				return err
			}
		}
		return nil
	})
}

// getPriceLog mengisi riwayat harga property ini, dan komisi terakhir tiap OTA dari semua property.
func (v *Villas) getPriceLog(ctx context.Context, out *UnitDetail) error {
	out.PriceLog, out.LastCommission = []PriceLog{}, map[string]int64{}
	err := v.each(ctx, `SELECT COALESCE(l.ota, ''), l.sold, l.field, l.previous, l.value, l.at, u.username
		FROM unit_price_log l JOIN users u ON u.id = l.by WHERE l.unit_id = $1 ORDER BY l.id DESC LIMIT 50`, out.ID, func(rows *sql.Rows) error {
		var l PriceLog
		err := rows.Scan(&l.OTA, &l.Sold, &l.Field, &l.Previous, &l.Value, &l.At, &l.By)
		out.PriceLog = append(out.PriceLog, l)
		return err
	})
	if err != nil {
		return err
	}
	// "Lainnya" bisa berarti OTA yang berbeda-beda, jadi komisinya tidak ditawarkan.
	rows, err := v.db.QueryContext(ctx, `SELECT DISTINCT ON (ota) ota, value FROM unit_price_log
		WHERE field = 'commission' AND value IS NOT NULL AND ota <> 'Lainnya' ORDER BY ota, id DESC`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var ota string
		var value int64
		if err := rows.Scan(&ota, &value); err != nil {
			return err
		}
		out.LastCommission[ota] = value
	}
	return rows.Err()
}

func (s *server) saveListingPrices(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Listings []ListingPriceInput `json:"listings"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	s.writeUnit(w, r, user, id, 0, s.villas().SaveListingPrices(r.Context(), user, id, in.Listings))
}
