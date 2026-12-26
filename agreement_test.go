package main

import (
	"maps"
	"net/http/httptest"
	"strings"
	"testing"
)

const pdfBytes = "%PDF-1.4\n1 0 obj<</Type/Catalog>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF\n"

func TestPKS(t *testing.T) {
	db, do := setupVilla(t)
	_, v := do("POST", "/api/villa", obj{"form": fullForm(nil)})
	upload := func(kind string, body []byte) any {
		code, out := do("POST", pathOf(v)+"/"+kind, body)
		if code != 200 {
			t.Fatalf("unggah %s: %d %v", kind, code, out)
		}
		return out["id"]
	}
	put := func(a obj, advance bool) (int, obj) {
		return do("PUT", pathOf(v)+"/agreement", obj{"agreement": a, "version": v["version"], "advance": advance})
	}
	if code, _ := put(obj{}, false); code != 409 {
		t.Fatalf("PKS sebelum tahap 4: %d", code)
	}
	mustExec(t, db, `UPDATE villa_stages SET stage = 4`)
	mustExec(t, db, `INSERT INTO visits (villa_id, owner_share) SELECT id, 60 FROM villas`)

	pdf, foto, hal2 := upload("pdf", []byte(pdfBytes)), upload("foto", photoBytes(20)), upload("foto", photoBytes(20))
	for name, body := range map[string]string{"bukan PDF": "<html>", "terpotong": pdfBytes[:30]} {
		if code, _ := do("POST", pathOf(v)+"/pdf", []byte(body)); code != 422 {
			t.Errorf("%s: %d", name, code)
		}
	}
	if code, _ := do("POST", pathOf(v)+"/pdf", make([]byte, maxPDFBytes+1)); code != 413 {
		t.Errorf("PDF terlalu besar: %d", code)
	}

	// Setengah jadi boleh, lanjut belum. Bagi hasil ikut tahap 2, jadi tidak disebut kurang.
	code, out := put(obj{}, true)
	fields, _ := out["fields"].(obj)
	for _, k := range []string{"management", "owner", "signedOn", "signedTime", "validFrom", "validUntil"} {
		if fields[k] == nil {
			t.Errorf("%s harusnya wajib", k)
		}
	}
	if code != 422 || len(fields) != 6 {
		t.Fatalf("lanjut kosong: %d %v", code, fields)
	}
	if code, v = put(obj{"signedOn": "2026-12-24"}, false); code != 200 || v["agreement"].(obj)["ownerShare"] != nil {
		t.Fatalf("draf: %d %v", code, v["agreement"])
	}

	full := obj{"management": []obj{{"id": pdf, "tag": " PKS  Mesvara "}}, "owner": []obj{{"id": hal2}, {"id": foto}}, "photos": []obj{},
		"signedOn": "2026-12-24", "signedTime": "14:30", "validFrom": "2027-01-01", "validUntil": "2029-01-01", "ownerShare": nil}
	with := func(change obj) obj { f := maps.Clone(full); maps.Copy(f, change); return f }
	many := []obj{}
	for range 11 {
		many = append(many, obj{"id": upload("foto", photoBytes(5))})
	}
	for name, c := range map[string]struct {
		key    string
		change obj
	}{
		"berakhir sebelum mulai": {"validUntil", obj{"validUntil": "2027-01-01"}},
		"jam":                    {"signedTime", obj{"signedTime": "25:00"}},
		"tanggal":                {"signedOn", obj{"signedOn": "24-12-2026"}},
		"bagi hasil 100":         {"ownerShare", obj{"ownerShare": "100"}},
		"bagi hasil kosong":      {"ownerShare", obj{"ownerShare": ""}},
		"file dobel":             {"photos", obj{"owner": []obj{{"id": foto}}, "photos": []obj{{"id": hal2}, {"id": hal2}}}},
		"11 foto":                {"photos", obj{"photos": many}},
		"PDF sebagai foto":       {"form", obj{"management": []obj{{"id": hal2}}, "owner": []obj{{"id": foto}}, "photos": []obj{{"id": pdf}}}},
		"file tidak ada":         {"form", obj{"owner": []obj{{"id": 999999}}}},
		"nama dokumen panjang":   {"owner.0.tag", obj{"owner": []obj{{"id": foto, "tag": strings.Repeat("a", 121)}}}},
		"tag panjang":            {"photos.0.tag", obj{"photos": []obj{{"id": many[0]["id"], "tag": strings.Repeat("a", 61)}}}},
	} {
		code, out := put(with(c.change), true)
		if f, _ := out["fields"].(obj); code != 422 || f[c.key] == nil || len(f) != 1 {
			t.Errorf("%s: %d %v", name, code, out)
		}
	}
	// PDF tidak bisa dipakai sebagai foto tahap 2.
	if code, _ := do("PUT", pathOf(v)+"/visit", obj{"visit": obj{"heldOn": "2026-12-20", "ownerShare": "60", "people": []string{"Agastya"},
		"rooms": []obj{{"name": "A", "photos": []any{pdf}}}}, "version": v["version"]}); code != 422 {
		t.Errorf("PDF di tahap 2: %d", code)
	}

	many[0]["tag"], many[1]["tag"] = "Foto  bersama", "Notaris"
	code, v = put(with(obj{"photos": many[:10]}), true)
	if code != 200 || v["stage"] != 5.0 {
		t.Fatalf("lanjut: %d %v", code, v)
	}
	got := v["agreement"].(obj)
	photos, owner := got["photos"].([]any), got["owner"].([]any)
	if len(photos) != 10 || photos[0].(obj)["tag"] != "Foto bersama" || owner[0].(obj)["id"] != hal2 || got["signedTime"] != "14:30" ||
		got["management"].([]any)[0].(obj)["name"] != "Dokumen.pdf" || got["management"].([]any)[0].(obj)["tag"] != "PKS Mesvara" || owner[0].(obj)["tag"] != "" || got["ownerShare"] != "60" {
		t.Fatalf("isi: %v", got)
	}

	// Angka PKS tidak ikut berubah lagi. Setelah lanjut boleh diubah, tapi tidak boleh jadi kurang.
	mustExec(t, db, `UPDATE visits SET owner_share = 55`)
	if _, now := do("GET", pathOf(v), nil); now["agreement"].(obj)["ownerShare"] != "60" {
		t.Fatal("bagi hasil PKS ikut berubah")
	}
	if code, _ := put(full, true); code != 409 {
		t.Fatalf("lanjut dua kali: %d", code)
	}
	if code, _ := put(with(obj{"owner": []obj{}}), false); code != 422 {
		t.Fatalf("PKS pemilik dikosongkan: %d", code)
	}
	if code, v = put(with(obj{"ownerShare": "62,5"}), false); code != 200 || v["agreement"].(obj)["ownerShare"] != "62.5" {
		t.Fatalf("ubah: %d %v", code, v)
	}
}

