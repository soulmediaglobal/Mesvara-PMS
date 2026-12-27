package main

import "testing"

func TestBeberapaVilla(t *testing.T) {
	db, do := setupVilla(t)
	units := func(list ...obj) obj { return obj{"form": fullForm(obj{"units": list}), "newOwner": true} }

	var taman, ac int64
	db.QueryRow(`SELECT (SELECT id FROM property_options WHERE list = 'fasilitas' AND name = 'Taman'), (SELECT id FROM property_options WHERE list = 'barang' AND name = 'AC')`).Scan(&taman, &ac)
	code, v := do("POST", "/api/villa", units(
		obj{"name": " Villa Senja ", "kindId": 8, "rooms": 4, "facilityIds": []int64{ac, taman, ac}, "facilities": []string{"Sauna"}}, obj{}, obj{"name": "Joglo", "kindId": 11, "rooms": 2}))
	if code != 200 {
		t.Fatalf("simpan: %d %v", code, v)
	}
	list := v["form"].(obj)["units"].([]any)
	if len(list) != 2 || jsonNum(list[0].(obj)["facilityIds"]) != jsonNum([]int64{taman, ac}) || jsonNum(list[0].(obj)["facilities"]) != `[]` || jsonNum(list[1].(obj)["facilityIds"]) != `[]` {
		t.Fatalf("isi: %s", jsonNum(list))
	}
	_, all := do("GET", "/api/villa", nil)
	row := all["villas"].([]any)[0].(obj)
	if row["name"] != "Villa Senja, Joglo" || row["units"] != 2.0 || row["rooms"] != 6.0 || row["kinds"] != "Villa, Guesthouse" || list[1].(obj)["kind"] != "Guesthouse" {
		t.Fatalf("daftar: %v", row)
	}
	_, opt := do("GET", "/api/pilihan", nil)
	if f := opt["facilities"].([]any); len(f) != 14 || f[0].(obj)["kind"] != "fasilitas" {
		t.Fatalf("pilihan fasilitas: %v", f)
	}

	for key, u := range map[string]obj{
		"units.0.rooms":      {"name": "A", "kindId": 10},
		"units.0.name":       {"kindId": 10, "rooms": 2},
		"units.0.kind":       {"name": "A", "rooms": 1},
		"units.0.facilities": {"name": "A", "kindId": 10, "rooms": 1, "facilityIds": []int64{8}},
	} {
		body := units(u)
		body["advance"] = true
		code, out := do("POST", "/api/villa", body)
		if f, _ := out["fields"].(obj); code != 422 || f[key] == nil || len(f) != 1 {
			t.Errorf("%s: %d %v", key, code, out)
		}
	}
	if code, _ := do("POST", "/api/villa", units(obj{"name": "A", "rooms": 0})); code != 422 {
		t.Errorf("nol kamar: %d", code)
	}

	if code, _ := do("POST", "/api/villa", units(obj{"name": "A", "kindId": 999999})); code != 422 {
		t.Errorf("jenis tidak dikenal: %d", code)
	}

	// Id villa tetap saat diubah, dan villa milik pendaftaran lain tidak bisa diambil.
	form := v["form"].(obj)
	form["units"] = []any{list[1], obj{"name": "Paviliun", "kindId": 8, "rooms": 1, "wilayah": "34.04.17.2001", "address": "A", "mapUrl": "maps.app.goo.gl/a"}}
	code, v2 := do("PUT", pathOf(v), obj{"form": form, "version": v["version"], "advance": true})
	got := v2["form"].(obj)["units"].([]any)
	if code != 200 || len(got) != 2 || got[0].(obj)["id"] != list[1].(obj)["id"] {
		t.Fatalf("ubah: %d %v", code, v2)
	}
	if code, _ := do("POST", "/api/villa", units(obj{"id": got[0].(obj)["id"], "name": "Curian"})); code != 409 {
		t.Fatalf("villa pendaftaran lain: %d", code)
	}
	if n := count(t, db, `SELECT count(*) FROM villa_units`); n != 2 {
		t.Fatalf("sisa: %d", n)
	}
}

