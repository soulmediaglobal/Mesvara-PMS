package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// Profil Super Admin hanya untuk r00t. Akun lain, termasuk Admin, tidak bisa melihat, membuka, atau menebaknya.
func TestSuperAdminTertutup(t *testing.T) {
	db, do, path, _ := setupUnit(t)
	mustExec(t, db, `TRUNCATE employees, candidates, candidate_files CASCADE`)
	mustExec(t, db, `UPDATE users SET role = 'super_admin', name = NULL, email = 'r00t@contoh.com' WHERE username = 'r00t'`)
	mustExec(t, db, `INSERT INTO positions (name) VALUES ('Posisi Rahasia') ON CONFLICT DO NOTHING`)
	mustExec(t, db, `INSERT INTO employees (name, email, user_id, super) SELECT 'Orang Rahasia', email, id, TRUE FROM users WHERE username = 'r00t'`)
	mustExec(t, db, `INSERT INTO employees (name) VALUES ('Biasa Saja')`)
	mustExec(t, db, `INSERT INTO candidate_files (file_name, content_type, created_by) SELECT n, 'image/jpeg', (SELECT id FROM users WHERE username = 'r00t') FROM unnest(ARRAY['a.jpg', 'b.jpg']) n`)
	mustExec(t, db, `UPDATE employees SET photo_id = (SELECT id FROM candidate_files WHERE file_name = 'a.jpg') WHERE super`)
	mustExec(t, db, `INSERT INTO employee_documents (file_id, employee_id, kind, pos) SELECT f.id, e.id, 'ktp', 0 FROM candidate_files f, employees e WHERE f.file_name = 'b.jpg' AND e.super`)
	t.Cleanup(func() {
		mustExec(t, db, `TRUNCATE employees, candidates, candidate_files, sessions CASCADE`)
		mustExec(t, db, `DELETE FROM positions WHERE name = 'Posisi Rahasia'`)
		mustExec(t, db, `UPDATE users SET role = 'super_admin' WHERE username = 'r00t'`)
		mustExec(t, db, `DELETE FROM auth_log WHERE user_id IN (SELECT id FROM users WHERE username LIKE 'tutup-%')`)
		mustExec(t, db, `DELETE FROM users WHERE username LIKE 'tutup-%'`)
	})
	id := count(t, db, `SELECT id FROM employees WHERE super`)
	photo := count(t, db, `SELECT id FROM candidate_files WHERE file_name = 'a.jpg'`)
	doc := count(t, db, `SELECT id FROM candidate_files WHERE file_name = 'b.jpg'`)
	own := "/api/karyawan/" + jsonNum(float64(id))

	// r00t: terlihat dan bisa diubah, tanpa masuk daftar orang, dan tetap Super Admin.
	form := func(more obj) obj {
		out := obj{"name": "Orang Rahasia", "phone": "0812 1111 2222", "email": "r00t@contoh.com", "active": false, "owner": true, "version": 1, "positionId": count(t, db, `SELECT id FROM positions WHERE name = 'Posisi Rahasia'`)}
		for k, v := range more {
			out[k] = v
		}
		return out
	}
	if code, out := do("PUT", own, form(nil)); code != 200 {
		t.Fatalf("simpan: %d %v", code, out)
	}
	if n := count(t, db, `SELECT count(*) FROM employees WHERE super AND active AND NOT owner AND person_id IS NULL AND phone = '+6281211112222'`); n != 1 {
		t.Error("profilnya berubah tipe, nonaktif, atau masuk daftar orang")
	}
	if n := count(t, db, `SELECT count(*) FROM people WHERE name = 'Orang Rahasia'`); n != 0 {
		t.Error("namanya masuk pilihan orang")
	}
	if _, out := do("GET", "/api/karyawan", nil); len(out["employees"].([]any)) != 2 {
		t.Errorf("daftar r00t: %v", out["employees"])
	}
	_, out := do("GET", path, nil)
	if code, out := do("PUT", path+"/tim", obj{"team": []obj{{"role": "PIC Utama", "employeeId": id}}, "version": out["property"].(obj)["version"]}); code != 422 {
		t.Errorf("ditugaskan: %d %v", code, out)
	}
	if code, _ := do("POST", "/api/karyawan", obj{"name": "Palsu", "super": true}); code != 200 || count(t, db, `SELECT count(*) FROM employees WHERE super`) != 1 {
		t.Error("tipe Super Admin bisa dibuat dari form")
	}

	auth := newAuth(db)
	h := (&server{auth: auth, files: dirStore(t.TempDir())}).handler()
	for n, role := range []string{adminRole, "Finance", "Operasional"} {
		name := "tutup-" + jsonNum(float64(n))
		mustExec(t, db, `INSERT INTO users (username, role, password_hash) VALUES ('`+name+`', '`+role+`', 'x')`)
		if err := auth.SetPassword(t.Context(), name, goodPassword); err != nil {
			t.Fatal(err)
		}
		cookie := login(h, name, goodPassword, false).Result().Cookies()[0]
		send := func(method, to string) *httptest.ResponseRecorder {
			r := httptest.NewRequest(method, to, strings.NewReader(`{}`))
			r.AddCookie(cookie)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			return w
		}
		secret := []string{"Orang Rahasia", "81211112222", "r00t@contoh.com"}
		for _, to := range []string{"/api/karyawan", "/api/pengguna", "/api/pilihan", path, "/api/kandidat", "/api/property"} {
			body := send("GET", to).Body.String()
			for _, s := range secret {
				if strings.Contains(body, s) {
					t.Errorf("%s, %s memuat %q", role, to, s)
				}
			}
		}
		for _, to := range []string{"GET " + own + "/foto", "GET " + own + "/gaji", "GET " + own + "/dokumen", "PUT " + own, "PUT " + own + "/foto", "PUT " + own + "/gaji", "PUT " + own + "/dokumen", "GET /api/berkas/" + jsonNum(float64(photo)), "GET /api/berkas/" + jsonNum(float64(doc)), "GET /api/karyawan/00" + jsonNum(float64(id)) + "/gaji"} {
			method, where, _ := strings.Cut(to, " ")
			if w := send(method, where); w.Code != 404 && w.Code != 403 || role == adminRole && w.Code != 404 {
				t.Errorf("%s, %s: %d %s", role, to, w.Code, w.Body)
			}
		}
		if role != "Operasional" && strings.Contains(send("GET", "/api/karyawan").Body.String(), `"name":"Posisi Rahasia","active":1`) {
			t.Errorf("%s melihat posisi itu dipakai", role)
		}
	}
}
