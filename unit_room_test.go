package main

import (
	"context"
	"testing"
)

func TestRuangan(t *testing.T) {
	db, do := setupVilla(t)
	register := func(units ...obj) (obj, []any) {
		t.Helper()
		code, v := do("POST", "/api/villa", obj{"form": fullForm(obj{"units": units}), "newOwner": true})
		if code != 200 {
			t.Fatalf("daftar: %d %v", code, v)
		}
		return v, v["form"].(obj)["units"].([]any)
	}
	v, units := register(obj{"name": "Villa Senja", "kind": "Villa", "rooms": 3, "facilities": []string{"AC"}}, obj{"name": "Joglo", "kind": "Villa", "rooms": 1})
	unit := "/api/property/" + jsonNum(units[0].(obj)["id"])
	joglo := "/api/property/" + jsonNum(units[1].(obj)["id"])

	if code, _ := do("GET", unit, nil); code != 404 {
		t.Fatalf("belum operasional: %d", code)
	}
	mustExec(t, db, `UPDATE villas SET operational_on = '2027-01-05'`)

	// Kamar awal dibuat sekali, walau halaman dibuka berkali-kali.
	do("GET", unit, nil)
	code, out := do("GET", unit, nil)
	p := out["property"].(obj)
	list := p["roomList"].([]any)
	if code != 200 || len(list) != 3 || list[0].(obj)["name"] != "Kamar 1" || list[2].(obj)["kind"] != "Kamar Tidur" || jsonNum(p["facilities"]) != `["AC"]` {
		t.Fatalf("kamar awal: %d %v", code, p)
	}

	upload := func(villa obj) any {
		_, out := do("POST", pathOf(villa)+"/foto", photoBytes(20))
		return out["id"]
	}
	p1, p2, visitPhoto := upload(v), upload(v), upload(v)
	mustExec(t, db, `INSERT INTO visits (villa_id) SELECT id FROM villas`)
	mustExec(t, db, `INSERT INTO visit_rooms (villa_id, name) SELECT id, 'Kamar depan' FROM villas`)
	mustExec(t, db, `INSERT INTO visit_photos (file_id, room_id, pos) SELECT `+jsonNum(visitPhoto)+`, id, 0 FROM visit_rooms`)
	if _, out := do("GET", unit, nil); jsonNum(out["property"].(obj)["visitRooms"]) != `[{"name":"Kamar depan","photos":[`+jsonNum(visitPhoto)+`]}]` {
		t.Fatalf("foto visit: %v", out["property"].(obj)["visitRooms"])
	}

	first := list[0].(obj)
	room := unit + "/ruangan/" + jsonNum(first["id"])
	body := obj{"name": " Kamar  Utama ", "kind": "Kamar Tidur", "version": 1, "subkind": "Dapur", "photos": []any{p2, p1, visitPhoto}}
	code, out = do("PUT", room, body)
	if code != 200 || out["savedRoom"] != first["id"] {
		t.Fatalf("simpan: %d %v", code, out)
	}
	p = out["property"].(obj)
	got := p["roomList"].([]any)[0].(obj)
	if got["name"] != "Kamar Utama" || jsonNum(got["photos"]) != jsonNum([]any{p2, p1, visitPhoto}) ||
		got["subkind"] != "" || len(p["visitRooms"].([]any)) != 0 {
		t.Fatalf("isi: %v", p)
	}
	if code, _ := do("PUT", room, body); code != 409 {
		t.Fatalf("versi lama: %d", code)
	}

	// Ruangan baru cukup nama dan jenis.
	code, out = do("POST", unit+"/ruangan", obj{"name": "Dapur", "kind": "Area Lain", "subkind": "Dapur"})
	if code != 200 || len(out["property"].(obj)["roomList"].([]any)) != 4 {
		t.Fatalf("ruangan baru: %d %v", code, out)
	}
	dapur := out["savedRoom"]

	other, _ := register(obj{"name": "Lain", "kind": "Villa", "rooms": 1})
	for key, in := range map[string]obj{
		"name":    {"kind": "Area Lain", "subkind": "Dapur"},
		"kind":    {"name": "A", "kind": "Gudang"},
		"subkind": {"name": "A", "kind": "Area Lain"},
		"photos":  {"name": "A", "kind": "Area Lain", "subkind": "Dapur", "photos": []any{p1}},
		"form":    {"name": "A", "kind": "Area Lain", "subkind": "Dapur", "photos": []any{upload(other)}},
	} {
		code, out := do("POST", unit+"/ruangan", in)
		if f, _ := out["fields"].(obj); code != 422 || f[key] == nil || len(f) != 1 {
			t.Errorf("%s: %d %v", key, code, out)
		}
	}
	if n := count(t, db, `SELECT count(*) FROM unit_rooms`); n != 4 {
		t.Fatalf("yang ditolak ikut tersimpan: %d", n)
	}

	// Ruangan property lain tidak bisa diubah atau dihapus lewat property ini.
	id := jsonNum(dapur)
	if code, _ := do("PUT", joglo+"/ruangan/"+id, obj{"name": "A", "kind": "Area Lain", "subkind": "Dapur", "version": 1}); code != 409 {
		t.Fatalf("ubah lewat property lain: %d", code)
	}
	if code, _ := do("DELETE", joglo+"/ruangan/"+id, obj{"version": 1}); code != 409 {
		t.Fatalf("hapus lewat property lain: %d", code)
	}

	// Kamar awal yang dihapus tidak muncul lagi.
	do("DELETE", unit+"/ruangan/"+id, obj{"version": 1})
	code, _ = do("DELETE", unit+"/ruangan/"+jsonNum(list[2].(obj)["id"]), obj{"version": 1})
	_, out = do("GET", unit, nil)
	if n := len(out["property"].(obj)["roomList"].([]any)); code != 200 || n != 2 {
		t.Fatalf("hapus: %d %d", code, n)
	}

	// Foto ruangan tidak ikut dibuang saat aplikasi dinyalakan.
	mustExec(t, db, `DELETE FROM visit_photos`)
	mustExec(t, db, `UPDATE villa_files SET created_at = now() - interval '2 days'`)
	if err := cleanupPhotos(context.Background(), db, dirStore(t.TempDir())); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, `SELECT count(*) FROM villa_files`); n != 3 {
		t.Fatalf("sisa foto: %d", n)
	}

	// Di pendaftaran, property yang ruangannya sudah berisi tidak bisa dihapus. Yang masih kosong bisa.
	do("GET", joglo, nil)
	_, v = do("GET", pathOf(v), nil)
	form := v["form"].(obj)
	both := form["units"].([]any)
	form["units"] = both[1:]
	if code, out := do("PUT", pathOf(v), obj{"form": form, "version": v["version"]}); code != 422 || out["fields"].(obj)["units"] == nil {
		t.Fatalf("hapus property berisi: %d %v", code, out)
	}
	form["units"] = both[:1]
	if code, out := do("PUT", pathOf(v), obj{"form": form, "version": v["version"]}); code != 200 {
		t.Fatalf("hapus property kosong: %d %v", code, out)
	}
}

