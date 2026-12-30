package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

// Keterangan hari: mengisi, menimpa, menghapus, surat dokter, dan siapa yang boleh melihat apa.
func TestKeteranganHari(t *testing.T) {
	db, _, _ := setup(t)
	clean := func() {
		mustExec(t, db, `TRUNCATE employees, sessions CASCADE`)
		mustExec(t, db, `DELETE FROM auth_log WHERE user_id IN (SELECT id FROM users WHERE username LIKE 'ket-%') OR actor_id IN (SELECT id FROM users WHERE username LIKE 'ket-%')`)
		mustExec(t, db, `DELETE FROM users WHERE username LIKE 'ket-%'`)
	}
	clean()
	t.Cleanup(clean)
	auth, dir := newAuth(db), t.TempDir()
	h := (&server{auth: auth, files: dirStore(dir)}).handler()
	type sender func(method, to string, body any, header string) (int, obj)
	enter := func(name, role, employee string) sender {
		mustExec(t, db, `INSERT INTO users (username, role, password_hash) VALUES ('`+name+`', '`+role+`', 'x')`)
		if err := auth.SetPassword(t.Context(), name, goodPassword); err != nil {
			t.Fatal(err)
		}
		mustExec(t, db, `INSERT INTO employees (name, status, user_id) SELECT '`+employee+`', 'Tetap', id FROM users WHERE username = '`+name+`'`)
		cookie := login(h, name, goodPassword, false).Result().Cookies()[0]
		return func(method, to string, body any, header string) (int, obj) {
			t.Helper()
			raw, ok := body.([]byte)
			if !ok {
				raw, _ = json.Marshal(body)
			}
			r := httptest.NewRequest(method, to, bytes.NewReader(raw))
			r.AddCookie(cookie)
			r.Header.Set("X-Surat", header)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			var out obj
			json.Unmarshal(w.Body.Bytes(), &out)
			return w.Code, out
		}
	}
	admin, staff, finance := enter("ket-admin", adminRole, "Ayu"), enter("ket-staf", "Staf Lain", "Budi"), enter("ket-fin", "Finance", "Fifi")
	budi := count(t, db, `SELECT id FROM employees WHERE name = 'Budi'`)
	today := time.Now().In(wib)
	day := func(n int) string { return today.AddDate(0, 0, n).Format(time.DateOnly) }
	set := func(from, until int, kind string) obj {
		return obj{"employeeId": budi, "date": day(from), "until": day(until), "kind": kind, "note": "Catatan rahasia"}
	}
	files := func() int {
		list, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	for _, c := range []struct {
		name string
		body obj
		want int
	}{{"terbalik", set(0, -1, "sakit"), 422}, {"terlalu panjang", set(-40, -1, "cuti"), 422}, {"terlalu jauh", set(400, 400, "cuti"), 422}, {"jenis lain", set(0, 0, "bolos"), 422},
		{"hapus yang tidak ada", set(0, 0, ""), 404}, {"karyawan tidak ada", obj{"employeeId": 999999, "date": day(0), "kind": "izin"}, 404},
		{"sakit 3 hari", set(-3, -1, "sakit"), 200}, {"cuti nanti", set(20, 22, "cuti"), 200}} {
		if code, out := admin("PUT", "/api/absen/keterangan", c.body, ""); code != c.want {
			t.Errorf("%s: %d %v", c.name, code, out)
		}
	}

	// Yang hari ini ada keterangannya tidak terkunci, tapi tetap boleh absen.
	if _, out := staff("GET", "/api/me/absen", nil, ""); out["required"] != true {
		t.Errorf("sebelum ada keterangan: %v", out)
	}
	admin("PUT", "/api/absen/keterangan", set(0, 0, "libur"), "")
	if _, out := staff("GET", "/api/me/absen", nil, ""); out["required"] != false || out["next"] != "masuk" || out["days"].([]any)[1].(obj)["status"].(obj)["kind"] != "sakit" {
		t.Errorf("sesudah ada keterangan: %v", out)
	}

	// Satu surat untuk tiga hari. Filenya baru dihapus kalau tidak dipakai hari mana pun.
	head := func(from, until int) string {
		b, _ := json.Marshal(obj{"employeeId": budi, "date": day(from), "until": day(until)})
		return string(b)
	}
	if code, _ := admin("PUT", "/api/absen/surat", photoBytes(20), head(0, 0)); code != 404 || files() != 0 {
		t.Errorf("surat untuk hari libur: %d, %d file", code, files())
	}
	if code, out := admin("PUT", "/api/absen/surat", photoBytes(20), head(-3, -1)); code != 200 || files() != 1 {
		t.Fatalf("surat: %d %v, %d file", code, out, files())
	}
	letter := "/api/me/absen/" + jsonNum(float64(count(t, db, `SELECT id FROM attendance_days WHERE letter IS NOT NULL ORDER BY work_date LIMIT 1`))) + "/surat"
	for name, c := range map[string]struct {
		as   sender
		want int
	}{"Admin": {admin, 200}, "sendiri": {staff, 200}, "Finance": {finance, 404}} {
		if code, _ := c.as("GET", letter, nil, ""); code != c.want {
			t.Errorf("surat dibuka %s: %d", name, code)
		}
	}
	admin("PUT", "/api/absen/keterangan", set(-1, -1, "izin"), "")
	if files() != 1 {
		t.Error("surat terhapus padahal masih dipakai")
	}
	admin("PUT", "/api/absen/keterangan", set(-3, -2, ""), "")
	if files() != 0 || count(t, db, `SELECT count(*) FROM attendance_days WHERE letter IS NOT NULL`) != 0 {
		t.Errorf("surat yang tidak dipakai masih ada: %d file", files())
	}

	// Kehadiran: Finance mendapat jenisnya saja, dan bulan cuti yang belum tiba bisa dibuka.
	admin("PUT", "/api/absen/keterangan", set(-1, -1, "sakit"), "")
	tab := "/api/karyawan/" + jsonNum(float64(budi)) + "/absen?bulan=" + day(-1)[:7]
	find := func(out obj) obj {
		for _, d := range out["days"].([]any) {
			if d.(obj)["date"] == day(-1) {
				return d.(obj)["status"].(obj)
			}
		}
		return nil
	}
	if _, out := admin("GET", tab, nil, ""); find(out)["note"] != "Catatan rahasia" || out["last"] != day(22)[:7] {
		t.Errorf("Kehadiran untuk Admin: %v", out)
	}
	if _, out := finance("GET", tab, nil, ""); find(out)["kind"] != "sakit" || len(find(out)) != 1 {
		t.Errorf("Kehadiran untuk Finance: %v", out)
	}
	if code, out := admin("GET", "/api/absen?tanggal="+day(21), nil, ""); code != 200 {
		t.Errorf("tanggal cuti nanti: %d %v", code, out)
	}
	if n := count(t, db, `SELECT count(*) FROM audit_log WHERE subject = 'Rincian gagal dibaca'`); n != 0 {
		t.Errorf("%d rincian log gagal dibaca", n)
	}
}
