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
