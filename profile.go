package main

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Isi tab Profile: pemilik dan pengelola, data property, rekening pencairan, dan listing OTA.

const maxAccounts, maxListings = 20, 100

// People adalah data orang yang sama dengan tahap 1 pendaftaran.
type People struct {
	OwnerName      string `json:"ownerName"`
	OwnerPhone     string `json:"ownerPhone"`
	OwnerEmail     string `json:"ownerEmail"`
	OwnerAddress   string `json:"ownerAddress"`
	ManagerSame    bool   `json:"managerSame"`
	ManagerName    string `json:"managerName"`
	ManagerPhone   string `json:"managerPhone"`
	ManagerEmail   string `json:"managerEmail"`
	ManagerAddress string `json:"managerAddress"`
}

// Place adalah data property yang sama dengan tahap 1 pendaftaran.
type Place struct {
	KindID  *int64 `json:"kindId"`
	Kind    string `json:"kind"` // hanya dibaca
	Rooms   *int64 `json:"rooms"`
	Wilayah string `json:"wilayah"`
	Address string `json:"address"`
	MapURL  string `json:"mapUrl"`
}

// OwnerAccount adalah satu rekening pencairan milik pemilik.
type OwnerAccount struct {
	ID      int64    `json:"id"`
	Version int      `json:"version"`
	Bank    string   `json:"bank"`
	Number  string   `json:"number"`
	Holder  string   `json:"holder"`
	Main    bool     `json:"main"`   // utama untuk property ini
	UsedBy  []string `json:"usedBy"` // property lain yang memakainya sebagai utama
}

func (a OwnerAccount) text() string { return a.Bank + " " + a.Number + " a.n. " + a.Holder }

type AccountLog struct {
	Action   string    `json:"action"` // tambah, ubah, hapus, utama
	Account  string    `json:"account"`
	Previous string    `json:"previous"`
	UnitName string    `json:"unitName"`
	At       time.Time `json:"at"`
	By       string    `json:"by"`
}

// Listing adalah satu iklan property di OTA. RoomID kosong berarti dijual utuh.
type Listing struct {
	ID           int64  `json:"id"`
	Version      int    `json:"version"`
	OTA          string `json:"ota"`
	URL          string `json:"url"`
	RoomID       *int64 `json:"roomId"`
	Active       bool   `json:"active"`
	PayOwner     bool   `json:"payOwner"` // OTA mencairkan langsung ke rekening pemilik
	ListingPrice        // diisi di tab Pengaturan Harga Sewa, SaveListing tidak menerimanya
}

// Profile adalah bagian UnitDetail yang hanya dipakai tab Profile dan Kelengkapan Data.
type Profile struct {
	VillaVersion int            `json:"villaVersion"`
	OwnerID      *int64         `json:"ownerId"`
	People       People         `json:"people"`
	OwnerVillas  []string       `json:"ownerVillas"` // pendaftaran lain milik pemilik yang sama
	Units        int            `json:"units"`       // jumlah property di pendaftaran ini
	Place        Place          `json:"place"`
	Accounts     []OwnerAccount `json:"accounts"`
	AccountLog   []AccountLog   `json:"accountLog"` // terbaru dulu
	Listings     []Listing      `json:"listings"`
}

