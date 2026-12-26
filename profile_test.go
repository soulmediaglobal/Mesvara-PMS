package main

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestProfileDataProperty(t *testing.T) {
	db, do, path, _ := setupUnit(t)
	_, out := do("GET", path, nil)
	p := out["property"].(obj)
	prof := p["profile"].(obj)
	place := prof["place"].(obj)
	if place["address"] != "Jl. Mawar 1" || place["rooms"] != 3.0 || p["info"].(obj)["capacity"] != nil {
		t.Fatalf("awal: %v", p)
	}
	place["address"], place["kind"] = "Jl. Melati 2", "Resort"
	info := obj{"capacity": 8, "checkIn": "14:00", "checkOut": "12:00", "deposit": 500000, "rules": " Tidak merokok\nTenang ", "adminPhone": "0812 1111 2222",
		"electricMeter": "1234 5678-901", "electricName": " Budi Santoso ", "internetProvider": " IndiHome ", "internetNumber": " AB-1234 ", "wifiName": "Villa Senja", "wifiPassword": "Rahasia <&> 1"}
	body := func(place, info obj, p obj) obj {
		return obj{"place": place, "info": info, "version": p["version"], "villaVersion": p["profile"].(obj)["villaVersion"]}
	}
	code, out := do("PUT", path+"/identitas", body(place, info, p))
	if code != 200 {
		t.Fatalf("simpan: %d %v", code, out)
	}
	got := out["property"].(obj)
	saved := got["info"].(obj)
	if saved["electricMeter"] != "12345678901" || saved["electricName"] != "Budi Santoso" || saved["internetProvider"] != "IndiHome" || saved["internetNumber"] != "AB-1234" || saved["wifiName"] != "Villa Senja" || saved["wifiPassword"] != "Rahasia <&> 1" {
		t.Fatalf("listrik dan wifi: %v", saved)
	}
	if saved["adminPhone"] != "+6281211112222" || saved["capacity"] != 8.0 || saved["checkIn"] != "14:00" || saved["deposit"] != 500000.0 || saved["rules"] != "Tidak merokok\nTenang" || got["kind"] != "Resort" {
		t.Fatalf("isi: %v", got)
	}
	if code, _ := do("PUT", path+"/identitas", body(place, info, p)); code != 409 {
		t.Fatalf("versi lama: %d", code)
	}
	for key, change := range map[string][2]obj{
		"capacity": {{}, {"capacity": 0}}, "deposit": {{}, {"deposit": -1}}, "checkIn": {{}, {"checkIn": "25:00"}}, "adminPhone": {{}, {"adminPhone": "12"}},
		"electricMeter": {{}, {"electricMeter": "12a"}}, "wifiPassword": {{}, {"wifiPassword": strings.Repeat("x", 101)}},
		"address": {{"address": ""}, {}}, "mapUrl": {{"mapUrl": "javascript://x.y/%0aalert(1)"}, {}}, "wilayah": {{"wilayah": "34.04"}, {}}, "rooms": {{"rooms": nil}, {}}, "kind": {{"kind": "Istana"}, {}},
	} {
		pl := obj{}
		for k, v := range place {
			pl[k] = v
		}
		for k, v := range change[0] {
			pl[k] = v
		}
		if code, out := do("PUT", path+"/identitas", body(pl, change[1], got)); code != 422 || out["fields"].(obj)[key] == nil || len(out["fields"].(obj)) != 1 {
			t.Errorf("%s: %d %v", key, code, out)
		}
	}
	// Pendaftarannya ikut berubah, dan property yang sudah berisi data tidak bisa dihapus dari sana.
	_, v := do("GET", "/api/villa/"+jsonNum(got["villaId"]), nil)
	form := v["form"].(obj)
	if u := form["units"].([]any)[0].(obj); u["address"] != "Jl. Melati 2" || u["name"] != "Villa Senja" {
		t.Fatalf("pendaftaran: %v", u)
	}
	form["units"] = []obj{{"name": "Pengganti", "kind": "Villa", "rooms": 1}}
	if code, _ := do("PUT", pathOf(v), obj{"form": form, "version": v["version"]}); code != 422 {
		t.Fatalf("hapus property: %d", code)
	}
	// Data lama tanpa alamat tidak menghalangi isian lain.
	mustExec(t, db, `UPDATE villa_units SET address = NULL`)
	place["address"] = ""
	if code, out := do("PUT", path+"/identitas", body(place, info, got)); code != 200 {
		t.Fatalf("alamat belum ada: %d %v", code, out)
	}
}

