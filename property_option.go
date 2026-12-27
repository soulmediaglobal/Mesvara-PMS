package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// OptionList adalah satu daftar pilihan di bagian "Pengaturan Property". Kuncinya sama dengan aturan kolom list di property_options.
type OptionList struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Used  string `json:"used"` // dipakai di mana
}

var optionLists = []OptionList{
	{"sumber", "Sumber permintaan", "Pendaftaran Property, tahap 1"},
	{"jenis", "Jenis property", "Pendaftaran Property dan Profile"},
	{"ruangan", "Kategori ruangan", "tab Ruangan dan Fasilitas"},
	{"fasilitas", "Fasilitas & Barang", "Pendaftaran Property tahap 1, dan barangnya juga di tab Ruangan dan Fasilitas"},
	{"ota", "OTA", "listing di Profile, Pengaturan Harga Sewa, Booking, dan Dompet"},
}

// facilityKinds adalah dua jenis di daftar "Fasilitas & Barang". Di property_options keduanya tetap tersimpan di kolom list,
// jadi mengganti jenis berarti memindahkan pilihannya.
var facilityKinds = []string{"fasilitas", "barang"}

// directSource adalah asal booking tanpa OTA. Tidak boleh jadi nama OTA, karena booking-nya akan dihitung sebagai tamu langsung.
const directSource = "Langsung"

// otaUsed: OTA o sudah tercatat di data. Listing, booking, dompet, dan riwayat harga saling terhubung lewat namanya, bukan nomornya,
// jadi sejak itu namanya dikunci dan tidak bisa dihapus. Data baru yang menyimpan nama OTA juga harus ditambahkan di sini.
const otaUsed = `(o.list = 'ota' AND (EXISTS (SELECT 1 FROM unit_listings WHERE ota = o.name) OR EXISTS (SELECT 1 FROM bookings WHERE source = o.name)
	OR EXISTS (SELECT 1 FROM pockets WHERE ota = o.name) OR EXISTS (SELECT 1 FROM unit_price_log WHERE ota = o.name)))`

// PropertyOption adalah satu pilihan.
type PropertyOption struct {
	ID        int64  `json:"id"`
	List      string `json:"list"`
	Name      string `json:"name"`
	Active    bool   `json:"active"`
	Builtin   bool   `json:"builtin"`   // tidak bisa dihapus, hanya dibaca
	FixedName bool   `json:"fixedName"` // tidak bisa diganti namanya, hanya dibaca
	Required  bool   `json:"required"`  // tidak bisa dinonaktifkan, hanya dibaca
	Version   int    `json:"version"`

	// Hanya untuk daftar sumber permintaan, hanya dibaca. Mengubahnya lewat Source.
	Mode      string       `json:"mode,omitempty"` // offline atau online
	Channel   string       `json:"channel,omitempty"`
	AccountID *int64       `json:"accountId,omitempty"` // kosong untuk online: akunnya belum dihubungkan
	Username  string       `json:"username,omitempty"`
	Source    *SourceInput `json:"source,omitempty"` // hanya diterima
}

func (v *Villas) PropertyOptions(ctx context.Context) ([]PropertyOption, error) {
	list := []PropertyOption{}
	err := v.each(ctx, `SELECT o.id, o.list, o.name, o.active, o.builtin, o.fixed_name OR `+otaUsed+`, o.required, o.version, COALESCE(o.mode, ''), COALESCE(o.channel, ''), o.account_id, COALESCE(a.username, '')
		FROM property_options o LEFT JOIN social_accounts a ON a.id = o.account_id WHERE o.id > $1 ORDER BY o.id`, 0, func(rows *sql.Rows) error {
		var o PropertyOption
		err := rows.Scan(&o.ID, &o.List, &o.Name, &o.Active, &o.Builtin, &o.FixedName, &o.Required, &o.Version, &o.Mode, &o.Channel, &o.AccountID, &o.Username)
		list = append(list, o)
		return err
	})
	return list, err
}

