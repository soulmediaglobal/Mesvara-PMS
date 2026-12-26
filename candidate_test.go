package main

import (
	"maps"
	"testing"
)

func TestRekrutmen(t *testing.T) {
	db, do := setupVilla(t)
	mustExec(t, db, `TRUNCATE candidates, candidate_files, employees CASCADE`)
	send := func(method, to string, in any, want int) obj {
		t.Helper()
		code, out := do(method, to, in)
		if code != want {
			t.Fatalf("%s %s: %d %v", method, to, code, out)
		}
		return out
	}
	positions := send("GET", "/api/karyawan", nil, 200)["positions"].([]any)
	if len(positions) == 0 {
		positions = send("POST", "/api/posisi", obj{"name": "Teknisi"}, 200)["positions"].([]any)
	}
	position := positions[0].(obj)["id"]
	photo := func() any { t.Helper(); return send("POST", "/api/berkas/foto", photoBytes(20), 200)["id"] }
	var c obj
	save := func(change obj, advance bool, want int) obj {
		t.Helper()
		in := maps.Clone(c)
		maps.Copy(in, change)
		out := send("PUT", "/api/kandidat/"+jsonNum(c["id"]), obj{"candidate": in, "advance": advance}, want)
		if want == 200 {
			c = out["candidate"].(obj)
		}
		return out
	}

	// Jalur lengkap: setiap tahap terkunci sampai syaratnya lengkap.
	send("POST", "/api/kandidat", obj{"candidate": obj{"phone": "081311112222"}}, 422)
	send("POST", "/api/kandidat", obj{"candidate": obj{"name": "Rani"}, "advance": true}, 422)
	if n := count(t, db, `SELECT count(*) FROM candidates`); n != 0 {
		t.Fatalf("calon tersimpan padahal ditolak: %d", n)
	}
	c = send("POST", "/api/kandidat", obj{"candidate": obj{"name": "Rani", "cv": []any{photo()}}}, 200)["candidate"].(obj)
	if c["stage"] != 1.0 || len(c["tasks"].([]any)) != 4 || len(c["cv"].([]any)) != 1 {
		t.Fatalf("calon baru: %v", c)
	}
	save(obj{"phone": "081311112222", "positionId": position, "status": "Kontrak"}, true, 200)
	save(obj{"phone": ""}, false, 422) // yang wajib di tahap selesai tidak boleh dikosongkan
	save(obj{"interviewOn": "2026-12-20", "interviewResult": "Tidak lolos"}, true, 422)
	save(obj{"interviewOn": "2026-12-20", "interviewTime": "10:00", "interviewResult": "Lolos"}, true, 200)
	save(obj{"pay": 2500000, "payPer": "bulan", "startOn": "2027-01-04", "answer": "Setuju"}, true, 200)
	save(obj{"ktp": []any{photo()}, "contract": []any{photo()}}, true, 422)
	save(obj{"ktp": []any{999999}}, false, 422)
	save(obj{"ktp": c["cv"]}, false, 422) // satu file tidak bisa dipakai dua kali
	save(obj{"ktp": []any{photo()}, "contract": []any{photo()}, "contractFrom": "2027-01-04", "contractUntil": "2026-01-04"}, true, 422)
	save(obj{"ktp": []any{photo()}, "contract": []any{photo(), photo()}, "contractFrom": "2027-01-04", "contractUntil": "2028-01-03"}, true, 200)
	save(nil, true, 422)
	save(obj{"tasks": []obj{{"name": "Training", "done": true}}}, true, 200)
	if c["stage"] != 6.0 || c["employeeId"] == nil || len(c["history"].([]any)) != 5 {
		t.Fatalf("aktif: %v", c)
	}
	e := send("GET", "/api/karyawan", nil, 200)["employees"].([]any)[0].(obj)
	if e["name"] != "Rani" || e["status"] != "Kontrak" || e["joinedOn"] != "2027-01-04" || e["candidateId"] != c["id"] || e["positionId"] != position {
		t.Fatalf("karyawan: %v", e)
	}
	save(obj{"name": "Nama Lain", "bank": "BCA"}, false, 200) // catatan tahap 1 sampai 3 tidak berubah lagi
	if c["name"] != "Rani" || c["bank"] != "BCA" {
		t.Fatalf("setelah aktif: %v", c)
	}
	send("PUT", "/api/kandidat/"+jsonNum(c["id"])+"/hasil", obj{"outcome": "Tidak lolos", "version": c["version"]}, 409)
	send("DELETE", "/api/posisi/"+jsonNum(position), nil, 422)
	if code, _ := do("GET", "/api/berkas/"+jsonNum(c["ktp"].([]any)[0]), nil); code != 200 {
		t.Fatalf("buka KTP: %d", code)
	}

	// Jalur pendek untuk Harian, dan nama yang sudah dipakai karyawan.
	c = send("POST", "/api/kandidat", obj{"candidate": obj{"name": "rani", "phone": "081311113333", "positionId": position, "status": "Harian"}, "advance": true}, 200)["candidate"].(obj)
	if c["stage"] != 3.0 {
		t.Fatalf("jalur pendek: %v", c)
	}
	save(obj{"pay": 100000, "payPer": "kunjungan", "startOn": "2027-01-04", "answer": "Setuju"}, true, 200)
	docs := obj{"ktp": []any{photo()}, "contract": []any{photo()}}
	if out := save(docs, true, 422); out["fields"].(obj)["form"] == nil {
		t.Fatalf("nama kembar: %v", out)
	}
	docs["name"] = "Rani Putri"
	save(docs, true, 200)
	if c["stage"] != 6.0 {
		t.Fatalf("harian aktif: %v", c)
	}

	// Dihentikan, lalu dilanjutkan lagi.
	c = send("POST", "/api/kandidat", obj{"candidate": obj{"name": "Bayu"}}, 200)["candidate"].(obj)
	result := func(outcome string, want int) {
		t.Helper()
		out := send("PUT", "/api/kandidat/"+jsonNum(c["id"])+"/hasil", obj{"outcome": outcome, "outcomeReason": "Penuh", "version": c["version"]}, want)
		if want == 200 {
			c = out["candidate"].(obj)
		}
	}
	result("Entah", 422)
	result("Simpan untuk nanti", 200)
	save(obj{"notes": "x"}, false, 422)
	result("", 200)
	if c["outcomeReason"] != "" {
		t.Fatalf("lanjut lagi: %v", c)
	}
	save(obj{"notes": "x"}, false, 200)
	c["version"] = 1.0
	save(nil, false, 409)

	mustExec(t, db, `UPDATE candidate_files SET created_at = now() - interval '2 days'`)
	before := count(t, db, `SELECT count(*) FROM candidate_documents`)
	if err := cleanupCandidateFiles(t.Context(), db, dirStore(t.TempDir())); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, `SELECT count(*) FROM candidate_files`); n != before {
		t.Fatalf("file tersisa %d, dipakai %d", n, before)
	}
}
