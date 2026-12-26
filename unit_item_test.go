package main

import "testing"

func TestFasilitas(t *testing.T) {
	db, do, path, rooms := setupUnit(t)
	items := func(out obj) []any { return out["property"].(obj)["items"].([]any) }
	code, out := do("POST", path+"/fasilitas", obj{"name": " AC ", "brand": "Daikin", "qty": 2, "roomId": rooms[0]})
	if a := items(out)[0].(obj); code != 200 || a["name"] != "AC" || a["qty"] != 2.0 || a["roomId"] != rooms[0] {
		t.Fatalf("di ruangan: %d %v", code, out)
	}
	if code, out = do("POST", path+"/fasilitas", obj{"name": "Setrika", "qty": 1}); code != 200 || items(out)[1].(obj)["roomId"] != nil || items(out)[1].(obj)["brand"] != "" {
		t.Fatalf("di mana saja: %d %v", code, out)
	}
	for key, in := range map[string]obj{"name": {"qty": 1}, "qty": {"name": "TV", "qty": 0}} {
		if code, out := do("POST", path+"/fasilitas", in); code != 422 || out["fields"].(obj)[key] == nil || len(out["fields"].(obj)) != 1 {
			t.Errorf("%s: %d %v", key, code, out)
		}
	}
	if code, _ := do("POST", path+"/fasilitas", obj{"name": "TV", "qty": 1, "roomId": 999999}); code != 409 {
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
	form["units"] = []obj{{"name": "Pengganti", "kind": "Villa", "rooms": 1}}
	if code, _ := do("PUT", pathOf(v), obj{"form": form, "version": v["version"]}); code != 422 {
		t.Fatalf("hapus property: %d", code)
	}
	if code, _ := do("DELETE", item, obj{"version": 2}); code != 200 || count(t, db, `SELECT count(*) FROM unit_items`) != 1 {
		t.Fatalf("hapus: %d", code)
	}
}
