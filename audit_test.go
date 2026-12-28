package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Setiap alamat simpan punya tempat, setiap tabel punya trigger, dan setiap kolom punya nama atau sengaja disembunyikan.
func TestLogMencakupSemua(t *testing.T) {
	src, err := os.ReadFile("server.go")
	if err != nil {
		t.Fatal(err)
	}
	routes := map[string]bool{}
	for _, m := range regexp.MustCompile(`"((?:POST|PUT|DELETE|PATCH) /api/[^"]+)"`).FindAllStringSubmatch(string(src), -1) {
		routes[m[1]] = true
		if _, ok := auditPlaces[m[1]]; !ok && !slices.Contains(auditSilent, m[1]) {
			t.Errorf("%s belum ada di auditPlaces", m[1])
		}
	}
	for r, p := range auditPlaces {
		if !routes[r] {
			t.Errorf("%s tidak ada di server.go", r)
		}
		if auditTables[p.main].label == "" {
			t.Errorf("%s: tabel %s tidak dikenal", r, p.main)
		}
		if menu, _, _ := strings.Cut(p.place, " › "); menu != "Ganti Password Awal" && !slices.Contains(auditMenus, menu) {
			t.Errorf("%s: menu %s belum ada di auditMenus", r, menu)
		}
	}
	// Nama dan urutannya harus sama dengan menu di kiri.
	page, err := os.ReadFile("web/src/Dashboard.svelte")
	if err != nil {
		t.Fatal(err)
	}
	last := -1
	for _, menu := range auditMenus {
		at := strings.Index(string(page), "label: '"+menu+"'")
		if at <= last {
			t.Errorf("menu %s tidak ada atau urutannya berbeda di Dashboard.svelte", menu)
		}
		last = at
	}

	db, _, _ := setup(t)
	rows, err := db.Query(`SELECT c.table_name, c.column_name, EXISTS (SELECT 1 FROM pg_trigger g WHERE g.tgname = 'audit_row' AND g.tgrelid = c.table_name::regclass)
		FROM information_schema.columns c JOIN information_schema.tables t USING (table_schema, table_name) WHERE c.table_schema = 'public' AND t.table_type = 'BASE TABLE'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var table, column string
		var watched bool
		if err := rows.Scan(&table, &column, &watched); err != nil {
			t.Fatal(err)
		}
		if skip := slices.Contains(auditSkip, table); skip || !watched {
			if skip == watched {
				t.Errorf("%s: trigger audit_row %v, dikecualikan %v", table, watched, skip)
			}
			continue
		}
		if auditTables[table].label == "" {
			t.Errorf("%s belum ada di auditTables", table)
		}
		_, own := auditColumns[table+"."+column]
		_, common := auditColumns[column]
		if !own && !common {
			t.Errorf("%s.%s belum ada di auditColumns", table, column)
		}
	}
}

func TestLogAktivitas(t *testing.T) {
	db, auth, h := setup(t)
	clean := func() {
		mustExec(t, db, `TRUNCATE sessions, login_attempts, auth_log, audit_log`)
		mustExec(t, db, `DELETE FROM social_password_views`)
		mustExec(t, db, `DELETE FROM social_accounts WHERE username = 'mesvara'`) // bukan TRUNCATE CASCADE, karena property_options ikut kosong
		mustExec(t, db, `DELETE FROM positions WHERE name LIKE '% Uji'`)
		mustExec(t, db, `UPDATE users SET updated_by = NULL`)
		mustExec(t, db, `DELETE FROM users WHERE username <> 'r00t'`)
	}
	clean()
	t.Cleanup(clean)

	const phone = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) Mobile/15E148 Safari/604.1"
	send := func(c *http.Cookie, method, path string, in any, want int) obj {
		t.Helper()
		b, _ := json.Marshal(in)
		r := httptest.NewRequest(method, path, strings.NewReader(string(b)))
		r.Header.Set("User-Agent", phone)
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var out obj
		json.Unmarshal(w.Body.Bytes(), &out)
		if w.Code != want {
			t.Fatalf("%s %s: %d %v", method, path, w.Code, out)
		}
		return out
	}
	enter := func(name, password string) *http.Cookie {
		t.Helper()
		w := login(h, name, password, false)
		wantCode(t, "masuk "+name, w, 200)
		return w.Result().Cookies()[0]
	}
	root := enter("r00t", goodPassword)
	list := func(query string) []any {
		t.Helper()
		return send(root, "GET", "/api/log-aktivitas"+query, nil, 200)["entries"].([]any)
	}
	last := func(tag, place, subject string) obj {
		t.Helper()
		e := list("")[0].(obj)
		if e["tag"] != tag || e["place"] != place || e["subject"] != subject {
			t.Errorf("mau %s | %s | %s, dapat %v | %v | %v", tag, place, subject, e["tag"], e["place"], e["subject"])
		}
		return e
	}
	field := func(e obj, label string) (string, string) {
		for _, c := range e["changes"].([]any) {
			for _, f := range c.(obj)["fields"].([]any) {
				if f := f.(obj); f["label"] == label {
					return f["from"].(string), f["to"].(string)
				}
			}
		}
		return "-", "-"
	}
	want := func(e obj, label, from, to string) {
		t.Helper()
		if a, b := field(e, label); a != from || b != to {
			t.Errorf("%s: %q → %q, mau %q → %q", label, a, b, from, to)
		}
	}

	last(tagLogin, "Dashboard", "Berhasil masuk")

	// Tambah, ubah, lalu hapus.
	out := send(root, "POST", "/api/posisi", obj{"name": "Kurir Uji"}, 200)
	var pos obj
	for _, p := range out["positions"].([]any) {
		if p.(obj)["name"] == "Kurir Uji" {
			pos = p.(obj)
		}
	}
	const at = "Karyawan › Setting Posisi Karyawan"
	e := last(tagAdd, at, "Posisi · Kurir Uji")
	want(e, "Nama", "", "Kurir Uji")
	if e["username"] != "r00t" || e["userAgent"] != phone || e["ip"] != "192.0.2.1" || e["important"] != false {
		t.Errorf("pelaku: %v", e)
	}
	send(root, "PUT", "/api/posisi/"+jsonNum(pos["id"]), obj{"name": "Sopir Uji"}, 200)
	want(last(tagEdit, at, "Posisi · Sopir Uji"), "Nama", "Kurir Uji", "Sopir Uji")
	n := count(t, db, `SELECT count(*) FROM audit_log`)
	send(root, "PUT", "/api/posisi/"+jsonNum(pos["id"]), obj{"name": "Sopir Uji"}, 200) // tidak ada yang berubah
	send(root, "PUT", "/api/posisi/"+jsonNum(pos["id"]), obj{"name": ""}, 422)          // ditolak
	if now := count(t, db, `SELECT count(*) FROM audit_log`); now != n {
		t.Errorf("yang tidak mengubah apa pun ikut tercatat: %d jadi %d", n, now)
	}
	send(root, "DELETE", "/api/posisi/"+jsonNum(pos["id"]), nil, 200)
	want(last(tagRemove, at, "Posisi · Sopir Uji"), "Nama", "Sopir Uji", "")

	// Akun: penting, dan password tidak pernah tertulis.
	send(root, "POST", "/api/pengguna", obj{"username": "sari", "role": "Admin", "name": "Sari", "password": "password-awal-1"}, 200)
	e = last(tagAdd, "Manajemen Pengguna", "Akun · sari")
	want(e, "Password", "", "Diisi")
	if e["important"] != true {
		t.Error("akun harusnya penting")
	}
	sari := enter("sari", "password-awal-1")
	send(sari, "PUT", "/api/password", obj{"password": "password-baru-22"}, 200)
	want(last(tagEdit, "Ganti Password Awal", "Akun · sari"), "Password", "", "Diganti")

	// Password lewat Terminal bukan login gagal.
	if err := auth.SetPassword(context.Background(), "r00t", goodPassword); err != nil {
		t.Fatal(err)
	}
	root = enter("r00t", goodPassword) // semua sesinya diputus
	if e := list("?menu=Terminal")[0].(obj); e["tag"] != tagEdit || e["failed"] != false || e["subject"] != "Password diatur lewat Terminal · r00t" {
		t.Errorf("password lewat Terminal: %v", e)
	}

	// Admin tidak bisa membuka log, begitu juga yang belum masuk.
	send(sari, "GET", "/api/log-aktivitas", nil, 403)
	send(nil, "GET", "/api/log-aktivitas", nil, 401)

	// Password sosmed.
	send(sari, "POST", "/api/akun-sosmed", obj{"channel": "Instagram", "url": "https://instagram.com/mesvara", "username": "mesvara", "password": "rahasia-sosmed"}, 200)
	id := jsonNum(float64(count(t, db, `SELECT max(id) FROM social_accounts`)))
	send(sari, "POST", "/api/akun-sosmed/"+id+"/password", obj{}, 200)
	if e := last(tagView, "Konfigurasi › Akun Social Media", "Instagram · mesvara"); e["username"] != "sari" || e["important"] != true {
		t.Errorf("lihat password: %v", e)
	}
	for _, secret := range []string{"rahasia-sosmed", "password-awal-1", "password-baru-22", "scrypt", "argon", "pbkdf2"} {
		if n := count(t, db, `SELECT count(*) FROM audit_log l WHERE l::text ILIKE '%`+secret+`%'`); n != 0 {
			t.Errorf("%s bocor ke log", secret)
		}
	}

	// Login gagal dan Logout. Yang diketik tidak disimpan.
	wantCode(t, "gagal", login(h, "sari", "password-salah-1", false), 401)
	last(tagLogin, "Halaman Login", "Password salah")
	wantCode(t, "tidak dikenal", login(h, "rahasia-ketikan", "password-salah-1", false), 401)
	last(tagLogin, "Halaman Login", "Akun tidak dikenal")
	if count(t, db, `SELECT count(*) FROM audit_log l WHERE l::text LIKE '%rahasia-ketikan%'`) != 0 {
		t.Error("ketikan login gagal ikut tersimpan")
	}
	send(sari, "POST", "/api/logout", nil, 200)
	send(sari, "POST", "/api/logout", nil, 200) // sudah keluar, tidak dicatat lagi
	if n := count(t, db, `SELECT count(*) FROM audit_log WHERE tag = 'Logout' AND username = 'sari'`); n != 1 {
		t.Errorf("logout tercatat %d kali", n)
	}

	// Filter dan ringkasan.
	for query, want := range map[string]int{"?tag=Logout": 1, "?status=gagal": 2, "?status=berhasil&tag=Login&user=sari": 1, "?penting=ya&tag=View+Password": 1, "?penting=ya&tag=Logout": 0, "?user=sari&tag=Add+Data": 1, "?cari=sopir+uji": 2, "?cari=%25": 0, "?menu=Konfigurasi": 2, "?menu=Halaman+Login": 2, "?cari=halaman+login": 2, "?sesi=0": 0, "?sesi=abc": 0, "?sampai=2020-01-01": 0, "?halaman=99&tag=Logout": 1} {
		if n := len(list(query)); n != want {
			t.Errorf("%s: %d, mau %d", query, n, want)
		}
	}
	// Satu sesi: login sari, ganti password, akun sosmed, lihat password, lalu keluar.
	var session string
	for _, e := range list("?user=sari&tag=Logout") {
		session = jsonNum(e.(obj)["session"])
	}
	tags := []string{}
	for _, e := range list("?sesi=" + session) {
		tags = append(tags, e.(obj)["tag"].(string))
	}
	if !slices.Equal(tags, []string{tagLogout, tagView, tagAdd, tagEdit, tagLogin}) {
		t.Errorf("isi sesi %s: %v", session, tags)
	}
	mustExec(t, db, `INSERT INTO ip_places (ip, place) VALUES ('192.0.2.1', 'Yogyakarta') ON CONFLICT (ip) DO UPDATE SET place = excluded.place`)
	defer mustExec(t, db, `DELETE FROM ip_places`)
	if e := list("?cari=yogyakarta")[0].(obj); e["city"] != "Yogyakarta" {
		t.Errorf("kota: %v", e)
	}
	send(root, "GET", "/api/log-aktivitas?dari=kemarin", nil, 400)
	if s := send(root, "GET", "/api/log-aktivitas", nil, 200)["summary"].(obj); s["today"] != 3.0 || s["failed"] != 2.0 || s["changes"] != 7.0 {
		t.Errorf("ringkasan: %v", s)
	}

	// Log tidak bisa diubah atau dihapus, dan tempat singgahnya selalu kosong.
	for _, q := range []string{`DELETE FROM audit_log`, `UPDATE audit_log SET username = 'x'`} {
		if _, err := db.Exec(q); err == nil {
			t.Errorf("%s harusnya ditolak", q)
		}
	}
	if count(t, db, `SELECT count(*) FROM audit_raw`) != 0 {
		t.Error("audit_raw tidak kosong")
	}

	// Gangguan di log tidak menggagalkan penyimpanan.
	ctx := context.WithValue(context.Background(), auditKey{}, &audit{user: User{ID: 1, Username: "r00t"}, method: "POST", route: "POST /api/posisi"})
	auditRefs["positions.name"] = `SELECT bukan_kolom FROM positions WHERE id::text = $1`
	defer delete(auditRefs, "positions.name")
	if err := (&Villas{auth.db}).SavePosition(ctx, User{ID: 1}, Position{Name: "Penjaga Uji"}); err != nil {
		t.Fatalf("penyimpanan ikut gagal: %v", err)
	}
	defer mustExec(t, db, `DELETE FROM positions WHERE name = 'Penjaga Uji'`)
	last(tagAdd, at, "Rincian gagal dibaca")
	if count(t, db, `SELECT count(*) FROM positions WHERE name = 'Penjaga Uji'`) != 1 || count(t, db, `SELECT count(*) FROM audit_raw`) != 0 {
		t.Error("data tidak tersimpan, atau audit_raw tertinggal")
	}
}

func TestAlamatPengunjung(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "100.64.0.2:4000"
	r.Header.Set("X-Real-IP", "203.0.113.7")
	if ip := (&server{}).client(r).ip; ip != "100.64.0.2" { // di Mac header dari luar tidak dipercaya
		t.Error(ip)
	}
	if ip := (&server{behindProxy: true}).client(r).ip; ip != "203.0.113.7" {
		t.Error(ip)
	}
	r.Header.Set("X-Real-IP", "bukan ip")
	if ip := (&server{behindProxy: true}).client(r).ip; ip != "100.64.0.2" {
		t.Error(ip)
	}
}
