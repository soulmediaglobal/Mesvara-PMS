package main

import "testing"

func TestBeberapaVilla(t *testing.T) {
	db, do := setupVilla(t)
	units := func(list ...obj) obj { return obj{"form": fullForm(obj{"units": list}), "newOwner": true} }

	code, v := do("POST", "/api/villa", units(
		obj{"name": " Villa Senja ", "kind": "Villa", "rooms": 4, "facilities": []string{"kolam renang", "Sauna  kayu", "sauna kayu", ""}}, obj{}, obj{"name": "Joglo", "kind": "Guesthouse", "rooms": 2}))
	if code != 200 {
		t.Fatalf("simpan: %d %v", code, v)
	}
	list := v["form"].(obj)["units"].([]any)
	if len(list) != 2 || jsonNum(list[0].(obj)["facilities"]) != `["Kolam renang","Sauna kayu"]` || jsonNum(list[1].(obj)["facilities"]) != `[]` {
		t.Fatalf("isi: %s", jsonNum(list))
	}
	_, all := do("GET", "/api/villa", nil)
	row := all["villas"].([]any)[0].(obj)
	if row["name"] != "Villa Senja, Joglo" || row["units"] != 2.0 || row["rooms"] != 6.0 || row["kinds"] != "Villa, Guesthouse" || list[1].(obj)["kind"] != "Guesthouse" {
		t.Fatalf("daftar: %v", row)
	}
	_, opt := do("GET", "/api/pilihan", nil)
	if f := opt["facilities"].([]any); len(f) != len(facilities)+1 || f[len(f)-1] != "Sauna kayu" {
		t.Fatalf("pilihan fasilitas: %v", f)
	}

	for key, u := range map[string]obj{
		"units.0.rooms":      {"name": "A", "kind": "Resort"},
		"units.0.name":       {"kind": "Resort", "rooms": 2},
		"units.0.kind":       {"name": "A", "rooms": 1},
		"units.0.facilities": {"name": "A", "kind": "Resort", "rooms": 1, "facilities": []string{string(make([]byte, 61))}},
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

	if code, _ := do("POST", "/api/villa", units(obj{"name": "A", "kind": "Hotel"})); code != 422 {
		t.Errorf("jenis tidak dikenal: %d", code)
	}

	// Id villa tetap saat diubah, dan villa milik pendaftaran lain tidak bisa diambil.
	form := v["form"].(obj)
	form["units"] = []any{list[1], obj{"name": "Paviliun", "kind": "Villa", "rooms": 1, "wilayah": "34.04.17.2001", "address": "A", "mapUrl": "maps.app.goo.gl/a"}}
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
	save("2026-12-01", obj{"name": "Lama", "kind": "Villa", "rooms": 3})
	save("2026-12-10", obj{"name": "Baru A", "kind": "Resort", "rooms": 5}, obj{"kind": "Villa", "rooms": 1}, obj{"name": "Baru B"})
	save("2026-12-20", obj{"name": "Belum siap", "kind": "Villa", "rooms": 2})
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