func TestDaftarProperty(t *testing.T) {
	db, do := setupVilla(t)
	if code, out := do("GET", "/api/property", nil); code != 200 || jsonNum(out["properties"]) != "[]" {
		t.Fatalf("kosong: %d %v", code, out)
	}
	save := func(date string, units ...obj) {
		t.Helper()
		body := obj{"form": fullForm(obj{"units": units, "requestedOn": date}), "newOwner": true}
		if code, out := do("POST", "/api/villa", body); code != 200 {
			t.Fatalf("simpan: %d %v", code, out)
		}
	}
	save("2026-12-01", obj{"name": "Lama", "kindId": 8, "rooms": 3})
	save("2026-12-10", obj{"name": "Baru A", "kindId": 10, "rooms": 5}, obj{"kindId": 8, "rooms": 1}, obj{"name": "Baru B"})
	save("2026-12-20", obj{"name": "Belum siap", "kindId": 8, "rooms": 2})
	mustExec(t, db, `UPDATE villas SET operational_on = '2027-01-05' WHERE name <> 'Belum siap'`)

	_, out := do("GET", "/api/property", nil)
	list := out["properties"].([]any)
	names := []any{}
	for _, p := range list {
		names = append(names, p.(obj)["name"])
	}
	if jsonNum(names) != `["Baru A","Baru B","Lama"]` {
		t.Fatalf("urutan: %s", jsonNum(names))
	}
	a, b := list[0].(obj), list[1].(obj)
	if a["kind"] != "Resort" || a["rooms"] != 5.0 || a["ownerName"] == "" || a["operationalOn"] != "2027-01-05" || b["rooms"] != nil || b["kind"] != "" {
		t.Fatalf("isi: %v %v", a, b)
	}
}

