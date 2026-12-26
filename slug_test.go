package main

import "testing"

func TestSlugs(t *testing.T) {
	names := []string{"DSADIN", "d'Sadin Villa", " Kamar  1 ", "kamar-1", "Kamar 1 4", "101", "Baru", "日本", "Joglo & Co."}
	want := []string{"dsadin", "dsadin-villa", "kamar-1", "kamar-1-4", "kamar-1-4-5", "101-6", "baru-7", "no-8", "joglo-co"}
	ids := make([]int64, len(names))
	for n := range names {
		ids[n] = int64(n + 1)
	}
	got := slugs(ids, names)
	for n, id := range ids {
		if got[id] != want[n] {
			t.Errorf("%q: %q, seharusnya %q", names[n], got[id], want[n])
		}
	}
}

func TestAlamatHalaman(t *testing.T) {
	db, do, path, rooms := setupUnit(t)
	_, byID := do("GET", path, nil)
	p := byID["property"].(obj)
	if p["slug"] != "villa-senja" || p["roomList"].([]any)[0].(obj)["slug"] != "kamar-1" {
		t.Fatalf("alamat: %v", p)
	}
	code, byName := do("GET", "/api/property/villa-senja", nil)
	if code != 200 || byName["property"].(obj)["id"] != p["id"] {
		t.Fatalf("lewat nama: %d", code)
	}
	if _, list := do("GET", "/api/property", nil); list["properties"].([]any)[0].(obj)["slug"] != "villa-senja" {
		t.Fatalf("daftar: %v", list)
	}
	if code, _ := do("GET", "/api/property/tidak-ada", nil); code != 404 {
		t.Fatalf("tidak ada: %d", code)
	}
	// Nama ruangan kembar tetap punya alamat sendiri.
	_, out := do("PUT", path+"/ruangan/"+jsonNum(rooms[1]), obj{"name": "Kamar 1", "kind": "Kamar Tidur", "version": 1})
	if got := out["property"].(obj)["roomList"].([]any)[1].(obj)["slug"]; got != "kamar-1-"+jsonNum(rooms[1]) {
		t.Fatalf("kembar: %v", got)
	}
	mustExec(t, db, `UPDATE villas SET operational_on = NULL`)
	if code, _ := do("GET", "/api/property/villa-senja", nil); code != 404 {
		t.Fatalf("belum operasional: %d", code)
	}
}
