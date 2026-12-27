package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/lib/pq"
)

// Channel yang bisa jadi sumber permintaan online. Namanya sama dengan socialChannels.
var sourceChannels = []string{"WhatsApp", "Instagram", "Facebook", "TikTok", emailChannel}

// SourceInput adalah isian form sumber permintaan. Offline cukup Name. Online menunjuk ke akun di Akun Social Media,
// yang sudah ada (AccountID) atau baru (Account), dan namanya dibuat otomatis dari channel dan pemilik akunnya.
type SourceInput struct {
	Mode      string         `json:"mode"`
	Name      string         `json:"name"`
	Channel   string         `json:"channel"`
	AccountID *int64         `json:"accountId"`
	Account   *SocialAccount `json:"account"`
	Owner     string         `json:"owner"` // hanya dipakai kalau akunnya belum punya pemilik
}

func (in *SourceInput) clean() fieldErrors {
	errs := fieldErrors{}
	switch in.Mode {
	case "offline":
		if cleanText(errs, "name", &in.Name, 60); in.Name == "" {
			errs["name"] = "Nama sumber wajib diisi."
		}
		in.Channel, in.AccountID, in.Account = "", nil, nil
	case "online":
		cleanText(errs, "owner", &in.Owner, 60)
		if !slices.Contains(sourceChannels, in.Channel) {
			errs["channel"] = "Pilih channel."
		} else if in.AccountID == nil && in.Account == nil {
			errs["accountId"] = "Pilih akunnya, atau isi data baru."
		}
	default:
		errs["mode"] = "Pilih Offline atau Online."
	}
	return errs
}

// saveSource menambah atau mengubah satu sumber permintaan. Akun baru ikut tersimpan di Akun Social Media dalam satu langkah.
func (v *Villas) saveSource(ctx context.Context, user User, secret *vault, id int64, version int, in SourceInput) error {
	if errs := in.clean(); len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if err := lockAccountsAndOptions(ctx, tx); err != nil {
			return err
		}
		name := in.Name
		if in.Mode == "online" {
			if in.Account != nil {
				in.Account.ID, in.Account.Channel, in.Account.Owner = 0, in.Channel, in.Owner
				if in.Owner == "" {
					errs := in.Account.clean()
					errs["owner"] = "Nama pemilik akun wajib diisi."
					return errs
				}
				accountID, err := storeSocialAccount(ctx, tx, user, secret, *in.Account)
				if err != nil {
					return err
				}
				in.AccountID = &accountID
			}
			var err error
			if name, err = sourceName(ctx, tx, id, *in.AccountID, in); err != nil {
				return err
			}
		}
		taken, err := optionTaken(ctx, tx, "sumber", name, id)
		if err != nil {
			return err
		}
		if taken {
			return fieldErrors{"name": "Sumber ini sudah ada, termasuk yang nonaktif."}
		}
		args := []any{name, in.Mode, null(in.Channel), in.AccountID, user.ID}
		if id == 0 {
			_, err := tx.ExecContext(ctx, `INSERT INTO property_options (list, name, mode, channel, account_id, updated_by) VALUES ('sumber', $1, $2, $3, $4, $5)`, args...)
			return err
		}
		return updateOne(ctx, tx, `UPDATE property_options SET name = $1, mode = $2, channel = $3, account_id = $4, version = version + 1, updated_at = now(), updated_by = $5
			WHERE id = $6 AND version = $7 AND list = 'sumber'`, append(args, id, version)...)
	})
}

