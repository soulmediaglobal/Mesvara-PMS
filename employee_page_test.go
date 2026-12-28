package main

import (
	"strings"
	"testing"
)

func TestHalamanKaryawan(t *testing.T) {
	db, do := setupVilla(t)
	mustExec(t, db, `TRUNCATE candidates, candidate_files, employees CASCADE`)
	send := func(method, to string, in any, want int) obj {
		t.Helper()
		code, out := do(method, to, in)
		if code != want {
			t.Fatalf("%s %s %v: %d %v", method, to, in, code, out)
		}
		return out
	}
	photo := func() any { t.Helper(); return send("POST", "/api/berkas/foto", photoBytes(20), 200)["id"] }
	first := func(out obj) obj { return out["employees"].([]any)[0].(obj) }

	e := first(send("POST", "/api/karyawan", obj{"name": "Raka", "status": "Kontrak", "address": " Jl.  Mawar 1 ", "emergencyName": "Sari", "emergencyPhone": "0812 0000 0002",
		"contractFrom": "2026-03-01", "contractUntil": "2027-02-28", "probationUntil": "2026-06-01"}, 200))
	if e["address"] != "Jl. Mawar 1" || e["emergencyPhone"] != "+6281200000002" || e["contractUntil"] != "2027-02-28" || e["probationUntil"] != "" || e["photo"] != nil || e["hasPay"] != false {
		t.Fatalf("data: %v", e)
	}
	page := "/api/karyawan/" + jsonNum(e["id"])
	for key, change := range map[string]obj{"contractUntil": {"contractUntil": "2026-02-01"}, "emergencyPhone": {"emergencyPhone": "12"}, "address": {"address": strings.Repeat("a", 301)}} {
		in := obj{"name": "Raka", "status": "Kontrak", "contractFrom": "2026-03-01", "active": true, "version": e["version"]}
		for k, v := range change {
			in[k] = v
		}
		if out := send("PUT", page, in, 422); out["fields"].(obj)[key] == nil {
			t.Errorf("%s: %v", key, out)
		}
	}
	e["status"] = "Tetap"
	if e = first(send("PUT", page, e, 200)); e["contractUntil"] != "" || e["contractFrom"] != "2026-03-01" || e["emergencyName"] != "Sari" {
		t.Fatalf("jadi tetap: %v", e)
	}

	// Gaji dan rekening.
	pay := obj{"pay": 2500000, "payPer": "bulan", "bank": "BCA", "accountNumber": "123 456-7890", "accountHolder": "Raka", "version": e["version"]}
	for key, change := range map[string]obj{"payPer": {"pay": 100}, "pay": {"pay": -5, "payPer": "bulan"}, "accountNumber": {"bank": "BCA"}, "bank": {"accountNumber": "1234567890"}} {
		change["version"] = e["version"]
		if out := send("PUT", page+"/gaji", change, 422); out["fields"].(obj)[key] == nil {
			t.Errorf("%s: %v", key, out)
		}
	}
	e = first(send("PUT", page+"/gaji", pay, 200))
	send("PUT", page+"/gaji", pay, 409)
	if p := send("GET", page+"/gaji", nil, 200)["pay"].(obj); p["accountNumber"] != "1234567890" || p["version"] != e["version"] || e["hasPay"] != true || e["hasAccount"] != true {
		t.Fatalf("gaji: %v %v", p, e)
	}

	// Dokumen: satu file hanya untuk satu tempat.
	ktp, face := photo(), photo()
	send("PUT", page+"/dokumen", obj{"ktp": []any{ktp, photo(), photo()}, "version": e["version"]}, 422)
	send("PUT", page+"/dokumen", obj{"ktp": []any{ktp}, "cv": []any{ktp}, "version": e["version"]}, 422)
	send("PUT", page+"/dokumen", obj{"ktp": []any{999999}, "version": e["version"]}, 422)
	e = first(send("PUT", page+"/dokumen", obj{"ktp": []any{ktp}, "version": e["version"]}, 200))
	e = first(send("PUT", page+"/dokumen", obj{"ktp": []any{ktp}, "contract": []any{photo()}, "version": e["version"]}, 200))
	if d := send("GET", page+"/dokumen", nil, 200)["documents"].(obj); len(d["ktp"].([]any)) != 1 || len(d["contract"].([]any)) != 1 || e["hasKtp"] != true || e["hasContract"] != true {
		t.Fatalf("dokumen: %v", d)
	}
	send("POST", "/api/kandidat", obj{"candidate": obj{"name": "Lain", "ktp": []any{ktp}}}, 422)

	// Foto profil: KTP tidak bisa dijadikan foto, dan tanpa foto jawabannya 404.
	send("GET", page+"/foto", nil, 404)
	send("PUT", page+"/foto", obj{"photo": ktp}, 422)
	if e = first(send("PUT", page+"/foto", obj{"photo": face}, 200)); e["photo"] != face {
		t.Fatalf("foto: %v", e)
	}
	send("PUT", "/api/karyawan/999999/foto", obj{"photo": photo()}, 404)
	send("GET", "/api/karyawan/999999/gaji", nil, 404)
	send("GET", "/api/karyawan/999999/dokumen", nil, 404)
	send("PUT", page+"/dokumen", obj{"cv": []any{face}, "version": e["version"]}, 422)
	if code, _ := do("GET", page+"/foto", nil); code != 200 {
		t.Fatalf("buka foto: %d", code)
	}

	// File yang masih dipakai tidak ikut dibersihkan.
	mustExec(t, db, `UPDATE candidate_files SET created_at = now() - interval '2 days'`)
	if err := cleanupCandidateFiles(t.Context(), db, dirStore(t.TempDir())); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, `SELECT count(*) FROM candidate_files`); n != 3 {
		t.Fatalf("file tersisa %d", n)
	}
	send("PUT", page+"/foto", obj{"photo": nil}, 200)

	// Log menyebut bagian yang diubah, dan gaji ditandai penting.
	if n := count(t, db, `SELECT count(*) FROM audit_log WHERE place = 'Karyawan › Raka › Gaji' AND important`); n < 1 {
		t.Error("gaji tidak tercatat di log")
	}
	if n := count(t, db, `SELECT count(*) FROM audit_log WHERE place = 'Karyawan › Raka › Dokumen' AND changes::text LIKE '%KTP%'`); n < 1 {
		t.Error("dokumen tidak tercatat di log")
	}
}