func (v *Villas) getProfile(ctx context.Context, unitID int64) (Profile, error) {
	out := Profile{OwnerVillas: []string{}, Accounts: []OwnerAccount{}, AccountLog: []AccountLog{}, Listings: []Listing{}}
	p, u := &out.People, &out.Place
	var villaID int64
	err := v.db.QueryRowContext(ctx, `SELECT v.id, v.version, v.owner_id, COALESCE(o.name, ''), COALESCE(o.phone, ''), COALESCE(o.email, ''), COALESCE(o.address, ''),
			v.manager_same, COALESCE(v.manager_name, ''), COALESCE(v.manager_phone, ''), COALESCE(v.manager_email, ''), COALESCE(v.manager_address, ''),
			(SELECT count(*) FROM villa_units WHERE villa_id = v.id),
			u.kind_id, COALESCE((SELECT name FROM property_options WHERE id = u.kind_id), ''), u.rooms, COALESCE(u.wilayah, ''), COALESCE(u.address, ''), COALESCE(u.map_url, '')
		FROM villa_units u JOIN villas v ON v.id = u.villa_id LEFT JOIN owners o ON o.id = v.owner_id WHERE u.id = $1`, unitID).
		Scan(&villaID, &out.VillaVersion, &out.OwnerID, &p.OwnerName, &p.OwnerPhone, &p.OwnerEmail, &p.OwnerAddress,
			&p.ManagerSame, &p.ManagerName, &p.ManagerPhone, &p.ManagerEmail, &p.ManagerAddress,
			&out.Units, &u.KindID, &u.Kind, &u.Rooms, &u.Wilayah, &u.Address, &u.MapURL)
	if err != nil {
		return out, err
	}
	err = v.each(ctx, `SELECT id, version, ota, url, room_id, active, commission, set_weekday, set_weekend, pay_owner FROM unit_listings WHERE unit_id = $1 ORDER BY active DESC, id`, unitID, func(rows *sql.Rows) error {
		var l Listing
		err := rows.Scan(&l.ID, &l.Version, &l.OTA, &l.URL, &l.RoomID, &l.Active, &l.Commission, &l.SetWeekday, &l.SetWeekend, &l.PayOwner)
		out.Listings = append(out.Listings, l)
		return err
	})
	if err != nil || out.OwnerID == nil {
		return out, err
	}
	if out.OwnerVillas, err = ownerVillas(ctx, v.db, *out.OwnerID, villaID); err != nil {
		return out, err
	}
	if out.Accounts, err = listAccounts(ctx, v.db, *out.OwnerID, unitID); err != nil {
		return out, err
	}
	err = v.each(ctx, `SELECT l.action, l.account, COALESCE(l.previous, ''), COALESCE(l.unit_name, ''), l.at, u.username
		FROM owner_account_log l JOIN users u ON u.id = l.by WHERE l.owner_id = $1 ORDER BY l.id DESC LIMIT 50`, *out.OwnerID, func(rows *sql.Rows) error {
		var l AccountLog
		err := rows.Scan(&l.Action, &l.Account, &l.Previous, &l.UnitName, &l.At, &l.By)
		out.AccountLog = append(out.AccountLog, l)
		return err
	})
	return out, err
}

