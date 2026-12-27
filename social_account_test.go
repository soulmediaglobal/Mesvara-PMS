package main

import (
	"bytes"
	"maps"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestAkunSosmed(t *testing.T) {
	db, do := setupVilla(t)
	clean := func() { db.Exec(`TRUNCATE social_accounts, social_password_views`) }
	clean()
	t.Cleanup(clean)
	const path, password = "/api/akun-sosmed", " rahasia-ünik "
	send := func(method, to string, change obj, want int) obj {
		t.Helper()
		in := obj{"channel": "instagram", "url": "instagram.com/contoh", "username": "@contoh", "password": password}
		maps.Copy(in, change)
		code, out := do(method, to, in)
		if code != want {
			t.Fatalf("%s %s %v: %d %v", method, to, change, code, out)
		}
		return out
	}
	for key, change := range map[string]obj{"channel": {"channel": " "}, "url": {"url": "bukan link"}, "username": {"username": "@"}} {
		if out := send("POST", path, change, 422); len(out["fields"].(obj)) != 1 || out["fields"].(obj)[key] == nil {
			t.Errorf("%s: %v", key, out)
		}
	}
	a := send("POST", path, nil, 200)["accounts"].([]any)[0].(obj)
	if a["channel"] != "Instagram" || a["username"] != "contoh" || a["url"] != "https://instagram.com/contoh" || a["hasPassword"] != true || a["password"] != nil || a["seenAt"] != nil {
		t.Fatalf("baru: %v", a)
	}
	var stored []byte
	if err := db.QueryRow(`SELECT password FROM social_accounts`).Scan(&stored); err != nil || bytes.Contains(stored, []byte("rahasia")) {
		t.Fatalf("password tersimpan apa adanya: %q %v", stored, err)
	}
	at := path + "/" + jsonNum(a["id"])
	if out := send("POST", at+"/password", nil, 200); out["password"] != password {
		t.Fatalf("lihat: %v", out)
	}
	if _, out := do("GET", path, nil); out["accounts"].([]any)[0].(obj)["seenBy"] != "r00t" {
		t.Fatalf("yang melihat: %v", out)
	}
	send("POST", path, obj{"username": "CONTOH"}, 422)
	// Password kosong: tidak diganti saat mengubah, dan boleh menyusul untuk akun baru.
	send("PUT", at, obj{"password": "", "username": "baru", "version": 1}, 200)
	if out := send("POST", at+"/password", nil, 200); out["password"] != password {
		t.Fatalf("setelah ubah: %v", out)
	}
	send("PUT", at, obj{"version": 1}, 409)
	send("PUT", at, obj{"password": "ganti", "version": 2}, 200)
	if out := send("POST", at+"/password", nil, 200); out["password"] != "ganti" {
		t.Fatalf("setelah ganti: %v", out)
	}
	b := send("POST", path, obj{"channel": "Channel Contoh", "password": ""}, 200)["accounts"].([]any)[1].(obj)
	if b["channel"] != "Channel Contoh" || b["hasPassword"] != false {
		t.Fatalf("channel lain: %v", b)
	}
	send("POST", path+"/"+jsonNum(b["id"])+"/password", nil, 404)
	// Dienkripsi dengan kunci lain: ditolak dan tidak dicatat sebagai dilihat.
	mustExec(t, db, `UPDATE social_accounts SET password = 'bukan hasil enkripsi yang benar'`)
	send("POST", at+"/password", nil, 422)
	send("DELETE", at, obj{"version": 3}, 200)
	if n := count(t, db, `SELECT count(*) FROM social_password_views WHERE account LIKE 'Instagram %' AND account_id IS NULL`); n != 3 {
		t.Fatalf("catatan setelah dihapus: %d", n)
	}
}

func TestAkunSosmedAksesDanTanpaKunci(t *testing.T) {
	db, auth, _ := setup(t)
	h := (&server{auth: auth}).handler()
	t.Cleanup(func() {
		db.Exec(`UPDATE users SET role = 'super_admin' WHERE username = 'r00t'`)
		db.Exec(`TRUNCATE social_accounts, social_password_views`)
	})
	c := login(h, "r00t", goodPassword, false).Result().Cookies()[0]
	send := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, bytes.NewReader([]byte(body)))
		r.AddCookie(c)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	const in = `{"channel":"TikTok","url":"tiktok.com/@contoh","username":"contoh","password":"%"}`
	wantCode(t, "tanpa kunci", send("POST", "/api/akun-sosmed", in), 422)
	mustExec(t, db, `UPDATE users SET role = 'Finance' WHERE username = 'r00t'`)
	wantCode(t, "daftar", send("GET", "/api/akun-sosmed", ""), 403)
	wantCode(t, "lihat", send("POST", "/api/akun-sosmed/1/password", "{}"), 403)
}

func TestKunciRahasia(t *testing.T) {
	file := filepath.Join(t.TempDir(), "data", "kunci-rahasia.txt")
	a, err := openVault("", file)
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("file kunci: %v %v", info, err)
	}
	sealed := a.seal("rahasia")
	key, _ := os.ReadFile(file)
	for name, open := range map[string]func() (*vault, error){
		"file yang sama": func() (*vault, error) { return openVault("", file) },
		"SECRET_KEY":     func() (*vault, error) { return openVault(string(key), "tidak-dipakai") },
	} {
		if b, err := open(); err != nil {
			t.Error(name, err)
		} else if text, err := b.open(sealed); err != nil || text != "rahasia" {
			t.Error(name, text, err)
		}
	}
	other, _ := openVault("", filepath.Join(t.TempDir(), "lain.txt"))
	if _, err := other.open(sealed); err == nil {
		t.Error("kunci lain bisa membuka")
	}
	if _, err := openVault("pendek", file); err == nil {
		t.Error("kunci tidak lengkap diterima")
	}
}