func TestBukaPDF(t *testing.T) {
	db, auth, _ := setup(t)
	mustExec(t, db, `TRUNCATE villa_stages, villas, owners, villa_files, visits, visit_rooms, visit_photos, visit_people, visit_costs, proposal_items, owner_transfers, proposals, villa_units, agreements, agreement_files, readiness_tasks CASCADE`)
	mustExec(t, db, `INSERT INTO villas (name, created_by, updated_by) SELECT 'A', id, id FROM users`)
	h := (&server{auth: auth, files: dirStore(t.TempDir())}).handler()
	c := login(h, "r00t", goodPassword, false).Result().Cookies()[0]
	r := httptest.NewRequest("POST", "/api/villa/"+jsonNum(count(t, db, `SELECT id FROM villas`))+"/pdf", strings.NewReader(pdfBytes))
	r.Header.Set("X-Nama-File", "PKS%20Villa%20%C3%89.pdf")
	r.AddCookie(c)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	wantCode(t, "unggah", w, 200)

	path := "/api/foto/" + jsonNum(count(t, db, `SELECT id FROM villa_files`))
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	wantCode(t, "tanpa masuk", w, 401)
	r = httptest.NewRequest("GET", path, nil)
	r.AddCookie(c)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/pdf" || w.Body.String() != pdfBytes ||
		w.Header().Get("Content-Disposition") != "inline; filename*=utf-8''PKS%20Villa%20%C3%89.pdf" {
		t.Fatalf("PDF: %d %v", w.Code, w.Header())
	}
}
