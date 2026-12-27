package main

import (
	"net/http/httptest"
	"slices"
	"testing"
)

func TestPengaturanProperty(t *testing.T) {
	db, do := setupVilla(t)
	reset := func() {
		db.Exec(`DELETE FROM property_options WHERE NOT builtin`)
		db.Exec(`UPDATE property_options SET active = TRUE, version = 1, updated_by = NULL`)
		db.Exec(`UPDATE property_options SET name = 'Offline Meeting' WHERE name = 'Ketemu langsung'`)
		db.Exec(`UPDATE property_options SET name = 'Instagram Fely', account_id = NULL WHERE name LIKE 'Instagram Fel%'`)
		db.Exec(`TRUNCATE social_password_views; DELETE FROM social_accounts`)
	}
	reset()
	t.Cleanup(reset)
	const path = "/api/pengaturan-property"
	send := func(method, to string, in obj, want int) obj {
		t.Helper()
		code, out := do(method, to, in)
		if code != want {
			t.Fatalf("%s %s %v: %d %v", method, to, in, code, out)
		}
		return out
	}
	out := send("GET", path, nil, 200)
	names := func(list string) (names []string) {
		for _, o := range out["options"].([]any) {
			if o.(obj)["list"] == list {
				names = append(names, o.(obj)["name"].(string))
			}
		}
		return names
	}
	find := func(list, name string) obj {
		t.Helper()
		for _, o := range out["options"].([]any) {
			if o.(obj)["list"] == list && o.(obj)["name"] == name {
				return o.(obj)
			}
		}
		t.Fatalf("%s %s tidak ada", list, name)
		return nil
	}
	at := func(o obj) string { return path + "/" + jsonNum(o["id"]) }

	offline := func(name string, version int) obj {
		return obj{"list": "sumber", "version": version, "source": obj{"mode": "offline", "name": name}}
	}

	// Isi awal. OTA harus sama dengan yang dipakai form sekarang, karena belum tersambung.
	for list, want := range map[string][]string{"sumber": {"Instagram Utama Mesvara", "Instagram Fely", "Instagram Agas", "Whatsapp Admin", "Whatsapp Fely", "Whatsapp Agas", "Offline Meeting"}, "jenis": {"Villa", "Cottage", "Resort", "Guesthouse", "Coliving", "Apartemen"}, "ruangan": {"Kamar Tidur", "Ruang Tamu", "Kamar Mandi", "Ruang Makan", "Luar Ruangan", "Ruang Hiburan", "Area Lain"}, "ota": listingOTAs,
		"barang": {"AC", "TV", "Kulkas", "Setrika", "Dispenser", "Water Heater", "Mesin Cuci", "Kipas Angin", "Rice Cooker", "Microwave", "Kompor", "Hair Dryer"}} {
		if got := names(list); !slices.Equal(got, want) {
			t.Errorf("%s: %v, di kode %v", list, got, want)
		}
	}

	if got := names("fasilitas"); !slices.Equal(got, []string{"Taman", "Parkir mobil"}) {
		t.Errorf("fasilitas: %v", got)
	}

	// Fasilitas dan barang: satu daftar dengan dua jenis yang bisa ditukar, dan namanya tidak boleh kembar.
	out = send("POST", path, obj{"list": "fasilitas", "name": "Gazebo"}, 200)
	send("POST", path, obj{"list": "barang", "name": "gazebo"}, 422)
	send("POST", path, obj{"list": "fasilitas", "name": "ac"}, 422)
	gazebo := find("fasilitas", "Gazebo")
	out = send("PUT", at(gazebo), obj{"list": "barang", "name": "Gazebo", "active": true, "version": 1}, 200)
	find("barang", "Gazebo")
	out = send("PUT", at(gazebo), obj{"name": "Gazebo", "active": false, "version": 2}, 200) // tanpa jenis: tidak pindah
	find("barang", "Gazebo")
	out = send("PUT", at(gazebo), obj{"list": "jenis", "name": "Gazebo", "active": true, "version": 3}, 200)
	find("barang", "Gazebo")

	out = send("POST", path, offline("  Referensi  pemilik ", 0), 200)
	mine := find("sumber", "Referensi pemilik")
	send("POST", path, offline("referensi PEMILIK", 0), 422)
	send("POST", path, offline(" ", 0), 422)
	send("POST", path, obj{"list": "sumber", "name": "Tanpa jenis"}, 422)
	send("POST", path, obj{"list": "lain", "name": "x"}, 422)
	out = send("POST", path, obj{"list": "ruangan", "name": "Referensi pemilik"}, 200) // nama sama di daftar lain boleh

	meet := find("sumber", "Offline Meeting")
	send("PUT", at(meet), obj{"name": "Ketemu langsung", "active": true, "version": 1}, 422)
	send("PUT", at(meet), offline("Ketemu langsung", 1), 200)
	out = send("PUT", at(meet), obj{"name": "Ketemu langsung", "active": false, "version": 2}, 200)
	if o := find("sumber", "Ketemu langsung"); o["active"] != false || o["builtin"] != true {
		t.Fatalf("ubah: %v", o)
	}
	send("PUT", at(meet), offline("Lain", 1), 409)
	send("PUT", at(meet), offline("Instagram fely", 3), 422)

	bed, airbnb := find("ruangan", "Kamar Tidur"), find("ota", "Airbnb")
	send("PUT", at(bed), obj{"name": "Kamar", "active": true, "version": 1}, 422)
	send("PUT", at(bed), obj{"name": "Kamar Tidur", "active": false, "version": 1}, 422)
	send("PUT", at(airbnb), obj{"name": "AirBnB", "active": true, "version": 1}, 422)
	send("PUT", at(airbnb), obj{"name": "Airbnb", "active": false, "version": 1}, 200)

	send("DELETE", at(airbnb), obj{"version": 2}, 422)
	send("DELETE", at(mine), obj{"version": 9}, 409)
	out = send("DELETE", at(mine), obj{"version": 1}, 200)
	if slices.Contains(names("sumber"), "Referensi pemilik") {
		t.Fatal("belum terhapus")
	}
	// Form lain belum terpengaruh: Airbnb sudah nonaktif di sini, tapi masih bisa dipilih di sana.
	if _, o := do("GET", "/api/pilihan", nil); len(o["otas"].([]any)) != len(listingOTAs) {
		t.Fatalf("form ikut berubah: %v", o["otas"])
	}
}

func TestPengaturanPropertyAkses(t *testing.T) {
	db, _, h := setup(t)
	t.Cleanup(func() { db.Exec(`UPDATE users SET role = 'super_admin' WHERE username = 'r00t'`) })
	for role, want := range map[string]int{"Admin": 200, "Finance": 403} {
		mustExec(t, db, `UPDATE users SET role = '`+role+`' WHERE username = 'r00t'`)
		r := httptest.NewRequest("GET", "/api/pengaturan-property", nil)
		r.AddCookie(login(h, "r00t", goodPassword, false).Result().Cookies()[0])
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		wantCode(t, role, w, want)
	}
}
