package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Semua alamat yang butuh login wajib punya syarat, dan semua bagian wajib tampil di halaman Hak Akses.
func TestHakAksesMencakupSemua(t *testing.T) {
	src, err := os.ReadFile("server.go")
	if err != nil {
		t.Fatal(err)
	}
	free := []string{"POST /api/login", "POST /api/logout", "GET /api/me", "GET /api/me/foto", "GET /api/me/absen", "POST /api/me/absen", "GET /api/me/absen/{id}/foto", "GET /api/me/absen/{id}/surat", "PUT /api/password"}
	routes := map[string]bool{}
	for _, m := range regexp.MustCompile(`"((?:GET|POST|PUT|DELETE|PATCH) /api/[^"]+)", (s\.\w+)`).FindAllStringSubmatch(string(src), -1) {
		routes[m[1]] = true
		if slices.Contains(free, m[1]) {
			continue
		}
		if len(routeNeeds[m[1]]) == 0 {
			t.Errorf("%s belum ada di routeNeeds", m[1])
		}
		if !slices.Contains([]string{"s.staff", "s.managers", "s.superAdmins"}, m[2]) {
			t.Errorf("%s tidak lewat pemeriksaan akses", m[1])
		}
	}
	keys := []string{}
	for _, a := range accessAreas {
		keys = append(keys, a.Key)
	}
	for route, needs := range routeNeeds {
		if !routes[route] {
			t.Errorf("%s tidak ada di server.go", route)
		}
		for _, n := range needs {
			if !slices.Contains(keys, n.area) {
				t.Errorf("%s: bagian %s tidak dikenal", route, n.area)
			}
			if !strings.HasPrefix(route, "GET ") && n.level != edit {
				t.Errorf("%s menyimpan data, jadi harus butuh hak ubah", route)
			}
		}
	}
	for _, role := range accessTypes {
		if roleAccess[role] == nil {
			t.Errorf("%s belum ada di roleAccess", role)
		}
	}
	for role, areas := range roleAccess {
		for key := range areas {
			if !slices.Contains(keys, key) {
				t.Errorf("%s: bagian %s tidak dikenal", role, key)
			}
		}
	}
	if (User{Role: "owner"}).allowed("GET /api/property") || (User{Role: adminRole}).allowed("GET /api/tidak-ada") || (User{Role: adminRole}).allowed("GET /api/log-aktivitas") {
		t.Error("ada yang seharusnya ditolak")
	}
}

