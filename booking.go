package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	bookingSources = []string{"Langsung", "Vilacation", "Airbnb", "Booking.com", "Agoda", "Traveloka", "Tiket.com", "Trip.com", "Lainnya"}
	blockReasons   = []string{"Maintenance", "Dipakai pemilik", "Lainnya"}
)

const (
	maxNights = 3660
	maxRange  = 1200 // hari yang boleh diminta sekaligus, sedikit di atas 3 tahun
)

// Booking adalah satu tamu atau satu blokir tanggal.
type Booking struct {
	ID         int64  `json:"id"`
	Version    int    `json:"version"`
	Kind       string `json:"kind"`   // tamu atau blokir
	RoomID     *int64 `json:"roomId"` // kosong berarti utuh
	StartOn    string `json:"startOn"`
	EndOn      string `json:"endOn"` // check-out. Untuk blokir, sehari setelah hari terakhir
	GuestName  string `json:"guestName"`
	GuestPhone string `json:"guestPhone"`
	Guests     *int64 `json:"guests"`
	Source     string `json:"source"`
	Rate       string `json:"rate"`  // jenis sewa. Booking lama bisa berisi special
	Total      *int64 `json:"total"` // harga sebelum komisi, boleh berbeda dari konfigurasi
	Reason     string `json:"reason"`
	Notes      string `json:"notes"`
	Cancelled  bool   `json:"cancelled"`

	ListingID   *int64 `json:"listingId"` // kosong berarti langsung
	OTACode     string `json:"otaCode"`
	Commission  *int64 `json:"commission"`  // seperseratus persen, dikunci di booking ini
	ConfigTotal *int64 `json:"configTotal"` // dihitung server, isian dari luar diabaikan
	PayOwner    bool   `json:"payOwner"`    // OTA mencairkan ke rekening pemilik, dikunci di booking ini

	CancelReason string `json:"cancelReason"` // tiga ini hanya dibaca
	Kept         *int64 `json:"kept"`         // yang tetap diterima setelah dibatalkan
	Paid         int64  `json:"paid"`         // pembayaran tamu langsung yang sudah tercatat
	PaidOut      bool   `json:"paidOut"`      // uang OTA-nya sudah dicairkan
}

// Quote adalah satu harga konfigurasi yang cocok dengan lama menginapnya. Total kosong berarti harganya belum diisi.
type Quote struct {
	Rate  string `json:"rate"`
	Total *int64 `json:"total"`
}

func (b *Booking) clean() fieldErrors {
	errs := fieldErrors{}
	checkDate(errs, "startOn", &b.StartOn)
	checkDate(errs, "endOn", &b.EndOn)
	if len(errs) == 0 {
		if n := nights(b.StartOn, b.EndOn); n < 1 {
			errs["endOn"] = "Harus setelah tanggal mulai."
		} else if n > maxNights {
			errs["endOn"] = "Terlalu lama, maksimal 10 tahun."
		}
	}
	b.Notes = strings.TrimSpace(b.Notes)
	if utf8.RuneCountInString(b.Notes) > 2000 || strings.ContainsRune(b.Notes, 0) {
		errs["notes"] = "Isian terlalu panjang atau berisi karakter yang tidak dikenal."
	}
	switch b.Kind {
	case "blokir":
		b.GuestName, b.GuestPhone, b.Guests, b.Source, b.Rate, b.Total = "", "", nil, "", "", nil
		b.ListingID, b.OTACode, b.Commission, b.PayOwner = nil, "", nil, false
		if !slices.Contains(blockReasons, b.Reason) {
			errs["reason"] = "Pilih alasan."
		}
	case "tamu":
		b.Reason = ""
		cleanText(errs, "guestName", &b.GuestName, 120)
		if b.GuestName == "" {
			errs["guestName"] = "Nama tamu wajib diisi."
		}
		cleanPhone(errs, "guestPhone", &b.GuestPhone)
		if b.Guests != nil && (*b.Guests < 1 || *b.Guests > 1000) {
			errs["guests"] = "Jumlah tamu belum benar."
		}
		if b.Source != "" && !slices.Contains(bookingSources, b.Source) {
			errs["source"] = "Pilih salah satu sumber."
		}
		if b.Source == "" {
			b.Source = "Langsung"
		}
		cleanText(errs, "otaCode", &b.OTACode, 60)
		if b.Commission != nil && (*b.Commission < 0 || *b.Commission > maxCommission) {
			errs["commission"] = "Isi 0 sampai 99,99."
		}
		if !slices.Contains([]string{"harian", "mingguan", "bulanan", "tahunan"}, b.Rate) {
			errs["rate"] = "Pilih jenis sewa."
		}
		if b.Total == nil || *b.Total <= 0 || *b.Total > maxCost {
			errs["total"] = "Isi total harganya."
		}
	default:
		errs["form"] = "Jenis booking tidak dikenal."
	}
	return errs
}