func listAccounts(ctx context.Context, q queryer, ownerID, unitID int64) ([]OwnerAccount, error) {
	// Property yang pemiliknya sudah diganti tidak dihitung memakai rekening ini.
	rows, err := q.QueryContext(ctx, `SELECT a.id, a.version, a.bank, a.number, a.holder, u.id, COALESCE(u.name, 'Property tanpa nama')
		FROM owner_accounts a
		LEFT JOIN (unit_configs c JOIN villa_units u ON u.id = c.unit_id JOIN villas v ON v.id = u.villa_id) ON c.account_id = a.id AND v.owner_id = a.owner_id
		WHERE a.owner_id = $1 AND a.deleted_at IS NULL ORDER BY a.id, u.id`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []OwnerAccount{}
	for rows.Next() {
		a := OwnerAccount{UsedBy: []string{}}
		var user *int64
		var name string
		if err := rows.Scan(&a.ID, &a.Version, &a.Bank, &a.Number, &a.Holder, &user, &name); err != nil {
			return nil, err
		}
		if len(list) == 0 || list[len(list)-1].ID != a.ID {
			list = append(list, a)
		}
		last := &list[len(list)-1]
		if user != nil && *user == unitID {
			last.Main = true
		} else if user != nil {
			last.UsedBy = append(last.UsedBy, name)
		}
	}
	return list, rows.Err()
}

// lockProfile mengunci pendaftaran lebih dulu, lalu property-nya, dengan urutan yang sama seperti tahap 1.
func lockProfile(ctx context.Context, tx *sql.Tx, unitID int64, villaVersion int) (villaID int64, owner *int64, err error) {
	err = tx.QueryRowContext(ctx, `SELECT villa_id FROM villa_units WHERE id = $1`, unitID).Scan(&villaID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil, errNotFound
	}
	if err != nil {
		return 0, nil, err
	}
	if _, owner, err = lockVilla(ctx, tx, villaID, villaVersion); err != nil {
		return 0, nil, err
	}
	_, err = lockUnit(ctx, tx, unitID)
	return villaID, owner, err
}

// SavePeople menyimpan data pemilik dan pengelola ke tempat yang sama dengan pendaftaran.
func (v *Villas) SavePeople(ctx context.Context, user User, unitID int64, in People, villaVersion int) error {
	f := RequestForm{OwnerName: in.OwnerName, OwnerPhone: in.OwnerPhone, OwnerEmail: in.OwnerEmail, OwnerAddress: in.OwnerAddress,
		ManagerSame: in.ManagerSame, ManagerName: in.ManagerName, ManagerPhone: in.ManagerPhone, ManagerEmail: in.ManagerEmail, ManagerAddress: in.ManagerAddress}
	errs := f.clean(time.Now())
	delete(errs, "units.0.name") // property tidak diubah di sini
	required := f.missing()
	for _, key := range []string{"ownerName", "ownerPhone", "managerName", "managerPhone"} {
		if required[key] != "" && errs[key] == "" {
			errs[key] = "Wajib diisi."
		}
	}
	if len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		villaID, owner, err := lockProfile(ctx, tx, unitID, villaVersion)
		if err != nil {
			return err
		}
		f.OwnerID = owner
		ownerID, err := saveOwner(ctx, tx, villaID, f, false)
		var known knownOwnerError
		if errors.As(err, &known) {
			return fieldErrors{"ownerPhone": "Nomor ini sudah terdaftar atas nama " + known.owners[0].Name + ". Ganti pemiliknya lewat Pendaftaran Property."}
		}
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE villas SET owner_id = $2, manager_same = $3, manager_name = $4, manager_phone = $5, manager_email = $6, manager_address = $7,
			version = version + 1, updated_at = now(), updated_by = $8 WHERE id = $1`,
			villaID, ownerID, f.ManagerSame, null(f.ManagerName), null(f.ManagerPhone), null(f.ManagerEmail), null(f.ManagerAddress), user.ID)
		return err
	})
}

// SaveProperty menyimpan data property. Place masuk ke pendaftaran, Info ke konfigurasi property.
func (v *Villas) SaveProperty(ctx context.Context, user User, unitID int64, place Place, info UnitInfo, version, villaVersion int) error {
	errs := info.clean()
	units := []Unit{{KindID: place.KindID, Rooms: place.Rooms, Wilayah: place.Wilayah, Address: place.Address, MapURL: place.MapURL}}
	found := fieldErrors{}
	cleanUnits(units, found)
	unprefix(found, errs)
	if len(errs) > 0 {
		return errs
	}
	u := units[0]
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		villaID, _, err := lockProfile(ctx, tx, unitID, villaVersion)
		if err != nil {
			return err
		}
		if err := checkPlaces(ctx, tx, units); err != nil {
			var fields fieldErrors
			if errors.As(err, &fields) {
				errs := fieldErrors{}
				unprefix(fields, errs)
				return errs
			}
			return err
		}
		// Yang wajib di pendaftaran tidak boleh dikosongkan. Data lama yang memang belum terisi boleh menyusul.
		var old Place
		if err := tx.QueryRowContext(ctx, `SELECT kind_id, rooms, COALESCE(wilayah, ''), COALESCE(address, ''), COALESCE(map_url, '') FROM villa_units WHERE id = $1`, unitID).
			Scan(&old.KindID, &old.Rooms, &old.Wilayah, &old.Address, &old.MapURL); err != nil {
			return err
		}
		errs := fieldErrors{}
		keep := func(key string, had, has bool) {
			if had && !has {
				errs[key] = "Tidak boleh dikosongkan."
			}
		}
		village := func(code string) bool { return strings.Count(code, ".") == 3 }
		keep("kind", old.KindID != nil, u.KindID != nil)
		keep("rooms", old.Rooms != nil, u.Rooms != nil)
		keep("wilayah", village(old.Wilayah), village(u.Wilayah))
		keep("address", old.Address != "", u.Address != "")
		keep("mapUrl", old.MapURL != "", u.MapURL != "")
		if ok, err := checkKind(ctx, tx, &unitID, u.KindID); err != nil {
			return err
		} else if !ok {
			errs["kind"] = badKind
		}
		if ok, err := checkProvider(ctx, tx, unitID, info.InternetVendorID); err != nil {
			return err
		} else if !ok {
			errs["internetVendorId"] = "Provider ini sudah dinonaktifkan atau dihapus di Konfigurasi. Pilih yang lain."
		}
		if len(errs) > 0 {
			return errs
		}
		if err := updateOne(ctx, tx, `UPDATE unit_configs SET capacity = $3, check_in = $4, check_out = $5, deposit = $6, rules = $7, admin_phone = $8,
				electric_meter = $9, internet_vendor_id = $10,
				internet_provider = CASE WHEN $10::bigint IS NULL AND internet_vendor_id IS NULL THEN internet_provider END, wifi_name = $11, wifi_password = $12, electric_name = $13, internet_number = $14, version = version + 1, updated_at = now(), updated_by = $15 WHERE unit_id = $1 AND version = $2`,
			unitID, version, info.Capacity, null(info.CheckIn), null(info.CheckOut), info.Deposit, null(info.Rules), null(info.AdminPhone),
			null(info.ElectricMeter), info.InternetVendorID, null(info.WifiName), null(info.WifiPassword), null(info.ElectricName), null(info.InternetNumber), user.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE villa_units SET kind_id = $2, rooms = $3, wilayah = $4, address = $5, map_url = $6 WHERE id = $1`,
			unitID, u.KindID, u.Rooms, null(u.Wilayah), null(u.Address), null(u.MapURL)); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE villas SET version = version + 1, updated_at = now(), updated_by = $2 WHERE id = $1`, villaID, user.ID)
		return err
	})
}

// unprefix menyalin pesan "units.0.kind" menjadi "kind".
func unprefix(from, to fieldErrors) {
	for key, message := range from {
		to[strings.TrimPrefix(key, "units.0.")] = message
	}
}

// lockOwner mengunci property dan pemiliknya sebelum rekening diubah.
func lockOwner(ctx context.Context, tx *sql.Tx, unitID int64) (ownerID int64, unitName string, err error) {
	if _, err = lockUnit(ctx, tx, unitID); err != nil {
		return
	}
	err = tx.QueryRowContext(ctx, `SELECT o.id, u.name FROM villa_units u JOIN villas v ON v.id = u.villa_id JOIN owners o ON o.id = v.owner_id
		WHERE u.id = $1 FOR UPDATE OF o`, unitID).Scan(&ownerID, &unitName)
	if errors.Is(err, sql.ErrNoRows) {
		err = fieldErrors{"form": "Isi data pemilik dulu."}
	}
	return
}

func logAccount(ctx context.Context, tx *sql.Tx, user User, ownerID int64, action, account, previous, unit string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO owner_account_log (owner_id, action, account, previous, unit_name, by) VALUES ($1, $2, $3, $4, $5, $6)`,
		ownerID, action, account, null(previous), null(unit), user.ID)
	return err
}

