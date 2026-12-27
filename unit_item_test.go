package main

import "testing"

func TestFasilitas(t *testing.T) {
	db, do, path, rooms := setupUnit(t)
	opt := func(name string) (id int64) {
		db.QueryRow(`SELECT id FROM property_options WHERE list IN ('fasilitas', 'barang') AND name = $1`, name).Scan(&id)
		return id
	}
	items := func(out obj) []any { return out["property"].(obj)["items"].([]any) }
	code, out := do("POST", path+"/fasilitas", obj{"optionId": opt("AC"), "brand": "Daikin", "qty": 2, "roomId": rooms[0]})
	if a := items(out)[0].(obj); code != 200 || a["name"] != "AC" || a["qty"] != 2.0 || a["roomId"] != rooms[0] {
		t.Fatalf("di ruangan: %d %v", code, out)
	}
	if code, out = do("POST", path+"/fasilitas", obj{"optionId": opt("Setrika"), "qty": 1}); code != 200 || items(out)[1].(obj)["roomId"] != nil || items(out)[1].(obj)["brand"] != "" {
		t.Fatalf("di mana saja: %d %v", code, out)
	}
	for key, in := range map[string]obj{"optionId": {"qty": 1}, "qty": {"optionId": opt("TV"), "qty": 0}} {
		if code, out := do("POST", path+"/fasilitas", in); code != 422 || out["fields"].(obj)[key] == nil || len(out["fields"].(obj)) != 1 {
			t.Errorf("%s: %d %v", key, code, out)
		}
	}
	if code, _ := do("POST", path+"/fasilitas", obj{"optionId": opt("TV"), "qty": 1, "roomId": 999999}); code != 409 {
		t.Fatalf("ruangan lain: %d", code)
	}
	ac := items(out)[0].(obj)
	item := path + "/fasilitas/" + jsonNum(ac["id"])
	ac["roomId"] = rooms[1]
	if code, out = do("PUT", item, ac); code != 200 || items(out)[0].(obj)["roomId"] != rooms[1] {
		t.Fatalf("pindah: %d %v", code, out)
	}
	if code, _ := do("PUT", item, ac); code != 409 {
		t.Fatalf("versi lama: %d", code)
	}
	// Ruangan dihapus: barangnya tetap ada.
	if code, out = do("DELETE", path+"/ruangan/"+jsonNum(rooms[1]), obj{"version": 1}); code != 200 || len(items(out)) != 2 || items(out)[0].(obj)["roomId"] != nil {
		t.Fatalf("hapus ruangan: %d %v", code, out)
	}
	// Property yang punya fasilitas tidak bisa dihapus dari pendaftaran.
	_, v := do("GET", "/api/villa/"+jsonNum(out["property"].(obj)["villaId"]), nil)
	form := v["form"].(obj)
	form["units"] = []obj{{"name": "Pengganti", "kindId": 8, "rooms": 1}}
	if code, _ := do("PUT", pathOf(v), obj{"form": form, "version": v["version"]}); code != 422 {
		t.Fatalf("hapus property: %d", code)
	}
	if code, _ := do("DELETE", item, obj{"version": 2}); code != 200 || count(t, db, `SELECT count(*) FROM unit_items`) != 1 {
		t.Fatalf("hapus: %d", code)
	}
}

// Barang menyimpan nomor pilihannya, jadi nama baru, nonaktif, dan hapus di Konfigurasi harus terlihat di sana.
func TestBarangDariKonfigurasi(t *testing.T) {
	db, do, path, _ := setupUnit(t)
	reset := func() {
		db.Exec(`DELETE FROM unit_items`)
		db.Exec(`DELETE FROM property_options WHERE NOT builtin`)
	}
	reset()
	t.Cleanup(reset)
	send := func(method, to string, in obj, want int) obj {
		t.Helper()
		code, out := do(method, to, in)
		if code != want {
			t.Fatalf("%s %s %v: %d %v", method, to, in, code, out)
		}
		return out
	}
	first := func() obj {
		return send("GET", path, nil, 200)["property"].(obj)["items"].([]any)[0].(obj)
	}
	const options = "/api/pengaturan-property"
	send("POST", options, obj{"list": "barang", "name": "Air Fryer"}, 200)
	var id, garden int64
	db.QueryRow(`SELECT (SELECT id FROM property_options WHERE name = 'Air Fryer'), (SELECT id FROM property_options WHERE name = 'Taman')`).Scan(&id, &garden)
	at := options + "/" + jsonNum(id)
	list := path + "/fasilitas"
	send("POST", list, obj{"optionId": garden, "qty": 1}, 422) // fasilitas, bukan barang
	send("POST", list, obj{"optionId": id, "qty": 1}, 200)
	send("DELETE", at, obj{"version": 1}, 422)
	send("PUT", at, obj{"list": "barang", "name": "Penggoreng Udara", "active": false, "version": 1}, 200)
	i := first()
	if i["name"] != "Penggoreng Udara" {
		t.Fatalf("ganti nama: %v", i)
	}
	i["qty"] = 3
	send("PUT", list+"/"+jsonNum(i["id"]), i, 200)
	send("POST", list, obj{"optionId": id, "qty": 1}, 422)

	// Barang lama tanpa pilihan: tetap bisa diubah, dan bisa dihubungkan belakangan. Yang sudah terhubung tidak bisa dikosongkan.
	i = first()
	i["optionId"] = nil
	send("PUT", list+"/"+jsonNum(i["id"]), i, 422)
	mustExec(t, db, `UPDATE unit_items SET option_id = NULL, name = 'Sofa Bed'`)
	send("DELETE", at, obj{"version": 2}, 200)
	i["qty"] = 5
	send("PUT", list+"/"+jsonNum(i["id"]), i, 200)
	if i = first(); i["name"] != "Sofa Bed" || i["qty"] != 5.0 || i["optionId"] != nil {
		t.Fatalf("barang lama: %v", i)
	}
}
