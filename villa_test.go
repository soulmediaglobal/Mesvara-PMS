package main

import (
	"database/sql"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type obj = map[string]any

func setupVilla(t *testing.T) (*sql.DB, func(method, path string, body any) (int, obj)) {
	t.Helper()
	db, _, h := setup(t)
	mustExec(t, db, `TRUNCATE villa_stages, villas, owners, villa_files, visits, visit_rooms, visit_photos, visit_people, visit_costs, proposal_items, owner_transfers, proposals, villa_units, agreements, agreement_files, readiness_tasks CASCADE`)
	mustExec(t, db, `DELETE FROM people WHERE NOT fixed`)
	c := login(h, "r00t", goodPassword, false).Result().Cookies()[0]
	return db, func(method, path string, body any) (int, obj) {
		b, raw := body.([]byte)
		if !raw {
			b, _ = json.Marshal(body)
		}
		r := httptest.NewRequest(method, path, strings.NewReader(string(b)))
		r.AddCookie(c)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var out obj
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
}

func fullForm(change obj) obj {
	f := obj{"source": "Whatsapp Fely", "requestedOn": "2026-12-01",
		"ownerName": "Budi Santoso", "ownerPhone": "0812-3456-7890", "ownerEmail": "", "managerSame": true,
		"units": []obj{{"name": "Villa Senja", "kind": "Villa", "rooms": 4}}}
	maps.Copy(f, change)
	units, _ := f["units"].([]obj)
	for _, u := range units { // lokasi hanya ditulis di tes yang membutuhkannya
		for key, value := range (obj{"wilayah": "34.04.17.2001", "address": "Jl. Mawar 1", "mapUrl": "maps.app.goo.gl/abc"}) {
			if _, ok := u[key]; !ok && len(u) > 0 {
				u[key] = value
			}
		}
	}
	return f
}

func pathOf(v obj) string { return "/api/villa/" + jsonNum(v["id"]) }
func jsonNum(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestVillaWajibMasuk(t *testing.T) {
	_, _, h := setup(t)
	for _, p := range []string{"/api/villa", "/api/villa/1", "/api/pilihan", "/api/property", "/api/property/1", "/api/karyawan"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", p, nil))
		wantCode(t, p, w, 401)
	}
	db, do := setupVilla(t)
	mustExec(t, db, `UPDATE users SET role = 'owner'`)
	defer mustExec(t, db, `UPDATE users SET role = 'super_admin'`)
	if code, _ := do("GET", "/api/villa", nil); code != 403 {
		t.Fatalf("pemilik bisa membuka daftar: %d", code)
	}
}

func TestVillaSetengahJadiLaluLanjut(t *testing.T) {
	db, do := setupVilla(t)
	if code, out := do("POST", "/api/villa", obj{"form": obj{}}); code != 422 || out["fields"] == nil {
		t.Fatalf("kosong semua: %d %v", code, out)
	}
	code, v := do("POST", "/api/villa", obj{"form": obj{"ownerName": "Budi", "units": []obj{{"wilayah": "34.04"}}}})
	if code != 200 || v["stage"] != 1.0 {
		t.Fatalf("setengah jadi: %d %v", code, v)
	}
	form := v["form"].(obj)
	if form["units"].([]any)[0].(obj)["wilayah"] != "34.04" || form["ownerName"] != "Budi" {
		t.Fatalf("isi: %v", form)
	}

	// Belum lengkap: semua isian wajib disebut, email tidak.
	code, out := do("PUT", pathOf(v), obj{"form": form, "version": v["version"], "advance": true})
	fields := out["fields"].(obj)
	for _, k := range []string{"source", "requestedOn", "ownerPhone", "managerName", "managerPhone", "units.0.name", "units.0.wilayah", "units.0.address", "units.0.mapUrl", "units.0.kind", "units.0.rooms"} {
		if fields[k] == nil {
			t.Errorf("%s harusnya wajib", k)
		}
	}
	if code != 422 || len(fields) != 11 {
		t.Fatalf("lanjut tanpa lengkap: %d %v", code, fields)
	}

	code, v2 := do("PUT", pathOf(v), obj{"form": fullForm(obj{"ownerId": form["ownerId"]}), "version": v["version"], "advance": true})
	if code != 200 || v2["stage"] != 2.0 {
		t.Fatalf("lanjut: %d %v", code, v2)
	}
	form = v2["form"].(obj)
	if form["ownerPhone"] != "+6281234567890" || form["units"].([]any)[0].(obj)["mapUrl"] != "https://maps.app.goo.gl/abc" {
		t.Fatalf("isi: %v", form)
	}
	stages := v2["stages"].([]any)
	if len(stages) != 2 || stages[0].(obj)["finishedAt"] == nil || stages[1].(obj)["finishedAt"] != nil {
		t.Fatalf("tanggal tahap: %v", stages)
	}
	if n := count(t, db, `SELECT count(*) FROM owners`); n != 1 {
		t.Fatalf("pemilik: %d", n)
	}

	// Setelah lanjut: tidak bisa lanjut dua kali, isian wajib tidak boleh dikosongkan.
	if code, _ := do("PUT", pathOf(v), obj{"form": form, "version": v2["version"], "advance": true}); code != 409 {
		t.Fatalf("lanjut dua kali: %d", code)
	}
	if code, _ := do("PUT", pathOf(v), obj{"form": fullForm(obj{"ownerId": form["ownerId"], "units": []obj{{"name": "A", "kind": "Villa", "rooms": 1, "mapUrl": ""}}}), "version": v2["version"]}); code != 422 {
		t.Fatalf("dikosongkan: %d", code)
	}
	code, v3 := do("PUT", pathOf(v), obj{"form": fullForm(obj{"ownerId": form["ownerId"], "units": []obj{{"name": "Villa Baru", "kind": "Cottage", "rooms": 2}}}), "version": v2["version"]})
	if code != 200 || v3["stage"] != 2.0 || v3["form"].(obj)["units"].([]any)[0].(obj)["name"] != "Villa Baru" {
		t.Fatalf("ubah setelah lanjut: %d %v", code, v3)
	}
}

func TestVillaIsianSalah(t *testing.T) {
	_, do := setupVilla(t)
	tomorrow := time.Now().In(wib).AddDate(0, 0, 1).Format(time.DateOnly)
	for key, value := range map[string]string{
		"source": "TikTok", "requestedOn": tomorrow, "ownerPhone": "12345", "ownerEmail": "budi@",
		"ownerAddress": strings.Repeat("a", 501), "ownerName": "a\x00b",
	} {
		code, out := do("POST", "/api/villa", obj{"form": fullForm(obj{key: value})})
		fields, _ := out["fields"].(obj)
		if code != 422 || fields[key] == nil || len(fields) != 1 {
			t.Errorf("%s: %d %v", key, code, out)
		}
	}
	for _, p := range []string{"/api/villa/999999", "/api/villa/abc", "/api/villa/0"} {
		if code, _ := do("GET", p, nil); code != 404 {
			t.Errorf("%s: %d", p, code)
		}
	}
}

func TestNomorHP(t *testing.T) {
	for in, want := range map[string]string{"0812 3456 7890": "+6281234567890", "+62 812-3456-7890": "+6281234567890",
		"6281234567890": "+6281234567890", "81234567890": "+6281234567890", "+62 (0)812 3456 7890": "+6281234567890",
		"+61 412 345 678": "+61412345678", "0061412345678": "+61412345678", "": ""} {
		if got, ok := normalizePhone(in); !ok || got != want {
			t.Errorf("%q: %q %v", in, got, ok)
		}
	}
	for _, in := range []string{"0812", "abc", "08123456789012345", "0812345678x"} {
		if got, ok := normalizePhone(in); ok {
			t.Errorf("%q diterima sebagai %q", in, got)
		}
	}
}

func TestPemilikSama(t *testing.T) {
	db, do := setupVilla(t)
	_, a := do("POST", "/api/villa", obj{"form": fullForm(nil)})
	owner := a["form"].(obj)["ownerId"]

	b := fullForm(obj{"units": []obj{{"name": "Villa Fajar", "rooms": 1}}, "ownerPhone": "+62 81234567890"})
	code, out := do("POST", "/api/villa", obj{"form": b})
	if code != 409 || out["owners"].([]any)[0].(obj)["villas"].([]any)[0] != "Villa Senja" {
		t.Fatalf("tidak ditawarkan: %d %v", code, out)
	}
	if _, out := do("POST", "/api/pemilik/cari", obj{"phone": "081234567890"}); len(out["owners"].([]any)) != 1 {
		t.Fatalf("cari: %v", out)
	}

	b["ownerId"] = owner
	code, vb := do("POST", "/api/villa", obj{"form": b})
	if code != 200 || vb["ownerVillas"].([]any)[0] != "Villa Senja" || count(t, db, `SELECT count(*) FROM owners`) != 1 {
		t.Fatalf("pakai yang ada: %d %v", code, vb)
	}

	// Ubah pemilik lewat villa B: villa A ikut berubah, dan form A yang lama ditolak.
	b["ownerName"] = "Budi S."
	if code, _ := do("PUT", pathOf(vb), obj{"form": b, "version": vb["version"]}); code != 200 {
		t.Fatalf("ubah: %d", code)
	}
	if _, now := do("GET", pathOf(a), nil); now["form"].(obj)["ownerName"] != "Budi S." {
		t.Fatal("villa A tidak ikut")
	}
	if code, _ := do("PUT", pathOf(a), obj{"form": a["form"], "version": a["version"]}); code != 409 {
		t.Fatalf("form usang diterima: %d", code)
	}

	// Lepas dari pemilik bersama, lalu pemilik yang tidak dipakai lagi ikut hilang.
	_, vb = do("GET", pathOf(vb), nil)
	b["ownerId"], b["ownerName"] = nil, "Orang Lain"
	code, vb = do("PUT", pathOf(vb), obj{"form": b, "version": vb["version"], "newOwner": true})
	if code != 200 || count(t, db, `SELECT count(*) FROM owners`) != 2 {
		t.Fatalf("lepas: %d %v", code, vb)
	}
	b["ownerId"], b["ownerName"] = owner, "Budi S."
	if code, _ := do("PUT", pathOf(vb), obj{"form": b, "version": vb["version"]}); code != 200 || count(t, db, `SELECT count(*) FROM owners`) != 1 {
		t.Fatalf("pemilik yatim tersisa: %d", code)
	}
}

func TestSimpanBersamaan(t *testing.T) {
	db, do := setupVilla(t)
	codes := make([]int, 8)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Go(func() { codes[i], _ = do("POST", "/api/villa", obj{"form": fullForm(nil)}) })
	}
	wg.Wait()
	ok := 0
	for _, c := range codes {
		if c == 200 {
			ok++
		} else if c != http.StatusConflict {
			t.Fatalf("%v", codes)
		}
	}
	if ok != 1 || count(t, db, `SELECT count(*) FROM owners`) != 1 {
		t.Fatalf("pemilik dobel: %v", codes)
	}

	_, v := do("GET", "/api/villa", nil)
	row := v["villas"].([]any)[0].(obj)
	_, full := do("GET", pathOf(row), nil)
	var advanced [4]int
	for i := range advanced {
		wg.Go(func() {
			advanced[i], _ = do("PUT", pathOf(row), obj{"form": full["form"], "version": full["version"], "advance": true})
		})
	}
	wg.Wait()
	if n := count(t, db, `SELECT count(*) FROM villa_stages`); n != 2 {
		t.Fatalf("tahap dobel: %d %v", n, advanced)
	}
}

func TestPilihan(t *testing.T) {
	_, do := setupVilla(t)
	_, opt := do("GET", "/api/pilihan", nil)
	if len(opt["sources"].([]any)) != 7 || len(opt["wilayah"].([]any)) != 522 {
		t.Fatal("pilihan tidak lengkap")
	}
}

func TestDaftarVilla(t *testing.T) {
	_, do := setupVilla(t)
	do("POST", "/api/villa", obj{"form": fullForm(obj{"requestedOn": "2026-12-05", "units": []obj{{"name": "Baru", "rooms": 2}, {"name": "Dua", "rooms": 3}}})})
	do("POST", "/api/villa", obj{"form": fullForm(obj{"requestedOn": "2026-11-01", "ownerPhone": "0813-0000-0000", "units": []obj{{"name": "Lama", "rooms": 2}, {"name": "Tanpa kamar"}}})})
	_, out := do("GET", "/api/villa", nil)
	rows := out["villas"].([]any)
	first, second := rows[0].(obj), rows[1].(obj)
	if first["requestedOn"] != "2026-12-05" || first["rooms"] != 5.0 || first["units"] != 2.0 {
		t.Fatalf("terbaru: %v", first)
	}
	if second["requestedOn"] != "2026-11-01" || second["rooms"] != 0.0 {
		t.Fatalf("terlama: %v", second)
	}
}
