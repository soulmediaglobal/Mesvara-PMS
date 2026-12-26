package main

import (
	"strings"
	"testing"
)

func TestPersiapan(t *testing.T) {
	db, do := setupVilla(t)
	_, v := do("POST", "/api/villa", obj{"form": fullForm(nil)})
	put := func(tasks []obj, advance bool) (int, obj) {
		return do("PUT", pathOf(v)+"/tasks", obj{"tasks": tasks, "version": v["version"], "advance": advance})
	}
	if code, _ := put([]obj{}, false); code != 409 {
		t.Fatalf("sebelum tahap 5: %d", code)
	}
	mustExec(t, db, `UPDATE villa_stages SET stage = 5`)
	if code, out := put([]obj{{}}, true); code != 422 || out["fields"].(obj)["tasks"] == nil {
		t.Fatalf("lanjut kosong: %d %v", code, out)
	}

	ready := obj{"name": "Training staf", "detail": "Dua hari", "readyOn": "2026-12-28", "readyTime": "09:00", "ready": true, "person": "fellyzania"}
	draft := []obj{ready, {}, {"detail": "Deposit listrik", "person": " Pak  Joko "}}
	code, out := put(draft, true)
	fields, _ := out["fields"].(obj)
	for _, k := range []string{"tasks.2.name", "tasks.2.readyOn", "tasks.2.readyTime", "tasks.2.ready"} {
		if fields[k] == nil {
			t.Errorf("%s harusnya wajib", k)
		}
	}
	if code != 422 || len(fields) != 4 {
		t.Fatalf("lanjut belum siap: %d %v", code, fields)
	}
	for key, task := range map[string]obj{"readyOn": {"readyOn": "28-12-2026"}, "readyTime": {"readyTime": "24:01"},
		"name": {"name": strings.Repeat("a", 201)}, "person": {"person": strings.Repeat("a", 81)}} {
		if code, out := put([]obj{task}, false); code != 422 || out["fields"].(obj)["tasks.0."+key] == nil {
			t.Errorf("%s: %d %v", key, code, out)
		}
	}

	code, v = put(draft, false)
	tasks := v["tasks"].([]any)
	if code != 200 || len(tasks) != 2 || tasks[0].(obj)["person"] != "Fellyzania" || tasks[0].(obj)["readyTime"] != "09:00" || tasks[1].(obj)["person"] != "Pak Joko" {
		t.Fatalf("draf: %d %v", code, v["tasks"])
	}
	people := func() string { _, opt := do("GET", "/api/pilihan", nil); return jsonNum(opt["people"]) }
	if p := people(); p != `["Agastya","Fellyzania","Pak Joko"]` {
		t.Fatalf("pilihan orang: %s", p)
	}
	// Menyimpan tahap 2 tidak membuang penanggung jawab.
	if code, v = do("PUT", pathOf(v)+"/visit", obj{"visit": obj{"heldOn": "2026-12-20", "ownerShare": "60", "people": []string{"Agastya"},
		"rooms": []obj{{"name": "A", "photos": []any{func() any { _, o := do("POST", pathOf(v)+"/foto", photoBytes(5)); return o["id"] }()}}}}, "version": v["version"]}); code != 200 {
		t.Fatalf("simpan tahap 2: %d %v", code, v)
	}

	code, v = put([]obj{ready}, true)
	if code != 200 || v["stage"] != 6.0 {
		t.Fatalf("LIVE: %d %v", code, v)
	}
	if p := people(); p != `["Agastya","Fellyzania"]` {
		t.Fatalf("nama tak terpakai tersisa: %s", p)
	}
	if code, _ := put([]obj{ready}, true); code != 409 {
		t.Fatalf("lanjut dua kali: %d", code)
	}
	if code, _ := put([]obj{ready, {"name": "Baru"}}, false); code != 422 {
		t.Fatalf("setelah LIVE ada yang belum siap: %d", code)
	}
	if code, _ := put([]obj{ready, ready}, false); code != 200 {
		t.Fatalf("ubah setelah LIVE: %d", code)
	}

	// Tahap 6: tanggal mulai operasional wajib benar, boleh diubah, dan tahapnya tetap 6.
	_, v = do("GET", pathOf(v), nil)
	if by := v["stages"].([]any)[0].(obj)["finishedBy"]; by != "r00t" {
		t.Fatalf("penyelesai tahap: %v", by)
	}
	start := func(on string) (int, obj) {
		return do("PUT", pathOf(v)+"/operational", obj{"operationalOn": on, "version": v["version"]})
	}
	for _, on := range []string{"", "1 Jan 2027", "1999-01-01"} {
		if code, out := start(on); code != 422 || out["fields"].(obj)["operationalOn"] == nil {
			t.Errorf("tanggal %q: %d %v", on, code, out)
		}
	}
	old := v
	for _, on := range []string{"2027-01-01", "2026-12-20"} {
		if code, v = start(on); code != 200 || v["operationalOn"] != on || v["stage"] != 6.0 {
			t.Fatalf("mulai operasional: %d %v", code, v)
		}
	}
	_, list := do("GET", "/api/villa", nil)
	if row := list["villas"].([]any)[0].(obj); row["operationalOn"] != "2026-12-20" || row["stage"] != 6.0 {
		t.Fatalf("daftar: %v", row)
	}
	v = old
	if code, _ := start("2027-01-01"); code != 409 {
		t.Fatalf("versi lama: %d", code)
	}
	_, v = do("POST", "/api/villa", obj{"form": obj{"ownerName": "Lain"}})
	if code, _ := start("2027-01-01"); code != 409 {
		t.Fatalf("sebelum tahap 6: %d", code)
	}
}
