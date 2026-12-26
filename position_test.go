package main

import "testing"

func TestPosisiKaryawan(t *testing.T) {
	db, do, _, _ := setupUnit(t)
	mustExec(t, db, `TRUNCATE employees CASCADE`)
	mustExec(t, db, `TRUNCATE candidates CASCADE; DELETE FROM positions`)
	send := func(method, to string, in any, want int) obj {
		t.Helper()
		code, out := do(method, to, in)
		if code != want {
			t.Fatalf("%s %s %v: %d %v", method, to, in, code, out)
		}
		return out
	}
	send("POST", "/api/posisi", obj{"name": "Sopir"}, 200)
	out := send("POST", "/api/posisi", obj{"name": "  Juru  Masak "}, 200)
	list := out["positions"].([]any)
	if len(list) != 2 || list[0].(obj)["name"] != "Juru Masak" || list[0].(obj)["active"] != 0.0 {
		t.Fatalf("daftar: %v", list)
	}
	cook, driver := list[0].(obj)["id"], list[1].(obj)["id"]
	send("POST", "/api/posisi", obj{"name": "sopir"}, 422)
	send("POST", "/api/posisi", obj{"name": " "}, 422)
	send("PUT", "/api/posisi/"+jsonNum(cook), obj{"name": "SOPIR"}, 422)

	out = send("POST", "/api/karyawan", obj{"name": "Wati", "positionId": driver}, 200)
	wati := out["employees"].([]any)[0].(obj)
	if wati["position"] != "Sopir" {
		t.Fatalf("posisi karyawan: %v", wati)
	}
	// Ganti nama terbawa ke karyawan. Yang dipakai tidak bisa dihapus, walau karyawannya nonaktif.
	out = send("PUT", "/api/posisi/"+jsonNum(driver), obj{"name": "sopir"}, 200)
	if e := out["employees"].([]any)[0].(obj); e["position"] != "sopir" {
		t.Fatalf("ganti nama: %v", e)
	}
	wati["active"] = false
	send("PUT", "/api/karyawan/"+jsonNum(wati["id"]), wati, 200)
	send("DELETE", "/api/posisi/"+jsonNum(driver), nil, 422)
	out = send("DELETE", "/api/posisi/"+jsonNum(cook), nil, 200)
	if left := out["positions"].([]any); len(left) != 1 || left[0].(obj)["inactive"] != 1.0 {
		t.Fatalf("sisa: %v", left)
	}
	send("POST", "/api/karyawan", obj{"name": "Dewi", "positionId": cook}, 422)
	send("DELETE", "/api/posisi/"+jsonNum(cook), nil, 409)
}
