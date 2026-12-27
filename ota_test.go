package main

import "testing"

// OTA baru dari Konfigurasi harus jalan dari listing sampai uangnya cair, dan namanya terkunci sejak dipakai.
func TestOTADariKonfigurasi(t *testing.T) {
	db, do, path, _ := setupUnit(t)
	reset := func() {
		db.Exec(`DELETE FROM property_options WHERE NOT builtin`)
		db.Exec(`UPDATE property_options SET active = TRUE, version = 1, updated_by = NULL WHERE list = 'ota'`)
	}
	reset()
	t.Cleanup(reset)
	mustExec(t, db, `TRUNCATE unit_price_log`)
	mustExec(t, db, `UPDATE unit_configs SET rent_mode = 'utuh'`)
	const options = "/api/pengaturan-property"
	send := func(method, to string, in any, want int) obj {
		t.Helper()
		code, out := do(method, to, in)
		if code != want {
			t.Fatalf("%s %s %v: %d %v", method, to, in, code, out)
		}
		return out
	}
	option := func(name string) obj {
		t.Helper()
		for _, o := range send("GET", options, nil, 200)["options"].([]any) {
			if o.(obj)["list"] == "ota" && o.(obj)["name"] == name {
				return o.(obj)
			}
		}
		t.Fatalf("OTA %s tidak ada", name)
		return nil
	}
	save := func(name, next string, active bool, want int) {
		t.Helper()
		o := option(name)
		send("PUT", options+"/"+jsonNum(o["id"]), obj{"name": next, "active": active, "version": o["version"]}, want)
	}
	remove := func(name string, want int) {
		t.Helper()
		o := option(name)
		send("DELETE", options+"/"+jsonNum(o["id"]), obj{"version": o["version"]}, want)
	}

	for _, name := range []string{"Langsung", " langsung "} {
		send("POST", options, obj{"list": "ota", "name": name}, 422)
	}
	send("POST", options, obj{"list": "ota", "name": "Expedya"}, 200)
	save("Expedya", "LANGSUNG", true, 422)
	save("Expedya", "Expedia", true, 200) // belum dipakai, jadi masih bisa dibetulkan
	otas := send("GET", "/api/pilihan", nil, 200)["otas"].([]any)
	if n := len(otas); n != 9 || otas[7].(obj)["name"] != "Expedia" || otas[8].(obj)["name"] != "Lainnya" {
		t.Fatalf("pilihan: %v", otas)
	}

	listing := func(ota, url string, want int) obj {
		t.Helper()
		out := send("POST", path+"/listing", obj{"ota": ota, "url": url, "active": true}, want)
		if want != 200 {
			return nil
		}
		list := out["property"].(obj)["profile"].(obj)["listings"].([]any)
		return list[len(list)-1].(obj)
	}
	listing("Expedya", "https://e.id/0", 422)
	listing("Langsung", "https://e.id/0", 422)
	l := listing("Expedia", "https://e.id/1", 200)
	if option("Expedia")["fixedName"] != true || option("Expedia")["builtin"] != false {
		t.Fatal("nama harusnya terkunci setelah dipakai")
	}
	save("Expedia", "Expedia Group", true, 422)
	remove("Expedia", 422)

	// Harga, booking, dompet, lalu cair.
	send("PUT", path+"/harga-ota", obj{"listings": []obj{{"id": l["id"], "version": 1, "commission": 2000, "setWeekday": 1000000, "setWeekend": 1000000}}}, 200)
	if last := send("GET", path, nil, 200)["property"].(obj)["lastCommission"].(obj); last["Expedia"] != 2000.0 {
		t.Fatalf("komisi terakhir: %v", last)
	}
	send("POST", path+"/pocket", obj{"party": "manajemen", "kind": "kas", "name": "Kas"}, 200)
	mustExec(t, db, `INSERT INTO cash_books (unit_id, started_on, updated_by) SELECT unit_id, current_date - 30, updated_by FROM unit_listings`)
	at := func(n int) (day string) {
		t.Helper()
		if err := db.QueryRow(`SELECT to_char((now() AT TIME ZONE 'Asia/Jakarta')::date + $1::int, 'YYYY-MM-DD')`, n).Scan(&day); err != nil {
			t.Fatal(err)
		}
		return day
	}
	days := "?dari=" + at(-30) + "&sampai=" + at(30)
	book := func(from int, change obj, want int) obj {
		t.Helper()
		in := obj{"kind": "tamu", "guestName": "Andi", "startOn": at(from), "endOn": at(from + 1), "rate": "harian", "total": 1000000, "listingId": l["id"], "source": "Expedia", "commission": 2000}
		for k, v := range change {
			in[k] = v
		}
		return send("POST", path+"/booking"+days, in, want)
	}
	book(-9, obj{"listingId": nil}, 422) // OTA tanpa listing tetap ditolak
	id := book(-5, nil, 200)["saved"]
	pockets := func() obj {
		t.Helper()
		out := obj{}
		for _, p := range send("GET", path+"/arus-kas", nil, 200)["cash"].(obj)["pockets"].([]any) {
			out[p.(obj)["name"].(string)] = p
		}
		return out
	}
	p := pockets()
	if p["Dompet Expedia"].(obj)["balance"] != 800000.0 {
		t.Fatalf("dompet: %v", p)
	}
	send("POST", path+"/transaksi", obj{"kind": "cair", "doneOn": at(0), "fromId": p["Dompet Expedia"].(obj)["id"], "toId": p["Kas"].(obj)["id"], "bookingIds": []any{id}, "received": 800000}, 200)
	if p = pockets(); p["Dompet Expedia"].(obj)["balance"] != 0.0 || p["Kas"].(obj)["balance"] != 800000.0 {
		t.Fatalf("setelah cair: %v", p)
	}

	// Nonaktif: tidak bisa untuk listing baru, tapi listing dan booking lamanya tetap jalan.
	save("Expedia", "Expedia", false, 200)
	listing("Expedia", "https://e.id/2", 422)
	book(5, nil, 200)
	edit := func(ota string, active bool, version, want int) {
		t.Helper()
		send("PUT", path+"/listing/"+jsonNum(l["id"]), obj{"ota": ota, "url": "https://e.id/1", "active": active, "version": version}, want)
	}
	edit("Expedia", false, 2, 200)
	edit("Expedia", true, 3, 200)
	air := listing("Airbnb", "https://e.id/3", 200)
	send("PUT", path+"/listing/"+jsonNum(air["id"]), obj{"ota": "Expedia", "url": "https://e.id/3", "active": true, "version": 1}, 422)

	// "Langsung" yang telanjur ditambahkan sebelum versi ini: tidak ditawarkan, dan masih bisa dinonaktifkan.
	mustExec(t, db, `INSERT INTO property_options (list, name) VALUES ('ota', 'Langsung')`)
	if n := len(send("GET", "/api/pilihan", nil, 200)["otas"].([]any)); n != 9 {
		t.Fatalf("Langsung ikut ditawarkan: %d", n)
	}
	listing("Langsung", "https://e.id/9", 422)
	save("Langsung", "Langsung", false, 200)

	// Yang belum pernah dipakai tetap bisa dihapus.
	send("POST", options, obj{"list": "ota", "name": "Salah"}, 200)
	remove("Salah", 200)
}