func TestHakAkses(t *testing.T) {
	db, do, path, rooms := setupUnit(t)
	mustExec(t, db, `TRUNCATE employees, candidates, candidate_files, bookings, unit_activities CASCADE`)
	t.Cleanup(func() {
		mustExec(t, db, `TRUNCATE employees, candidates, candidate_files, sessions CASCADE`)
		mustExec(t, db, `UPDATE users SET updated_by = NULL`)
		mustExec(t, db, `DELETE FROM audit_raw`)
		mustExec(t, db, `TRUNCATE villas, villa_files, owners CASCADE`)
		mustExec(t, db, `UPDATE users SET active = FALSE, username = 'lama-' || id, email = NULL WHERE username LIKE 'uji-%'`)
	})
	ok := func(code int, out obj) obj {
		t.Helper()
		if code != 200 {
			t.Fatalf("persiapan: %d %v", code, out)
		}
		return out
	}
	var photo bytes.Buffer
	jpeg.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 4, 4)), nil)

	// Isi: rekening pemilik, harga, booking, kegiatan dengan bukti, karyawan, calon, dan satu foto PKS.
	unit := func() obj { t.Helper(); return ok(do("GET", path, nil))["property"].(obj) }
	u := unit()
	villa := "/api/villa/" + jsonNum(u["villaId"])
	upload := func() any { t.Helper(); return ok(do("POST", villa+"/foto", photo.Bytes()))["id"] }
	roomPhoto, proof, secret := upload(), upload(), upload()
	ok(do("PUT", path+"/harga", obj{"rentMode": "utuh", "version": u["version"], "prices": []obj{{"weekday": 1500000, "weekend": 1900000}}}))
	ok(do("POST", path+"/rekening", obj{"bank": "BCA", "number": "5550001112", "holder": "Budi", "ownerId": u["profile"].(obj)["ownerId"]}))
	room := u["roomList"].([]any)[0].(obj)
	ok(do("PUT", path+"/ruangan/"+jsonNum(rooms[0]), obj{"name": room["name"], "kindId": room["kindId"], "photos": []any{roomPhoto}, "version": room["version"]}))
	span := path + "/booking?dari=2027-01-01&sampai=2027-02-01"
	ok(do("POST", span, obj{"kind": "tamu", "startOn": "2027-01-08", "endOn": "2027-01-10", "guestName": "Andi Pratama", "guestPhone": "081234567890", "guests": 2, "rate": "harian", "total": 3800000, "source": "Langsung", "notes": "catatan-tamu"}))
	ok(do("POST", path+"/kegiatan", obj{"doneOn": "2027-01-06", "description": "Servis kolam", "cost": 300000, "payer": "Manajemen", "proof": proof}))
	ok(do("POST", "/api/karyawan", obj{"name": "Raka", "phone": "081200000001", "email": "raka@contoh.com", "status": "Tetap"}))
	document := func() any { t.Helper(); return ok(do("POST", "/api/berkas/foto", photo.Bytes()))["id"] }
	ktp, cv, contract := document(), document(), document()
	c := ok(do("POST", "/api/kandidat", obj{"candidate": obj{"name": "Sinta", "ktp": []any{ktp}, "cv": []any{cv}, "contract": []any{contract}, "pay": 2500000, "payPer": "bulan"}}))["candidate"].(obj)
	candidate := "/api/kandidat/" + jsonNum(c["id"])

	staff := "/api/karyawan/" + jsonNum(ok(do("GET", "/api/karyawan", nil))["employees"].([]any)[0].(obj)["id"])
	face, idCard := document(), document()
	ok(do("PUT", staff+"/foto", obj{"photo": face}))
	ok(do("PUT", staff+"/gaji", obj{"pay": 4100000, "payPer": "bulan", "bank": "BCA", "accountNumber": "7770001112", "version": 1}))
	ok(do("PUT", staff+"/dokumen", obj{"ktp": []any{idCard}, "version": 2}))

	key, err := openVault("", t.TempDir()+"/kunci.txt")
	if err != nil {
		t.Fatal(err)
	}
	h := (&server{auth: newAuth(db), files: dirStore(t.TempDir()), secret: key}).handler()
	enter := func(role string) func(string, string, any) (int, obj, string) {
		t.Helper()
		name := "uji-" + strings.ToLower(strings.ReplaceAll(role, " ", "-"))
		ok(do("POST", "/api/pengguna", obj{"username": name, "role": role, "name": role, "password": "password-awal-1"}))
		mustExec(t, db, `UPDATE users SET must_change = FALSE WHERE username = '`+name+`'`)
		w := login(h, name, "password-awal-1", false)
		if w.Code != 200 {
			t.Fatalf("masuk %s: %d %s", role, w.Code, w.Body)
		}
		cookie := w.Result().Cookies()[0]
		return func(method, path string, in any) (int, obj, string) {
			b, raw := in.([]byte)
			if !raw {
				b, _ = json.Marshal(in)
			}
			r := httptest.NewRequest(method, path, bytes.NewReader(b))
			r.AddCookie(cookie)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			var out obj
			json.Unmarshal(w.Body.Bytes(), &out)
			return w.Code, out, w.Body.String()
		}
	}
	type session = func(string, string, any) (int, obj, string)
	want := func(role string, s session, code int, routes ...string) {
		t.Helper()
		for _, route := range routes {
			method, to, _ := strings.Cut(route, " ")
			if got, _, body := s(method, to, obj{}); got != code {
				t.Errorf("%s %s: %d, seharusnya %d %.120s", role, route, got, code, body)
			}
		}
	}
	clean := func(role, what, body string, words ...string) {
		t.Helper()
		for _, w := range words {
			if strings.Contains(body, w) {
				t.Errorf("%s: %s memuat %q", role, what, w)
			}
		}
	}
	foto := func(id any) string { return "GET /api/foto/" + jsonNum(id) }
	saveAll := []string{"PUT " + path + "/orang", "PUT " + path + "/identitas", "POST " + path + "/rekening", "POST " + path + "/listing", "PUT " + path + "/harga", "PUT " + path + "/harga-ota",
		"PUT " + path + "/arus-kas", "POST " + path + "/pocket", "POST " + path + "/modal", "PUT " + path + "/banner", "POST /api/villa", "PUT " + villa, "PUT " + villa + "/agreement", "POST /api/pemilik/cari",
		"POST /api/karyawan", "PUT " + staff, "PUT " + staff + "/foto", "PUT " + staff + "/gaji", "PUT " + staff + "/dokumen", "GET " + staff + "/dokumen", "GET /api/berkas/" + jsonNum(idCard), "GET /api/berkas/" + jsonNum(face), "POST /api/posisi", "POST /api/kandidat", "PUT " + candidate, "POST /api/berkas/foto", "POST /api/pengguna", "PUT /api/manajemen", "POST /api/vendor", "POST /api/akun-sosmed",
		"GET /api/pengguna", "GET /api/manajemen", "GET /api/rekening-manajemen", "GET /api/akun-sosmed", "GET /api/pengaturan-property", "GET /api/vendor", "GET /api/log-aktivitas"}

	// Admin: semuanya kecuali Log Aktivitas.
	admin := enter("Admin")
	want("Admin", admin, 200, "GET "+path, "GET "+villa, "GET "+candidate, "GET /api/pengguna", "GET /api/vendor", "GET "+path+"/arus-kas", "GET /api/karyawan")
	want("Admin", admin, 403, "GET /api/log-aktivitas")

	// Finance: Kegiatan dan Arus Kas bisa diubah, sisanya hanya dilihat. Tanpa KTP.
	finance := enter("Finance")
	want("Finance", finance, 403, append(saveAll, "PUT "+path+"/tim", "POST "+path+"/ruangan", "POST "+path+"/fasilitas", "POST "+span, "POST "+path+"/hitung", "GET /api/berkas/"+jsonNum(ktp))...)
	want("Finance", finance, 200, "GET "+path, "GET "+villa, "GET /api/villa", "GET /api/pilihan", "GET /api/peta", "GET "+path+"/arus-kas", "GET "+path+"/kegiatan", "GET "+span, "GET /api/karyawan", "GET /api/kandidat", "GET "+candidate, "GET "+staff+"/gaji")
	if code, _, _ := finance("GET", staff+"/foto", nil); code != 404 { // boleh, tapi filenya ada di folder lain
		t.Errorf("Finance, foto karyawan: %d", code)
	}
	want("Finance", finance, 422, "POST "+path+"/kegiatan", "POST "+path+"/transaksi")
	_, out, _ := finance("GET", path, nil)
	if n := len(out["property"].(obj)["profile"].(obj)["accounts"].([]any)); n != 1 {
		t.Errorf("Finance harus melihat rekening: %d", n)
	}
	_, out, _ = finance("GET", candidate, nil)
	seen := out["candidate"].(obj)
	if seen["pay"] != 2500000.0 || len(seen["ktp"].([]any))+len(seen["cv"].([]any))+len(seen["contract"].([]any)) != 0 {
		t.Errorf("Finance, calon: %v", seen)
	}

	// Operasional: ruangan, tim, booking, kegiatan. Tanpa rekening, modal, saldo, Pendaftaran, dan PKS.
	ops := enter("Operasional")
	want("Operasional", ops, 403, append(saveAll, "GET /api/villa", "GET "+villa, "GET /api/kandidat", "GET "+candidate, "GET "+staff+"/gaji", "GET "+staff+"/foto", "GET /api/peta", "POST "+path+"/transaksi", "GET /api/berkas/"+jsonNum(ktp), foto(secret))...)
	want("Operasional", ops, 422, "POST "+path+"/kegiatan", "POST "+path+"/ruangan")
	want("Operasional", ops, 200, "GET /api/property", "GET "+path, "GET "+span, "GET "+path+"/kegiatan", "GET /api/karyawan", "GET /api/pilihan")
	_, out, body := ops("GET", path, nil)
	clean("Operasional", "property", body, "5550001112")
	if out["property"].(obj)["ownerName"] != "Budi Santoso" || len(out["property"].(obj)["prices"].([]any)) != 1 {
		t.Errorf("Operasional, property: %v", out["property"])
	}
	_, out, body = ops("GET", path+"/arus-kas", nil)
	clean("Operasional", "arus kas", body, "balance", "rows", "opening", "accounts", "number", "shares", "capital")
	if out["cash"].(obj)["pockets"] == nil {
		t.Errorf("Operasional butuh nama dompet: %v", out)
	}
	_, out, body = ops("GET", "/api/karyawan", nil)
	clean("Operasional", "karyawan", body, "raka@contoh.com", "Tetap", `"photo":`+jsonNum(face), `"hasPay":true`)
	if e := out["employees"].([]any)[0].(obj); e["name"] != "Raka" || e["phone"] != "+6281200000001" {
		t.Errorf("Operasional, karyawan: %v", e)
	}
	// Foto PKS tidak bisa dibuka dengan cara memasangnya sebagai foto ruangan atau bukti kegiatan.
	if code, _, _ := ops("POST", path+"/ruangan", obj{"name": "Akal", "kindId": room["kindId"], "photos": []any{secret}}); code != 403 {
		t.Errorf("foto rahasia di ruangan: %d", code)
	}
	if code, _, _ := ops("POST", path+"/kegiatan", obj{"doneOn": "2027-01-07", "description": "Akal", "proof": secret}); code != 403 {
		t.Errorf("foto rahasia di kegiatan: %d", code)
	}
	code, out, body := ops("POST", villa+"/foto", photo.Bytes())
	if code != 200 {
		t.Fatalf("unggah: %d %s", code, body)
	}
	if code, _, body = ops("POST", path+"/kegiatan", obj{"doneOn": "2027-01-07", "description": "Ganti lampu", "proof": out["id"]}); code != 200 {
		t.Errorf("kegiatan dengan bukti sendiri: %d %s", code, body)
	}

	// Cleaning Service: ruangan, jadwal, dan kegiatan, tanpa angka dan kontak.
	cleaner := enter("Cleaning Service")
	want("Cleaning Service", cleaner, 403, append(saveAll, "GET /api/villa", "GET "+villa, "GET /api/pilihan", "GET /api/karyawan", "GET "+staff+"/gaji", "GET "+staff+"/foto", "GET /api/kandidat", "GET "+path+"/arus-kas", "GET /api/peta",
		"POST "+path+"/kegiatan", "POST "+path+"/ruangan", "PUT "+path+"/tim", "POST "+span, "POST "+path+"/hitung", "POST "+villa+"/foto", foto(proof), foto(secret))...)
	private := []string{"Budi", "5550001112", "81234567890", "1500000", "3800000", "300000", "catatan-tamu"}
	for _, to := range []string{"/api/property", path, span, path + "/kegiatan"} {
		code, _, body := cleaner("GET", to, nil)
		if code != 200 {
			t.Errorf("Cleaning Service %s: %d", to, code)
		}
		clean("Cleaning Service", to, body, private...)
	}
	_, out, _ = cleaner("GET", span, nil)
	if b := out["bookings"].([]any)[0].(obj); b["guestName"] != "Andi Pratama" || b["startOn"] != "2027-01-08" {
		t.Errorf("Cleaning Service, jadwal: %v", b)
	}
	if code, _, _ := cleaner("GET", "/api/foto/"+jsonNum(roomPhoto), nil); code == 403 { // filenya ada di folder lain, jadi 404
		t.Error("Cleaning Service harus bisa membuka foto ruangan")
	}

	// Staf Lain: tidak ada satu pun.
	other := enter("Staf Lain")
	for route := range routeNeeds {
		method, to, _ := strings.Cut(route, " ")
		to = strings.NewReplacer("{id}", jsonNum(u["id"]), "{item}", "1", "{room}", "1").Replace(to)
		if code, _, _ := other(method, to, obj{}); code != 403 {
			t.Errorf("Staf Lain %s: %d", route, code)
		}
	}
	_, out, _ = ops("GET", "/api/me", nil)
	if a := out["user"].(obj)["access"].(obj); a["booking"] != "ubah" || a["profile"] != "sebagian" || a["arus-kas"] != nil {
		t.Errorf("hak akses untuk tampilan: %v", a)
	}
}

