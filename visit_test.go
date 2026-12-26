package main

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"maps"
	"net/http/httptest"
	"os"
	"testing"
)

func photoBytes(side int) []byte {
	var b bytes.Buffer
	jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, side, side)), nil)
	return b.Bytes()
}

func TestVisit(t *testing.T) {
	db, do := setupVilla(t)
	_, v := do("POST", "/api/villa", obj{"form": fullForm(nil)})
	put := func(visit obj, advance bool) (int, obj) {
		return do("PUT", pathOf(v)+"/visit", obj{"visit": visit, "version": v["version"], "advance": advance})
	}
	if code, _ := put(obj{}, false); code != 409 {
		t.Fatalf("visit sebelum tahap 1 selesai: %d", code)
	}
	_, v = do("PUT", pathOf(v), obj{"form": v["form"], "version": v["version"], "advance": true})

	photo := func(villa obj) any {
		code, out := do("POST", pathOf(villa)+"/foto", photoBytes(20))
		if code != 200 {
			t.Fatalf("unggah: %d %v", code, out)
		}
		return out["id"]
	}
	p1, p2, nota := photo(v), photo(v), photo(v)

	// Setengah jadi boleh, lanjut belum.
	code, out := put(obj{"rooms": []obj{{"name": "Dapur"}, {}}, "costs": []obj{{"name": "Bensin"}}}, true)
	fields := out["fields"].(obj)
	for _, k := range []string{"heldOn", "ownerShare", "people", "rooms.0.photos", "costs.0.amount"} {
		if fields[k] == nil {
			t.Errorf("%s harusnya wajib", k)
		}
	}
	if code != 422 || len(fields) != 5 {
		t.Fatalf("lanjut: %d %v", code, fields)
	}
	code, v = put(obj{"rooms": []obj{{"name": "Dapur"}, {}}, "costs": []obj{{"name": "Bensin"}}}, false)
	if code != 200 || len(v["visit"].(obj)["rooms"].([]any)) != 1 {
		t.Fatalf("draf: %d %v", code, v)
	}

	full := obj{"heldOn": "2026-12-20", "ownerShare": "62,5", "notes": "Setelah biaya operasional",
		"people": []string{"fellyzania", " Orang  Baru ", "orang baru"},
		"rooms":  []obj{{"name": "Kamar 1", "photos": []any{p2, p1}}, {"name": "Dapur", "photos": []any{photo(v)}}},
		"costs":  []obj{{"name": "Bensin", "amount": 150000, "receipt": nota}, {"name": "Makan", "amount": 80000}}}
	with := func(change obj) obj { f := maps.Clone(full); maps.Copy(f, change); return f }
	for key, change := range map[string]obj{
		"heldOn":         {"heldOn": "2026-11-30"},
		"ownerShare":     {"ownerShare": "100"},
		"rooms":          {"rooms": []obj{}},
		"rooms.1.photos": {"rooms": []obj{{"name": "A", "photos": []any{p1}}, {"name": "B", "photos": []any{p1}}}},
		"costs.0.amount": {"costs": []obj{{"name": "A", "amount": -5}}},
		"form":           {"rooms": []obj{{"name": "A", "photos": []any{999999}}}},
	} {
		code, out := put(with(change), true)
		if f, _ := out["fields"].(obj); code != 422 || f[key] == nil || len(f) != 1 {
			t.Errorf("%s: %d %v", key, code, out)
		}
	}
	// Foto villa lain tidak bisa dipakai.
	_, other := do("POST", "/api/villa", obj{"form": obj{"units": []obj{{"name": "Lain"}}}})
	if code, _ := put(with(obj{"rooms": []obj{{"name": "A", "photos": []any{photo(other)}}}}), false); code != 422 {
		t.Fatalf("foto villa lain: %d", code)
	}

	// Sebelum tanggal permintaan masuk ditolak walau hanya disimpan. Hari yang sama dan tanggal yang belum tiba boleh.
	if code, _ := put(with(obj{"heldOn": "2026-11-30"}), false); code != 422 {
		t.Fatalf("draf sebelum permintaan masuk: %d", code)
	}
	if code, v = put(with(obj{"heldOn": "2026-12-01"}), false); code != 200 {
		t.Fatalf("hari yang sama: %d", code)
	}
	full["heldOn"] = "2099-01-01"
	code, v = put(full, true)
	if code != 200 || v["stage"] != 3.0 {
		t.Fatalf("lanjut: %d %v", code, v)
	}
	got := v["visit"].(obj)
	room := got["rooms"].([]any)[0].(obj)
	if got["ownerShare"] != "62.5" || room["name"] != "Kamar 1" || room["photos"].([]any)[0] != p2 ||
		jsonNum(got["people"]) != `["Fellyzania","Orang Baru"]` || got["costs"].([]any)[0].(obj)["receipt"] != nota {
		t.Fatalf("isi: %v", got)
	}
	if _, opt := do("GET", "/api/pilihan", nil); jsonNum(opt["people"]) != `["Agastya","Fellyzania","Orang Baru"]` {
		t.Fatalf("pilihan orang: %v", opt["people"])
	}

	// Setelah lanjut masih bisa diubah, tapi tidak boleh jadi kurang. Nama yang tidak dipakai hilang dari pilihan.
	if code, _ := put(with(obj{"people": []string{}}), false); code != 422 {
		t.Fatalf("peserta dikosongkan: %d", code)
	}
	if code, _ := put(full, true); code != 409 {
		t.Fatalf("lanjut dua kali: %d", code)
	}
	if code, v = put(with(obj{"people": []string{"Agastya"}, "costs": []obj{}}), false); code != 200 {
		t.Fatalf("ubah: %d", code)
	}
	if n := count(t, db, `SELECT count(*) FROM people`); n != 2 {
		t.Fatalf("orang: %d", n)
	}
	if n := count(t, db, `SELECT count(*) FROM villa_stages WHERE villa_id = `+jsonNum(v["id"])); n != 3 {
		t.Fatalf("tahap: %d", n)
	}
}

