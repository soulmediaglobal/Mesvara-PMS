package main

import (
	"fmt"
	"maps"
	"net/http/httptest"
	"testing"
)

func TestVendor(t *testing.T) {
	db, do := setupVilla(t)
	reset := func() {
		db.Exec(`DELETE FROM vendors WHERE updated_by IS NOT NULL`)
		db.Exec(`UPDATE vendor_categories SET name = 'Internet', version = 1, updated_by = NULL WHERE name = 'Provider Internet'`)
		db.Exec(`DELETE FROM vendor_categories WHERE updated_by IS NOT NULL`)
	}
	reset()
	t.Cleanup(reset)
	const path, categoryPath = "/api/vendor", "/api/vendor-kategori"
	categories := map[string]obj{}
	learn := func(out obj) {
		clear(categories)
		for _, c := range out["categories"].([]any) {
			categories[c.(obj)["name"].(string)] = c.(obj)
		}
	}
	_, out := do("GET", path, nil)
	learn(out)
	category := func(name string) any { return categories[name]["id"] }
	send := func(method, to string, change obj, want int) obj {
		t.Helper()
		in := obj{"categoryId": category("Service AC"), "name": "Sejuk Teknik", "active": true}
		maps.Copy(in, change)
		code, out := do(method, to, in)
		if code != want {
			t.Fatalf("%s %s %v: %d %v", method, to, change, code, out)
		}
		return out
	}
	find := func(out obj, in, name string) obj {
		for _, a := range out["vendors"].([]any) {
			if a.(obj)["categoryId"] == category(in) && a.(obj)["name"] == name {
				return a.(obj)
			}
		}
		return nil
	}
	// Provider internet pindah ke sini.
	if a := find(out, "Internet", "IndiHome"); a == nil || a["active"] != true || a["updatedBy"] != "" || len(a["contacts"].([]any)) != 0 {
		t.Fatalf("isi awal: %v", out)
	}

	contact := func(c obj) obj { return obj{"contacts": []obj{{}, c}} }
	many := make([]obj, maxVendorContacts+1)
	for i := range many {
		many[i] = obj{"name": "x"}
	}
	for key, changes := range map[string][]obj{
		"name": {{"name": " "}, {"categoryId": category("Internet"), "name": "indihome"}}, "form": {{"categoryId": 0}, {"contacts": many}}, "wilayah": {{"wilayah": "99"}}, "mapUrl": {{"mapUrl": "bukan link"}},
		"contacts.1.phone": {contact(obj{"phone": "12"})}, "contacts.1.kind": {contact(obj{"name": "Budi", "kind": "Bos"})}, "contacts.1.name": {contact(obj{"kind": "Owner"})},
	} {
		for _, change := range changes {
			if out := send("POST", path, change, 422); len(out["fields"].(obj)) != 1 || out["fields"].(obj)[key] == nil {
				t.Errorf("%s: %v", key, out)
			}
		}
	}

	// Cukup nama. Nama yang sama di sub menu lain boleh, di sub menu yang sama ditolak.
	send("POST", path, nil, 200)
	send("POST", path, obj{"name": "SEJUK teknik"}, 422)
	out = send("POST", path, obj{"categoryId": category("Maintenance Listrik"), "wilayah": "34.04", "address": "Jl. Magelang 1", "mapUrl": "maps.app.goo.gl/abc", "note": "Senin sampai Sabtu",
		"contacts": []obj{{"name": "Budi", "phone": "+6281574555114", "kind": "Teknisi"}, {}, {"phone": "+6281574555115", "kind": "Customer Service"}}}, 200)
	a := find(out, "Maintenance Listrik", "Sejuk Teknik")
	if fmt.Sprint(a["contacts"]) != "[map[kind:Teknisi name:Budi phone:+6281574555114] map[kind:Customer Service name: phone:+6281574555115]]" || a["wilayah"] != "34.04" ||
		a["address"] != "Jl. Magelang 1" || a["mapUrl"] != "https://maps.app.goo.gl/abc" || a["note"] != "Senin sampai Sabtu" || a["active"] != true {
		t.Fatalf("baru: %v", a)
	}
	if len(categories) != 4 || fmt.Sprint(out["contactKinds"]) != "[Owner Sales Teknisi Customer Service]" {
		t.Fatalf("pilihan: %v %v", categories, out["contactKinds"])
	}
	// Mengubah tidak memindahkan sub menu.
	at := path + "/" + jsonNum(a["id"])
	out = send("PUT", at, obj{"categoryId": category("Internet"), "active": false, "contacts": []obj{{"name": "Tono"}}, "version": 1}, 200)
	if a = find(out, "Maintenance Listrik", "Sejuk Teknik"); a == nil || a["active"] != false || fmt.Sprint(a["contacts"]) != "[map[kind: name:Tono phone:]]" || a["address"] != "" {
		t.Fatalf("ubah: %v", a)
	}
	send("PUT", at, obj{"version": 1}, 409)
	send("DELETE", at, obj{"version": 1}, 409)
	if out = send("DELETE", at, obj{"version": 2}, 200); find(out, "Maintenance Listrik", "Sejuk Teknik") != nil || find(out, "Service AC", "Sejuk Teknik") == nil {
		t.Fatal("hapus")
	}

	// Kategori: nama wajib dan tidak boleh kembar. Ganti nama tidak memindahkan vendornya, dan yang masih berisi tidak bisa dihapus.
	at = categoryPath + "/" + jsonNum(category("Internet"))
	send("POST", categoryPath, obj{"name": " "}, 422)
	send("POST", categoryPath, obj{"name": "service ac"}, 422)
	learn(send("POST", categoryPath, obj{"name": " Laundry "}, 200))
	out = send("PUT", at, obj{"name": "Provider Internet", "version": 1}, 200)
	if learn(out); find(out, "Provider Internet", "IndiHome") == nil {
		t.Fatalf("ganti nama: %v", categories)
	}
	send("PUT", at, obj{"name": "Lain", "version": 1}, 409)
	send("DELETE", at, obj{"version": 2}, 422)
	laundry := categoryPath + "/" + jsonNum(category("Laundry"))
	out = send("POST", path, obj{"categoryId": category("Laundry"), "name": "Bersih Wangi"}, 200)
	send("DELETE", laundry, obj{"version": 1}, 422)
	a = find(out, "Laundry", "Bersih Wangi")
	send("DELETE", path+"/"+jsonNum(a["id"]), obj{"version": 1}, 200)
	if learn(send("DELETE", laundry, obj{"version": 1}, 200)); category("Laundry") != nil {
		t.Fatal("kategori belum terhapus")
	}
}

func TestVendorAkses(t *testing.T) {
	db, _, h := setup(t)
	t.Cleanup(func() { db.Exec(`UPDATE users SET role = 'super_admin' WHERE username = 'r00t'`) })
	for role, want := range map[string]int{"Admin": 200, "Finance": 403} {
		mustExec(t, db, `UPDATE users SET role = '`+role+`' WHERE username = 'r00t'`)
		r := httptest.NewRequest("GET", "/api/vendor", nil)
		r.AddCookie(login(h, "r00t", goodPassword, false).Result().Cookies()[0])
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		wantCode(t, role, w, want)
	}
}
