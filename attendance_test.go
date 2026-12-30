package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// Absen: jam server, selfie dan lokasi wajib, tanda di luar lokasi, koreksi Admin, dan siapa yang boleh melihat.
func TestAbsen(t *testing.T) {
	db, _, _ := setup(t)
	clean := func() {
		mustExec(t, db, `TRUNCATE employees, attendance_places, sessions CASCADE`)
		mustExec(t, db, `UPDATE attendance_settings SET start_time = '08:00', end_time = '17:00', updated_by = NULL`)
		mustExec(t, db, `UPDATE users SET updated_by = NULL`)
		mustExec(t, db, `DELETE FROM auth_log WHERE user_id IN (SELECT id FROM users WHERE username LIKE 'absen-%') OR actor_id IN (SELECT id FROM users WHERE username LIKE 'absen-%')`)
		mustExec(t, db, `DELETE FROM users WHERE username LIKE 'absen-%'`)
		mustExec(t, db, `UPDATE users SET role = 'super_admin' WHERE username = 'r00t'`)
	}
	clean()
	t.Cleanup(clean)
	auth, dir := newAuth(db), t.TempDir()
	h := (&server{auth: auth, files: dirStore(dir)}).handler()
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 40, 40)), nil); err != nil {
		t.Fatal(err)
	}
	type sender func(method, to string, body any, meta obj) (int, obj)
	enter := func(name, role, employee string) sender {
		if name != "r00t" {
			mustExec(t, db, `INSERT INTO users (username, role, password_hash) VALUES ('`+name+`', '`+role+`', 'x')`)
			if err := auth.SetPassword(t.Context(), name, goodPassword); err != nil {
				t.Fatal(err)
			}
		}
		if employee != "" {
			mustExec(t, db, `INSERT INTO employees (name, status, super, user_id) SELECT '`+employee+`', 'Tetap', role = 'super_admin', id FROM users WHERE username = '`+name+`'`)
		}
		cookie := login(h, name, goodPassword, false).Result().Cookies()[0]
		return func(method, to string, body any, meta obj) (int, obj) {
			t.Helper()
			var raw []byte
			switch b := body.(type) {
			case []byte:
				raw = b
			default:
				raw, _ = json.Marshal(b)
			}
			r := httptest.NewRequest(method, to, bytes.NewReader(raw))
			r.AddCookie(cookie)
			if meta != nil {
				b, _ := json.Marshal(meta)
				r.Header.Set("X-Absen", string(b))
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			var out obj
			json.Unmarshal(w.Body.Bytes(), &out)
			return w.Code, out
		}
	}
	root := enter("r00t", "", "Pemilik Sistem")
	admin := enter("absen-admin", adminRole, "Ayu Admin")
	staff := enter("absen-staf", "Staf Lain", "Budi Staf")
	other := enter("absen-lain", "Cleaning Service", "Cici Lain")
	finance := enter("absen-fin", "Finance", "")
	at := func(kind string) obj {
		return obj{"kind": kind, "lat": -7.76, "lng": 110.37, "accuracy": 12.4, "deviceAt": time.Now().Format(time.RFC3339)}
	}
	with := func(o obj, more obj) obj {
		for k, v := range more {
			o[k] = v
		}
		return o
	}
	files := func() int {
		list, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}

	// Yang tidak lengkap ditolak, dan tidak meninggalkan file.
	for name, c := range map[string]struct {
		body any
		meta obj
		want int
	}{
		"tanpa lokasi":      {photo.Bytes(), obj{"kind": "masuk"}, 422},
		"titik nol":         {photo.Bytes(), with(at("masuk"), obj{"lat": 0, "lng": 0}), 422},
		"di luar bumi":      {photo.Bytes(), with(at("masuk"), obj{"lat": 91}), 422},
		"tanpa selfie":      {[]byte{}, at("masuk"), 422},
		"bukan foto":        {[]byte("halo"), at("masuk"), 422},
		"tanpa keterangan":  {photo.Bytes(), nil, 400},
		"jenis lain":        {photo.Bytes(), at("istirahat"), 422},
		"pulang sebelum in": {photo.Bytes(), at("pulang"), 422},
	} {
		if code, out := staff("POST", "/api/me/absen", c.body, c.meta); code != c.want {
			t.Errorf("%s: %d %v", name, code, out)
		}
	}
	if n := count(t, db, `SELECT count(*) FROM attendance_marks`); n != 0 || files() != 0 {
		t.Errorf("tercatat %d absen, %d file", n, files())
	}

	if _, out := staff("GET", "/api/me/absen", nil, nil); out["linked"] != true || out["required"] != true || out["next"] != "masuk" || len(out["days"].([]any)) != 5 {
		t.Errorf("sebelum absen: %v", out)
	}
	if _, out := root("GET", "/api/me/absen", nil, nil); out["linked"] != true || out["required"] != false {
		t.Errorf("r00t tidak boleh terkunci: %v", out)
	}
	if _, out := finance("GET", "/api/me/absen", nil, nil); out["linked"] != false || out["required"] != false {
		t.Errorf("tanpa data karyawan: %v", out)
	}
	if code, _ := finance("POST", "/api/me/absen", photo.Bytes(), at("masuk")); code != 422 || files() != 0 {
		t.Errorf("tanpa data karyawan: %d, %d file", code, files())
	}

	// Jam HP yang dimundurkan 2 jam tidak dipakai, hanya ditandai. Lokasinya belum diatur, jadi belum bisa dinilai.
	code, out := staff("POST", "/api/me/absen", photo.Bytes(), with(at("masuk"), obj{"deviceAt": time.Now().Add(-2 * time.Hour).Format(time.RFC3339)}))
	if code != 200 || out["next"] != "pulang" {
		t.Fatalf("absen masuk: %d %v", code, out)
	}
	in := out["days"].([]any)[0].(obj)["in"].(obj)
	if in["clockOff"] != -120.0 || in["outside"] != nil || in["photo"] != true || in["lat"] != nil {
		t.Errorf("tanda absen masuk: %v", in)
	}
	if n := count(t, db, `SELECT count(*) FROM attendance_marks WHERE abs(extract(epoch FROM now() - at)) < 60`); n != 1 {
		t.Error("jamnya bukan jam server")
	}
	if code, _ := staff("POST", "/api/me/absen", photo.Bytes(), at("masuk")); code != 422 || files() != 1 {
		t.Errorf("absen dobel: %d, %d file", code, files())
	}

	// Titik lokasi, lalu absen di dalam dan di luarnya.
	place := obj{"name": "Villa Uji", "lat": -7.76, "lng": 110.37, "radius": 100}
	if code, out := admin("POST", "/api/absen/lokasi", place, nil); code != 200 || len(out["places"].([]any)) != 1 {
		t.Fatalf("lokasi: %d %v", code, out)
	}
	if code, _ := admin("POST", "/api/absen/lokasi", with(obj{"name": "villa uji"}, obj{"lat": 1, "lng": 1, "radius": 100}), nil); code != 422 {
		t.Errorf("nama kembar: %d", code)
	}
	for text, want := range map[string]int{"-7.8, 110.4": 200, "https://www.google.com/maps/place/X/@-7.8,110.4,17z": 200, "bukan titik": 422, "https://contoh.com/x": 422, "0, 0": 422} {
		if code, out := admin("POST", "/api/absen/lokasi", obj{"name": "Dari teks", "point": text, "radius": 200}, nil); code != want {
			t.Errorf("titik %q: %d %v", text, code, out)
		}
		mustExec(t, db, `DELETE FROM attendance_places WHERE name = 'Dari teks'`)
	}
	if code, _ := admin("POST", "/api/absen/lokasi", obj{"name": "Tanpa titik", "radius": 100}, nil); code != 422 {
		t.Errorf("tanpa titik: %d", code)
	}
	_, out = other("POST", "/api/me/absen", photo.Bytes(), with(at("masuk"), obj{"lat": -7.7615})) // sekitar 167 m, GPS meleset 12 m
	if m := out["days"].([]any)[0].(obj)["in"].(obj); m["outside"] != true || m["place"] != "Villa Uji" || m["distance"].(float64) < 160 || m["distance"].(float64) > 175 {
		t.Errorf("di luar lokasi: %v", m)
	}
	_, out = staff("POST", "/api/me/absen", photo.Bytes(), with(at("pulang"), obj{"lat": -7.7605}))
	if m := out["days"].([]any)[0].(obj)["out"].(obj); m["outside"] != false || out["next"] != "" {
		t.Errorf("di lokasi: %v", out)
	}

	// Siapa yang boleh melihat.
	mine := jsonNum(float64(count(t, db, `SELECT m.id FROM attendance_marks m JOIN employees e ON e.id = m.employee_id WHERE e.name = 'Budi Staf' AND kind = 'masuk'`)))
	root("POST", "/api/me/absen", photo.Bytes(), at("masuk"))
	hers := jsonNum(float64(count(t, db, `SELECT m.id FROM attendance_marks m JOIN employees e ON e.id = m.employee_id WHERE e.super`)))
	for _, c := range []struct {
		name string
		as   sender
		to   string
		want int
	}{{"sendiri", staff, mine, 200}, {"orang lain", other, mine, 404}, {"Finance", finance, mine, 404}, {"Admin", admin, mine, 200}, {"r00t", root, mine, 200}, {"Admin ke r00t", admin, hers, 404}, {"r00t sendiri", root, hers, 200}} {
		if code, _ := c.as("GET", "/api/me/absen/"+c.to+"/foto", nil, nil); code != c.want {
			t.Errorf("selfie, %s: %d", c.name, code)
		}
	}
	for name, as := range map[string]sender{"staf": staff, "Finance": finance, "Cleaning Service": other} {
		for _, r := range []string{"GET /api/absen", "PUT /api/absen", "PUT /api/absen/keterangan", "PUT /api/absen/surat", "PUT /api/absen/jam-kerja", "POST /api/absen/lokasi", "PUT /api/absen/lokasi/1", "DELETE /api/absen/lokasi/1"} {
			method, to, _ := strings.Cut(r, " ")
			if code, _ := as(method, to, obj{}, nil); code != 403 {
				t.Errorf("%s %s: %d", name, r, code)
			}
		}
	}
	names := func(out obj) string {
		list := []string{}
		for _, r := range out["rows"].([]any) {
			list = append(list, r.(obj)["name"].(string))
		}
		return strings.Join(list, ", ")
	}
	if _, out := admin("GET", "/api/absen", nil, nil); names(out) != "Ayu Admin, Budi Staf, Cici Lain" {
		t.Errorf("daftar Admin: %s", names(out))
	}
	if _, out := root("GET", "/api/absen", nil, nil); names(out) != "Ayu Admin, Budi Staf, Cici Lain, Pemilik Sistem" {
		t.Errorf("daftar r00t: %s", names(out))
	}
	if code, _ := admin("GET", "/api/absen?tanggal=2100-01-01", nil, nil); code != 400 {
		t.Errorf("tanggal yang belum tiba: %d", code)
	}

	// Koreksi: wajib beralasan, jam aslinya tetap ada, dan pulang tidak boleh sebelum masuk.
	id := func(name string) int { return count(t, db, `SELECT id FROM employees WHERE name = '`+name+`'`) }
	yesterday := time.Now().In(wib).AddDate(0, 0, -1).Format(time.DateOnly)
	fix := func(more obj) obj {
		return with(obj{"employeeId": id("Budi Staf"), "date": yesterday, "kind": "masuk", "time": "08:05", "reason": "HP mati"}, more)
	}
	for _, c := range []struct {
		name string
		body obj
		want int
	}{
		{"tanpa alasan", fix(obj{"reason": " "}), 422}, {"jam salah", fix(obj{"time": "25:00"}), 422}, {"pulang dulu", fix(obj{"kind": "pulang"}), 422},
		{"masuk", fix(nil), 200}, {"pulang lebih awal", fix(obj{"kind": "pulang", "time": "07:00"}), 422}, {"pulang", fix(obj{"kind": "pulang", "time": "17:10"}), 200},
		{"masuk sesudah pulang", fix(obj{"time": "18:00"}), 422}, {"hapus masuk duluan", fix(obj{"time": ""}), 422}, {"hapus pulang", fix(obj{"kind": "pulang", "time": ""}), 200},
		{"belum lewat", fix(obj{"date": time.Now().In(wib).AddDate(0, 0, 1).Format(time.DateOnly)}), 422},
		{"profil r00t", fix(obj{"employeeId": id("Pemilik Sistem")}), 404},
	} {
		if code, out := admin("PUT", "/api/absen", c.body, nil); code != c.want {
			t.Errorf("koreksi %s: %d %v", c.name, code, out)
		}
	}
	mustExec(t, db, `UPDATE attendance_marks SET work_date = work_date - 3, at = at - interval '3 days', device_at = at - interval '3 days' WHERE id = `+mine+` OR (kind = 'pulang' AND file_name IS NOT NULL)`)
	past := time.Now().In(wib).AddDate(0, 0, -3).Format(time.DateOnly)
	if code, out := admin("PUT", "/api/absen", fix(obj{"date": past, "time": "00:01"}), nil); code != 200 {
		t.Errorf("koreksi yang ada selfienya: %d %v", code, out)
	} else {
		for _, r := range out["rows"].([]any) {
			if r := r.(obj); r["name"] == "Budi Staf" {
				if m := r["in"].(obj); m["clock"] != "00:01" || m["original"] == nil || m["photo"] != true || m["reason"] != "HP mati" || m["by"] != "Ayu Admin" {
					t.Errorf("hasil koreksi: %v", m)
				}
			}
		}
	}
	if code, _ := admin("PUT", "/api/absen", fix(obj{"date": past, "kind": "pulang", "time": ""}), nil); code != 422 {
		t.Errorf("menghapus yang ada selfienya: %d", code)
	}

	// Tab Kehadiran: Admin lengkap, Finance hanya jamnya, yang lain ditutup, dan profil r00t hanya untuk r00t.
	mustExec(t, db, `DELETE FROM attendance_marks WHERE employee_id = `+jsonNum(float64(id("Budi Staf"))))
	for _, c := range [][3]string{{"2026-01-31", "masuk", "08:00"}, {"2026-02-01", "masuk", "08:10"}, {"2026-02-01", "pulang", "17:00"}, {"2026-02-28", "masuk", "07:50"}} {
		if code, out := admin("PUT", "/api/absen", fix(obj{"date": c[0], "kind": c[1], "time": c[2]}), nil); code != 200 {
			t.Fatalf("isi %v: %d %v", c, code, out)
		}
	}
	mustExec(t, db, `UPDATE attendance_marks SET file_name = 'x.jpg', lat = 1, lng = 1, accuracy = 5, place = 'Villa Uji', distance = 900, outside = TRUE WHERE work_date = '2026-02-01'`)
	tab := "/api/karyawan/" + jsonNum(float64(id("Budi Staf"))) + "/absen"
	code, out = admin("GET", tab+"?bulan=2026-02", nil, nil)
	if code != 200 || out["first"] != "2026-01" || len(out["days"].([]any)) != 28 {
		t.Fatalf("Kehadiran: %d %v", code, out)
	}
	if d := out["days"].([]any); d[0].(obj)["date"] != "2026-02-28" || d[0].(obj)["out"] != nil || d[1].(obj)["in"] != nil || d[27].(obj)["in"].(obj)["outside"] != true || d[27].(obj)["in"].(obj)["photo"] != true {
		t.Errorf("Kehadiran, isi: %v", d)
	}
	_, out = finance("GET", tab+"?bulan=2026-02", nil, nil)
	if m := out["days"].([]any)[27].(obj)["in"].(obj); m["clock"] != "08:10" || m["photo"] != false || m["place"] != "" || m["outside"] != nil || m["distance"] != nil || m["reason"] != nil || m["lat"] != nil {
		t.Errorf("Kehadiran untuk Finance: %v", m)
	}
	for _, c := range []struct {
		name string
		as   sender
		to   string
		want int
	}{{"staf", staff, tab, 403}, {"Cleaning Service", other, tab, 403}, {"bulan salah", admin, tab + "?bulan=2026-13", 400}, {"tidak ada", admin, "/api/karyawan/999999/absen", 404},
		{"Admin ke r00t", admin, "/api/karyawan/" + jsonNum(float64(id("Pemilik Sistem"))) + "/absen", 404}, {"Finance ke r00t", finance, "/api/karyawan/" + jsonNum(float64(id("Pemilik Sistem"))) + "/absen", 404},
		{"r00t", root, "/api/karyawan/" + jsonNum(float64(id("Pemilik Sistem"))) + "/absen", 200}} {
		if code, _ := c.as("GET", c.to, nil, nil); code != c.want {
			t.Errorf("Kehadiran, %s: %d", c.name, code)
		}
	}

	// Jam kerja, dan semuanya masuk log dengan nama orangnya.
	if code, _ := admin("PUT", "/api/absen/jam-kerja", obj{"start": "09:00", "end": "08:00"}, nil); code != 422 {
		t.Errorf("jam kerja terbalik: %d", code)
	}
	if code, out := admin("PUT", "/api/absen/jam-kerja", obj{"start": "09:00", "end": "18:00"}, nil); code != 200 || out["hours"].(obj)["end"] != "18:00" {
		t.Errorf("jam kerja: %d %v", code, out)
	}
	if n := count(t, db, `SELECT count(*) FROM audit_log WHERE place = 'Karyawan › Absen › Koreksi' AND subject LIKE '%Budi Staf%' AND username = 'absen-admin'`); n != 8 {
		t.Errorf("koreksi di log: %d", n)
	}
	if n := count(t, db, `SELECT count(*) FROM audit_log WHERE subject = 'Rincian gagal dibaca'`); n != 0 {
		t.Errorf("%d rincian log gagal dibaca", n)
	}
	if code, out := admin("DELETE", "/api/absen/lokasi/"+jsonNum(float64(count(t, db, `SELECT id FROM attendance_places`))), nil, nil); code != 200 || len(out["places"].([]any)) != 0 {
		t.Errorf("hapus lokasi: %d %v", code, out)
	}
}