// Beranda menyapa dengan nama pegawainya, atau nama di akunnya.
func TestNamaAkun(t *testing.T) {
	db, _, h := setup(t)
	mustExec(t, db, `UPDATE employees SET user_id = NULL`)
	mustExec(t, db, `UPDATE users SET name = 'Nama Akun' WHERE username = 'r00t'`)
	t.Cleanup(func() {
		db.Exec(`DELETE FROM employees WHERE name = 'Nama Pegawai'`)
		db.Exec(`UPDATE users SET name = NULL WHERE username = 'r00t'`)
	})
	res := login(h, "r00t", goodPassword, false)
	name := func(w *httptest.ResponseRecorder) string {
		var out struct{ User User }
		json.Unmarshal(w.Body.Bytes(), &out)
		return out.User.Name
	}
	if got := name(res); got != "Nama Akun" {
		t.Errorf("setelah login: %q", got)
	}
	mustExec(t, db, `INSERT INTO employees (name, user_id) SELECT 'Nama Pegawai', id FROM users WHERE username = 'r00t'`)
	if got := name(me(h, res.Result().Cookies()[0])); got != "Nama Pegawai" {
		t.Errorf("dari pegawai: %q", got)
	}
}

// Foto di Beranda hanya foto akun yang sedang masuk, termasuk untuk yang tidak punya akses ke menu Karyawan.
func TestFotoSendiri(t *testing.T) {
	db, _, h := setup(t)
	mustExec(t, db, `TRUNCATE employees, candidates, candidate_files CASCADE`)
	t.Cleanup(func() { mustExec(t, db, `TRUNCATE employees, candidates, candidate_files, sessions CASCADE`) })
	cookie := login(h, "r00t", goodPassword, false).Result().Cookies()[0]
	get := func(in bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/api/me/foto", nil)
		if in {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	wantCode(t, "tanpa login", get(false), 401)
	mustExec(t, db, `INSERT INTO candidate_files (file_name, content_type, created_by) SELECT 'lain.jpg', 'image/jpeg', id FROM users WHERE username = 'r00t'`)
	mustExec(t, db, `INSERT INTO employees (name, photo_id) SELECT 'Orang Lain', id FROM candidate_files`)
	wantCode(t, "belum tersambung", get(true), 404)
	mustExec(t, db, `INSERT INTO employees (name, user_id) SELECT 'Sendiri', id FROM users WHERE username = 'r00t'`)
	wantCode(t, "belum ada foto", get(true), 404)
	var out struct{ User User }
	json.Unmarshal(me(h, cookie).Body.Bytes(), &out)
	if out.User.Photo != nil || out.User.EmployeeID == nil {
		t.Errorf("isi /api/me: %+v", out.User)
	}
}
