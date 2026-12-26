package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// Alamat halaman dari nama property dan ruangan, misalnya "Kamar 1" menjadi kamar-1.

var (
	slugSkip   = strings.NewReplacer("'", "", "’", "", "‘", "", "`", "")
	slugOthers = regexp.MustCompile(`[^a-z0-9]+`)
	slugNumber = regexp.MustCompile(`^[0-9]+$`)
)

// slugs memberi alamat untuk tiap nama. Nama kembar, nama yang hanya angka, dan "baru" ditambah nomor id-nya,
// supaya tidak tertukar. ids harus urut, karena yang lebih dulu dibuat mendapat alamat tanpa nomor.
func slugs(ids []int64, names []string) map[int64]string {
	out, used := map[int64]string{}, map[string]bool{"": true, "baru": true}
	for n, id := range ids {
		slug := strings.Trim(slugOthers.ReplaceAllString(slugSkip.Replace(strings.ToLower(names[n])), "-"), "-")
		for used[slug] || slugNumber.MatchString(slug) {
			slug = strings.TrimPrefix(fmt.Sprintf("%s-%d", slug, id), "-")
			if slugNumber.MatchString(slug) { // namanya tidak berisi huruf atau angka
				slug = "no-" + slug
			}
		}
		used[slug] = true
		out[id] = slug
	}
	return out
}

// unitSlugs mengembalikan alamat semua property yang punya nama.
func (v *Villas) unitSlugs(ctx context.Context) (map[int64]string, error) {
	ids, names := []int64{}, []string{}
	err := v.each(ctx, `SELECT id, name FROM villa_units WHERE name IS NOT NULL AND id > $1 ORDER BY id`, 0, func(rows *sql.Rows) error {
		var id int64
		var name string
		err := rows.Scan(&id, &name)
		ids, names = append(ids, id), append(names, name)
		return err
	})
	return slugs(ids, names), err
}

// findUnit membaca property dari alamat. Nomor id juga diterima, supaya link lama tetap jalan.
func (v *Villas) findUnit(ctx context.Context, address string) (int64, error) {
	if id, err := strconv.ParseInt(address, 10, 64); err == nil {
		return id, nil
	}
	list, err := v.unitSlugs(ctx)
	if err != nil {
		return 0, err
	}
	for id, slug := range list {
		if slug == address {
			return id, nil
		}
	}
	return 0, errNotFound
}

func (s *server) getUnit(w http.ResponseWriter, r *http.Request, user User) {
	id, err := s.villas().findUnit(r.Context(), r.PathValue("id"))
	s.writeUnit(w, r, user, id, 0, err)
}
