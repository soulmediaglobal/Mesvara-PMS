package main

import "testing"

func TestKaryawanDanTim(t *testing.T) {
	db, do, path, _ := setupUnit(t)
	mustExec(t, db, `TRUNCATE employees CASCADE`)
	add := func(name string) any {
		t.Helper()
		code, out := do("POST", "/api/karyawan", obj{"name": name, "phone": "0813-1111-2222"})
		if code != 200 {
			t.Fatalf("tambah %s: %d %v", name, code, out)
		}
		for _, e := range out["employees"].([]any) {
			if e.(obj)["name"] == name {
				return e.(obj)["id"]
			}
		}
		t.Fatalf("%s tidak ada", name)
		return nil
	}
	wati, dewi := add("Wati"), add("Dewi")
	_, out := do("GET", "/api/karyawan", nil)
	first := out["employees"].([]any)[0].(obj)
	if first["name"] != "Dewi" || first["phone"] != "+6281311112222" || first["active"] != true {
		t.Fatalf("daftar: %v", first)
	}
	for key, in := range map[string]obj{"name": {"phone": ""}, "phone": {"name": "A", "phone": "123"}} {
		if code, out := do("POST", "/api/karyawan", in); code != 422 || out["fields"].(obj)[key] == nil {
			t.Errorf("%s: %d %v", key, code, out)
		}
	}

	_, out = do("GET", path, nil)
	version := out["property"].(obj)["version"]
	put := func(team ...obj) (int, obj) {
		code, out := do("PUT", path+"/tim", obj{"team": team, "version": version})
		if code == 200 {
			version = out["property"].(obj)["version"]
		}
		return code, out
	}
	pic, cs := obj{"role": "PIC Utama", "employeeId": dewi}, obj{"role": "Cleaning Service", "employeeId": wati}
	code, out := put(pic, cs, obj{"role": "Tukang kebun", "employeeId": wati})
	team := out["property"].(obj)["team"].([]any)
	if code != 200 || len(team) != 3 || team[0].(obj)["name"] != "Dewi" || team[2].(obj)["role"] != "Tukang kebun" {
		t.Fatalf("tim: %d %v", code, out)
	}
	if _, out := do("GET", "/api/karyawan", nil); len(out["employees"].([]any)[1].(obj)["assignments"].([]any)) != 2 || len(out["gaps"].([]any)) != 0 {
		t.Fatalf("property karyawan: %v", out)
	}
	for key, m := range map[string]obj{"team.1.role": {"employeeId": wati}, "team.1.employeeId": pic} {
		if code, out := put(pic, m); code != 422 || out["fields"].(obj)[key] == nil {
			t.Errorf("%s: %d %v", key, code, out)
		}
	}

	// Nonaktif: tetap terlihat di tim lama, tapi tidak bisa ditambahkan lagi setelah dilepas.
	code, _ = do("PUT", "/api/karyawan/"+jsonNum(wati), obj{"name": "Wati", "active": false, "version": 1})
	if code != 200 {
		t.Fatalf("nonaktifkan: %d", code)
	}
	if code, _ := do("PUT", "/api/karyawan/"+jsonNum(wati), obj{"name": "Wati", "active": true, "version": 1}); code != 409 {
		t.Fatalf("versi lama: %d", code)
	}
	if code, out := put(pic, cs); code != 200 || out["property"].(obj)["team"].([]any)[1].(obj)["active"] != false {
		t.Fatalf("tim dengan yang nonaktif: %d %v", code, out)
	}
	put(pic)
	if code, _ := put(pic, cs); code != 422 {
		t.Fatalf("menambah yang nonaktif: %d", code)
	}
	if code, _ := do("DELETE", "/api/karyawan/"+jsonNum(wati), nil); code == 200 {
		t.Fatal("karyawan bisa dihapus")
	}
}

