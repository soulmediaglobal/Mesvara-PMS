package main

import "testing"

func TestHargaOTA(t *testing.T) {
	db, do, path, rooms := setupUnit(t)
	mustExec(t, db, `TRUNCATE unit_price_log`)
	prop := func(out obj) obj { return out["property"].(obj) }
	item := func(out obj, n int) obj { return prop(out)["profile"].(obj)["listings"].([]any)[n].(obj) }
	logs := func(out obj) []any { return prop(out)["priceLog"].([]any) }
	put := func(items ...obj) (int, obj) { return do("PUT", path+"/harga-ota", obj{"listings": items}) }

	do("POST", path+"/listing", obj{"ota": "Airbnb", "url": "https://a.id/1", "active": true, "commission": 500}) // komisi dari sini diabaikan
	_, out := do("POST", path+"/listing", obj{"ota": "Agoda", "url": "https://a.id/2", "roomId": rooms[0], "active": true})
	a, b := item(out, 0), item(out, 1)
	if a["commission"] != nil || a["setWeekday"] != nil || len(logs(out)) != 0 {
		t.Fatalf("awal: %v", out)
	}
	code, out := put(obj{"id": a["id"], "version": 1, "commission": 1750}, obj{"id": b["id"], "version": 1, "commission": 0, "setWeekday": 900000})
	if code != 200 || item(out, 0)["commission"] != 1750.0 || item(out, 1)["commission"] != 0.0 || item(out, 1)["setWeekday"] != 900000.0 {
		t.Fatalf("simpan: %d %v", code, out)
	}
	if last := prop(out)["lastCommission"].(obj); last["Airbnb"] != 1750.0 || last["Agoda"] != 0.0 || len(logs(out)) != 3 {
		t.Fatalf("riwayat: %v", out)
	}
	newest := logs(out)[0].(obj)
	if newest["ota"] != "Agoda" || newest["sold"] != "Kamar 1" || newest["field"] != "setWeekday" || newest["previous"] != nil || newest["value"] != 900000.0 || newest["by"] != "r00t" {
		t.Fatalf("isi riwayat: %v", newest)
	}
	// Tidak ada yang berubah: versi dan riwayat tetap.
	if code, out = put(obj{"id": a["id"], "version": 2, "commission": 1750}); code != 200 || item(out, 0)["version"] != 2.0 || len(logs(out)) != 3 {
		t.Fatalf("tanpa perubahan: %d %v", code, out)
	}
	// Satu gagal, semuanya batal.
	if code, _ := put(obj{"id": a["id"], "version": 2, "commission": 100}, obj{"id": b["id"], "version": 1}); code != 409 || count(t, db, `SELECT count(*) FROM unit_listings WHERE commission = 1750`) != 1 {
		t.Fatalf("versi lama: %d", code)
	}
	for _, bad := range []obj{{"commission": -1}, {"commission": 10000}, {"setWeekday": 0}, {"setWeekend": -5}} {
		bad["id"], bad["version"] = a["id"], 2
		if code, _ := put(bad); code != 422 {
			t.Errorf("%v: %d", bad, code)
		}
	}
	// Mengubah link atau status tidak menyentuh harga. Ganti kamar membuang harga ketikan, ganti OTA juga membuang komisi.
	b = item(out, 1)
	target := path + "/listing/" + jsonNum(b["id"])
	edit := func(key string, value any) obj {
		b[key] = value
		code, out := do("PUT", target, b)
		if code != 200 {
			t.Fatalf("ubah %s: %d %v", key, code, out)
		}
		for _, l := range prop(out)["profile"].(obj)["listings"].([]any) {
			if l.(obj)["id"] == b["id"] {
				b = l.(obj)
			}
		}
		return b
	}
	if l := edit("active", false); l["setWeekday"] != 900000.0 {
		t.Errorf("nonaktif: %v", l)
	}
	if l := edit("roomId", rooms[1]); l["setWeekday"] != nil || l["commission"] != 0.0 {
		t.Errorf("ganti kamar: %v", l)
	}
	if l := edit("ota", "Traveloka"); l["commission"] != nil {
		t.Errorf("ganti OTA: %v", l)
	}
}

func TestRiwayatHargaStandar(t *testing.T) {
	db, do, path, _ := setupUnit(t)
	_, out := do("GET", path, nil)
	for _, price := range []int{1000000, 1000000, 1200000} {
		_, out = do("PUT", path+"/harga", obj{"rentMode": "utuh", "prices": []obj{{"weekday": price}}, "version": out["property"].(obj)["version"]})
	}
	log := out["property"].(obj)["priceLog"].([]any)
	if len(log) != 2 || log[0].(obj)["previous"] != 1000000.0 || log[0].(obj)["value"] != 1200000.0 || log[0].(obj)["ota"] != "" || log[0].(obj)["sold"] != "Utuh" {
		t.Fatalf("riwayat: %v", log)
	}
	if count(t, db, `SELECT count(*) FROM unit_price_log WHERE ota IS NOT NULL AND unit_id = (SELECT max(unit_id) FROM unit_price_log)`) != 0 {
		t.Error("base price tercatat sebagai OTA")
	}
}
