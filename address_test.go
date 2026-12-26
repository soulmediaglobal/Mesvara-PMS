package main

import "testing"

func TestAlamat(t *testing.T) {
	db, do := setupVilla(t)
	place := func(name, wilayah, address string) obj {
		return obj{"name": name, "kind": "Villa", "rooms": 1, "wilayah": wilayah, "address": address}
	}
	form := fullForm(obj{"ownerAddress": " Jl. Kaliurang 5 ", "units": []obj{place("A", "34.04.17.2001", "Jl. Mawar 1"), place("B", "34.71.01.1001", "Jl. Magelang 2"), place("C", "34.04.12.2001", "Jl. Srikandi 16")}})
	code, v := do("POST", "/api/villa", obj{"form": form, "advance": true})
	if code != 200 || v["stage"] != 2.0 {
		t.Fatalf("simpan: %d %v", code, v)
	}
	f := v["form"].(obj)
	b := f["units"].([]any)[1].(obj)
	if f["ownerAddress"] != "Jl. Kaliurang 5" || b["wilayah"] != "34.71.01.1001" || b["address"] != "Jl. Magelang 2" || b["mapUrl"] != "https://maps.app.goo.gl/abc" {
		t.Fatalf("isi: %v", f)
	}
	// Daftar menyebut tiap kabupaten sekali, dan tiap property memakai lokasinya sendiri.
	_, list := do("GET", "/api/villa", nil)
	if got := jsonNum(list["villas"].([]any)[0].(obj)["regencies"]); got != `["34.04","34.71"]` {
		t.Fatalf("daftar: %s", got)
	}
	mustExec(t, db, `UPDATE villas SET operational_on = '2026-12-05'`)
	if _, out := do("GET", "/api/property/"+jsonNum(b["id"]), nil); out["property"].(obj)["location"] != "Kota Yogyakarta" {
		t.Fatalf("lokasi property: %v", out)
	}

	for key, value := range map[string]string{"wilayah": "99.99", "mapUrl": "javascript://x.y/%0aalert(1)", "address": "a\x00"} {
		u := place("A", "34.04.17.2001", "Jl. Mawar 1")
		u[key] = value
		code, out := do("POST", "/api/villa", obj{"form": fullForm(obj{"units": []obj{u}}), "newOwner": true})
		if fields, _ := out["fields"].(obj); code != 422 || fields["units.0."+key] == nil || len(fields) != 1 {
			t.Errorf("%s: %d %v", key, code, out)
		}
	}

	// Alamat pengelola tersimpan sendiri, dan ikut pemilik kalau disamakan.
	f["managerSame"], f["managerName"], f["managerPhone"], f["managerAddress"] = false, "Agas", "081300000000", "Jl. Palagan 9"
	if code, v = do("PUT", pathOf(v), obj{"form": f, "version": v["version"]}); code != 200 || v["form"].(obj)["managerAddress"] != "Jl. Palagan 9" {
		t.Fatalf("pengelola: %d %v", code, v)
	}
	f["managerSame"] = true
	if code, v = do("PUT", pathOf(v), obj{"form": f, "version": v["version"]}); code != 200 || v["form"].(obj)["managerAddress"] != "" {
		t.Fatalf("disamakan: %d %v", code, v)
	}
	// Pemilik lama yang dicari lewat nomor HP membawa alamatnya.
	if _, out := do("POST", "/api/pemilik/cari", obj{"phone": "081234567890"}); out["owners"].([]any)[0].(obj)["address"] != "Jl. Kaliurang 5" {
		t.Fatalf("cari pemilik: %v", out)
	}
	if n := count(t, db, `SELECT count(*) FROM wilayah WHERE (length(code) = 13) <> (postcode ~ '^55[0-9]{3}$') IS TRUE OR (length(code) = 13 AND postcode IS NULL)`); n != 0 {
		t.Fatalf("kodepos tidak lengkap: %d", n)
	}
}