// SavePropertyOption menambah pilihan (ID 0), atau mengganti nama dan status aktifnya. Yang bisa dipindah hanya antara fasilitas dan barang.
func (v *Villas) SavePropertyOption(ctx context.Context, user User, secret *vault, in PropertyOption) error {
	if in.Source != nil {
		return v.saveSource(ctx, user, secret, in.ID, in.Version, *in.Source)
	}
	errs := fieldErrors{}
	if cleanText(errs, "name", &in.Name, 60); in.Name == "" {
		errs["name"] = "Nama pilihan wajib diisi."
	}
	if in.ID == 0 && in.List != "barang" && !slices.ContainsFunc(optionLists, func(l OptionList) bool { return l.Key == in.List }) {
		errs["form"] = "Daftar ini tidak dikenal."
	}
	if in.ID == 0 && in.List == "sumber" {
		errs["form"] = "Pilih dulu Offline atau Online."
	}
	if len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `LOCK TABLE property_options IN SHARE ROW EXCLUSIVE MODE`); err != nil {
			return err
		}
		var old PropertyOption
		if in.ID != 0 {
			err := tx.QueryRowContext(ctx, `SELECT o.list, o.name, o.fixed_name, o.required FROM property_options o WHERE o.id = $1 AND o.version = $2 FOR UPDATE`, in.ID, in.Version).
				Scan(&old.List, &old.Name, &old.FixedName, &old.Required)
			if err == sql.ErrNoRows {
				return errStale
			}
			if err != nil {
				return err
			}
			if old.List == "ota" && !old.FixedName { // dibaca setelah barisnya dikunci, supaya listing yang baru disimpan ikut terhitung
				if err := tx.QueryRowContext(ctx, `SELECT `+otaUsed+` FROM property_options o WHERE o.id = $1`, in.ID).Scan(&old.FixedName); err != nil {
					return err
				}
			}
			if old.FixedName && in.Name != old.Name {
				return fieldErrors{"name": "Nama ini dipakai bagian lain di aplikasi, jadi tidak bisa diganti."}
			}
			if old.List == "sumber" && in.Name != old.Name {
				return fieldErrors{"form": "Nama sumber diubah lewat form sumber permintaan."}
			}
			if old.Required && !in.Active {
				return fieldErrors{"form": "Pilihan ini dipakai hitungan di aplikasi, jadi tidak bisa dinonaktifkan."}
			}
			if !slices.Contains(facilityKinds, old.List) || !slices.Contains(facilityKinds, in.List) {
				in.List = old.List
			}
		}
		if in.List == "ota" && in.Name != old.Name && strings.EqualFold(in.Name, directSource) {
			return fieldErrors{"name": "Nama ini dipakai untuk booking tanpa OTA. Pakai nama lain."}
		}
		taken, err := optionTaken(ctx, tx, in.List, in.Name, in.ID)
		if err != nil {
			return err
		}
		if taken {
			return fieldErrors{"name": "Pilihan ini sudah ada, termasuk yang nonaktif."}
		}
		if in.ID == 0 {
			_, err := tx.ExecContext(ctx, `INSERT INTO property_options (list, name, updated_by) VALUES ($1, $2, $3)`, in.List, in.Name, user.ID)
			return err
		}
		return updateOne(ctx, tx, `UPDATE property_options SET list = $1, name = $2, active = $3, version = version + 1, updated_at = now(), updated_by = $4 WHERE id = $5 AND version = $6`,
			in.List, in.Name, in.Active, user.ID, in.ID, in.Version)
	})
}

