package main

import (
	"database/sql"
	"testing"
)

// setupUnit membuat satu property dengan 3 kamar yang siap operasional.
func setupUnit(t *testing.T) (*sql.DB, func(string, string, any) (int, obj), string, []any) {
	t.Helper()
	db, do := setupVilla(t)
	_, v := do("POST", "/api/villa", obj{"form": fullForm(obj{"units": []obj{{"name": "Villa Senja", "kind": "Villa", "rooms": 3}}})})
	path := "/api/property/" + jsonNum(v["form"].(obj)["units"].([]any)[0].(obj)["id"])
	mustExec(t, db, `UPDATE villas SET operational_on = '2027-01-05'`)
	_, out := do("GET", path, nil)
	ids := []any{}
	for _, r := range out["property"].(obj)["roomList"].([]any) {
		ids = append(ids, r.(obj)["id"])
	}
	return db, do, path, ids
}

func TestHarga(t *testing.T) {
	db, do, path, rooms := setupUnit(t)
	_, out := do("GET", path, nil)
	version := out["property"].(obj)["version"]
	put := func(mode string, prices ...obj) (int, obj) {
		code, out := do("PUT", path+"/harga", obj{"rentMode": mode, "prices": prices, "version": version})
		if code == 200 {
			version = out["property"].(obj)["version"]
		}
		return code, out
	}
	code, out := put("dua", obj{"weekday": 1500000, "weekend": 1900000}, obj{"roomId": rooms[0], "weekday": 550000})
	if code != 200 || len(out["property"].(obj)["prices"].([]any)) != 2 || out["property"].(obj)["rentMode"] != "dua" {
		t.Fatalf("simpan: %d %v", code, out)
	}
	// Ganti cara sewa saja: harga lama tetap ada. Harga utuh disimpan ulang, tidak jadi dobel.
	put("kamar")
	_, out = put("utuh", obj{"weekday": 1600000})
	prices := out["property"].(obj)["prices"].([]any)
	if len(prices) != 2 || prices[0].(obj)["weekday"] != 1600000.0 || prices[0].(obj)["weekend"] != nil || prices[1].(obj)["weekday"] != 550000.0 {
		t.Fatalf("setelah ganti: %v", prices)
	}
	if code, _ := put("sembarang"); code != 422 {
		t.Errorf("cara sewa: %d", code)
	}
	if code, _ := put("utuh", obj{"weekday": -1}); code != 422 {
		t.Errorf("harga minus: %d", code)
	}
	mustExec(t, db, `UPDATE unit_rooms SET kind = 'Ruang Tamu' WHERE id = `+jsonNum(rooms[1]))
	if code, _ := put("kamar", obj{"roomId": rooms[1], "weekday": 1000}); code != 409 {
		t.Errorf("harga dapur: %d", code)
	}
}