func TestFoto(t *testing.T) {
	db, auth, _ := setup(t)
	mustExec(t, db, `TRUNCATE villa_stages, villas, owners, villa_files, visits, visit_rooms, visit_photos, visit_people, visit_costs, proposal_items, owner_transfers, proposals, villa_units, agreements, agreement_files, readiness_tasks CASCADE`)
	dir := t.TempDir()
	h := (&server{auth: auth, files: dirStore(dir)}).handler()
	c := login(h, "r00t", goodPassword, false).Result().Cookies()[0]
	do := func(method, path string, body []byte, in bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, bytes.NewReader(body))
		if in {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	mustExec(t, db, `INSERT INTO villas (name, created_by, updated_by) SELECT 'A', id, id FROM users`)
	id := jsonNum(count(t, db, `SELECT id FROM villas`))
	up := "/api/villa/" + id + "/foto"

	wantCode(t, "tanpa masuk", do("POST", up, photoBytes(10), false), 401)
	wantCode(t, "bukan foto", do("POST", up, []byte("<svg onload=alert(1)>"), true), 422)
	wantCode(t, "terpotong", do("POST", up, photoBytes(400)[:700], true), 422)
	wantCode(t, "sisi terlalu besar", do("POST", up, photoBytes(4097), true), 422)
	wantCode(t, "file terlalu besar", do("POST", up, make([]byte, maxPhotoBytes+1), true), 413)
	wantCode(t, "villa tidak ada", do("POST", "/api/villa/999999/foto", photoBytes(10), true), 404)
	wantCode(t, "benar", do("POST", up, photoBytes(10), true), 200)

	photo := "/api/foto/" + jsonNum(count(t, db, `SELECT id FROM villa_files`))
	w := do("GET", photo, nil, true)
	wantCode(t, "buka", w, 200)
	if w.Header().Get("Content-Type") != "image/jpeg" || !bytes.Equal(w.Body.Bytes(), photoBytes(10)) {
		t.Fatal("isi foto berbeda")
	}
	wantCode(t, "buka tanpa masuk", do("GET", photo, nil, false), 401)

	files := func() int { e, _ := os.ReadDir(dir); return len(e) }
	if err := cleanupPhotos(context.Background(), db, dirStore(dir)); err != nil || files() != 1 {
		t.Fatalf("foto baru ikut terbuang: %v", err)
	}
	mustExec(t, db, `UPDATE villa_files SET created_at = now() - interval '2 days'`)
	mustExec(t, db, `INSERT INTO visits (villa_id) SELECT id FROM villas`)
	mustExec(t, db, `INSERT INTO visit_costs (villa_id, receipt_id) SELECT villa_id, id FROM villa_files`)
	if err := cleanupPhotos(context.Background(), db, dirStore(dir)); err != nil || files() != 1 {
		t.Fatalf("foto yang dipakai terbuang: %v", err)
	}
	mustExec(t, db, `DELETE FROM visit_costs`)
	mustExec(t, db, `INSERT INTO owner_transfers (villa_id, pos, proof_id, created_by) SELECT villa_id, 0, id, created_by FROM villa_files`)
	if err := cleanupPhotos(context.Background(), db, dirStore(dir)); err != nil || files() != 1 {
		t.Fatalf("bukti transfer terbuang: %v", err)
	}
	mustExec(t, db, `DELETE FROM owner_transfers`)
	mustExec(t, db, `INSERT INTO proposal_items (villa_id, pos, receipt_id) SELECT villa_id, 0, id FROM villa_files`)
	if err := cleanupPhotos(context.Background(), db, dirStore(dir)); err != nil || files() != 1 {
		t.Fatalf("nota barang terbuang: %v", err)
	}
	mustExec(t, db, `DELETE FROM proposal_items`)
	mustExec(t, db, `INSERT INTO agreements (villa_id) SELECT id FROM villas`)
	mustExec(t, db, `INSERT INTO agreement_files (file_id, villa_id, kind, pos) SELECT id, villa_id, 'owner', 0 FROM villa_files`)
	if err := cleanupPhotos(context.Background(), db, dirStore(dir)); err != nil || files() != 1 {
		t.Fatalf("dokumen PKS terbuang: %v", err)
	}
	mustExec(t, db, `DELETE FROM agreement_files`)
	if err := cleanupPhotos(context.Background(), db, dirStore(dir)); err != nil || files() != 0 {
		t.Fatalf("foto tak terpakai tersisa: %v", err)
	}
}
