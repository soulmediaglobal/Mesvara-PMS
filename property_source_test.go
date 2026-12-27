package main

import "testing"

func TestSumberPermintaan(t *testing.T) {
	db, do := setupVilla(t)
	reset := func() {
		db.Exec(`DELETE FROM property_options WHERE NOT builtin`)
		db.Exec(`UPDATE property_options SET name = 'Instagram Fely', account_id = NULL, version = 1 WHERE account_id IS NOT NULL`)
		db.Exec(`TRUNCATE social_password_views; DELETE FROM social_accounts`)
	}
	reset()
	t.Cleanup(reset)
	const path, accounts = "/api/pengaturan-property", "/api/akun-sosmed"
	send := func(method, to string, in obj, want int) obj {
		t.Helper()
		code, out := do(method, to, in)
		if code != want {
			t.Fatalf("%s %s %v: %d %v", method, to, in, code, out)
		}
		return out
	}
	source := func(version int, in obj) obj { return obj{"list": "sumber", "version": version, "source": in} }
	find := func(name string) obj {
		t.Helper()
		_, out := do("GET", path, nil)
		for _, o := range out["options"].([]any) {
			if o.(obj)["list"] == "sumber" && o.(obj)["name"] == name {
				return o.(obj)
			}
		}
		t.Fatalf("sumber %s tidak ada", name)
		return nil
	}
	account := func(username string) obj {
		t.Helper()
		_, out := do("GET", accounts, nil)
		for _, a := range out["accounts"].([]any) {
			if a.(obj)["username"] == username {
				return a.(obj)
			}
		}
		return nil
	}
	at := func(base string, o obj) string { return base + "/" + jsonNum(o["id"]) }

	// Sumber lama: channel terbaca dari namanya, akunnya belum dihubungkan.
	fely := find("Instagram Fely")
	if fely["mode"] != "online" || fely["channel"] != "Instagram" || fely["accountId"] != nil || find("Whatsapp Agas")["channel"] != "WhatsApp" || find("Offline Meeting")["mode"] != "offline" {
		t.Fatalf("sumber lama: %v", fely)
	}

	ig := obj{"url": "instagram.com/fely", "username": "fely"}
	for key, in := range map[string]obj{
		"mode": {}, "name": {"mode": "offline"}, "channel": {"mode": "online", "channel": "YouTube"}, "accountId": {"mode": "online", "channel": "Instagram"},
		"owner": {"mode": "online", "channel": "Instagram", "account": ig}, "url": {"mode": "online", "channel": "Instagram", "owner": "Fely", "account": obj{"username": "fely"}},
	} {
		if out := send("POST", path, source(0, in), 422); len(out["fields"].(obj)) != 1 || out["fields"].(obj)[key] == nil {
			t.Errorf("%s: %v", key, out)
		}
	}
	// Nama yang sama dengan sumber lama diarahkan untuk melengkapi yang lama, dan akunnya tidak ikut tersimpan.
	if out := send("POST", path, source(0, obj{"mode": "online", "channel": "Instagram", "owner": "Fely", "account": ig}), 422); out["fields"].(obj)["form"] == nil || account("fely") != nil {
		t.Fatalf("sumber lama: %v", out)
	}
	send("PUT", at(path, fely), source(1, obj{"mode": "online", "channel": "Instagram", "owner": "Fely", "account": ig}), 200)
	a := account("fely")
	if o := find("Instagram Fely"); o["accountId"] != a["id"] || o["username"] != "fely" || a["owner"] != "Fely" || a["url"] != "https://instagram.com/fely" {
		t.Fatalf("dihubungkan: %v %v", o, a)
	}

	// Akun kedua milik orang yang sama memakai username di namanya. Akun yang sudah dipakai ditolak.
	send("POST", path, source(0, obj{"mode": "online", "channel": "Instagram", "owner": "fely", "account": obj{"url": "instagram.com/fely2", "username": "fely2"}}), 200)
	find("Instagram fely (fely2)")
	send("POST", path, source(0, obj{"mode": "online", "channel": "Instagram", "accountId": a["id"]}), 422)
	send("DELETE", at(accounts, a), obj{"version": a["version"]}, 422)

	// Akun yang sudah ada tanpa pemilik: pemiliknya diisi sekali dan menempel di akun.
	send("POST", accounts, obj{"channel": "TikTok", "url": "tiktok.com/@mesvara", "username": "mesvara"}, 200)
	tt := account("mesvara")
	send("POST", path, source(0, obj{"mode": "online", "channel": "Instagram", "accountId": tt["id"], "owner": "Mesvara"}), 422)
	send("POST", path, source(0, obj{"mode": "online", "channel": "TikTok", "accountId": tt["id"]}), 422)
	send("POST", path, source(0, obj{"mode": "online", "channel": "TikTok", "accountId": tt["id"], "owner": "Mesvara"}), 200)
	find("TikTok Mesvara")

	// Mengubah akunnya ikut mengubah nama sumber.
	tt = account("mesvara")
	change := obj{"channel": "TikTok", "url": tt["url"], "username": "mesvara", "owner": "Tim Konten", "version": tt["version"]}
	send("PUT", at(accounts, tt), change, 200)
	find("TikTok Tim Konten")
	change["version"] = account("mesvara")["version"]
	change["owner"] = ""
	send("PUT", at(accounts, tt), change, 422)
	change["owner"], change["channel"] = "Tim Konten", "YouTube"
	send("PUT", at(accounts, tt), change, 422)

	// Email tanpa URL.
	send("POST", path, source(0, obj{"mode": "online", "channel": "Email", "owner": "Admin", "account": obj{"username": "bukan"}}), 422)
	send("POST", path, source(0, obj{"mode": "online", "channel": "Email", "owner": "Admin", "account": obj{"username": "halo@contoh.com"}}), 200)
	if e := account("halo@contoh.com"); e["url"] != "mailto:halo@contoh.com" || find("Email Admin")["accountId"] != e["id"] {
		t.Fatalf("email: %v", e)
	}
	// Sumber dihapus: akunnya tetap ada dan boleh dihapus.
	mail := find("Email Admin")
	send("DELETE", at(path, mail), obj{"version": mail["version"]}, 200)
	e := account("halo@contoh.com")
	send("DELETE", at(accounts, e), obj{"version": e["version"]}, 200)
	// Aktif dan nonaktif tetap bisa tanpa membuka form.
	agas := find("Instagram Agas")
	send("PUT", at(path, agas), obj{"name": "Instagram Agas", "active": false, "version": agas["version"]}, 200)
	send("PUT", at(path, agas), obj{"name": "Instagram Agas", "active": true, "version": 2}, 200)
	mustExec(t, db, `UPDATE property_options SET version = 1 WHERE name = 'Instagram Agas'`)
}