func TestKaryawanRiwayat(t *testing.T) {
	db, do, path, _ := setupUnit(t)
	mustExec(t, db, `TRUNCATE employees CASCADE`)
	find := func(out obj, name string) obj {
		t.Helper()
		for _, e := range out["employees"].([]any) {
			if e.(obj)["name"] == name {
				return e.(obj)
			}
		}
		t.Fatalf("%s tidak ada: %v", name, out)
		return nil
	}
	save := func(in obj, want int) obj {
		t.Helper()
		method, to := "POST", "/api/karyawan"
		if in["id"] != nil {
			method, to = "PUT", to+"/"+jsonNum(in["id"])
		}
		code, out := do(method, to, in)
		if code != want {
			t.Fatalf("%v: %d %v", in, code, out)
		}
		return out
	}
	out := save(obj{"name": "Wati", "status": "Harian", "joinedOn": "2026-01-05"}, 200)
	wati := find(out, "Wati")
	if wati["status"] != "Harian" || wati["joinedOn"] != "2026-01-05" || wati["active"] != true {
		t.Fatalf("data: %v", wati)
	}
	if gaps := out["gaps"].([]any); len(gaps) != 1 || jsonNum(gaps[0].(obj)["roles"]) != `["PIC Utama","Cleaning Service"]` {
		t.Fatalf("kekurangan: %v", gaps)
	}
	dewi := find(save(obj{"name": "Dewi"}, 200), "Dewi")
	save(obj{"name": " wati "}, 422)
	save(obj{"name": "Sari", "status": "Magang"}, 422)
	save(obj{"name": "Sari", "joinedOn": "2026-13-01"}, 422)

	// Orang yang sama dipakai di pilihan peserta visit, dan ganti nama ikut terbawa.
	people := func() string { _, opt := do("GET", "/api/pilihan", nil); return jsonNum(opt["people"]) }
	if p := people(); p != `["Agastya","Fellyzania","Dewi","Wati"]` {
		t.Fatalf("pilihan: %s", p)
	}
	wati["name"] = "Wati S."
	wati = find(save(wati, 200), "Wati S.")
	if p := people(); p != `["Agastya","Fellyzania","Dewi","Wati S."]` {
		t.Fatalf("ganti nama: %s", p)
	}

	_, got := do("GET", path, nil)
	version := got["property"].(obj)["version"]
	put := func(ended string, want int, team ...obj) obj {
		t.Helper()
		if team == nil {
			team = []obj{}
		}
		code, out := do("PUT", path+"/tim", obj{"team": team, "endedOn": ended, "version": version})
		if code != want {
			t.Fatalf("tim: %d %v", code, out)
		}
		if code == 200 {
			version = out["property"].(obj)["version"]
		}
		return out
	}
	cs := func(e obj, from string) obj {
		return obj{"role": "Cleaning Service", "employeeId": e["id"], "startedOn": from}
	}
	put("", 200, cs(wati, "2026-02-01"))
	put("", 200, cs(wati, "2026-02-10")) // hanya tanggalnya diubah, tidak jadi baris baru
	put("2026-02-09", 422, cs(dewi, "2026-02-09"))
	out = put("2026-06-01", 200, cs(dewi, "2026-06-01"))
	if m := out["property"].(obj)["team"].([]any)[0].(obj); m["startedOn"] != "2026-06-01" || m["name"] != "Dewi" {
		t.Fatalf("tim baru: %v", m)
	}
	_, out = do("GET", "/api/karyawan", nil)
	list := find(out, "Wati S.")["assignments"].([]any)
	if len(list) != 1 || list[0].(obj)["startedOn"] != "2026-02-10" || list[0].(obj)["endedOn"] != "2026-06-01" || list[0].(obj)["slug"] != "villa-senja" {
		t.Fatalf("riwayat: %v", list)
	}
	put("", 200) // dilepas tanpa tanggal berarti hari ini
	if n := count(t, db, `SELECT count(*) FROM team_history WHERE ended_on = (now() AT TIME ZONE 'Asia/Jakarta')::date`); n != 1 {
		t.Fatalf("selesai hari ini: %d", n)
	}
	put("", 200, cs(wati, "")) // kembali bertugas jadi baris baru
	if n := count(t, db, `SELECT count(*) FROM team_history`); n != 3 {
		t.Fatalf("baris riwayat: %d", n)
	}

	// Nonaktif: tanggal keluar tersimpan, hilang dari pilihan, dan tugasnya dihitung kosong.
	wati["active"], wati["leftOn"] = false, "2026-01-01"
	save(wati, 422)
	wati["leftOn"] = "2026-12-20"
	out = save(wati, 200)
	wati = find(out, "Wati S.")
	if wati["leftOn"] != "2026-12-20" || len(out["gaps"].([]any)[0].(obj)["roles"].([]any)) != 2 {
		t.Fatalf("nonaktif: %v", out)
	}
	if p := people(); p != `["Agastya","Fellyzania","Dewi"]` {
		t.Fatalf("pilihan setelah nonaktif: %s", p)
	}
	wati["active"] = true
	if wati = find(save(wati, 200), "Wati S."); wati["leftOn"] != "" {
		t.Fatalf("aktif lagi: %v", wati)
	}
}

func TestOwnerMesvara(t *testing.T) {
	db, do, path, _ := setupUnit(t)
	mustExec(t, db, `TRUNCATE employees CASCADE`)
	code, out := do("POST", "/api/karyawan", obj{"name": "Agastya", "owner": true})
	if code != 200 || out["employees"].([]any)[0].(obj)["owner"] != true {
		t.Fatalf("simpan owner: %d %v", code, out)
	}
	owner := out["employees"].([]any)[0].(obj)
	if _, opt := do("GET", "/api/pilihan", nil); jsonNum(opt["owners"]) != `["Agastya"]` {
		t.Fatalf("pilihan: %v", opt["owners"])
	}
	// Owner bisa ditugaskan, dan tugasnya dihitung terisi.
	_, got := do("GET", path, nil)
	code, out = do("PUT", path+"/tim", obj{"team": []obj{{"role": "PIC Utama", "employeeId": owner["id"]}}, "version": got["property"].(obj)["version"]})
	if code != 200 || out["property"].(obj)["team"].([]any)[0].(obj)["name"] != "Agastya" {
		t.Fatalf("tim: %d %v", code, out)
	}
	_, out = do("GET", "/api/karyawan", nil)
	if jsonNum(out["gaps"].([]any)[0].(obj)["roles"]) != `["Cleaning Service"]` {
		t.Fatalf("kekurangan: %v", out["gaps"])
	}
	owner["owner"] = false
	if code, out := do("PUT", "/api/karyawan/"+jsonNum(owner["id"]), owner); code != 200 || out["employees"].([]any)[0].(obj)["owner"] != false {
		t.Fatalf("jadi karyawan: %d %v", code, out)
	}
}
