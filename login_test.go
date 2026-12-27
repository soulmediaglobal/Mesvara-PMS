package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
)

const goodPassword = "kata-sandi-uji"

// Jalankan dengan TEST_DATABASE_URL ke database khusus tes. Isinya akan dihapus.
func setup(t *testing.T) (*sql.DB, *Auth, http.Handler) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL kosong")
	}
	if !strings.Contains(url, "test") {
		t.Fatal("nama database tes harus mengandung kata test")
	}
	ctx := context.Background()
	db, err := openDB(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	mustExec(t, db, `TRUNCATE sessions, login_attempts, auth_log`)
	mustExec(t, db, `UPDATE users SET email = 'r00t@contoh.com', active = TRUE WHERE username = 'r00t'`)
	auth := newAuth(db)
	if err := auth.SetPassword(ctx, "r00t", goodPassword); err != nil {
		t.Fatal(err)
	}
	secret, err := openVault("", t.TempDir()+"/kunci.txt")
	if err != nil {
		t.Fatal(err)
	}
	return db, auth, (&server{auth: auth, files: dirStore(t.TempDir()), secret: secret}).handler()
}

func mustExec(t *testing.T, db *sql.DB, q string) {
	t.Helper()
	if _, err := db.Exec(q); err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, db *sql.DB, q string) (n int) {
	t.Helper()
	if err := db.QueryRow(q).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func login(h http.Handler, user, pass string, remember bool, headers ...string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]any{"username": user, "password": pass, "remember": remember})
	r := httptest.NewRequest("POST", "/api/login", strings.NewReader(string(body)))
	for i := 0; i < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func me(h http.Handler, c *http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", "/api/me", nil)
	if c != nil {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func wantCode(t *testing.T, what string, w *httptest.ResponseRecorder, code int) {
	t.Helper()
	if w.Code != code {
		t.Fatalf("%s: dapat %d, harusnya %d (%s)", what, w.Code, code, w.Body)
	}
}

func TestMasuk(t *testing.T) {
	db, _, h := setup(t)
	for _, id := range []string{"r00t", " R00T ", "r00t@contoh.com"} {
		wantCode(t, id, login(h, id, goodPassword, false), 200)
	}

	w := login(h, "r00t", goodPassword, false)
	c := w.Result().Cookies()[0]
	if c.MaxAge != 0 || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie: %+v", c)
	}
	if strings.Contains(w.Body.String(), "pbkdf2") || strings.Contains(w.Body.String(), c.Value) {
		t.Fatal("rahasia ikut terkirim")
	}
	wantCode(t, "me", me(h, c), 200)
	if n := count(t, db, `SELECT count(*) FROM sessions WHERE expires_at > now() + interval '12 hours'`); n != 0 {
		t.Fatal("sesi biasa lebih dari 12 jam")
	}

	r := login(h, "r00t", goodPassword, true).Result().Cookies()[0]
	if r.MaxAge != 30*24*3600 {
		t.Fatalf("ingat saya: %d", r.MaxAge)
	}
	wantCode(t, "perangkat pertama tetap masuk", me(h, c), 200)

	mustExec(t, db, `UPDATE sessions SET expires_at = now() - interval '1 second'`)
	if w := me(h, c); w.Code != 401 || !strings.Contains(w.Body.String(), "true") {
		t.Fatalf("sesi habis: %d %s", w.Code, w.Body)
	}
	wantCode(t, "tanpa cookie", me(h, nil), 401)
}

func TestKeluar(t *testing.T) {
	_, _, h := setup(t)
	here := login(h, "r00t", goodPassword, true).Result().Cookies()[0]
	other := login(h, "r00t", goodPassword, false).Result().Cookies()[0]
	logout := func(c *http.Cookie, origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/logout", nil)
		if c != nil {
			r.AddCookie(c)
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	wantCode(t, "situs lain", logout(here, "https://jahat.example"), 403)
	wantCode(t, "belum keluar", me(h, here), 200)

	w := logout(here, "")
	wantCode(t, "keluar", w, 200)
	if c := w.Result().Cookies(); len(c) != 1 || c[0].Name != cookieName || c[0].MaxAge >= 0 {
		t.Fatalf("cookie tidak dihapus: %+v", c)
	}
	wantCode(t, "token lama ditolak", me(h, here), 401)
	wantCode(t, "perangkat lain tetap masuk", me(h, other), 200)
	wantCode(t, "keluar dua kali", logout(here, ""), 200)
	wantCode(t, "keluar tanpa cookie", logout(nil, ""), 200)
}

func TestPesanGagalSama(t *testing.T) {
	db, _, h := setup(t)
	a, b := login(h, "r00t", "salah", false), login(h, "tidak-ada", "salah", false)
	mustExec(t, db, `UPDATE users SET active = FALSE WHERE username = 'r00t'`)
	c := login(h, "r00t", goodPassword, false)
	wantCode(t, "password salah", a, 401)
	if a.Body.String() != b.Body.String() || a.Body.String() != c.Body.String() || b.Code != 401 || c.Code != 401 {
		t.Fatal("jawabannya berbeda")
	}
}

func TestTerkunci(t *testing.T) {
	db, auth, h := setup(t)
	alive := login(h, "r00t", goodPassword, false).Result().Cookies()[0]
	ids := []string{"r00t", "r00t@contoh.com"}
	for i := range 5 {
		wantCode(t, "salah", login(h, ids[i%2], "salah", false), 401)
	}
	wantCode(t, "benar tapi terkunci", login(h, "r00t", goodPassword, false), 429)
	wantCode(t, "sesi lama tetap hidup", me(h, alive), 200)

	mustExec(t, db, `UPDATE login_attempts SET locked_until = now() - interval '1 second'`)
	wantCode(t, "satu kali salah setelah kunci lewat", login(h, "r00t", "salah", false), 401)
	wantCode(t, "kunci sudah lewat", login(h, "r00t", goodPassword, false), 200)

	for range 5 {
		login(h, "r00t", "salah", false)
	}
	if err := auth.SetPassword(context.Background(), "r00t", goodPassword); err != nil {
		t.Fatal(err)
	}
	wantCode(t, "sesi putus setelah password diatur ulang", me(h, alive), 401)
	wantCode(t, "atur ulang membuka kunci", login(h, "r00t", goodPassword, false), 200)
	if err := auth.SetPassword(context.Background(), "r00t", "123456789"); err == nil {
		t.Fatal("9 karakter diterima")
	}
}

func TestTebakanBersamaan(t *testing.T) {
	db, _, h := setup(t)
	codes := make([]int, 40)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Go(func() { codes[i] = login(h, "r00t", "salah", false).Code })
	}
	wg.Wait()
	got := map[int]int{}
	for _, c := range codes {
		got[c]++
	}
	if got[401] != 5 || got[429] != 35 {
		t.Fatalf("%v", got)
	}
	if n := count(t, db, `SELECT count(*) FROM auth_log WHERE event IN ('login_gagal', 'login_ditahan')`); n != 40 {
		t.Fatalf("log: %d", n)
	}
}

func TestPermintaanAneh(t *testing.T) {
	_, _, h := setup(t)
	wantCode(t, "situs lain", login(h, "r00t", goodPassword, false, "Origin", "https://jahat.example"), 403)
	wantCode(t, "kosong", login(h, "", "", false), 400)
	wantCode(t, "karakter nol", login(h, "r00t\x00", "x", false), 400)
	wantCode(t, "terlalu panjang", login(h, "r00t", strings.Repeat("x", 129), false), 400)
}
