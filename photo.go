package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"image/jpeg"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lib/pq"
)

// Browser mengecilkan foto dan mengubahnya jadi JPEG sebelum diunggah.
const (
	maxPhotoBytes = 8 << 20
	maxPhotoSide  = 4096
	maxPDFBytes   = 20 << 20
)

// uploadPhoto menyimpan satu foto. Foto baru terikat ke ruangan atau biaya saat form disimpan.
func (s *server) uploadPhoto(w http.ResponseWriter, r *http.Request, user User) {
	villaID, ok := pathID(w, r)
	if !ok {
		return
	}
	if data, ok := readPhoto(w, r); ok {
		s.storeFile(w, r, user, villaID, data, "image/jpeg", "")
	}
}

func readPhoto(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPhotoBytes))
	if err != nil {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "foto terlalu besar"})
		return nil, false
	}
	size, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err == nil && (size.Width > maxPhotoSide || size.Height > maxPhotoSide) {
		err = errors.New("ukuran foto terlalu besar")
	}
	if err == nil {
		_, err = jpeg.Decode(bytes.NewReader(data))
	}
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "foto tidak bisa dibaca"})
		return nil, false
	}
	return data, true
}

func (s *server) uploadPDF(w http.ResponseWriter, r *http.Request, user User) {
	villaID, ok := pathID(w, r)
	if !ok {
		return
	}
	if data, name, ok := readPDF(w, r); ok {
		s.storeFile(w, r, user, villaID, data, "application/pdf", name)
	}
}

// readPDF membaca satu PDF apa adanya. Nama aslinya dikirim di header, supaya tidak tercatat di alamat.
func readPDF(w http.ResponseWriter, r *http.Request) ([]byte, string, bool) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPDFBytes))
	if err != nil {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "PDF terlalu besar"})
		return nil, "", false
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) || !bytes.Contains(data[max(0, len(data)-2048):], []byte("%%EOF")) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "PDF tidak bisa dibaca"})
		return nil, "", false
	}
	name, err := url.PathUnescape(r.Header.Get("X-Nama-File"))
	name = strings.Join(strings.FieldsFunc(name, unicode.IsControl), " ")
	if runes := []rune(name); len(runes) > 200 {
		name = string(runes[:200])
	}
	if err != nil || !utf8.ValidString(name) || strings.TrimSpace(name) == "" {
		name = "Dokumen.pdf"
	}
	return data, name, true
}

func (s *server) storeFile(w http.ResponseWriter, r *http.Request, user User, villaID int64, data []byte, contentType, original string) {
	var exists bool
	if err := s.auth.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM villas WHERE id = $1)`, villaID).Scan(&exists); err != nil {
		serverError(w, err)
		return
	}
	if !exists {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": errNotFound.Error()})
		return
	}
	s.writeFile(r.Context(), w, data, contentType, func(name string) (id int64, err error) {
		err = s.auth.db.QueryRowContext(r.Context(), `INSERT INTO villa_files (villa_id, file_name, created_by, content_type, original_name) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			villaID, name, user.ID, contentType, null(original)).Scan(&id)
		return id, err
	})
}

// writeFile menulis file ke penyimpanan foto, lalu mencatatnya lewat insert dan menjawab dengan nomornya.
func (s *server) writeFile(ctx context.Context, w http.ResponseWriter, data []byte, contentType string, insert func(name string) (int64, error)) {
	ext := ".jpg"
	if contentType == "application/pdf" {
		ext = ".pdf"
	}
	name := rand.Text() + ext
	if err := s.files.put(ctx, name, data, contentType); err != nil {
		serverError(w, err)
		return
	}
	id, err := insert(name)
	if err != nil {
		s.files.remove(ctx, name)
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"id": id})
}

func (s *server) getPhoto(w http.ResponseWriter, r *http.Request, _ User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if ok, err := s.fileAllowed(r, id); err != nil {
		serverError(w, err)
		return
	} else if !ok {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "tidak punya akses"})
		return
	}
	s.sendFile(w, r, "villa_files")
}

// sendFile mengirim file dari satu tabel. Nama tabelnya selalu dari kode, bukan dari isian.
func (s *server) sendFile(w http.ResponseWriter, r *http.Request, table string) {
	if id, ok := pathID(w, r); ok {
		s.sendFileID(w, r, table, id)
	}
}

func (s *server) sendFileID(w http.ResponseWriter, r *http.Request, table string, id int64) {
	var name, contentType, original string
	err := s.auth.db.QueryRowContext(r.Context(), `SELECT file_name, content_type, COALESCE(original_name, '') FROM `+table+` WHERE id = $1`, id).
		Scan(&name, &contentType, &original)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		serverError(w, err)
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": errNotFound.Error()})
		return
	}
	s.sendNamed(w, r, name, contentType, original)
}

// sendNamed mengirim satu file dari penyimpanan foto. Hak aksesnya sudah diperiksa pemanggilnya.
func (s *server) sendNamed(w http.ResponseWriter, r *http.Request, name, contentType, original string) {
	etag := `"` + name + `"` // isi file tidak pernah berubah, jadi yang sudah ada di browser tidak perlu diambil lagi
	if r.Header.Get("If-None-Match") == etag {
		w.Header().Set("Cache-Control", "private, no-cache")
		w.Header().Set("ETag", etag)
		w.WriteHeader(http.StatusNotModified)
		return
	}
	file, modified, err := s.files.get(r.Context(), name)
	if errors.Is(err, os.ErrNotExist) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": errNotFound.Error()})
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	defer file.Close()
	// Browser boleh menyimpan, tapi wajib bertanya dulu. Jadi setelah keluar, foto tidak bisa dibuka lagi.
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("ETag", etag)
	w.Header().Set("Content-Type", contentType)
	if original != "" {
		w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": original}))
	}
	http.ServeContent(w, r, "", modified, file)
}

// cleanupPhotos membuang foto yang tidak dipakai form mana pun selama lebih dari sehari.
func cleanupPhotos(ctx context.Context, db *sql.DB, files fileStore) error {
	var names []string
	err := db.QueryRowContext(ctx, `WITH gone AS (
			DELETE FROM villa_files f WHERE created_at < now() - interval '1 day'
				AND NOT EXISTS (SELECT 1 FROM visit_photos WHERE file_id = f.id)
				AND NOT EXISTS (SELECT 1 FROM visit_costs WHERE receipt_id = f.id)
				AND NOT EXISTS (SELECT 1 FROM owner_transfers WHERE proof_id = f.id)
				AND NOT EXISTS (SELECT 1 FROM proposal_items WHERE receipt_id = f.id)
				AND NOT EXISTS (SELECT 1 FROM agreement_files WHERE file_id = f.id)
				AND NOT EXISTS (SELECT 1 FROM renewal_files WHERE file_id = f.id)
				AND NOT EXISTS (SELECT 1 FROM unit_room_photos WHERE file_id = f.id)
				AND NOT EXISTS (SELECT 1 FROM villa_units WHERE banner_id = f.id)
				AND NOT EXISTS (SELECT 1 FROM unit_activities WHERE proof_id = f.id)
				AND NOT EXISTS (SELECT 1 FROM cash_entries WHERE proof_id = f.id)
				AND NOT EXISTS (SELECT 1 FROM owner_investments WHERE proof_id = f.id)
			RETURNING file_name)
		SELECT COALESCE(array_agg(file_name), '{}') FROM gone`).Scan(pq.Array(&names))
	if err != nil {
		return err
	}
	return removeFiles(ctx, files, names)
}
