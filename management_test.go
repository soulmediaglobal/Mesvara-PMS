package main

import (
	"maps"
	"net/http/httptest"
	"testing"
)

func TestDataManajemen(t *testing.T) {
	db, do := setupVilla(t)
	mustExec(t, db, `TRUNCATE management CASCADE`)
	t.Cleanup(func() { db.Exec(`TRUNCATE management CASCADE`) })
	const path = "/api/manajemen"
	put := func(change obj, want int) obj {
		t.Helper()
		in := obj{"name": "Mesvara", "version": 0}
		maps.Copy(in, change)
		code, out := do("PUT", path, in)
		if code != want {
			t.Fatalf("%v: %d %v", change, code, out)
		}
		return out
	}
	if code, out := do("GET", path, nil); code != 200 || out["management"].(obj)["version"] != 0.0 {
		t.Fatalf("kosong: %d %v", code, out)
	}
	for key, bad := range map[string]string{"name": " ", "phone": "+62abc", "email": "bukan", "wilayah": "99.99", "mapUrl": "bukan link"} {
		if out := put(obj{key: bad}, 422); out["fields"].(obj)[key] == nil {
			t.Errorf("%s: %v", key, out)
		}
	}
	// Cukup nama. Yang kedua tanpa versi ditolak, tidak menimpa.
	put(nil, 200)
	put(obj{"name": "Lain"}, 409)
	full := obj{"phone": "+6281574555114", "email": "halo@contoh.com", "wilayah": "34.04.17.2001", "address": "Jl. Mawar 1", "mapUrl": "maps.app.goo.gl/abc",
		"pics": []obj{{"name": "Sari", "phone": "+62081234567890", "email": "sari@contoh.com"}, {"name": " "}, {"name": "Budi"}}, "version": 1}
	m := put(full, 200)["management"].(obj)
	if m["phone"] != "+6281574555114" || m["mapUrl"] != "https://maps.app.goo.gl/abc" || m["version"] != 2.0 || m["updatedBy"] != "r00t" || m["updatedAt"] == nil {
		t.Fatalf("lengkap: %v", m)
	}
	pics := m["pics"].([]any)
	if len(pics) != 2 || pics[0].(obj)["phone"] != "+6281234567890" || pics[1].(obj)["name"] != "Budi" {
		t.Fatalf("PIC: %v", pics)
	}
	put(full, 409)
	// Pesan salah mengikuti urutan di form, termasuk yang kosong. Yang ditolak tidak mengubah apa pun.
	bad := put(obj{"version": 2, "pics": []obj{{}, {"phone": "+6281234567890"}, {"name": "Ani", "phone": "+6281", "email": "bukan"}}}, 422)["fields"].(obj)
	if len(bad) != 3 || bad["pics.1.name"] == nil || bad["pics.2.phone"] == nil || bad["pics.2.email"] == nil {
		t.Fatalf("PIC salah: %v", bad)
	}
	many := []obj{}
	for range 11 {
		many = append(many, obj{"name": "Ani"})
	}
	put(obj{"version": 2, "pics": many}, 422)
	if n := count(t, db, `SELECT count(*) FROM management_pics`); n != 2 {
		t.Fatalf("PIC setelah ditolak: %d", n)
	}
	// Boleh dikosongkan lagi, kecuali nama.
	if m := put(obj{"version": 2}, 200)["management"].(obj); m["phone"] != "" || m["wilayah"] != "" || len(m["pics"].([]any)) != 0 {
		t.Fatalf("dikosongkan: %v", m)
	}
	if n := count(t, db, `SELECT count(*) FROM management`); n != 1 {
		t.Fatalf("baris: %d", n)
	}
}

func TestDataManajemenAkses(t *testing.T) {
	db, _, h := setup(t)
	t.Cleanup(func() { db.Exec(`UPDATE users SET role = 'super_admin' WHERE username = 'r00t'`) })
	for role, want := range map[string]int{"super_admin": 200, "Admin": 200, "Finance": 403, "Operasional": 403, "Staf Lain": 403} {
		mustExec(t, db, `UPDATE users SET role = '`+role+`' WHERE username = 'r00t'`)
		r := httptest.NewRequest("GET", "/api/manajemen", nil)
		r.AddCookie(login(h, "r00t", goodPassword, false).Result().Cookies()[0])
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		wantCode(t, role, w, want)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/manajemen", nil))
	wantCode(t, "tanpa login", w, 401)
}
