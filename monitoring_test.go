package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMonitoring(t *testing.T) {
	db, auth, h := setup(t)
	old := monitoringFile
	monitoringFile = filepath.Join(t.TempDir(), "data.xlsx")
	t.Cleanup(func() {
		monitoringFile = old
		db.Exec(`UPDATE users SET role = 'super_admin' WHERE username = 'r00t'`)
	})
	mustExec(t, db, `UPDATE users SET role = 'super_admin' WHERE username = 'r00t'`)
	cookie := login(h, "r00t", goodPassword, false).Result().Cookies()[0]
	get := func(path string, in bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		if in {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	message := func(want string) {
		t.Helper()
		if w := get("/app-monitoring/data", true); !strings.Contains(w.Body.String(), want) {
			t.Errorf("ingin %q, dapat %s", want, w.Body)
		}
	}
	page := get("/app-monitoring", true)
	wantCode(t, "r00t", page, 200)
	policy := page.Header().Get("Content-Security-Policy")
	_, nonce, _ := strings.Cut(policy, "'nonce-")
	nonce, _, _ = strings.Cut(nonce, "'")
	if nonce == "" || !strings.Contains(page.Body.String(), `<script nonce="`+nonce+`">`) || strings.Contains(policy, "script-src 'unsafe") {
		t.Errorf("skrip halaman tidak diizinkan: %s", policy)
	}

	message("tidak ditemukan")
	os.WriteFile(monitoringFile, []byte("setengah tersimpan"), 0o600)
	message("belum terbaca")
	other, err := os.ReadFile("testdata/kebutuhan-uji.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(monitoringFile, other, 0o600)
	message("sudah berubah")

	if w := get("/app-monitoring", false); w.Code != 303 || w.Header().Get("Location") != "/" {
		t.Errorf("tanpa login: %d", w.Code)
	}
	wantCode(t, "data tanpa login", get("/app-monitoring/data", false), 403)
	mustExec(t, db, `UPDATE users SET role = 'Admin' WHERE username = 'r00t'`)
	wantCode(t, "Admin", get("/app-monitoring", true), 303)
	wantCode(t, "data untuk Admin", get("/app-monitoring/data", true), 403)

	// Versi online: alamatnya tidak ada, termasuk untuk r00t.
	mustExec(t, db, `UPDATE users SET role = 'super_admin' WHERE username = 'r00t'`)
	h = (&server{auth: auth, behindProxy: true}).handler()
	for _, path := range []string{"/app-monitoring", "/app-monitoring/data"} {
		if w := get(path, true); strings.Contains(w.Body.String(), "Monitoring PMS") || json.Valid(w.Body.Bytes()) {
			t.Errorf("%s terbuka di versi online", path)
		}
	}
}