// sourceName memeriksa akun yang dipilih, mengisi pemiliknya kalau masih kosong, lalu menyusun nama sumbernya.
func sourceName(ctx context.Context, tx *sql.Tx, id, accountID int64, in SourceInput) (string, error) {
	var channel, username, owner, used string
	err := tx.QueryRowContext(ctx, `SELECT a.channel, a.username, COALESCE(a.owner_name, ''), COALESCE((SELECT name FROM property_options WHERE account_id = a.id AND id <> $2), '')
		FROM social_accounts a WHERE a.id = $1`, accountID, id).Scan(&channel, &username, &owner, &used)
	if errors.Is(err, sql.ErrNoRows) || err == nil && channel != in.Channel {
		return "", fieldErrors{"accountId": "Akun ini sudah berubah atau dihapus. Pilih lagi."}
	}
	if err != nil {
		return "", err
	}
	if used != "" {
		return "", fieldErrors{"accountId": fmt.Sprintf("Akun ini sudah jadi sumber %s.", used)}
	}
	if owner == "" {
		if owner = in.Owner; owner == "" {
			return "", fieldErrors{"owner": "Nama pemilik akun wajib diisi."}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE social_accounts SET owner_name = $2, version = version + 1 WHERE id = $1`, accountID, owner); err != nil {
			return "", err
		}
	}
	name := channel + " " + owner
	var waiting bool // sumber lama dengan nama ini yang akunnya belum dihubungkan
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM property_options WHERE list = 'sumber' AND mode = 'online' AND account_id IS NULL AND lower(name) = lower($1) AND id <> $2)`, name, id).Scan(&waiting); err != nil {
		return "", err
	}
	if waiting {
		return "", fieldErrors{"form": fmt.Sprintf("%s sudah ada, tapi akunnya belum dihubungkan. Lengkapi lewat tombol Ubah di sumber itu.", name)}
	}
	taken, err := optionTaken(ctx, tx, "sumber", name, id)
	if taken {
		name += " (" + username + ")"
	}
	return name, err
}

// RequestSource adalah satu pilihan sumber di Pendaftaran Property, dipilih bertahap: Mode, Channel, lalu Label.
type RequestSource struct {
	ID      int64  `json:"id"`
	Mode    string `json:"mode"`    // offline atau online
	Channel string `json:"channel"` // kosong untuk offline
	Label   string `json:"label"`   // pemilik akunnya. Untuk offline, atau yang akunnya belum dihubungkan, nama sumbernya
	Active  bool   `json:"active"`
}

// RequestSources berisi sumber yang aktif, ditambah yang nonaktif tapi masih dipakai pendaftaran. Urutannya sama dengan di Konfigurasi.
// Halaman ini dibuka semua staf, jadi username hanya ikut kalau dua akun di satu channel dipegang orang yang sama.
func (v *Villas) RequestSources(ctx context.Context) ([]RequestSource, error) {
	list := []RequestSource{}
	err := v.each(ctx, `SELECT o.id, o.mode, COALESCE(o.channel, ''), o.active, CASE WHEN a.owner_name IS NULL THEN o.name
			WHEN EXISTS (SELECT 1 FROM property_options p JOIN social_accounts b ON b.id = p.account_id
				WHERE p.id <> o.id AND b.channel = a.channel AND lower(b.owner_name) = lower(a.owner_name)) THEN a.owner_name || ' (' || a.username || ')'
			ELSE a.owner_name END
		FROM property_options o LEFT JOIN social_accounts a ON a.id = o.account_id
		WHERE o.list = 'sumber' AND o.id > $1 AND (o.active OR EXISTS (SELECT 1 FROM villas WHERE source_id = o.id)) ORDER BY o.id`, 0, func(rows *sql.Rows) error {
		var o RequestSource
		err := rows.Scan(&o.ID, &o.Mode, &o.Channel, &o.Active, &o.Label)
		list = append(list, o)
		return err
	})
	return list, err
}

// checkSource memastikan sumber yang dipilih ada dan aktif. Yang nonaktif hanya boleh untuk pendaftaran yang memang sudah memakainya.
// Barisnya dikunci supaya tidak terhapus sebelum pendaftarannya tersimpan.
func checkSource(ctx context.Context, tx *sql.Tx, villaID int64, sourceID *int64) error {
	if sourceID == nil {
		return nil
	}
	var ok bool
	err := tx.QueryRowContext(ctx, `SELECT active OR EXISTS (SELECT 1 FROM villas WHERE id = $2 AND source_id = $1)
		FROM property_options WHERE id = $1 AND list = 'sumber' FOR KEY SHARE`, *sourceID, villaID).Scan(&ok)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if !ok {
		return fieldErrors{"sourceId": "Sumber ini sudah dinonaktifkan atau dihapus di Konfigurasi. Pilih yang lain."}
	}
	return nil
}

// renameSource menyamakan nama sumber setelah akunnya diubah dari Akun Social Media.
func renameSource(ctx context.Context, tx *sql.Tx, a SocialAccount) error {
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM property_options WHERE account_id = $1`, a.ID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if !slices.Contains(sourceChannels, a.Channel) {
		return fieldErrors{"channel": "Akun ini dipakai di Sumber permintaan, jadi channel-nya hanya bisa WhatsApp, Instagram, Facebook, TikTok, atau Email."}
	}
	if a.Owner == "" {
		return fieldErrors{"owner": "Akun ini dipakai di Sumber permintaan, jadi nama pemiliknya wajib diisi."}
	}
	name, err := sourceName(ctx, tx, id, a.ID, SourceInput{Channel: a.Channel})
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE property_options SET name = $2, channel = $3, version = version + 1 WHERE id = $1 AND (name <> $2 OR channel <> $3)`, id, name, a.Channel)
	return err
}

// optionTaken memeriksa nama kembar di satu daftar. Fasilitas dan barang dihitung satu daftar.
func optionTaken(ctx context.Context, tx *sql.Tx, list, name string, id int64) (taken bool, err error) {
	lists := []string{list}
	if slices.Contains(facilityKinds, list) {
		lists = facilityKinds
	}
	err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM property_options WHERE list = ANY($1) AND lower(name) = lower($2) AND id <> $3)`, pq.Array(lists), name, id).Scan(&taken)
	return taken, err
}

// lockAccountsAndOptions selalu dipakai dengan urutan ini, supaya dua penyimpanan bersamaan tidak saling menunggu.
func lockAccountsAndOptions(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `LOCK TABLE social_accounts, property_options IN SHARE ROW EXCLUSIVE MODE`)
	return err
}