// Pulang sesudah tengah malam tetap ikut hari masuknya, sampai jam 5 pagi.
func TestHariKerja(t *testing.T) {
	db, _, _ := setup(t)
	mustExec(t, db, `TRUNCATE employees CASCADE`)
	t.Cleanup(func() { mustExec(t, db, `TRUNCATE employees CASCADE`) })
	mustExec(t, db, `INSERT INTO employees (name) VALUES ('Malam')`)
	id := int64(count(t, db, `SELECT id FROM employees`))
	add := func(date, kind, at string) {
		mustExec(t, db, `INSERT INTO attendance_marks (employee_id, work_date, kind, at, reason) SELECT id, '`+date+`', '`+kind+`', '`+at+`', 'uji' FROM employees`)
	}
	day := func(now string) string {
		at, err := time.ParseInLocation("2006-01-02 15:04", now, wib)
		if err != nil {
			t.Fatal(err)
		}
		date, err := workDayAt(t.Context(), db, id, at)
		if err != nil {
			t.Fatal(err)
		}
		return date
	}
	if got := day("2026-12-02 01:00"); got != "2026-12-02" {
		t.Errorf("tanpa absen kemarin: %s", got)
	}
	add("2026-12-01", "masuk", "2026-12-01 14:00+07")
	for now, want := range map[string]string{"2026-12-01 23:00": "2026-12-01", "2026-12-02 01:00": "2026-12-01", "2026-12-02 05:00": "2026-12-02"} {
		if got := day(now); got != want {
			t.Errorf("%s: %s, mau %s", now, got, want)
		}
	}
	add("2026-12-01", "pulang", "2026-12-02 01:30+07")
	if got := day("2026-12-02 02:00"); got != "2026-12-02" {
		t.Errorf("sesudah pulang: %s", got)
	}
}
