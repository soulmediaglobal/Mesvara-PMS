package main

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// AgreementFile adalah satu file di tahap 4. Name adalah nama asli PDF.
// Tag: nama yang ditulis staf untuk dokumen PKS, atau tag untuk foto dokumentasi.
type AgreementFile struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Tag  string `json:"tag"`
}

// Agreement adalah isian tahap 4, Penandatanganan PKS.
type Agreement struct {
	Management []AgreementFile `json:"management"` // PKS yang ditandatangani manajemen
	Owner      []AgreementFile `json:"owner"`      // PKS yang ditandatangani pemilik
	Photos     []AgreementFile `json:"photos"`
	SignedOn   string          `json:"signedOn"`
	SignedTime string          `json:"signedTime"` // WIB, misalnya "14:30"
	ValidFrom  string          `json:"validFrom"`
	ValidUntil string          `json:"validUntil"`
	OwnerShare *string         `json:"ownerShare"` // null: masih mengikuti hasil negosiasi tahap 2
}

const (
	maxAgreementPages  = 50
	maxAgreementPhotos = 10
)

func (a *Agreement) clean() fieldErrors {
	errs := fieldErrors{}
	for key, value := range map[string]*string{"signedOn": &a.SignedOn, "validFrom": &a.ValidFrom, "validUntil": &a.ValidUntil} {
		*value = strings.TrimSpace(*value)
		if *value == "" {
			continue
		}
		if _, err := time.Parse(time.DateOnly, *value); err != nil || *value < "2000-01-01" || *value > "2100-01-01" {
			errs[key] = "Tanggal belum benar."
		}
	}
	if len(errs) == 0 && a.ValidFrom != "" && a.ValidUntil != "" && a.ValidUntil <= a.ValidFrom {
		errs["validUntil"] = "Tanggal berakhir harus setelah tanggal mulai."
	}
	a.SignedTime = strings.TrimSpace(a.SignedTime)
	if a.SignedTime != "" {
		if _, err := time.Parse("15:04", a.SignedTime); err != nil {
			errs["signedTime"] = "Jam belum benar."
		}
	}
	if a.OwnerShare != nil {
		share := strings.ReplaceAll(strings.TrimSpace(*a.OwnerShare), ",", ".")
		a.OwnerShare = &share
		if share != "" {
			if n, err := strconv.ParseFloat(share, 64); !sharePattern.MatchString(share) || err != nil || n <= 0 {
				errs["ownerShare"] = "Isi angka antara 0 dan 100, misalnya 60."
			}
		}
	}

	seen := map[int64]bool{}
	for key, list := range map[string][]AgreementFile{"management": a.Management, "owner": a.Owner, "photos": a.Photos} {
		for _, f := range list {
			if seen[f.ID] {
				errs[key] = "File yang sama dipakai dua kali."
			}
			seen[f.ID] = true
		}
	}
	label := func(key string, files []AgreementFile, limit int) {
		for i := range files {
			tag := strings.Join(strings.Fields(files[i].Tag), " ")
			if utf8.RuneCountInString(tag) > limit || strings.ContainsRune(tag, 0) {
				errs[fmt.Sprintf("%s.%d.tag", key, i)] = "Terlalu panjang atau berisi karakter yang tidak dikenal."
			}
			files[i].Tag = tag
		}
	}
	label("management", a.Management, 120)
	label("owner", a.Owner, 120)
	label("photos", a.Photos, 60)
	if len(a.Photos) > maxAgreementPhotos {
		errs["photos"] = "Maksimal 10 foto."
	}
	if len(a.Management) > maxAgreementPages || len(a.Owner) > maxAgreementPages {
		errs["form"] = "File PKS terlalu banyak."
	}
	return errs
}

// missing memeriksa isian wajib untuk lanjut ke tahap 5. Foto dokumentasi tidak wajib.
func (a Agreement) missing() fieldErrors {
	errs := fieldErrors{}
	need := func(key string, ok bool, message string) {
		if !ok {
			errs[key] = message
		}
	}
	const required = "Wajib diisi sebelum lanjut."
	need("management", len(a.Management) > 0, "Unggah PKS yang ditandatangani manajemen.")
	need("owner", len(a.Owner) > 0, "Unggah PKS yang ditandatangani pemilik.")
	need("signedOn", a.SignedOn != "", required)
	need("signedTime", a.SignedTime != "", required)
	need("validFrom", a.ValidFrom != "", required)
	need("validUntil", a.ValidUntil != "", required)
	need("ownerShare", a.OwnerShare != nil && *a.OwnerShare != "", required)
	return errs
}

func emptyAgreement() Agreement {
	return Agreement{Management: []AgreementFile{}, Owner: []AgreementFile{}, Photos: []AgreementFile{}}
}

func (a *Agreement) add(kind string, f AgreementFile) {
	switch kind {
	case "manajemen":
		a.Management = append(a.Management, f)
	case "owner":
		a.Owner = append(a.Owner, f)
	default:
		a.Photos = append(a.Photos, f)
	}
}

