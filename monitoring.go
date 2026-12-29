package main

import (
	"crypto/rand"
	_ "embed"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
)

//go:embed templates/monitoring.html
var monitoringPage string

// monitoringFile dibaca langsung dari folder dokumentasi di sebelah PMS-APP, jadi isinya tidak ikut ke repo.
var monitoringFile = "../PMS-DOKUMENTASI/PMS-Data.xlsx"

// Halaman /app-monitoring hanya didaftarkan di Mac dan hanya untuk r00t, karena isinya menyebut bagian aplikasi yang belum beres.
func (s *server) monitoringUser(r *http.Request) (bool, error) {
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return false, nil
	}
	user, err := s.auth.UserByToken(r.Context(), cookie.Value)
	if errors.Is(err, errNoSession) {
		return false, nil
	}
	return err == nil && user.Role == superAdminRole && !user.MustChange, err
}

func (s *server) monitoring(w http.ResponseWriter, r *http.Request) {
	ok, err := s.monitoringUser(r)
	if err != nil {
		serverError(w, err)
		return
	}
	if !ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	nonce := rand.Text()
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'nonce-"+nonce+"'; style-src 'unsafe-inline'; img-src data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	w.Write([]byte(strings.Replace(monitoringPage, "<script>", `<script nonce="`+nonce+`">`, 1)))
}

// monitoringData membaca Excel setiap kali filenya berubah. Kegagalan membaca biasanya karena Excel sedang menyimpan, dan halamannya mencoba lagi.
func (s *server) monitoringData(w http.ResponseWriter, r *http.Request) {
	ok, err := s.monitoringUser(r)
	if err != nil {
		serverError(w, err)
		return
	}
	if !ok {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Sesi berakhir. Masuk lagi sebagai r00t, lalu buka halaman ini."})
		return
	}
	info, err := os.Stat(monitoringFile)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]string{"error": "PMS-Data.xlsx tidak ditemukan di folder PMS-DOKUMENTASI."})
		return
	}
	stamp := strconv.FormatInt(info.ModTime().UnixMilli(), 10)
	if r.URL.Query().Get("stamp") == stamp {
		writeJSON(w, http.StatusOK, map[string]bool{"same": true})
		return
	}
	data, err := os.ReadFile(monitoringFile)
	var features, links []map[string]string
	if err == nil {
		features, err = monitoringRows(data, "Fitur", "Fungsi")
	}
	if err == nil {
		links, err = monitoringRows(data, "Hubungan", "Fitur asal")
	}
	if err != nil {
		text := "Excel belum terbaca. Kalau baru disimpan, tunggu sebentar."
		if errors.Is(err, errSheetChanged) {
			text = err.Error()
		}
		writeJSON(w, http.StatusOK, map[string]string{"error": text})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"stamp": stamp, "features": features, "links": links})
}

var errSheetChanged = errors.New("Tab Fitur atau Hubungan, atau judul kolomnya, sudah berubah di Excel.")

// monitoringRows memakai baris pertama sebagai nama kolom. readSheet mengambil sheet pertama kalau namanya tidak ada, jadi kolom khasnya ikut dicek.
func monitoringRows(data []byte, sheet, must string) ([]map[string]string, error) {
	rows, err := readSheet(data, sheet)
	if err != nil {
		return nil, err
	}
	out := []map[string]string{}
	heads, found := map[int]string{}, false
	for i, r := range rows {
		row := map[string]string{}
		for c, cell := range r.cells {
			if i == 0 {
				heads[c] = cell.text
				found = found || cell.text == must
			} else if heads[c] != "" && cell.text != "" {
				row[heads[c]] = cell.text
			}
		}
		if len(row) > 0 {
			out = append(out, row)
		}
	}
	if !found {
		return nil, errSheetChanged
	}
	return out, nil
}
