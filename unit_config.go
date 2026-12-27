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

const bedroom = "Kamar Tidur" // satu-satunya jenis ruangan yang bisa disewakan per kamar

var rentModes = []string{"utuh", "kamar", "dua"}

// UnitInfo adalah info menginap di tab Profile.
type UnitInfo struct {
	Capacity         *int64 `json:"capacity"`
	CheckIn          string `json:"checkIn"` // WIB, misalnya "14:00"
	CheckOut         string `json:"checkOut"`
	Deposit          *int64 `json:"deposit"` // rupiah
	Rules            string `json:"rules"`
	AdminPhone       string `json:"adminPhone"`
	ElectricMeter    string `json:"electricMeter"`    // nomor pelanggan, hanya angka
	ElectricName     string `json:"electricName"`     // nama pelanggan
	InternetVendorID *int64 `json:"internetVendorId"` // vendor di Konfigurasi, kategori internet
	InternetProvider string `json:"internetProvider"` // namanya, atau tulisan lama yang vendornya belum dipilih. Hanya dibaca
	InternetNumber   string `json:"internetNumber"`   // nomor pelanggan, boleh huruf dan angka
	WifiName         string `json:"wifiName"`
	WifiPassword     string `json:"wifiPassword"`
}

// UnitPrice adalah base price untuk satu yang disewakan. RoomID kosong berarti utuh.
type UnitPrice struct {
	RoomID  *int64 `json:"roomId"`
	Weekday *int64 `json:"weekday"`
	Weekend *int64 `json:"weekend"`
	Weekly  *int64 `json:"weekly"`
	Monthly *int64 `json:"monthly"`
	Yearly  *int64 `json:"yearly"`
}

// lockConfig mengunci property dan menolak kalau isinya sudah diubah orang lain. Mengembalikan nomor pendaftarannya.
func lockConfig(ctx context.Context, tx *sql.Tx, user User, unitID int64, version int) (int64, error) {
	villaID, err := lockUnit(ctx, tx, unitID)
	if err != nil {
		return 0, err
	}
	return villaID, updateOne(ctx, tx, `UPDATE unit_configs SET version = version + 1, updated_at = now(), updated_by = $3 WHERE unit_id = $1 AND version = $2`,
		unitID, version, user.ID)
}

func (i *UnitInfo) clean() fieldErrors {
	errs := fieldErrors{}
	if i.Capacity != nil && (*i.Capacity < 1 || *i.Capacity > 1000) {
		errs["capacity"] = "Kapasitas belum benar."
	}
	if i.Deposit != nil && *i.Deposit == 0 {
		i.Deposit = nil
	}
	if i.Deposit != nil && (*i.Deposit < 0 || *i.Deposit > maxCost) {
		errs["deposit"] = "Nominal belum benar."
	}
	for key, value := range map[string]*string{"checkIn": &i.CheckIn, "checkOut": &i.CheckOut} {
		*value = strings.TrimSpace(*value)
		if _, err := time.Parse("15:04", *value); *value != "" && err != nil {
			errs[key] = "Jam belum benar."
		}
	}
	i.Rules = strings.TrimSpace(i.Rules)
	if utf8.RuneCountInString(i.Rules) > 4000 || strings.ContainsRune(i.Rules, 0) {
		errs["rules"] = "Isian terlalu panjang atau berisi karakter yang tidak dikenal."
	}
	phone, ok := normalizePhone(i.AdminPhone)
	if !ok {
		errs["adminPhone"] = "Nomor HP belum benar. Contoh: 0812 3456 7890."
	}
	i.AdminPhone = phone
	i.ElectricMeter = strings.NewReplacer(" ", "", "-", "", ".", "").Replace(strings.TrimSpace(i.ElectricMeter))
	if i.ElectricMeter != "" && !accountPattern.MatchString(i.ElectricMeter) {
		errs["electricMeter"] = "Nomor pelanggan hanya berisi angka."
	}
	for key, value := range map[string]*string{"electricName": &i.ElectricName, "internetNumber": &i.InternetNumber, "wifiName": &i.WifiName, "wifiPassword": &i.WifiPassword} {
		*value = strings.TrimSpace(*value)
		if utf8.RuneCountInString(*value) > 100 || strings.ContainsRune(*value, 0) {
			errs[key] = "Isian terlalu panjang atau berisi karakter yang tidak dikenal."
		}
	}
	return errs
}

