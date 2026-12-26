package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestManajemenPengguna(t *testing.T) {
	db, auth, h := setup(t)
	mustExec(t, db, `TRUNCATE employees CASCADE`)
	mustExec(t, db, `UPDATE users SET role = 'super_admin' WHERE username = 'r00t'`)
	clean := func() {
		mustExec(t, db, `TRUNCATE sessions, login_attempts, auth_log, employees CASCADE`)
		mustExec(t, db, `UPDATE users SET updated_by = NULL`)
		mustExec(t, db, `DELETE FROM users WHERE username <> 'r00t'`)
	}
	clean()
	t.Cleanup(clean)

	enter := func(name, password string) *http.Cookie {
		t.Helper()
		w := login(h, name, password, false)
		if w.Code != 200 {
			t.Fatalf("masuk %s: %d %s", name, w.Code, w.Body)
		}
		return w.Result().Cookies()[0]
	}
	send := func(c *http.Cookie, method, path string, in any, want int) obj {
		t.Helper()
		b, _ := json.Marshal(in)
		r := httptest.NewRequest(method, path, strings.NewReader(string(b)))
		r.AddCookie(c)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var out obj
		json.Unmarshal(w.Body.Bytes(), &out)
		if w.Code != want {
			t.Fatalf("%s %s %v: %d %v", method, path, in, w.Code, out)
		}
		return out
	}
	root := enter("r00t", goodPassword)
	find := func(name string) obj {
		t.Helper()
		for _, a := range send(root, "GET", "/api/pengguna", nil, 200)["accounts"].([]any) {
			if a.(obj)["username"] == name {
				return a.(obj)
			}
		}
		t.Fatalf("akun %s tidak ada", name)
		return nil
	}
	at := func(name, rest string) string { t.Helper(); return "/api/pengguna/" + jsonNum(find(name)["id"]) + rest }

	// Super Admin tidak bisa diubah dari sini.
	own := find("r00t")
	send(root, "PUT", at("r00t", ""), obj{"username": "lain", "role": "Admin", "name": "x", "version": own["version"]}, 422)
	send(root, "PUT", at("r00t", "/aktif"), obj{"active": false, "version": own["version"]}, 422)
	send(root, "PUT", at("r00t", "/password"), obj{"password": goodPassword, "version": own["version"]}, 422)

	// Pengguna baru.
	first := "password-awal-1"
	good := obj{"username": "Sari.K", "role": "Finance", "name": "Sari", "phone": "0812 3456 7890", "email": "sari@contoh.com", "password": first}
	for key, bad := range map[string]any{"username": "a@b", "role": "super_admin", "name": "", "phone": "abc", "email": "bukan", "password": "pendek"} {
		in := obj{}
		for k, v := range good {
			in[k] = v
		}
		in[key] = bad
		if out := send(root, "POST", "/api/pengguna", in, 422); out["fields"].(obj)[key] == nil {
			t.Errorf("%s: %v", key, out)
		}
	}
	send(root, "POST", "/api/pengguna", good, 200)
	send(root, "POST", "/api/pengguna", good, 422) // username kembar
	good["username"], good["email"] = "lain", "SARI@contoh.com"
	send(root, "POST", "/api/pengguna", good, 422) // email kembar

	// Masuk dengan email atau username, lalu wajib mengganti password awal.
	c := enter("sari@contoh.com", first)
	send(c, "GET", "/api/villa", nil, 403)
	if u := send(c, "GET", "/api/me", nil, 200)["user"].(obj); u["mustChange"] != true {
		t.Errorf("belum ditandai: %v", u)
	}
	send(c, "PUT", "/api/password", obj{"password": "pendek"}, 422)
	send(c, "PUT", "/api/password", obj{"password": first}, 422)
	other := enter("sari.k", first)
	send(c, "PUT", "/api/password", obj{"password": "password-sendiri"}, 200)
	send(c, "GET", "/api/villa", nil, 200)
	send(other, "GET", "/api/villa", nil, 401) // perangkat lain diputus
	send(c, "PUT", "/api/password", obj{"password": "password-lagi-1"}, 409)
	send(c, "GET", "/api/pengguna", nil, 403) // bukan Admin
	send(c, "POST", "/api/pengguna", good, 403)

	// Dari pegawai: data pegawai dipakai, dan yang kosong dilengkapi.
	send(root, "POST", "/api/karyawan", obj{"name": "Raka", "phone": "081200000001", "owner": true}, 200)
	id := count(t, db, `SELECT id FROM employees`)
	link := obj{"username": "raka", "role": "Admin", "employeeId": id, "name": "Nama Lain", "phone": "081299999999", "email": "raka@contoh.com", "password": first}
	send(root, "POST", "/api/pengguna", link, 200)
	link["username"] = "raka2"
	send(root, "POST", "/api/pengguna", link, 422) // satu pegawai satu akun
	if a := find("raka"); a["name"] != "Raka" || a["phone"] != "+6281200000001" || a["email"] != "raka@contoh.com" {
		t.Errorf("data pegawai: %v", a)
	}
	employee := func() obj {
		t.Helper()
		return send(root, "GET", "/api/karyawan", nil, 200)["employees"].([]any)[0].(obj)
	}
	e := employee()
	if e["email"] != "raka@contoh.com" || e["username"] != "raka" {
		t.Errorf("pegawai: %v", e)
	}
	save := func(who *http.Cookie, change obj, want int) {
		t.Helper()
		e := employee()
		for k, v := range change {
			e[k] = v
		}
		send(who, "PUT", "/api/karyawan/"+jsonNum(e["id"]), e, want)
	}
	save(root, obj{"email": "sari@contoh.com"}, 422) // dipakai akun lain
	save(root, obj{"email": "baru@contoh.com", "name": "Raka P"}, 200)
	boss := enter("baru@contoh.com", first)
	if a := find("raka"); a["name"] != "Raka P" {
		t.Errorf("nama ikut pegawai: %v", a)
	}
	send(boss, "PUT", "/api/password", obj{"password": "password-raka"}, 200)

	// Admin mengelola akun lain, tapi tidak mengunci dirinya sendiri.
	me := find("raka")
	send(boss, "PUT", at("raka", "/aktif"), obj{"active": false, "version": me["version"]}, 422)
	send(boss, "PUT", at("raka", ""), obj{"username": "raka", "role": "Finance", "version": me["version"]}, 422)
	send(boss, "PUT", at("raka", ""), obj{"username": "raka.p", "role": "Admin", "version": me["version"]}, 200)
	save(boss, obj{"active": false}, 422)
	save(c, obj{"active": false}, 422) // bukan Admin
	sari := find("sari.k")
	send(boss, "PUT", at("sari.k", ""), obj{"username": "sari.k", "role": "Operasional", "version": sari["version"]}, 422) // nama wajib
	send(boss, "PUT", at("sari.k", "/password"), obj{"password": "password-awal-2", "version": 99}, 409)
	send(boss, "PUT", at("sari.k", "/password"), obj{"password": "password-awal-2", "version": sari["version"]}, 200)
	send(c, "GET", "/api/villa", nil, 401)
	c = enter("sari.k", "password-awal-2")
	send(boss, "PUT", at("sari.k", "/aktif"), obj{"active": false, "version": find("sari.k")["version"]}, 200)
	send(c, "GET", "/api/me", nil, 401)
	if w := login(h, "sari.k", "password-awal-2", false); w.Code != 401 {
		t.Errorf("akun nonaktif masih bisa masuk: %d", w.Code)
	}
	send(boss, "PUT", at("sari.k", "/aktif"), obj{"active": true, "version": find("sari.k")["version"]}, 200)

	// Pegawai nonaktif: akunnya ikut nonaktif, dan tidak bisa diaktifkan sendiri.
	save(root, obj{"active": false}, 200)
	send(boss, "GET", "/api/me", nil, 401)
	send(root, "PUT", at("raka.p", "/aktif"), obj{"active": true, "version": find("raka.p")["version"]}, 422)
	save(root, obj{"active": true}, 200)
	if find("raka.p")["active"] != false {
		t.Error("akun tidak boleh aktif sendiri")
	}
	send(root, "PUT", at("raka.p", "/aktif"), obj{"active": true, "version": find("raka.p")["version"]}, 200)
	if n := count(t, db, `SELECT count(*) FROM auth_log WHERE actor_id IS NOT NULL AND event = 'akun_dibuat'`); n != 2 {
		t.Errorf("catatan akun dibuat: %d", n)
	}
	_ = auth
}