func (a Agreement) checkFiles(ctx context.Context, tx *sql.Tx, villaID int64) error {
	var docs, photos []int64
	for _, f := range append(append([]AgreementFile{}, a.Management...), a.Owner...) {
		docs = append(docs, f.ID)
	}
	for _, f := range a.Photos {
		photos = append(photos, f.ID)
	}
	if err := checkFilesOf(ctx, tx, villaID, docs, "image/jpeg", "application/pdf"); err != nil {
		return err
	}
	return checkFiles(ctx, tx, villaID, photos)
}

// saveFiles mengganti semua file milik satu PKS. table dan column: tempat file PKS tahap 4 atau perpanjangan.
func (a Agreement) saveFiles(ctx context.Context, tx *sql.Tx, table, column string, id int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE `+column+` = $1`, id); err != nil {
		return err
	}
	for _, group := range []struct {
		kind  string
		files []AgreementFile
	}{{"manajemen", a.Management}, {"owner", a.Owner}, {"dokumentasi", a.Photos}} {
		for pos, f := range group.files {
			if _, err := tx.ExecContext(ctx, `INSERT INTO `+table+` (file_id, `+column+`, kind, pos, tag) VALUES ($1, $2, $3, $4, $5)`,
				f.ID, id, group.kind, pos, null(f.Tag)); err != nil {
				return err
			}
		}
	}
	return nil
}

// SaveAgreement menyimpan isian tahap 4.
func (v *Villas) SaveAgreement(ctx context.Context, user User, id int64, in Agreement, opt stageOptions) error {
	if errs := in.clean(); len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		stage, _, err := lockVilla(ctx, tx, id, opt.Version)
		if err != nil {
			return err
		}
		if stage < 4 || (opt.Advance && stage != 4) {
			return errStale
		}
		marks, err := allowAbsent(ctx, tx, id, opt.Absent)
		if err != nil {
			return err
		}
		final := opt.Advance || stage > 4
		if final {
			if in.OwnerShare == nil { // angka tahap 2 jadi angka PKS, dan tidak ikut berubah lagi
				var share string
				if err := tx.QueryRowContext(ctx, `SELECT COALESCE((SELECT owner_share::text FROM visits WHERE villa_id = $1), '')`, id).Scan(&share); err != nil {
					return err
				}
				in.OwnerShare = &share
			}
		}
		errs := in.missing()
		marks = waive(errs, 4, marks)
		if final && len(errs) > 0 {
			return errs
		}
		if err := checkOverlap(ctx, tx, id, 0, in.ValidFrom, in.ValidUntil); err != nil {
			return err
		}

		if err := in.checkFiles(ctx, tx, id); err != nil {
			return err
		}

		exec := func(query string, args ...any) {
			if err == nil {
				_, err = tx.ExecContext(ctx, query, args...)
			}
		}
		var share any
		if in.OwnerShare != nil {
			share = null(*in.OwnerShare)
		}
		exec(`INSERT INTO agreements (villa_id, signed_on, signed_time, valid_from, valid_until, owner_share) VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (villa_id) DO UPDATE SET signed_on = $2, signed_time = $3, valid_from = $4, valid_until = $5, owner_share = $6`,
			id, null(in.SignedOn), null(in.SignedTime), null(in.ValidFrom), null(in.ValidUntil), share)
		if err != nil {
			return err
		}
		if err := in.saveFiles(ctx, tx, "agreement_files", "villa_id", id); err != nil {
			return err
		}
		if err := saveAbsent(ctx, tx, id, 4, marks); err != nil {
			return err
		}
		exec(`UPDATE villas SET version = version + 1, updated_at = now(), updated_by = $2 WHERE id = $1`, id, user.ID)
		if err != nil {
			return err
		}
		if opt.Advance {
			return nextStage(ctx, tx, id, stage, user, opt.FinishedOn)
		}
		return nil
	})
}

func (v *Villas) getAgreement(ctx context.Context, id int64) (Agreement, error) {
	out := emptyAgreement()
	err := v.db.QueryRowContext(ctx, `SELECT COALESCE(to_char(signed_on, `+dateSQL+`), ''), COALESCE(to_char(signed_time, 'HH24:MI'), ''),
		COALESCE(to_char(valid_from, `+dateSQL+`), ''), COALESCE(to_char(valid_until, `+dateSQL+`), ''), trim_scale(owner_share)::text
		FROM agreements WHERE villa_id = $1`, id).Scan(&out.SignedOn, &out.SignedTime, &out.ValidFrom, &out.ValidUntil, &out.OwnerShare)
	if err == sql.ErrNoRows {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	err = v.each(ctx, `SELECT a.kind, a.file_id, COALESCE(f.original_name, ''), COALESCE(a.tag, '')
		FROM agreement_files a JOIN villa_files f ON f.id = a.file_id WHERE a.villa_id = $1 ORDER BY a.kind, a.pos`, id,
		func(rows *sql.Rows) error {
			var kind string
			var f AgreementFile
			if err := rows.Scan(&kind, &f.ID, &f.Name, &f.Tag); err != nil {
				return err
			}
			out.add(kind, f)
			return nil
		})
	return out, err
}
