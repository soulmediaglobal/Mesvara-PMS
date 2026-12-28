package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Penanggung biaya. "Kas Operasional Property" dipotong dari pendapatan property sebelum bagi hasil.
// Kalau berubah, aturan kolom payer di unit_activities juga harus diubah.
var payers = []string{"Pemilik", "Manajemen", "Kas Operasional Property"}

// Activity adalah satu catatan kegiatan atau maintenance.
type Activity struct {
	ID          int64  `json:"id"`
	Version     int    `json:"version"`
	DoneOn      string `json:"doneOn"`
	Description string `json:"description"`
	VendorID    *int64 `json:"vendorId"`   // yang mengerjakan, dari vendor di Konfigurasi
	VendorName  string `json:"vendorName"` // hanya dibaca
	Cost        *int64 `json:"cost"`       // rupiah
	Payer       string `json:"payer"`      // penanggung biaya, hanya kalau ada biaya
	Category    string `json:"category"`   // kategori pengeluaran, hanya kalau ada biaya
	PocketID    *int64 `json:"pocketId"`   // dibayar dari
	OwnerSide   bool   `json:"ownerSide"`  // atau dibayar pemilik dari uang villa yang dia pegang
	Fee         int64  `json:"fee"`        // biaya transfer
	FeeAdded    bool   `json:"feeAdded"`   // ditambahkan di atas nominal. Kalau tidak, dipotong dari yang diterima
	Proof       *int64 `json:"proof"`
	ProofName   string `json:"proofName"` // nama file kalau buktinya PDF, hanya dibaca
}

func checkDate(errs fieldErrors, key string, value *string) {
	*value = strings.TrimSpace(*value)
	if *value == "" {
		errs[key] = "Tanggal wajib diisi."
	} else if _, err := time.Parse(time.DateOnly, *value); err != nil || *value < "2000-01-01" || *value > "2100-01-01" {
		errs[key] = "Tanggal belum benar."
	}
}

func (a *Activity) clean() fieldErrors {
	errs := fieldErrors{}
	checkDate(errs, "doneOn", &a.DoneOn)
	a.Description = strings.TrimSpace(a.Description)
	if a.Description == "" {
		errs["description"] = "Deskripsi wajib diisi."
	} else if utf8.RuneCountInString(a.Description) > 500 || strings.ContainsRune(a.Description, 0) {
		errs["description"] = "Isian terlalu panjang atau berisi karakter yang tidak dikenal."
	}
	if a.Cost != nil && *a.Cost == 0 {
		a.Cost = nil
	}
	if a.Cost == nil {
		a.Payer, a.Category, a.PocketID, a.OwnerSide, a.Fee, a.FeeAdded = "", "", nil, false, 0, false
	} else {
		if *a.Cost < 0 || *a.Cost > maxCost {
			errs["cost"] = "Nominal belum benar."
		}
		if a.Fee < 0 || a.Fee > maxCost || (!a.FeeAdded && a.Fee > 0 && a.Fee >= *a.Cost) {
			errs["fee"] = "Biaya harus lebih kecil dari nominalnya."
		}
		a.FeeAdded = a.FeeAdded && a.Fee > 0
		if !slices.Contains(payers, a.Payer) {
			errs["payer"] = "Pilih penanggung biaya."
		}
		if a.OwnerSide = a.OwnerSide && a.Payer != "Pemilik"; a.OwnerSide {
			a.PocketID = nil
		}
		if a.Category == "" {
			a.Category = "Maintenance"
		}
		if !slices.Contains(expenseCategories, a.Category) {
			errs["category"] = "Pilih kategorinya."
		}
	}
	return errs
}

func (v *Villas) Activities(ctx context.Context, unitID int64) ([]Activity, error) {
	list := []Activity{}
	err := v.each(ctx, `SELECT a.id, a.version, to_char(a.done_on, `+dateSQL+`), a.description, a.cost, COALESCE(a.payer, ''), COALESCE(a.category, ''), a.pocket_id, a.proof_id,
			CASE WHEN f.content_type = 'application/pdf' THEN COALESCE(f.original_name, 'Dokumen.pdf') ELSE '' END, a.owner_side, a.fee, a.fee_added,
			a.vendor_id, COALESCE((SELECT name FROM vendors WHERE id = a.vendor_id), '')
		FROM unit_activities a LEFT JOIN villa_files f ON f.id = a.proof_id WHERE a.unit_id = $1 ORDER BY a.done_on DESC, a.id DESC`, unitID,
		func(rows *sql.Rows) error {
			var a Activity
			var name sql.NullString
			err := rows.Scan(&a.ID, &a.Version, &a.DoneOn, &a.Description, &a.Cost, &a.Payer, &a.Category, &a.PocketID, &a.Proof, &name, &a.OwnerSide, &a.Fee, &a.FeeAdded, &a.VendorID, &a.VendorName)
			a.ProofName = name.String
			list = append(list, a)
			return err
		})
	return list, err
}