func TestProfileOrang(t *testing.T) {
	_, do, path, _ := setupUnit(t)
	// Pemilik yang sama punya pendaftaran lain, dan ada pemilik lain.
	_, list := do("GET", "/api/villa", nil)
	_, v := do("GET", "/api/villa/"+jsonNum(list["villas"].([]any)[0].(obj)["id"]), nil)
	_, second := do("POST", "/api/villa", obj{"form": fullForm(obj{"ownerId": v["form"].(obj)["ownerId"], "units": []obj{{"name": "Villa Kedua", "kind": "Villa", "rooms": 1}}})})
	do("POST", "/api/villa", obj{"form": fullForm(obj{"ownerName": "Sari", "ownerPhone": "0813 0000 0000"})})

	_, out := do("GET", path, nil)
	prof := out["property"].(obj)["profile"].(obj)
	if jsonNum(prof["ownerVillas"]) != `["Villa Kedua"]` {
		t.Fatalf("property lain: %v", prof)
	}
	people := prof["people"].(obj)
	people["ownerEmail"], people["ownerName"] = "budi@contoh.id", "Budi S."
	people["managerSame"], people["managerName"], people["managerPhone"] = false, "Agas", "0813 1111 1111"
	put := func(change obj) (int, obj) {
		in := obj{}
		for k, v := range people {
			in[k] = v
		}
		for k, v := range change {
			in[k] = v
		}
		return do("PUT", path+"/orang", obj{"people": in, "villaVersion": prof["villaVersion"]})
	}
	for key, value := range map[string]string{"ownerName": "", "ownerPhone": "0813-0000-0000", "ownerEmail": "x", "managerPhone": ""} {
		if code, out := put(obj{key: value}); code != 422 || out["fields"].(obj)[key] == nil || len(out["fields"].(obj)) != 1 {
			t.Errorf("%s: %d %v", key, code, out)
		}
	}
	if code, out := put(nil); code != 200 || out["property"].(obj)["ownerName"] != "Budi S." {
		t.Fatalf("simpan: %d %v", code, out)
	}
	if code, _ := put(nil); code != 409 {
		t.Fatalf("versi lama: %d", code)
	}
	if _, v := do("GET", pathOf(second), nil); v["form"].(obj)["ownerEmail"] != "budi@contoh.id" || v["form"].(obj)["managerName"] != "" {
		t.Fatalf("pendaftaran lain: %v", v["form"])
	}
}

func TestProfileRekening(t *testing.T) {
	db, do, path, _ := setupUnit(t)
	_, out := do("GET", path, nil)
	owner := out["property"].(obj)["profile"].(obj)["ownerId"]
	accounts := func(out obj) []any { return out["property"].(obj)["profile"].(obj)["accounts"].([]any) }
	add := func(number string) (int, obj) {
		return do("POST", path+"/rekening", obj{"bank": "BCA", "number": number, "holder": " Budi  Santoso ", "ownerId": owner})
	}
	code, out := add("123-456 7890")
	if a := accounts(out)[0].(obj); code != 200 || a["number"] != "1234567890" || a["holder"] != "Budi Santoso" || a["main"] != true {
		t.Fatalf("pertama: %d %v", code, out)
	}
	if code, _ := add("1234567890"); code != 422 {
		t.Fatalf("dobel: %d", code)
	}
	if code, out := do("POST", path+"/rekening", obj{"bank": "Bank X", "number": "12a", "ownerId": owner}); code != 422 || len(out["fields"].(obj)) != 3 {
		t.Fatalf("salah: %d %v", code, out)
	}
	if code, _ := do("POST", path+"/rekening", obj{"bank": "BCA", "number": "99999", "holder": "X", "ownerId": 999999}); code != 409 {
		t.Fatalf("pemilik lain: %d", code)
	}
	_, out = add("22222")
	first, second := accounts(out)[0].(obj), accounts(out)[1].(obj)
	if second["main"] != false {
		t.Fatalf("kedua: %v", second)
	}
	at := func(a obj) string { return path + "/rekening/" + jsonNum(a["id"]) }
	if code, _ := do("DELETE", at(first), obj{"version": first["version"]}); code != 422 {
		t.Fatalf("hapus utama: %d", code)
	}
	if code, out = do("PUT", at(second)+"/utama", obj{"version": second["version"]}); code != 200 || accounts(out)[1].(obj)["main"] != true || accounts(out)[0].(obj)["main"] != false {
		t.Fatalf("utama: %d %v", code, out)
	}
	if code, out = do("PUT", at(first), obj{"bank": "BRI", "number": "33333", "holder": "Budi", "version": first["version"], "ownerId": owner}); code != 200 {
		t.Fatalf("ubah: %d %v", code, out)
	}
	if code, _ := do("DELETE", at(first), obj{"version": first["version"]}); code != 409 {
		t.Fatalf("versi lama: %d", code)
	}
	if code, out = do("DELETE", at(first), obj{"version": 2}); code != 200 || len(accounts(out)) != 1 {
		t.Fatalf("hapus: %d %v", code, out)
	}
	logs := out["property"].(obj)["profile"].(obj)["accountLog"].([]any)
	actions := []string{}
	for _, l := range logs {
		actions = append(actions, l.(obj)["action"].(string))
	}
	if strings.Join(actions, " ") != "hapus ubah utama tambah utama tambah" || logs[1].(obj)["previous"] != "BCA 1234567890 a.n. Budi Santoso" || logs[0].(obj)["by"] != "r00t" {
		t.Fatalf("riwayat: %v", logs)
	}
	// Ganti pemilik: rekening pemilik lama tidak ikut tampil, tapi riwayatnya tidak hilang.
	_, v := do("GET", "/api/villa/"+jsonNum(out["property"].(obj)["villaId"]), nil)
	form := v["form"].(obj)
	form["ownerId"], form["ownerName"], form["ownerPhone"] = nil, "Sari", "081300000000"
	if code, out := do("PUT", pathOf(v), obj{"form": form, "version": v["version"]}); code != 200 {
		t.Fatalf("ganti pemilik: %d %v", code, out)
	}
	if _, out = do("GET", path, nil); len(accounts(out)) != 0 {
		t.Fatalf("rekening pemilik lama tampil: %v", out)
	}
	if n := count(t, db, `SELECT count(*) FROM owner_account_log`); n != 6 {
		t.Fatalf("riwayat hilang: %d", n)
	}
}