func nights(start, end string) int {
	a, _ := time.Parse(time.DateOnly, start)
	b, _ := time.Parse(time.DateOnly, end)
	return int(b.Sub(a).Hours() / 24)
}

// addMonths maju n bulan. Kalau tanggalnya tidak ada, dipakai hari terakhir bulan itu, misalnya 31 Januari jadi 28 Februari.
func addMonths(day time.Time, n int) time.Time {
	first := time.Date(day.Year(), day.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	return first.AddDate(0, 0, min(day.Day(), first.AddDate(0, 1, -1).Day())-1)
}

// quotes menghitung harga konfigurasi. Harian selalu ada, sisanya hanya kalau lamanya pas.
func quotes(p UnitPrice, start, end string) []Quote {
	from, _ := time.Parse(time.DateOnly, start)
	to, _ := time.Parse(time.DateOnly, end)
	days, weekends := nights(start, end), 0
	for d := from; d.Before(to); d = d.AddDate(0, 0, 1) {
		if d.Weekday() == time.Friday || d.Weekday() == time.Saturday { // menginap Jumat malam dan Sabtu malam
			weekends++
		}
	}
	times := func(price *int64, n int) *int64 {
		if price == nil {
			return nil
		}
		total := *price * int64(n)
		return &total
	}
	daily := Quote{Rate: "harian"}
	weekday, weekend := times(p.Weekday, days-weekends), times(p.Weekend, weekends)
	if (weekday != nil || days == weekends) && (weekend != nil || weekends == 0) {
		var total int64
		if weekday != nil {
			total += *weekday
		}
		if weekend != nil {
			total += *weekend
		}
		daily.Total = &total
	}
	out := []Quote{daily}
	if days%7 == 0 {
		out = append(out, Quote{"mingguan", times(p.Weekly, days/7)})
	}
	months := (to.Year()-from.Year())*12 + int(to.Month()-from.Month())
	if months > 0 && addMonths(from, months).Equal(to) {
		out = append(out, Quote{"bulanan", times(p.Monthly, months)})
		if months%12 == 0 {
			out = append(out, Quote{"tahunan", times(p.Yearly, months/12)})
		}
	}
	return out
}

// getPrice mengambil base price, atau harga listing kalau booking-nya dari OTA. Listing hanya punya harga weekday dan weekend.
func getPrice(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, unitID int64, roomID, listingID *int64) (UnitPrice, error) {
	var p UnitPrice
	if listingID != nil {
		err := q.QueryRowContext(ctx, `SELECT set_weekday, set_weekend FROM unit_listings WHERE unit_id = $1 AND id = $2`, unitID, *listingID).Scan(&p.Weekday, &p.Weekend)
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
		return p, err
	}
	err := q.QueryRowContext(ctx, `SELECT weekday, weekend, weekly, monthly, yearly FROM unit_prices WHERE unit_id = $1 AND room_id IS NOT DISTINCT FROM $2`, unitID, roomID).
		Scan(&p.Weekday, &p.Weekend, &p.Weekly, &p.Monthly, &p.Yearly)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return p, err
}

const bookingColumns = `b.id, b.version, b.kind, b.room_id, to_char(b.start_on, ` + dateSQL + `), to_char(b.end_on, ` + dateSQL + `), COALESCE(b.guest_name, ''),
	COALESCE(b.guest_phone, ''), b.guests, COALESCE(b.source, ''), COALESCE(b.rate, ''), b.total, COALESCE(b.reason, ''), COALESCE(b.notes, ''), b.cancelled_at IS NOT NULL,
	b.listing_id, COALESCE(b.ota_code, ''), b.commission, b.config_total, COALESCE(b.cancel_reason, ''), b.kept,
	COALESCE((SELECT sum(amount) FROM cash_entries WHERE booking_id = b.id AND kind = 'bayar'), 0), EXISTS (SELECT 1 FROM cash_payouts WHERE booking_id = b.id), b.pay_owner`

func (b *Booking) scan(row interface{ Scan(...any) error }) error {
	return row.Scan(&b.ID, &b.Version, &b.Kind, &b.RoomID, &b.StartOn, &b.EndOn, &b.GuestName, &b.GuestPhone, &b.Guests, &b.Source, &b.Rate, &b.Total,
		&b.Reason, &b.Notes, &b.Cancelled, &b.ListingID, &b.OTACode, &b.Commission, &b.ConfigTotal, &b.CancelReason, &b.Kept, &b.Paid, &b.PaidOut, &b.PayOwner)
}

// Bookings mengembalikan yang menyentuh from sampai sebelum to, termasuk yang dibatalkan.
func (v *Villas) Bookings(ctx context.Context, unitID int64, from, to string) ([]Booking, error) {
	rows, err := v.db.QueryContext(ctx, `SELECT `+bookingColumns+` FROM bookings b
		WHERE b.unit_id = $1 AND b.start_on < $3::date AND b.end_on > $2::date ORDER BY b.start_on, b.id`, unitID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Booking{}
	for rows.Next() {
		var b Booking
		if err := b.scan(rows); err != nil {
			return nil, err
		}
		list = append(list, b)
	}
	return list, rows.Err()
}

// SaveBooking menyimpan booking atau blokir. ID 0 berarti baru.
// Semua penyimpanan mengunci property-nya dulu, jadi dua booking bersamaan diperiksa bergantian.
func (v *Villas) SaveBooking(ctx context.Context, user User, unitID int64, b Booking) (int64, error) {
	if errs := b.clean(); len(errs) > 0 {
		return 0, errs
	}
	id := b.ID
	err := inTx(ctx, v.db, func(tx *sql.Tx) error {
		if _, err := lockUnit(ctx, tx, unitID); err != nil {
			return err
		}
		var old Booking
		if b.ID != 0 {
			err := old.scan(tx.QueryRowContext(ctx, `SELECT `+bookingColumns+` FROM bookings b WHERE b.unit_id = $1 AND b.id = $2`, unitID, b.ID))
			if errors.Is(err, sql.ErrNoRows) {
				return errStale
			}
			if err != nil {
				return err
			}
			if old.Version != b.Version || old.Cancelled || old.Kind != b.Kind {
				return errStale
			}
		}
		if b.Kind == "tamu" {
			if err := setOrigin(ctx, tx, unitID, &b, old); err != nil {
				return err
			}
			if err := keepCash(ctx, tx, &b, old); err != nil {
				return err
			}
		}
		sameRoom := b.ID != 0 && equal(old.RoomID, b.RoomID)
		if b.RoomID != nil && !sameRoom {
			if err := checkBedroom(ctx, tx, unitID, *b.RoomID); err != nil {
				return err
			}
		}
		if b.Kind == "tamu" && !sameRoom {
			var mode sql.NullString
			if err := tx.QueryRowContext(ctx, `SELECT rent_mode FROM unit_configs WHERE unit_id = $1`, unitID).Scan(&mode); err != nil {
				return err
			}
			if !mode.Valid || (b.RoomID == nil && mode.String == "kamar") || (b.RoomID != nil && mode.String == "utuh") {
				return fieldErrors{"roomId": "Tidak sesuai dengan cara sewa property ini."}
			}
		}

		clash, err := findClash(ctx, tx, unitID, b.ID, b.RoomID, b.StartOn, b.EndOn)
		if err != nil {
			return err
		}
		if clash != "" {
			return fieldErrors{"form": clash}
		}

		if b.Kind == "tamu" {
			if sameRoom && equal(old.ListingID, b.ListingID) && old.Rate == b.Rate && old.StartOn == b.StartOn && old.EndOn == b.EndOn {
				b.ConfigTotal = old.ConfigTotal // konfigurasi yang berubah belakangan tidak mengubah booking lama
			} else {
				price, err := getPrice(ctx, tx, unitID, b.RoomID, b.ListingID)
				if err != nil {
					return err
				}
				b.ConfigTotal = nil
				for _, q := range quotes(price, b.StartOn, b.EndOn) {
					if q.Rate == b.Rate {
						b.ConfigTotal = q.Total
					}
				}
			}
		}
		if b.ID == 0 {
			return tx.QueryRowContext(ctx, `INSERT INTO bookings (unit_id, room_id, kind, start_on, end_on, guest_name, guest_phone, guests, source, rate, total, reason, notes, created_by, updated_by,
				listing_id, ota_code, commission, config_total, pay_owner)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $14, $15, $16, $17, $18, $19) RETURNING id`, unitID, b.RoomID, b.Kind, b.StartOn, b.EndOn, null(b.GuestName),
				null(b.GuestPhone), b.Guests, null(b.Source), null(b.Rate), b.Total, null(b.Reason), null(b.Notes), user.ID,
				b.ListingID, null(b.OTACode), b.Commission, b.ConfigTotal, b.PayOwner).Scan(&id)
		}
		return updateOne(ctx, tx, `UPDATE bookings SET room_id = $4, start_on = $5, end_on = $6, guest_name = $7, guest_phone = $8, guests = $9, source = $10, rate = $11,
			total = $12, reason = $13, notes = $14, listing_id = $16, ota_code = $17, commission = $18, config_total = $19, pay_owner = $20, version = version + 1, updated_at = now(), updated_by = $15 WHERE unit_id = $1 AND id = $2 AND version = $3`,
			unitID, b.ID, b.Version, b.RoomID, b.StartOn, b.EndOn, null(b.GuestName), null(b.GuestPhone), b.Guests, null(b.Source), null(b.Rate), b.Total, null(b.Reason), null(b.Notes), user.ID,
			b.ListingID, null(b.OTACode), b.Commission, b.ConfigTotal, b.PayOwner)
	})
	return id, err
}

// setOrigin mencocokkan sumber, yang disewa, dan komisi dengan listing-nya. old kosong untuk booking baru.
func setOrigin(ctx context.Context, tx *sql.Tx, unitID int64, b *Booking, old Booking) error {
	if b.ListingID == nil {
		// Booking lama dari OTA yang belum terhubung ke listing boleh tetap memakai sumbernya.
		if b.Source != "Langsung" && (b.ID == 0 || old.ListingID != nil || old.Source != b.Source) {
			return fieldErrors{"source": "Pilih listing-nya, supaya harga dan komisinya cocok."}
		}
		if b.Source == "Langsung" {
			b.Commission, b.OTACode, b.PayOwner = nil, "", false
		}
		return nil
	}
	if equal(old.ListingID, b.ListingID) { // listing boleh sudah nonaktif, isinya mengikuti saat booking dicatat
		b.Source, b.RoomID = old.Source, old.RoomID
		return nil
	}
	err := tx.QueryRowContext(ctx, `SELECT ota, room_id FROM unit_listings WHERE unit_id = $1 AND id = $2 AND active`, unitID, *b.ListingID).Scan(&b.Source, &b.RoomID)
	if errors.Is(err, sql.ErrNoRows) {
		return fieldErrors{"source": "Listing ini sudah tidak aktif. Pilih yang lain."}
	}
	return err
}

// findClash menyebut booking atau blokir yang menabrak, kosong kalau tidak ada. Utuh menabrak semua kamar.
func findClash(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, unitID, id int64, roomID *int64, from, to string) (string, error) {
	var kind, name, reason, room, start, end string
	err := q.QueryRowContext(ctx, `SELECT b.kind, COALESCE(b.guest_name, ''), COALESCE(b.reason, ''), COALESCE(r.name, 'Utuh'), to_char(b.start_on, 'DD/MM/YYYY'), to_char(b.end_on, 'DD/MM/YYYY')
		FROM bookings b LEFT JOIN unit_rooms r ON r.id = b.room_id
		WHERE b.unit_id = $1 AND b.id <> $2 AND b.cancelled_at IS NULL AND b.start_on < $4::date AND b.end_on > $3::date
			AND (b.room_id IS NULL OR $5::bigint IS NULL OR b.room_id = $5) ORDER BY b.start_on LIMIT 1`, unitID, id, from, to, roomID).
		Scan(&kind, &name, &reason, &room, &start, &end)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	what := "booking " + name
	if kind == "blokir" {
		what = "blokir " + reason
	}
	return "Bentrok dengan " + what + " di " + room + ", " + start + " sampai " + end + ".", nil
}

func equal(a, b *int64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

// CancelBooking membatalkan booking atau membuka blokir. Barisnya tetap ada, dan uang yang dikembalikan ikut tercatat.
func (v *Villas) CancelBooking(ctx context.Context, user User, unitID, id int64, c Cancel) error {
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if _, err := lockUnit(ctx, tx, unitID); err != nil {
			return err
		}
		if err := refund(ctx, tx, user, unitID, id, &c); err != nil {
			return err
		}
		return updateOne(ctx, tx, `UPDATE bookings SET cancelled_at = now(), cancelled_by = $4, cancel_reason = $5, kept = $6, version = version + 1, updated_at = now(), updated_by = $4
			WHERE unit_id = $1 AND id = $2 AND version = $3 AND cancelled_at IS NULL`, unitID, id, c.Version, user.ID, null(c.Reason), c.Kept)
	})
}

func (s *server) listBookings(w http.ResponseWriter, r *http.Request, _ User) {
	if id, ok := pathID(w, r); ok {
		s.writeBookings(w, r, id, 0, nil)
	}
}

// saveBooking dipakai untuk booking baru (POST), mengubah (PUT), dan membatalkan (DELETE).
func (s *server) saveBooking(w http.ResponseWriter, r *http.Request, user User) {
	unitID, ok := pathID(w, r)
	if !ok {
		return
	}
	if r.Method == http.MethodDelete {
		id, ok := pathNumber(w, r, "item")
		var in Cancel
		if ok && readJSON(w, r, &in) {
			s.writeBookings(w, r, unitID, id, s.villas().CancelBooking(r.Context(), user, unitID, id, in))
		}
		return
	}
	var in Booking
	if !readJSON(w, r, &in) {
		return
	}
	in.ID = 0
	if r.Method != http.MethodPost {
		if in.ID, ok = pathNumber(w, r, "item"); !ok {
			return
		}
	}
	id, err := s.villas().SaveBooking(r.Context(), user, unitID, in)
	s.writeBookings(w, r, unitID, id, err)
}

// writeBookings menjawab dengan booking dari ?dari= sampai sebelum ?sampai=, dan nomor booking yang baru disimpan.
func (s *server) writeBookings(w http.ResponseWriter, r *http.Request, unitID, saved int64, err error) {
	from, to, errs := r.URL.Query().Get("dari"), r.URL.Query().Get("sampai"), fieldErrors{}
	checkDate(errs, "dari", &from)
	checkDate(errs, "sampai", &to)
	if len(errs) == 0 && (nights(from, to) < 1 || nights(from, to) > maxRange) {
		errs["sampai"] = "Rentang tanggal belum benar."
	}
	if err == nil && len(errs) > 0 {
		err = errs
	}
	var list []Booking
	if err == nil {
		list, err = s.villas().Bookings(r.Context(), unitID, from, to)
	}
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"bookings": list, "saved": saved, "sources": bookingSources, "reasons": blockReasons})
}

// quoteBooking menghitung harga konfigurasi dan memeriksa bentrok sebelum booking disimpan.
func (s *server) quoteBooking(w http.ResponseWriter, r *http.Request, _ User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		ID        int64  `json:"id"`
		RoomID    *int64 `json:"roomId"`
		ListingID *int64 `json:"listingId"`
		StartOn   string `json:"startOn"`
		EndOn     string `json:"endOn"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	errs := fieldErrors{}
	checkDate(errs, "startOn", &in.StartOn)
	checkDate(errs, "endOn", &in.EndOn)
	if len(errs) > 0 || nights(in.StartOn, in.EndOn) < 1 || nights(in.StartOn, in.EndOn) > maxNights {
		writeJSON(w, http.StatusOK, map[string]any{"quotes": []Quote{}, "clash": ""})
		return
	}
	price, err := getPrice(r.Context(), s.auth.db, id, in.RoomID, in.ListingID)
	var clash string
	if err == nil {
		clash, err = findClash(r.Context(), s.auth.db, id, in.ID, in.RoomID, in.StartOn, in.EndOn)
	}
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"quotes": quotes(price, in.StartOn, in.EndOn), "clash": clash})
}