func TestBanner(t *testing.T) {
	db, do := setupVilla(t)
	_, v := do("POST", "/api/villa", obj{"form": fullForm(nil)})
	path := "/api/property/" + jsonNum(v["form"].(obj)["units"].([]any)[0].(obj)["id"])
	upload := func(villa obj) any {
		_, out := do("POST", pathOf(villa)+"/foto", photoBytes(20))
		return out["id"]
	}
	first, second := upload(v), upload(v)
	if code, _ := do("PUT", path+"/banner", obj{"photo": first}); code != 404 {
		t.Fatalf("belum operasional: %d", code)
	}
	mustExec(t, db, `UPDATE villas SET operational_on = '2027-01-05'`)
	mustExec(t, db, `INSERT INTO visits (villa_id) SELECT id FROM villas`)
	mustExec(t, db, `INSERT INTO visit_rooms (villa_id, name) SELECT id, 'Depan' FROM villas`)
	mustExec(t, db, `INSERT INTO visit_photos (file_id, room_id, pos) SELECT `+jsonNum(second)+`, id, 0 FROM visit_rooms`)
	_, out := do("GET", path, nil)
	if p := out["property"].(obj); p["banner"] != nil || p["visitPhoto"] != second {
		t.Fatalf("cadangan: %v %v", p["banner"], p["visitPhoto"])
	}
	code, out := do("PUT", path+"/banner", obj{"photo": first})
	if code != 200 || out["property"].(obj)["banner"] != first {
		t.Fatalf("ganti: %d %v", code, out)
	}
	_, other := do("POST", "/api/villa", obj{"form": obj{"units": []obj{{"name": "Lain"}}}})
	for _, photo := range []any{upload(other), 0, 999999} {
		if code, _ := do("PUT", path+"/banner", obj{"photo": photo}); code != 422 {
			t.Errorf("foto %v: %d", photo, code)
		}
	}
	mustExec(t, db, `UPDATE villa_files SET created_at = now() - interval '2 days'`)
	if err := cleanupPhotos(context.Background(), db, dirStore(t.TempDir())); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, `SELECT count(*) FROM villa_files`); n != 2 {
		t.Fatalf("sisa foto: %d", n)
	}
}