// SavePrices menyimpan cara sewa, dan harga yang dikirim. Harga lain dibiarkan, supaya tidak hilang saat cara sewa diganti.
func (v *Villas) SavePrices(ctx context.Context, user User, unitID int64, mode string, prices []UnitPrice, version int) error {
	errs := fieldErrors{}
	if !slices.Contains(rentModes, mode) {
		errs["rentMode"] = "Pilih cara sewa."
	}
	if len(prices) > maxUnitRooms+1 {
		errs["form"] = "Isian terlalu banyak."
	}
	for n, p := range prices {
		for key, value := range map[string]*int64{"weekday": p.Weekday, "weekend": p.Weekend, "weekly": p.Weekly, "monthly": p.Monthly, "yearly": p.Yearly} {
			if value != nil && (*value <= 0 || *value > maxCost) {
				errs[fmt.Sprintf("prices.%d.%s", n, key)] = "Harga belum benar."
			}
		}
	}
	if len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if _, err := lockConfig(ctx, tx, user, unitID, version); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE unit_configs SET rent_mode = $2 WHERE unit_id = $1`, unitID, mode); err != nil {
			return err
		}
		for _, p := range prices {
			if p.RoomID != nil {
				if err := checkBedroom(ctx, tx, unitID, *p.RoomID); err != nil {
					return err
				}
			}
			old, err := getPrice(ctx, tx, unitID, p.RoomID, nil)
			if err != nil {
				return err
			}
			if err := logPrices(ctx, tx, user, unitID, "", p.RoomID, old.changes(p)); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO unit_prices (unit_id, room_id, weekday, weekend, weekly, monthly, yearly) VALUES ($1, $2, $3, $4, $5, $6, $7)
				ON CONFLICT (unit_id, room_id) DO UPDATE SET weekday = $3, weekend = $4, weekly = $5, monthly = $6, yearly = $7`,
				unitID, p.RoomID, p.Weekday, p.Weekend, p.Weekly, p.Monthly, p.Yearly); err != nil {
				return err
			}
		}
		return nil
	})
}

// checkBedroom gagal kalau ruangannya bukan kamar tidur di property ini.
func checkBedroom(ctx context.Context, tx *sql.Tx, unitID, roomID int64) error {
	var ok bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM unit_rooms WHERE unit_id = $1 AND id = $2 AND kind = $3)`, unitID, roomID, bedroom).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return errStale
	}
	return nil
}

func (v *Villas) getConfig(ctx context.Context, out *UnitDetail) error {
	err := v.db.QueryRowContext(ctx, `SELECT version, capacity, COALESCE(to_char(check_in, 'HH24:MI'), ''), COALESCE(to_char(check_out, 'HH24:MI'), ''),
		deposit, COALESCE(rules, ''), COALESCE(admin_phone, ''), COALESCE(electric_meter, ''), COALESCE(electric_name, ''), internet_vendor_id, COALESCE((SELECT name FROM vendors WHERE id = internet_vendor_id), internet_provider, ''), COALESCE(internet_number, ''), COALESCE(wifi_name, ''), COALESCE(wifi_password, ''), COALESCE(rent_mode, '') FROM unit_configs WHERE unit_id = $1`, out.ID).
		Scan(&out.Version, &out.Info.Capacity, &out.Info.CheckIn, &out.Info.CheckOut, &out.Info.Deposit, &out.Info.Rules, &out.Info.AdminPhone, &out.Info.ElectricMeter, &out.Info.ElectricName, &out.Info.InternetVendorID, &out.Info.InternetProvider, &out.Info.InternetNumber, &out.Info.WifiName, &out.Info.WifiPassword, &out.RentMode)
	if err != nil {
		return err
	}
	out.Prices = []UnitPrice{}
	return v.each(ctx, `SELECT room_id, weekday, weekend, weekly, monthly, yearly FROM unit_prices WHERE unit_id = $1 ORDER BY room_id NULLS FIRST`, out.ID,
		func(rows *sql.Rows) error {
			var p UnitPrice
			err := rows.Scan(&p.RoomID, &p.Weekday, &p.Weekend, &p.Weekly, &p.Monthly, &p.Yearly)
			out.Prices = append(out.Prices, p)
			return err
		})
}