// DeletePropertyOption hanya untuk pilihan yang ditambah sendiri. Yang sudah dipakai data ditolak.
func (v *Villas) DeletePropertyOption(ctx context.Context, id int64, version int) error {
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		var builtin bool
		err := tx.QueryRowContext(ctx, `SELECT builtin FROM property_options WHERE id = $1 FOR UPDATE`, id).Scan(&builtin)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		if builtin {
			return fieldErrors{"form": "Pilihan bawaan tidak bisa dihapus, cukup dinonaktifkan."}
		}
		var ota bool
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE((SELECT `+otaUsed+` FROM property_options o WHERE o.id = $1), FALSE)`, id).Scan(&ota); err != nil {
			return err
		}
		if ota {
			return fieldErrors{"form": "OTA ini sudah dipakai di listing, booking, dompet, atau riwayat harga, jadi tidak bisa dihapus. Cukup dinonaktifkan."}
		}
		var sources, kinds, facilities, items, rooms int // setiap sambungan baru ke daftar ini juga harus diperiksa di sini
		if err := tx.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM villas WHERE source_id = $1), (SELECT count(*) FROM villa_units WHERE kind_id = $1), (SELECT count(*) FROM unit_facilities WHERE option_id = $1),
			(SELECT count(DISTINCT unit_id) FROM unit_items WHERE option_id = $1), (SELECT count(*) FROM unit_rooms WHERE kind_id = $1)`, id).Scan(&sources, &kinds, &facilities, &items, &rooms); err != nil {
			return err
		}
		if sources > 0 {
			return fieldErrors{"form": fmt.Sprintf("Sumber ini dipakai %d pendaftaran, jadi tidak bisa dihapus. Cukup dinonaktifkan.", sources)}
		}
		if kinds > 0 {
			return fieldErrors{"form": fmt.Sprintf("Jenis ini dipakai %d property, jadi tidak bisa dihapus. Cukup dinonaktifkan.", kinds)}
		}
		if facilities > 0 {
			return fieldErrors{"form": fmt.Sprintf("Pilihan ini dicentang di %d property, jadi tidak bisa dihapus. Cukup dinonaktifkan.", facilities)}
		}
		if items > 0 {
			return fieldErrors{"form": fmt.Sprintf("Barang ini tercatat di Ruangan dan Fasilitas %d property, jadi tidak bisa dihapus. Cukup dinonaktifkan.", items)}
		}
		if rooms > 0 {
			return fieldErrors{"form": fmt.Sprintf("Kategori ini dipakai %d ruangan, jadi tidak bisa dihapus. Cukup dinonaktifkan.", rooms)}
		}
		return updateOne(ctx, tx, `DELETE FROM property_options WHERE id = $1 AND version = $2`, id, version)
	})
}

// OTAChoice adalah satu pilihan OTA di form listing.
type OTAChoice struct {
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

// OTAs berisi semua OTA. Urutannya sama dengan di Konfigurasi, dengan "Lainnya" paling akhir.
func (v *Villas) OTAs(ctx context.Context) ([]OTAChoice, error) {
	list := []OTAChoice{}
	err := v.each(ctx, `SELECT name, active FROM property_options WHERE list = 'ota' AND id > $1 AND name <> '`+directSource+`' ORDER BY name = 'Lainnya', id`, 0, func(rows *sql.Rows) error {
		var o OTAChoice
		err := rows.Scan(&o.Name, &o.Active)
		list = append(list, o)
		return err
	})
	return list, err
}

// checkOTA memastikan OTA yang baru dipilih masih aktif. Barisnya dikunci, jadi namanya tidak bisa diganti sebelum listing-nya tersimpan.
func checkOTA(ctx context.Context, tx *sql.Tx, name string) error {
	var active bool
	err := tx.QueryRowContext(ctx, `SELECT active FROM property_options WHERE list = 'ota' AND name = $1 AND name <> $2 FOR SHARE`, name, directSource).Scan(&active)
	if err == sql.ErrNoRows || (err == nil && !active) {
		return fieldErrors{"ota": "OTA ini sudah tidak ada atau nonaktif di Konfigurasi. Pilih yang lain."}
	}
	return err
}

func (s *server) writePropertyOptions(w http.ResponseWriter, r *http.Request, err error) {
	var list []PropertyOption
	var accounts []SocialAccount // untuk dipilih sebagai sumber permintaan, tanpa password
	if err == nil {
		list, err = s.villas().PropertyOptions(r.Context())
	}
	if err == nil {
		accounts, err = s.villas().SocialAccounts(r.Context())
	}
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"options": list, "lists": optionLists, "accounts": accounts, "sourceChannels": sourceChannels})
}

func (s *server) listPropertyOptions(w http.ResponseWriter, r *http.Request, _ User) {
	s.writePropertyOptions(w, r, nil)
}

// savePropertyOption dipakai untuk pilihan baru (POST), ubah (PUT), dan hapus (DELETE). Jawabannya selalu semua daftar terbaru.
func (s *server) savePropertyOption(w http.ResponseWriter, r *http.Request, user User) {
	var in PropertyOption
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
		s.writePropertyOptions(w, r, s.villas().DeletePropertyOption(r.Context(), in.ID, in.Version))
		return
	}
	s.writePropertyOptions(w, r, s.villas().SavePropertyOption(r.Context(), user, s.secret, in))
}
