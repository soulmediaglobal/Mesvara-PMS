package main

import (
	"context"
	"database/sql"
	"net/http"

	"github.com/lib/pq"
)

// Renewal adalah satu perpanjangan PKS. Isiannya sama dengan tahap 4.
type Renewal struct {
	ID int64 `json:"id"`
	Agreement
	Absent []string `json:"absent"` // yang ditandai "Belum ada"
}

// agreementEndsSQL: tanggal berakhir PKS terakhir dari satu pendaftaran (villas v), termasuk perpanjangannya.
const agreementEndsSQL = `COALESCE(to_char(GREATEST((SELECT valid_until FROM agreements WHERE villa_id = v.id),
	(SELECT max(valid_until) FROM renewals WHERE villa_id = v.id)), ` + dateSQL + `), '')`

// checkOverlap menolak masa berlaku yang tumpang tindih dengan PKS lain. PKS baru boleh mulai di tanggal PKS lama berakhir.
// renewalID 0 berarti yang diperiksa adalah PKS tahap 4, -1 berarti perpanjangan baru.
func checkOverlap(ctx context.Context, tx *sql.Tx, villaID, renewalID int64, from, until string) error {
	if from == "" || until == "" {
		return nil
	}
	var a, b string
	err := tx.QueryRowContext(ctx, `SELECT to_char(valid_from, 'DD-MM-YYYY'), to_char(valid_until, 'DD-MM-YYYY') FROM (
			SELECT 0 AS id, valid_from, valid_until FROM agreements WHERE villa_id = $1
			UNION ALL SELECT id, valid_from, valid_until FROM renewals WHERE villa_id = $1) p
		WHERE id <> $2 AND valid_from < $4::date AND valid_until > $3::date ORDER BY p.valid_from LIMIT 1`,
		villaID, renewalID, from, until).Scan(&a, &b)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	return fieldErrors{"validFrom": "Tumpang tindih dengan PKS " + a + " sampai " + b + "."}
}

// SaveRenewal menyimpan satu perpanjangan. ID 0 berarti perpanjangan baru.
func (v *Villas) SaveRenewal(ctx context.Context, user User, villaID int64, in Renewal, version int) error {
	if errs := in.clean(); len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		stage, _, err := lockVilla(ctx, tx, villaID, version)
		if err != nil {
			return err
		}
		if stage != 6 {
			return errStale
		}
		marks, err := allowAbsent(ctx, tx, villaID, in.Absent)
		if err != nil {
			return err
		}
		errs := in.missing()
		marks = waive(errs, 4, marks)
		if len(errs) > 0 {
			return errs
		}
		self := in.ID
		if self == 0 {
			self = -1
		}
		if err := checkOverlap(ctx, tx, villaID, self, in.ValidFrom, in.ValidUntil); err != nil {
			return err
		}
		if err := in.checkFiles(ctx, tx, villaID); err != nil {
			return err
		}
		args := []any{villaID, null(in.SignedOn), null(in.SignedTime), in.ValidFrom, in.ValidUntil, *in.OwnerShare, pq.Array(marks), user.ID}
		if in.ID == 0 {
			err = tx.QueryRowContext(ctx, `INSERT INTO renewals (villa_id, signed_on, signed_time, valid_from, valid_until, owner_share, absent, created_by, updated_by)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8) RETURNING id`, args...).Scan(&in.ID)
		} else {
			err = updateOne(ctx, tx, `UPDATE renewals SET signed_on = $2, signed_time = $3, valid_from = $4, valid_until = $5, owner_share = $6, absent = $7,
				updated_at = now(), updated_by = $8 WHERE villa_id = $1 AND id = $9`, append(args, in.ID)...)
		}
		if err != nil {
			return err
		}
		if err := in.saveFiles(ctx, tx, "renewal_files", "renewal_id", in.ID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE villas SET version = version + 1, updated_at = now(), updated_by = $2 WHERE id = $1`, villaID, user.ID)
		return err
	})
}

func (v *Villas) getRenewals(ctx context.Context, villaID int64) ([]Renewal, error) {
	out := []Renewal{}
	index := map[int64]int{}
	err := v.each(ctx, `SELECT id, COALESCE(to_char(signed_on, `+dateSQL+`), ''), COALESCE(to_char(signed_time, 'HH24:MI'), ''),
		to_char(valid_from, `+dateSQL+`), to_char(valid_until, `+dateSQL+`), trim_scale(owner_share)::text, absent
		FROM renewals WHERE villa_id = $1 ORDER BY valid_from, id`, villaID, func(rows *sql.Rows) error {
		r := Renewal{Agreement: emptyAgreement()}
		err := rows.Scan(&r.ID, &r.SignedOn, &r.SignedTime, &r.ValidFrom, &r.ValidUntil, &r.OwnerShare, pq.Array(&r.Absent))
		index[r.ID] = len(out)
		out = append(out, r)
		return err
	})
	if err != nil {
		return nil, err
	}
	err = v.each(ctx, `SELECT a.renewal_id, a.kind, a.file_id, COALESCE(f.original_name, ''), COALESCE(a.tag, '')
		FROM renewal_files a JOIN villa_files f ON f.id = a.file_id JOIN renewals r ON r.id = a.renewal_id
		WHERE r.villa_id = $1 ORDER BY a.renewal_id, a.kind, a.pos`, villaID, func(rows *sql.Rows) error {
		var id int64
		var kind string
		var f AgreementFile
		if err := rows.Scan(&id, &kind, &f.ID, &f.Name, &f.Tag); err != nil {
			return err
		}
		if n, ok := index[id]; ok {
			out[n].add(kind, f)
		}
		return nil
	})
	return out, err
}

// saveRenewal dipakai untuk perpanjangan baru (POST) dan mengubah yang sudah ada (PUT).
func (s *server) saveRenewal(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Agreement Agreement `json:"agreement"`
		Absent    []string  `json:"absent"`
		Version   int       `json:"version"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	renewal := Renewal{Agreement: in.Agreement, Absent: in.Absent}
	if r.Method == http.MethodPut {
		if renewal.ID, ok = pathNumber(w, r, "item"); !ok {
			return
		}
	}
	s.writeSaved(w, r, id, s.villas().SaveRenewal(r.Context(), user, id, renewal, in.Version))
}
