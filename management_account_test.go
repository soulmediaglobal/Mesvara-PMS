package main

import (
	"maps"
	"strings"
	"testing"
)

func TestRekeningManajemen(t *testing.T) {
	db, do := setupVilla(t)
	mustExec(t, db, `TRUNCATE management_accounts`)
	t.Cleanup(func() { db.Exec(`TRUNCATE management_accounts`) })
	const path = "/api/rekening-manajemen"
	send := func(method, to string, change obj, want int) obj {
		t.Helper()
		in := obj{"bank": "bca", "number": "123 456-7890", "holder": "PT Mesvara", "purpose": "operasional"}
		maps.Copy(in, change)
		code, out := do(method, to, in)
		if code != want {
			t.Fatalf("%s %s %v: %d %v", method, to, change, code, out)
		}
		return out
	}
	for key, change := range map[string]obj{
		"bank": {"bank": " "}, "number": {"number": "12a"}, "holder": {"holder": ""}, "purpose": {"purpose": "x"}, "purposeNote": {"purpose": "lainnya"},
		"openedOn": {"opening": 0}, "opening": {"openedOn": "2026-01-01"},
	} {
		if out := send("POST", path, change, 422); len(out["fields"].(obj)) != 1 || out["fields"].(obj)[key] == nil {
			t.Errorf("%s: %v", key, out)
		}
	}
	send("POST", path, obj{"openedOn": "2026-01-01", "opening": -1}, 422)

	out := send("POST", path, nil, 200)
	a := out["accounts"].([]any)[0].(obj)
	if a["bank"] != "BCA" || a["number"] != "1234567890" || a["opening"] != nil || len(out["banks"].([]any)) != len(bankList) {
		t.Fatalf("baru: %v", a)
	}
	// Nomor yang sama di bank yang sama ditolak, di bank lain boleh. BPR diketik sendiri. Saldo awal 0 berbeda dari kosong.
	send("POST", path, nil, 422)
	out = send("POST", path, obj{"bank": "BPR Contoh Jogja", "purpose": "lainnya", "purposeNote": "Dana darurat", "openedOn": "2026-12-01", "opening": 0}, 200)
	b := out["accounts"].([]any)[1].(obj)
	if b["bank"] != "BPR Contoh Jogja" || b["purposeNote"] != "Dana darurat" || b["opening"] != 0.0 || b["openedOn"] != "2026-12-01" {
		t.Fatalf("bank lain: %v", b)
	}
	at := func(a obj) string { return path + "/" + jsonNum(a["id"]) }
	send("PUT", at(b), obj{"version": 1}, 422)
	out = send("PUT", at(b), obj{"bank": "BNI", "purpose": "penampung", "purposeNote": "sisa", "version": 1}, 200)
	if b := out["accounts"].([]any)[1].(obj); b["purposeNote"] != "" || b["opening"] != nil || b["version"] != 2.0 {
		t.Fatalf("ubah: %v", b)
	}
	send("PUT", at(b), obj{"bank": "BRI", "version": 1}, 409)
	send("DELETE", at(b), obj{"version": 1}, 409)
	if out = send("DELETE", at(b), obj{"version": 2}, 200); len(out["accounts"].([]any)) != 1 {
		t.Fatalf("hapus: %v", out)
	}
}

func TestDaftarBank(t *testing.T) {
	seen := map[string]bool{}
	for _, b := range bankList {
		if key := strings.ToLower(b.Name); seen[key] || b.About == "" {
			t.Errorf("dobel atau tanpa keterangan: %v", b)
		} else {
			seen[key] = true
		}
	}
	for _, name := range banks { // supaya nanti bisa dihubungkan tanpa mengubah data
		if !seen[strings.ToLower(name)] {
			t.Errorf("%s tidak ada di bankList", name)
		}
	}
}