// Pendaftaran menyimpan nomor sumbernya, jadi nama baru, nonaktif, dan hapus di Konfigurasi harus terlihat di sana.
func TestSumberDiPendaftaran(t *testing.T) {
	db, do := setupVilla(t)
	reset := func() {
		db.Exec(`UPDATE villas SET source_id = NULL`)
		db.Exec(`DELETE FROM property_options WHERE NOT builtin`)
		db.Exec(`UPDATE property_options SET active = TRUE, version = 1`)
	}
	reset()
	t.Cleanup(reset)
	const path = "/api/pengaturan-property"
	send := func(method, to string, in obj, want int) obj {
		t.Helper()
		code, out := do(method, to, in)
		if code != want {
			t.Fatalf("%s %s %v: %d %v", method, to, in, code, out)
		}
		return out
	}
	offered := func(name string) bool {
		_, out := do("GET", "/api/pilihan", nil)
		for _, s := range out["sources"].([]any) {
			if s.(obj)["label"] == name && s.(obj)["active"] == true {
				return true
			}
		}
		return false
	}
	offline := func(version int, name string) obj {
		return obj{"list": "sumber", "version": version, "source": obj{"mode": "offline", "name": name}}
	}
	send("POST", path, offline(0, "Pameran"), 200)
	var id int64
	if err := db.QueryRow(`SELECT id FROM property_options WHERE name = 'Pameran'`).Scan(&id); err != nil || !offered("Pameran") {
		t.Fatalf("sumber baru tidak muncul: %v", err)
	}
	at := path + "/" + jsonNum(id)
	v := send("POST", "/api/villa", obj{"form": fullForm(obj{"sourceId": id}), "advance": true}, 200)

	// Ganti nama langsung terlihat, dan yang dipakai tidak bisa dihapus.
	send("PUT", at, offline(1, "Pameran Wisata"), 200)
	if v = send("GET", pathOf(v), nil, 200); v["form"].(obj)["source"] != "Pameran Wisata" {
		t.Fatalf("nama: %v", v["form"])
	}
	send("DELETE", at, obj{"version": 2}, 422)

	// Nonaktif: hilang dari pilihan, tapi pendaftaran yang memakainya masih bisa disimpan.
	send("PUT", at, obj{"name": "Pameran Wisata", "active": false, "version": 2}, 200)
	if offered("Pameran Wisata") {
		t.Fatal("yang nonaktif masih ditawarkan")
	}
	if v = send("PUT", pathOf(v), obj{"form": v["form"], "version": v["version"]}, 200); v["form"].(obj)["source"] != "Pameran Wisata" {
		t.Fatalf("setelah nonaktif: %v", v["form"])
	}
	other := fullForm(obj{"sourceId": id, "ownerPhone": "081299998888"})
	send("POST", "/api/villa", obj{"form": other}, 422)
	other["sourceId"] = 8 // jenis property, bukan sumber
	send("POST", "/api/villa", obj{"form": other}, 422)
	none := v["form"].(obj)
	none["sourceId"] = nil
	send("PUT", pathOf(v), obj{"form": none, "version": v["version"]}, 422)

	none["sourceId"] = 7
	send("PUT", pathOf(v), obj{"form": none, "version": v["version"]}, 200)
	send("DELETE", at, obj{"version": 3}, 200)

	// Online: labelnya pemilik akun, dan username hanya ikut kalau pemiliknya kembar di channel itu.
	db.Exec(`DELETE FROM social_accounts`)
	t.Cleanup(func() { reset(); db.Exec(`DELETE FROM social_accounts`) })
	add := func(username, owner string) {
		send("POST", path, obj{"list": "sumber", "source": obj{"mode": "online", "channel": "WhatsApp", "owner": owner,
			"account": obj{"url": "https://wa.me/" + username, "username": username}}}, 200)
	}
	add("6281200000001", "Mesvara Villa Management")
	add("6281200000002", "Felly")
	if !offered("Mesvara Villa Management") || !offered("Felly") {
		t.Fatal("label akun")
	}
	add("6281200000003", "felly")
	if !offered("Felly (6281200000002)") || !offered("felly (6281200000003)") || !offered("Mesvara Villa Management") || !offered("Instagram Agas") {
		t.Fatal("label kembar")
	}
}