// Property menyimpan nomor jenisnya, jadi nama baru, nonaktif, dan hapus di Konfigurasi harus terlihat di semua tempat.
func TestJenisDariKonfigurasi(t *testing.T) {
	db, do, unit, _ := setupUnit(t)
	reset := func() {
		db.Exec(`UPDATE villa_units SET kind_id = NULL`)
		db.Exec(`DELETE FROM property_options WHERE NOT builtin`)
	}
	db.Exec(`DELETE FROM property_options WHERE NOT builtin`)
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
	send("POST", path, obj{"list": "jenis", "name": "Homestay"}, 200)
	var id int64
	if err := db.QueryRow(`SELECT id FROM property_options WHERE name = 'Homestay'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	at := path + "/" + jsonNum(id)

	// Dari Profile: jenis baru bisa dipakai, dan pendaftarannya ikut berubah.
	profile := func(kind any, want int) obj {
		t.Helper()
		p := send("GET", unit, nil, 200)["property"].(obj)
		prof := p["profile"].(obj)
		place := prof["place"].(obj)
		place["kindId"] = kind
		return send("PUT", unit+"/identitas", obj{"place": place, "info": obj{}, "version": p["version"], "villaVersion": prof["villaVersion"]}, want)
	}
	profile(id, 200)
	send("PUT", at, obj{"name": "Homestay Keluarga", "active": true, "version": 1}, 200)
	p := send("GET", unit, nil, 200)["property"].(obj)
	rows := send("GET", "/api/villa", nil, 200)["villas"].([]any)
	list := send("GET", "/api/property", nil, 200)["properties"].([]any)
	for where, got := range map[string]any{"detail": p["kind"], "profile": p["profile"].(obj)["place"].(obj)["kind"], "pendaftaran": rows[0].(obj)["kinds"], "daftar": list[0].(obj)["kind"]} {
		if got != "Homestay Keluarga" {
			t.Errorf("%s: %v", where, got)
		}
	}
	send("DELETE", at, obj{"version": 2}, 422)

	// Nonaktif: property ini masih bisa disimpan, yang lain ditolak.
	send("PUT", at, obj{"name": "Homestay Keluarga", "active": false, "version": 2}, 200)
	profile(id, 200)
	v := send("GET", pathOf(rows[0].(obj)), nil, 200)
	send("PUT", pathOf(v), obj{"form": v["form"], "version": v["version"]}, 200)
	other := func(kind any) obj {
		return obj{"form": fullForm(obj{"ownerPhone": "081299998888", "units": []obj{{"name": "Lain", "kindId": kind, "rooms": 1}}})}
	}
	if f := send("POST", "/api/villa", other(id), 422)["fields"].(obj); f["units.0.kind"] == nil {
		t.Fatalf("jenis nonaktif: %v", f)
	}
	send("POST", "/api/villa", other(5), 422) // sumber permintaan, bukan jenis
	if f := profile(nil, 422)["fields"].(obj); f["kind"] == nil {
		t.Fatalf("dikosongkan: %v", f)
	}
	profile(9, 200)
	profile(id, 422)
	send("DELETE", at, obj{"version": 3}, 200)
}

// Centang di pendaftaran menyimpan nomor pilihannya, jadi nama baru, nonaktif, dan hapus di Konfigurasi harus terlihat di sana.
func TestFasilitasDariKonfigurasi(t *testing.T) {
	db, do := setupVilla(t)
	reset := func() {
		db.Exec(`DELETE FROM unit_facilities`)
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
	const path = "/api/pengaturan-property"
	send("POST", path, obj{"list": "fasilitas", "name": "Gazebo"}, 200)
	var id int64
	if err := db.QueryRow(`SELECT id FROM property_options WHERE name = 'Gazebo'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	at := path + "/" + jsonNum(id)
	unit := obj{"name": "A", "kindId": 8, "rooms": 1, "facilityIds": []int64{id}}
	v := send("POST", "/api/villa", obj{"form": fullForm(obj{"units": []obj{unit}}), "advance": true}, 200)

	send("DELETE", at, obj{"version": 1}, 422)
	send("PUT", at, obj{"list": "barang", "name": "Gazebo Kayu", "active": false, "version": 1}, 200)
	found := false
	for _, f := range send("GET", "/api/pilihan", nil, 200)["facilities"].([]any) {
		if f := f.(obj); f["name"] == "Gazebo Kayu" {
			found = f["active"] == false && f["kind"] == "barang"
		}
	}
	if !found {
		t.Fatal("nonaktif yang masih dipakai harus ikut")
	}
	other := fullForm(obj{"ownerPhone": "081299998888", "units": []obj{{"name": "B", "kindId": 8, "rooms": 1, "facilityIds": []int64{id}}}})
	send("POST", "/api/villa", obj{"form": other}, 422)

	// Catatan lama bisa dipertahankan atau dilepas, tapi tidak bisa ditambah.
	mustExec(t, db, `UPDATE villa_units SET facilities = '{Dapur,WiFi}'`)
	save := func(ids []any, old []any) obj {
		t.Helper()
		v = send("GET", pathOf(v), nil, 200)
		u := v["form"].(obj)["units"].([]any)[0].(obj)
		u["facilityIds"], u["facilities"] = ids, old
		v = send("PUT", pathOf(v), obj{"form": v["form"], "version": v["version"]}, 200)
		return v["form"].(obj)["units"].([]any)[0].(obj)
	}
	if u := save([]any{id}, []any{"WiFi", "Dapur", "Sauna"}); jsonNum(u["facilities"]) != `["Dapur","WiFi"]` || jsonNum(u["facilityIds"]) != jsonNum([]int64{id}) {
		t.Fatalf("dipertahankan: %v", u)
	}
	if u := save([]any{}, []any{"WiFi"}); jsonNum(u["facilities"]) != `["WiFi"]` || jsonNum(u["facilityIds"]) != `[]` {
		t.Fatalf("dilepas: %v", u)
	}
	send("DELETE", at, obj{"version": 2}, 200)
}