// SaveAccount menambah atau mengubah rekening. in.ID 0 berarti rekening baru. seenOwner: pemilik yang dilihat staf.
func (v *Villas) SaveAccount(ctx context.Context, user User, unitID, seenOwner int64, in OwnerAccount) error {
	if errs := in.clean(); len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		_, err := storeAccount(ctx, tx, user, unitID, seenOwner, in)
		return err
	})
}

func (in *OwnerAccount) clean() fieldErrors {
	errs := fieldErrors{}
	if !slices.Contains(banks, in.Bank) {
		errs["bank"] = "Pilih salah satu bank."
	}
	in.Number = strings.NewReplacer(" ", "", "-", "", ".", "").Replace(strings.TrimSpace(in.Number))
	if !accountPattern.MatchString(in.Number) {
		errs["number"] = "Isi nomor rekening, hanya angka."
	}
	in.Holder = strings.Join(strings.Fields(in.Holder), " ")
	if in.Holder == "" {
		errs["holder"] = "Nama pemilik rekening wajib diisi."
	} else if utf8.RuneCountInString(in.Holder) > 120 || strings.ContainsRune(in.Holder, 0) {
		errs["holder"] = "Isian terlalu panjang atau berisi karakter yang tidak dikenal."
	}
	return errs
}

// storeAccount menyimpan rekening yang isiannya sudah diperiksa, dan mengembalikan nomornya.
func storeAccount(ctx context.Context, tx *sql.Tx, user User, unitID, seenOwner int64, in OwnerAccount) (int64, error) {
	ownerID, unitName, err := lockOwner(ctx, tx, unitID)
	if err != nil {
		return 0, err
	}
	if ownerID != seenOwner {
		return 0, errStale
	}
	list, err := listAccounts(ctx, tx, ownerID, unitID)
	if err != nil {
		return 0, err
	}
	if slices.ContainsFunc(list, func(a OwnerAccount) bool { return a.ID != in.ID && a.Bank == in.Bank && a.Number == in.Number }) {
		return 0, fieldErrors{"number": "Rekening ini sudah ada."}
	}
	if in.ID != 0 {
		n := slices.IndexFunc(list, func(a OwnerAccount) bool { return a.ID == in.ID && a.Version == in.Version })
		if n < 0 {
			return 0, errStale
		}
		if list[n].text() == in.text() {
			return in.ID, nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE owner_accounts SET bank = $2, number = $3, holder = $4, version = version + 1 WHERE id = $1`, in.ID, in.Bank, in.Number, in.Holder); err != nil {
			return 0, err
		}
		return in.ID, logAccount(ctx, tx, user, ownerID, "ubah", in.text(), list[n].text(), "")
	}
	if len(list) >= maxAccounts {
		return 0, fieldErrors{"form": "Rekeningnya terlalu banyak."}
	}
	if err := tx.QueryRowContext(ctx, `INSERT INTO owner_accounts (owner_id, bank, number, holder) VALUES ($1, $2, $3, $4) RETURNING id`,
		ownerID, in.Bank, in.Number, in.Holder).Scan(&in.ID); err != nil {
		return 0, err
	}
	if err := logAccount(ctx, tx, user, ownerID, "tambah", in.text(), "", ""); err != nil || len(list) > 0 {
		return in.ID, err
	}
	// Rekening pertama langsung jadi utama di property ini.
	if _, err := tx.ExecContext(ctx, `UPDATE unit_configs SET account_id = $2 WHERE unit_id = $1`, unitID, in.ID); err != nil {
		return 0, err
	}
	return in.ID, logAccount(ctx, tx, user, ownerID, "utama", in.text(), "", unitName)
}

// SetMainAccount memilih rekening utama untuk satu property.
func (v *Villas) SetMainAccount(ctx context.Context, user User, unitID, id int64, version int) error {
	return v.changeAccount(ctx, unitID, id, version, func(tx *sql.Tx, ownerID int64, unitName string, a OwnerAccount, _ int) error {
		if a.Main {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE unit_configs SET account_id = $2 WHERE unit_id = $1`, unitID, id); err != nil {
			return err
		}
		return logAccount(ctx, tx, user, ownerID, "utama", a.text(), "", unitName)
	})
}