func TestProfileListing(t *testing.T) {
	db, do, path, rooms := setupUnit(t)
	list := func(out obj) []any { return out["property"].(obj)["profile"].(obj)["listings"].([]any) }
	code, out := do("POST", path+"/listing", obj{"ota": "Airbnb", "url": "airbnb.com/rooms/1", "active": true})
	if code != 200 || list(out)[0].(obj)["url"] != "https://airbnb.com/rooms/1" || list(out)[0].(obj)["roomId"] != nil {
		t.Fatalf("utuh: %d %v", code, out)
	}
	// OTA yang sama boleh dipakai lagi untuk kamar tertentu, tapi link-nya tidak boleh sama.
	if code, _ := do("POST", path+"/listing", obj{"ota": "Airbnb", "url": "https://airbnb.com/rooms/1", "roomId": rooms[0], "active": true}); code != 422 {
		t.Fatalf("link sama: %d", code)
	}
	code, out = do("POST", path+"/listing", obj{"ota": "Airbnb", "url": "https://airbnb.com/rooms/2", "roomId": rooms[0], "active": true})
	if code != 200 || len(list(out)) != 2 {
		t.Fatalf("kamar: %d %v", code, out)
	}
	for _, in := range []obj{{"ota": "Langsung", "url": "https://a.id"}, {"ota": "Airbnb", "url": "javascript://x.y/%0aalert(1)"}, {"ota": "Airbnb", "url": ""}} {
		if code, _ := do("POST", path+"/listing", in); code != 422 {
			t.Errorf("%v: %d", in, code)
		}
	}
	// Kamar yang dipakai listing tidak bisa dihapus atau diganti jenisnya.
	room := path + "/ruangan/" + jsonNum(rooms[0])
	if code, out := do("DELETE", room, obj{"version": 1}); code != 422 {
		t.Fatalf("hapus kamar: %d %v", code, out)
	}
	if code, out := do("PUT", room, obj{"name": "Dapur", "kind": "Ruang Tamu", "version": 1}); code != 422 || out["fields"].(obj)["kind"] == nil {
		t.Fatalf("ganti jenis: %d %v", code, out)
	}
	second := list(out)[1].(obj)
	item := path + "/listing/" + jsonNum(second["id"])
	second["active"] = false
	if code, out = do("PUT", item, second); code != 200 || list(out)[1].(obj)["active"] != false {
		t.Fatalf("nonaktif: %d %v", code, out)
	}
	if code, _ := do("PUT", item, second); code != 409 {
		t.Fatalf("versi lama: %d", code)
	}
	if code, _ := do("DELETE", item, obj{"version": 2}); code != 200 || count(t, db, `SELECT count(*) FROM unit_listings`) != 1 {
		t.Fatalf("hapus: %d", code)
	}
}

// Dua rekening pertama yang masuk bersamaan: hanya satu yang jadi utama.
func TestProfileRekeningBersamaan(t *testing.T) {
	db, do, path, _ := setupUnit(t)
	_, out := do("GET", path, nil)
	owner := out["property"].(obj)["profile"].(obj)["ownerId"]
	var wg sync.WaitGroup
	for n := range 6 {
		wg.Go(func() {
			do("POST", path+"/rekening", obj{"bank": "BCA", "number": fmt.Sprintf("10000%d", n/2), "holder": "Budi", "ownerId": owner})
		})
	}
	wg.Wait()
	if n := count(t, db, `SELECT count(*) FROM owner_accounts`); n != 3 {
		t.Fatalf("rekening: %d", n)
	}
	if n := count(t, db, `SELECT count(*) FROM owner_account_log WHERE action = 'utama'`); n != 1 {
		t.Fatalf("utama: %d", n)
	}
}
