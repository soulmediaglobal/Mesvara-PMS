package main

import (
	"context"
	"maps"
	"testing"
	"time"
)

func TestPropertySudahBerjalan(t *testing.T) {
	db, do := setupVilla(t)
	today := time.Now().In(wib).Format(time.DateOnly)
	put := func(v obj, part string, body obj) (int, obj) {
		b := obj{"version": v["version"]}
		maps.Copy(b, body)
		return do("PUT", pathOf(v)+part, b)
	}
	field := func(out obj, key string) any { f, _ := out["fields"].(obj); return f[key] }

	// Property baru: tanda "Belum ada" tidak berlaku.
	_, v := do("POST", "/api/villa", obj{"form": fullForm(nil), "advance": true})
	if v["form"].(obj)["running"] != false || v["stages"].([]any)[0].(obj)["finishedOn"] != today {
		t.Fatalf("bawaan: %v", v)
	}
	all := []string{"visit", "photos", "share"}
	if code, out := put(v, "/visit", obj{"visit": obj{}, "advance": true, "absent": all}); code != 422 || len(out["fields"].(obj)) != 4 {
		t.Fatalf("property baru melewati tahap 2: %d %v", code, out)
	}

	if code, _ := put(v, "/stage-date", obj{"stage": 1}); code != 422 {
		t.Fatalf("property baru tanpa tanggal: %d", code)
	}

	// Diganti jadi sudah berjalan. Tahap 2: hanya yang ditandai yang dilewati.
	old := fullForm(obj{"running": true, "requestedOn": "2025-01-05", "ownerId": v["form"].(obj)["ownerId"]})
	old["units"] = v["form"].(obj)["units"]
	code, v := put(v, "", obj{"form": old})
	if code != 200 || v["form"].(obj)["running"] != true {
		t.Fatalf("ganti jadi berjalan: %d %v", code, v)
	}
	if code, out := put(v, "/visit", obj{"visit": obj{}, "advance": true, "absent": []string{"photos", "tasks", "ngawur"}}); code != 422 ||
		field(out, "rooms") != nil || field(out, "heldOn") == nil || field(out, "ownerShare") == nil {
		t.Fatalf("tahap 2 sebagian: %d %v", code, out)
	}
	for _, on := range []string{"2999-01-01", "5 Jan 2025"} {
		if code, out := put(v, "/visit", obj{"visit": obj{}, "advance": true, "absent": all, "finishedOn": on}); code != 422 || field(out, "finishedOn") == nil {
			t.Fatalf("tanggal selesai %s: %d %v", on, code, out)
		}
	}
	// Peserta diisi tapi tanggalnya tidak ada: tandanya tetap.
	code, v = put(v, "/visit", obj{"visit": obj{"people": []string{"Agastya"}}, "advance": true, "absent": all, "finishedOn": "2025-01-10"})
	if code != 200 || v["stage"] != 3.0 || jsonNum(v["absent"]) != `["visit","photos","share"]` {
		t.Fatalf("lanjut tahap 2: %d %v", code, v)
	}
	if s := v["stages"].([]any)[1].(obj); s["finishedOn"] != "2025-01-10" || s["finishedAt"].(string)[:4] == "2025" {
		t.Fatalf("tanggal tahap 2: %v", s)
	}

	if code, _ := put(v, "/proposal", obj{"proposal": obj{}, "advance": true}); code != 422 {
		t.Fatalf("tahap 3 tanpa tanda: %d", code)
	}
	code, v = put(v, "/proposal", obj{"proposal": obj{}, "advance": true, "absent": []string{"estimate"}, "finishedOn": "2025-01-12"})
	if code != 200 || v["stage"] != 4.0 {
		t.Fatalf("tahap 3: %d %v", code, v)
	}

	// Tahap 4: masa berlaku dan bagi hasil tetap wajib.
	docs := []string{"documents", "signed"}
	if code, out := put(v, "/agreement", obj{"agreement": obj{}, "advance": true, "absent": docs}); code != 422 || len(out["fields"].(obj)) != 3 {
		t.Fatalf("tahap 4 kosong: %d %v", code, out)
	}
	code, v = put(v, "/agreement", obj{"agreement": obj{"validFrom": "2025-02-01", "validUntil": "2026-02-01", "ownerShare": "70"}, "advance": true, "absent": docs})
	if code != 200 || v["stage"] != 5.0 {
		t.Fatalf("tahap 4: %d %v", code, v)
	}
	if code, _ := do("POST", pathOf(v)+"/renewals", obj{"version": v["version"], "agreement": obj{"validFrom": "2026-02-01", "validUntil": "2027-02-01", "ownerShare": "60"}, "absent": docs}); code != 409 {
		t.Fatalf("perpanjang sebelum LIVE: %d", code)
	}
	code, v = put(v, "/tasks", obj{"tasks": []obj{}, "advance": true, "absent": []string{"tasks"}})
	if code != 200 || v["stage"] != 6.0 || len(v["absent"].([]any)) != 7 {
		t.Fatalf("tahap 5: %d %v", code, v)
	}
	code, v = put(v, "/operational", obj{"operationalOn": "2025-02-01"})
	if code != 200 {
		t.Fatalf("mulai operasional: %d", code)
	}

	// Masih ada yang belum ada: tidak bisa diganti jadi property baru.
	form := maps.Clone(v["form"].(obj))
	form["running"] = false
	if code, out := put(v, "", obj{"form": form}); code != 422 || field(out, "running") == nil {
		t.Fatalf("kembali jadi baru: %d %v", code, out)
	}
	// Setelah dilengkapi, tandanya lepas sendiri walau masih dikirim.
	code, v = put(v, "/tasks", obj{"tasks": []obj{{"name": "Training", "readyOn": "2025-01-20", "readyTime": "09:00", "ready": true}}, "absent": []string{"tasks"}})
	if code != 200 || len(v["absent"].([]any)) != 6 {
		t.Fatalf("melengkapi checklist: %d %v", code, v["absent"])
	}
	// Tanpa tanda, yang kurang tetap ditolak setelah LIVE.
	if code, _ := put(v, "/visit", obj{"visit": obj{}}); code != 422 {
		t.Fatalf("tahap 2 dikosongkan tanpa tanda: %d", code)
	}

	// Tanggal selesai bisa diubah, waktu inputnya tetap.
	before := v["stages"].([]any)[0].(obj)["finishedAt"]
	code, v = put(v, "/stage-date", obj{"stage": 1, "finishedOn": "2025-01-06"})
	if s := v["stages"].([]any)[0].(obj); code != 200 || s["finishedOn"] != "2025-01-06" || s["finishedAt"] != before {
		t.Fatalf("ubah tanggal tahap: %d %v", code, v)
	}
	for name, body := range map[string]obj{"besok": {"stage": 1, "finishedOn": "2999-01-01"}} {
		if code, _ := put(v, "/stage-date", body); code != 422 {
			t.Errorf("%s: %d", name, code)
		}
	}
	// Yang tidak diisi tetap kosong, bukan dianggap hari ini, dan boleh dikosongkan lagi.
	if s := v["stages"].([]any)[3].(obj); s["finishedOn"] != "" || s["finishedAt"] == nil {
		t.Fatalf("tanggal yang tidak diisi: %v", s)
	}
	if code, v = put(v, "/stage-date", obj{"stage": 1}); code != 200 || v["stages"].([]any)[0].(obj)["finishedOn"] != "" {
		t.Fatalf("mengosongkan tanggal: %d %v", code, v)
	}
	if code, _ := put(v, "/stage-date", obj{"stage": 6, "finishedOn": "2025-01-06"}); code != 409 {
		t.Errorf("tahap yang masih berjalan: %d", code)
	}

	// Perpanjangan PKS.
	upload := func() any { _, o := do("POST", pathOf(v)+"/pdf", []byte(pdfBytes)); return o["id"] }
	a, b := upload(), upload()
	full := obj{"validFrom": "2026-02-01", "validUntil": "2027-02-01", "ownerShare": "60", "signedOn": "2026-01-20", "signedTime": "10:00",
		"management": []obj{{"id": a, "tag": "PKS 2"}}, "owner": []obj{{"id": b}}, "photos": []obj{}}
	with := func(change obj) obj { f := maps.Clone(full); maps.Copy(f, change); return f }
	renew := func(method, item string, agreement obj, absent ...string) (int, obj) {
		return do(method, pathOf(v)+"/renewals"+item, obj{"version": v["version"], "agreement": agreement, "absent": absent})
	}
	for name, c := range map[string]struct {
		key    string
		change obj
	}{
		"tumpang tindih": {"validFrom", obj{"validFrom": "2026-01-31"}},
		"tanpa dokumen":  {"owner", obj{"owner": []obj{}}},
		"tanpa masa":     {"validUntil", obj{"validUntil": ""}},
		"tanpa bagi":     {"ownerShare", obj{"ownerShare": nil}},
		"terbalik":       {"validUntil", obj{"validUntil": "2026-01-01"}},
		"file asing":     {"form", obj{"owner": []obj{{"id": 999999}}}},
	} {
		if code, out := renew("POST", "", with(c.change)); code != 422 || field(out, c.key) == nil {
			t.Errorf("%s: %d %v", name, code, out)
		}
	}
	code, v = renew("POST", "", full, docs...)
	r := v["renewals"].([]any)
	if code != 200 || len(r) != 1 || len(r[0].(obj)["absent"].([]any)) != 0 || r[0].(obj)["ownerShare"] != "60" || r[0].(obj)["management"].([]any)[0].(obj)["tag"] != "PKS 2" ||
		v["agreement"].(obj)["ownerShare"] != "70" {
		t.Fatalf("perpanjang: %d %v", code, v)
	}
	item := "/" + jsonNum(r[0].(obj)["id"])
	if code, _ := renew("PUT", "/999999", with(obj{"validFrom": "2030-01-01", "validUntil": "2031-01-01"}), docs...); code != 409 {
		t.Errorf("perpanjangan tidak dikenal: %d", code)
	}
	if code, v = renew("PUT", item, with(obj{"ownerShare": "65", "signedTime": ""}), docs...); code != 200 || jsonNum(v["renewals"].([]any)[0].(obj)["absent"]) != `["signed"]` {
		t.Fatalf("ubah perpanjangan: %d %v", code, v)
	}
	// Riwayat yang lebih lama boleh ditambahkan belakangan.
	if code, v = renew("POST", "", obj{"validFrom": "2024-01-01", "validUntil": "2025-01-01", "ownerShare": "75"}, docs...); code != 200 || v["renewals"].([]any)[0].(obj)["validFrom"] != "2024-01-01" {
		t.Fatalf("PKS lebih lama: %d %v", code, v)
	}
	if code, out := put(v, "/agreement", obj{"agreement": obj{"validFrom": "2025-02-01", "validUntil": "2026-03-01", "ownerShare": "70"}, "absent": docs}); code != 422 || field(out, "validFrom") == nil {
		t.Fatalf("PKS pertama menabrak perpanjangan: %d %v", code, out)
	}

	// Berakhirnya PKS terakhir tampil di Management Property, dan file perpanjangan tidak ikut dibersihkan.
	_, list := do("GET", "/api/property", nil)
	row := list["properties"].([]any)[0].(obj)
	if row["agreementEnds"] != "2027-02-01" || row["villaId"] != v["id"] {
		t.Fatalf("daftar property: %v", row)
	}
	if _, out := do("GET", "/api/property/"+jsonNum(row["id"]), nil); out["property"].(obj)["agreementEnds"] != "2027-02-01" || out["property"].(obj)["villaId"] != v["id"] {
		t.Fatalf("halaman property: %v", out)
	}
	mustExec(t, db, `UPDATE villa_files SET created_at = now() - interval '2 days'`)
	if err := cleanupPhotos(context.Background(), db, dirStore(t.TempDir())); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, `SELECT count(*) FROM villa_files`); n != 2 {
		t.Fatalf("file perpanjangan tersisa %d", n)
	}
}