// DeleteAccount menghapus rekening dari daftar. Riwayatnya tetap ada.
func (v *Villas) DeleteAccount(ctx context.Context, user User, unitID, id int64, version int) error {
	return v.changeAccount(ctx, unitID, id, version, func(tx *sql.Tx, ownerID int64, unitName string, a OwnerAccount, total int) error {
		users := a.UsedBy
		if a.Main {
			users = append([]string{unitName}, users...)
		}
		if len(users) > 0 && total > 1 {
			return fieldErrors{"form": "Rekening ini masih jadi rekening utama di " + strings.Join(users, ", ") + ". Pilih rekening utama lain dulu."}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE unit_configs SET account_id = NULL WHERE account_id = $1`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE owner_accounts SET deleted_at = now(), version = version + 1 WHERE id = $1`, id); err != nil {
			return err
		}
		return logAccount(ctx, tx, user, ownerID, "hapus", a.text(), "", "")
	})
}

func (v *Villas) changeAccount(ctx context.Context, unitID, id int64, version int, change func(tx *sql.Tx, ownerID int64, unitName string, a OwnerAccount, total int) error) error {
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		ownerID, unitName, err := lockOwner(ctx, tx, unitID)
		if err != nil {
			return err
		}
		list, err := listAccounts(ctx, tx, ownerID, unitID)
		if err != nil {
			return err
		}
		n := slices.IndexFunc(list, func(a OwnerAccount) bool { return a.ID == id && a.Version == version })
		if n < 0 {
			return errStale
		}
		return change(tx, ownerID, unitName, list[n], len(list))
	})
}

