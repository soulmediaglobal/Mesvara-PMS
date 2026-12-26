package main

import (
	"context"
	"testing"
)

func TestKegiatan(t *testing.T) {
	db, do, path, _ := setupUnit(t)
	_, out := do("GET", path, nil)
	villa := "/api/villa/" + jsonNum(out["property"].(obj)["villaId"])
	_, photo := do("POST", villa+"/foto", photoBytes(20))
	proof := photo["id"]
	path += "/kegiatan"

	code, out := do("POST", path, obj{"doneOn": "2027-01-06", "description": " Servis kolam ", "cost": 350000, "payer": "Pemilik", "proof": proof})
	if code != 200 {
		t.Fatalf("catat: %d %v", code, out)
	}
	code, out = do("POST", path, obj{"doneOn": "2027-01-08", "description": "Ganti sprei", "payer": "Manajemen"})
	list := out["activities"].([]any)
	first, second := list[0].(obj), list[1].(obj)
	if code != 200 || first["description"] != "Ganti sprei" || first["payer"] != "" || second["description"] != "Servis kolam" || second["proof"] != proof {
		t.Fatalf("daftar: %v", list)
	}
	for key, in := range map[string]obj{
		"doneOn":      {"description": "A"},
		"description": {"doneOn": "2027-01-06"},
		"cost":        {"doneOn": "2027-01-06", "description": "A", "cost": -1, "payer": "Pemilik"},
		"payer":       {"doneOn": "2027-01-06", "description": "A", "cost": 1000},
		"proof":       {"doneOn": "2027-01-06", "description": "A", "proof": proof},
		"form":        {"doneOn": "2027-01-06", "description": "A", "proof": 999999},
	} {
		if code, out := do("POST", path, in); code != 422 || out["fields"].(obj)[key] == nil {
			t.Errorf("%s: %d %v", key, code, out)
		}
	}

	item := path + "/" + jsonNum(second["id"])
	second["cost"] = 400000
	code, out = do("PUT", item, second)
	if code != 200 || out["activities"].([]any)[1].(obj)["cost"] != 400000.0 {
		t.Fatalf("ubah: %d %v", code, out)
	}
	if code, _ := do("POST", path, obj{"doneOn": "2026-01-06", "description": "Token listrik", "cost": 100000, "payer": "Kas Operasional Property"}); code != 200 {
		t.Fatalf("kas operasional: %d", code)
	}
	if code, _ := do("PUT", item, second); code != 409 {
		t.Fatalf("versi lama: %d", code)
	}
	mustExec(t, db, `UPDATE villa_files SET created_at = now() - interval '2 days'`)
	if err := cleanupPhotos(context.Background(), db, dirStore(t.TempDir())); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, `SELECT count(*) FROM villa_files`); n != 1 {
		t.Fatal("bukti ikut dibuang")
	}
	if code, out := do("DELETE", item, obj{"version": 2}); code != 200 || len(out["activities"].([]any)) != 2 {
		t.Fatalf("hapus: %d %v", code, out)
	}
}