// SaveActivity menyimpan satu catatan. ID 0 berarti catatan baru.
func (v *Villas) SaveActivity(ctx context.Context, user User, unitID int64, a Activity) error {
	if errs := a.clean(); len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		villaID, err := lockUnit(ctx, tx, unitID)
		if err != nil {
			return err
		}
		if a.Proof != nil {
			if err := checkFilesOf(ctx, tx, villaID, []int64{*a.Proof}, "image/jpeg", "application/pdf"); err != nil {
				return err
			}
			var taken bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM unit_activities WHERE proof_id = $1 AND id <> $2)`, *a.Proof, a.ID).Scan(&taken); err != nil {
				return err
			}
			if taken {
				return fieldErrors{"proof": "Bukti ini sudah dipakai di catatan lain."}
			}
		}
		if a.VendorID != nil {
			// Yang nonaktif hanya boleh untuk catatan yang memang sudah memakainya. Barisnya dikunci supaya tidak terhapus sebelum catatannya tersimpan.
			var ok bool
			err := tx.QueryRowContext(ctx, `SELECT active OR EXISTS (SELECT 1 FROM unit_activities WHERE unit_id = $2 AND id = $3 AND vendor_id = $1)
				FROM vendors WHERE id = $1 FOR KEY SHARE`, *a.VendorID, unitID, a.ID).Scan(&ok)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if !ok {
				return fieldErrors{"vendorId": "Vendor ini sudah dinonaktifkan atau dihapus di Konfigurasi. Pilih yang lain."}
			}
		}
		if a.PocketID != nil {
			var known bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pockets WHERE unit_id = $1 AND id = $2 AND kind <> 'ota')`, unitID, *a.PocketID).Scan(&known); err != nil {
				return err
			}
			if !known {
				return fieldErrors{"pocketId": "Dompet ini tidak ditemukan."}
			}
		}
		if a.ID == 0 {
			_, err := tx.ExecContext(ctx, `INSERT INTO unit_activities (unit_id, done_on, description, cost, payer, proof_id, created_by, updated_by, category, pocket_id, owner_side, fee, fee_added, vendor_id)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $7, $8, $9, $10, $11, $12, $13)`, unitID, a.DoneOn, a.Description, a.Cost, null(a.Payer), a.Proof, user.ID, null(a.Category), a.PocketID, a.OwnerSide, a.Fee, a.FeeAdded, a.VendorID)
			return err
		}
		return updateOne(ctx, tx, `UPDATE unit_activities SET done_on = $4, description = $5, cost = $6, payer = $7, proof_id = $8, category = $10, pocket_id = $11, owner_side = $12, fee = $13, fee_added = $14, vendor_id = $15,
			version = version + 1, updated_at = now(), updated_by = $9 WHERE unit_id = $1 AND id = $2 AND version = $3`,
			unitID, a.ID, a.Version, a.DoneOn, a.Description, a.Cost, null(a.Payer), a.Proof, user.ID, null(a.Category), a.PocketID, a.OwnerSide, a.Fee, a.FeeAdded, a.VendorID)
	})
}

func (v *Villas) DeleteActivity(ctx context.Context, unitID, id int64, version int) error {
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if _, err := lockUnit(ctx, tx, unitID); err != nil {
			return err
		}
		return updateOne(ctx, tx, `DELETE FROM unit_activities WHERE unit_id = $1 AND id = $2 AND version = $3`, unitID, id, version)
	})
}

func (s *server) listActivities(w http.ResponseWriter, r *http.Request, _ User) {
	if id, ok := pathID(w, r); ok {
		s.writeActivities(w, r, id, nil)
	}
}

// saveActivity dipakai untuk catatan baru (POST), mengubah (PUT), dan menghapus (DELETE).
func (s *server) saveActivity(w http.ResponseWriter, r *http.Request, user User) {
	unitID, ok := pathID(w, r)
	if !ok {
		return
	}
	var in Activity
	if !readJSON(w, r, &in) || (in.Proof != nil && !s.filesAllowed(w, r, *in.Proof)) {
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
		err = s.villas().DeleteActivity(r.Context(), unitID, in.ID, in.Version)
	} else {
		err = s.villas().SaveActivity(r.Context(), user, unitID, in)
	}
	s.writeActivities(w, r, unitID, err)
}

func (s *server) writeActivities(w http.ResponseWriter, r *http.Request, unitID int64, err error) {
	var list []Activity
	vendors := []VendorChoice{}
	if err == nil {
		list, err = s.villas().Activities(r.Context(), unitID)
	}
	if err == nil && viewer(r).can(areaActivity, view) {
		vendors, err = s.villas().VendorChoices(r.Context())
	}
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"activities": trimActivities(viewer(r), list), "vendors": vendors})
}

// pathNumber membaca nomor lain di alamat selain id.
func pathNumber(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id < 1 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": errNotFound.Error()})
		return 0, false
	}
	return id, true
}