// cleanLink merapikan link web. Kosong kalau bentuknya bukan link.
func cleanLink(s string) string {
	s = strings.TrimSpace(s)
	if s != "" && !strings.Contains(s, "://") {
		s = "https://" + s
	}
	link, err := url.Parse(s)
	if err != nil || len(s) > 1000 || (link.Scheme != "https" && link.Scheme != "http") || !strings.Contains(link.Hostname(), ".") || strings.ContainsAny(s, " \t\n") {
		return ""
	}
	return s
}

// SaveListing menambah atau mengubah listing. in.ID 0 berarti listing baru.
func (v *Villas) SaveListing(ctx context.Context, user User, unitID int64, in Listing) error {
	errs := fieldErrors{}
	if in.OTA == "" {
		errs["ota"] = "Pilih nama OTA."
	}
	if in.URL = cleanLink(in.URL); in.URL == "" {
		errs["url"] = "Link belum benar. Salin link listing dari halaman OTA-nya."
	}
	if len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if _, err := lockUnit(ctx, tx, unitID); err != nil {
			return err
		}
		if in.RoomID != nil {
			if err := checkBedroom(ctx, tx, unitID, *in.RoomID); err != nil {
				return err
			}
		}
		var same bool
		var total int
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(bool_or(url = $2 AND id <> $3), FALSE), count(*) FROM unit_listings WHERE unit_id = $1`, unitID, in.URL, in.ID).Scan(&same, &total); err != nil {
			return err
		}
		if same {
			return fieldErrors{"url": "Link ini sudah ada di daftar."}
		}
		var old Listing
		if in.ID != 0 {
			var err error
			if old, err = lockedListing(ctx, tx, unitID, in.ID, in.Version); err != nil {
				return err
			}
		}
		if in.OTA != old.OTA { // yang sudah nonaktif di Konfigurasi tetap boleh dipakai listing lamanya
			if err := checkOTA(ctx, tx, in.OTA); err != nil {
				return err
			}
		}
		if in.ID != 0 {
			// Harga ketikan hanya berlaku untuk OTA dan yang dijual saat itu, komisi hanya untuk OTA-nya.
			price := old.ListingPrice
			if old.OTA != in.OTA {
				price = ListingPrice{}
			} else if !equal(old.RoomID, in.RoomID) {
				price = ListingPrice{Commission: old.Commission}
			}
			if err := logPrices(ctx, tx, user, unitID, old.OTA, old.RoomID, old.changes(price)); err != nil {
				return err
			}
			return updateOne(ctx, tx, `UPDATE unit_listings SET ota = $4, url = $5, room_id = $6, active = $7, commission = $8, set_weekday = $9, set_weekend = $10, pay_owner = $12,
				version = version + 1, updated_at = now(), updated_by = $11 WHERE unit_id = $1 AND id = $2 AND version = $3`,
				unitID, in.ID, in.Version, in.OTA, in.URL, in.RoomID, in.Active, price.Commission, price.SetWeekday, price.SetWeekend, user.ID, in.PayOwner)
		}
		if total >= maxListings {
			return fieldErrors{"form": "Listing-nya terlalu banyak."}
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO unit_listings (unit_id, room_id, ota, url, active, updated_by, pay_owner) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			unitID, in.RoomID, in.OTA, in.URL, in.Active, user.ID, in.PayOwner)
		return err
	})
}

// DeleteListing untuk listing yang salah catat. Yang berhenti cukup dinonaktifkan.
func (v *Villas) DeleteListing(ctx context.Context, unitID, id int64, version int) error {
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if _, err := lockUnit(ctx, tx, unitID); err != nil {
			return err
		}
		var used bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM bookings WHERE listing_id = $1)`, id).Scan(&used); err != nil {
			return err
		}
		if used {
			return fieldErrors{"form": "Listing ini sudah dipakai di booking, jadi tidak bisa dihapus. Ubah statusnya jadi Nonaktif."}
		}
		return updateOne(ctx, tx, `DELETE FROM unit_listings WHERE unit_id = $1 AND id = $2 AND version = $3`, unitID, id, version)
	})
}

// noListings menolak dengan pesan kalau ruangan dipakai di listing OTA.
func noListings(ctx context.Context, tx *sql.Tx, roomID int64, key, message string) error {
	var used bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM unit_listings WHERE room_id = $1)`, roomID).Scan(&used); err != nil {
		return err
	}
	if used {
		return fieldErrors{key: message}
	}
	return nil
}
