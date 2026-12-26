package main

import (
	"maps"
	"sync"
	"testing"
)

func setupBooking(t *testing.T, mode string) (func(string, string, any) (int, obj), string, []any, func(obj) (int, obj)) {
	t.Helper()
	_, do, path, rooms := setupUnit(t)
	_, out := do("GET", path, nil)
	code, _ := do("PUT", path+"/harga", obj{"rentMode": mode, "version": out["property"].(obj)["version"], "prices": []obj{
		{"weekday": 1500000, "weekend": 1900000, "weekly": 9800000, "monthly": 32000000}, {"roomId": rooms[0], "weekday": 550000}}})
	if code != 200 {
		t.Fatalf("harga: %d", code)
	}
	return do, path, rooms, func(change obj) (int, obj) {
		b := obj{"kind": "tamu", "startOn": "2027-01-08", "endOn": "2027-01-10", "guestName": "Andi Pratama", "rate": "harian", "total": 3800000}
		maps.Copy(b, change)
		return do("POST", path+"/booking?dari=2027-01-05&sampai=2027-01-19", b)
	}
}

func TestBookingBentrok(t *testing.T) {
	do, path, rooms, book := setupBooking(t, "dua")
	code, out := book(obj{"guestPhone": "0812 3456 7890", "guests": 6})
	if code != 200 {
		t.Fatalf("booking: %d %v", code, out)
	}
	first := out["bookings"].([]any)[0].(obj)
	if first["total"] != 3800000.0 || first["guestPhone"] != "+6281234567890" || first["roomId"] != nil || out["saved"] != first["id"] {
		t.Fatalf("isi: %v", first)
	}
	for name, in := range map[string]obj{
		"utuh lagi":          {"startOn": "2027-01-09", "endOn": "2027-01-11"},
		"kamar saat utuh":    {"roomId": rooms[0], "startOn": "2027-01-09", "endOn": "2027-01-10"},
		"mengurung":          {"startOn": "2027-01-01", "endOn": "2027-01-31"},
		"blokir saat terisi": {"kind": "blokir", "reason": "Maintenance", "roomId": rooms[1]},
	} {
		if code, out := book(in); code != 422 || out["fields"].(obj)["form"] == nil {
			t.Errorf("%s: %d %v", name, code, out)
		}
	}
	// Check-out dan check-in di hari yang sama boleh.
	if code, out := book(obj{"startOn": "2027-01-10", "endOn": "2027-01-12", "roomId": rooms[0]}); code != 200 {
		t.Fatalf("hari yang sama: %d %v", code, out)
	}
	// Kamar lain tetap bisa dijual, sewa utuh tidak.
	if code, _ := book(obj{"startOn": "2027-01-10", "endOn": "2027-01-12", "roomId": rooms[1], "total": 400000}); code != 200 {
		t.Fatalf("kamar lain: %d", code)
	}
	if code, _ := book(obj{"startOn": "2027-01-11", "endOn": "2027-01-13"}); code != 422 {
		t.Fatalf("utuh saat kamar terisi: %d", code)
	}

	// Ubah tidak bentrok dengan dirinya sendiri. Setelah dibatalkan, tanggalnya bisa dipakai lagi dan catatannya tetap ada.
	item := path + "/booking/" + jsonNum(first["id"]) + "?dari=2027-01-05&sampai=2027-01-19"
	first["startOn"] = "2027-01-07"
	code, out = do("PUT", item, first)
	if code != 200 || out["bookings"].([]any)[0].(obj)["configTotal"] != 5300000.0 {
		t.Fatalf("ubah: %d %v", code, out)
	}
	if code, _ := do("PUT", item, first); code != 409 {
		t.Fatalf("versi lama: %d", code)
	}
	if code, _ := do("DELETE", item, obj{"version": 2, "cancelReason": "Tamu sakit"}); code != 200 {
		t.Fatalf("batal: %d", code)
	}
	if code, _ := do("DELETE", item, obj{"version": 3}); code != 409 {
		t.Fatalf("batal dua kali: %d", code)
	}
	code, out = book(obj{})
	if code != 200 || len(out["bookings"].([]any)) != 4 || out["bookings"].([]any)[0].(obj)["cancelled"] != true {
		t.Fatalf("setelah batal: %d %v", code, out)
	}

	// Ruangan yang punya booking tidak bisa dihapus atau diganti jenisnya.
	room := path + "/ruangan/" + jsonNum(rooms[0])
	if code, out := do("DELETE", room, obj{"version": 1}); code != 422 {
		t.Fatalf("hapus kamar: %d %v", code, out)
	}
	if code, _ := do("PUT", room, obj{"name": "Kamar 1", "kind": "Dapur", "version": 1}); code != 422 {
		t.Fatalf("ganti jenis kamar: %d", code)
	}
	if code, _ := do("PUT", room, obj{"name": "Kamar Utama", "kind": "Kamar Tidur", "version": 1}); code != 200 {
		t.Fatalf("ganti nama kamar: %d", code)
	}
}

func TestBookingBersamaan(t *testing.T) {
	_, _, rooms, book := setupBooking(t, "dua")
	var wg sync.WaitGroup
	var mu sync.Mutex
	accepted := 0
	for n := range 8 {
		wg.Go(func() {
			in := obj{"total": 1000000}
			if n%2 == 0 {
				in["roomId"] = rooms[0]
			}
			if code, _ := book(in); code == 200 {
				mu.Lock()
				accepted++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if accepted != 1 {
		t.Fatalf("diterima: %d", accepted)
	}
}

func TestBookingIsian(t *testing.T) {
	do, path, rooms, book := setupBooking(t, "utuh")
	for key, in := range map[string]obj{
		"guestName":  {"guestName": " "},
		"guestPhone": {"guestPhone": "12"},
		"endOn":      {"endOn": "2027-01-08"},
		"rate":       {"rate": "special"},
		"total":      {"total": nil},
		"commission": {"commission": 10000},
		"source":     {"source": "Airbnb"}, // OTA harus lewat listing
		"roomId":     {"roomId": rooms[0]},
		"reason":     {"kind": "blokir"},
		"form":       {"kind": "lain"},
	} {
		if code, out := book(in); code != 422 || out["fields"].(obj)[key] == nil {
			t.Errorf("%s: %d %v", key, code, out)
		}
	}
	// Lama yang tidak pas atau harga yang belum diisi tidak mengunci, totalnya diketik.
	if code, out := book(obj{"startOn": "2027-03-01", "endOn": "2027-03-03", "rate": "tahunan", "total": 5000}); code != 200 || out["saved"] == 0.0 {
		t.Errorf("harga tahunan kosong: %d %v", code, out)
	}
	// Blokir satu kamar boleh walau disewa utuh. Base price yang berubah tidak mengubah booking lama.
	if code, _ := book(obj{"kind": "blokir", "reason": "Dipakai pemilik", "roomId": rooms[2], "startOn": "2027-02-01", "endOn": "2027-02-02"}); code != 200 {
		t.Errorf("blokir kamar: %d", code)
	}
	_, out := book(obj{})
	b := out["bookings"].([]any)[0].(obj)
	_, unit := do("GET", path, nil)
	do("PUT", path+"/harga", obj{"rentMode": "utuh", "version": unit["property"].(obj)["version"], "prices": []obj{{"weekday": 1, "weekend": 1}}})
	b["notes"] = "Datang malam"
	_, out = do("PUT", path+"/booking/"+jsonNum(b["id"])+"?dari=2027-01-05&sampai=2027-01-19", b)
	if got := out["bookings"].([]any)[0].(obj); got["total"] != 3800000.0 || got["configTotal"] != 3800000.0 || got["notes"] != "Datang malam" {
		t.Fatalf("total ikut berubah: %v", got)
	}
	if code, _ := do("GET", path+"/booking", nil); code != 422 {
		t.Errorf("tanpa tanggal: %d", code)
	}
	for _, q := range []string{"?dari=2027-01-05", "?dari=2027-01-05&sampai=2027-01-05", "?dari=2027-01-05&sampai=2031-01-05"} {
		if code, _ := do("GET", path+"/booking"+q, nil); code != 422 {
			t.Errorf("rentang %s: %d", q, code)
		}
	}
}

func TestHargaStandar(t *testing.T) {
	n := func(v int64) *int64 { return &v }
	p := UnitPrice{Weekday: n(100), Weekend: n(150), Weekly: n(600), Monthly: n(2000), Yearly: n(20000)}
	for _, c := range []struct{ start, end, want string }{
		{"2027-01-08", "2027-01-10", `[{"rate":"harian","total":300}]`}, // Jumat dan Sabtu malam
		{"2027-01-10", "2027-01-11", `[{"rate":"harian","total":100}]`}, // Minggu malam
		{"2027-01-04", "2027-01-18", `[{"rate":"harian","total":1600},{"rate":"mingguan","total":1200}]`},
		{"2027-01-31", "2027-02-28", `[{"rate":"harian","total":3200},{"rate":"mingguan","total":2400},{"rate":"bulanan","total":2000}]`},
		{"2027-01-05", "2028-01-05", `[{"rate":"harian","total":41700},{"rate":"bulanan","total":24000},{"rate":"tahunan","total":20000}]`},
	} {
		if got := jsonNum(quotes(p, c.start, c.end)); got != c.want {
			t.Errorf("%s sampai %s: %s", c.start, c.end, got)
		}
	}
	if q := quotes(UnitPrice{Weekend: n(150)}, "2027-01-08", "2027-01-11"); q[0].Total != nil {
		t.Error("harga weekday kosong harusnya tidak bisa dihitung")
	}
}

func TestBookingOTA(t *testing.T) {
	do, path, rooms, _ := setupBooking(t, "dua")
	book := func(change obj) (int, obj) {
		b := obj{"kind": "tamu", "startOn": "2038-01-08", "endOn": "2038-01-10", "guestName": "Andi Pratama", "rate": "harian", "total": 3800000}
		maps.Copy(b, change)
		return do("POST", path+"/booking?dari=2038-01-05&sampai=2038-01-19", b)
	}
	add := func(ota, url string, room any) obj {
		_, out := do("POST", path+"/listing", obj{"ota": ota, "url": url, "roomId": room, "active": true})
		list := out["property"].(obj)["profile"].(obj)["listings"].([]any)
		return list[len(list)-1].(obj)
	}
	air, agoda := add("Airbnb", "https://a.id/1", nil), add("Agoda", "https://a.id/2", rooms[0])
	do("PUT", path+"/harga-ota", obj{"listings": []obj{{"id": air["id"], "version": 1, "commission": 1550, "setWeekday": 2000000, "setWeekend": 2500000}}})
	find := func(out obj) obj {
		for _, x := range out["bookings"].([]any) {
			if x.(obj)["id"] == out["saved"] {
				return x.(obj)
			}
		}
		t.Fatalf("tidak ketemu: %v", out)
		return nil
	}

	_, q := do("POST", path+"/hitung", obj{"listingId": air["id"], "startOn": "2038-01-08", "endOn": "2038-01-10"})
	if q["quotes"].([]any)[0].(obj)["total"] != 5000000.0 || q["clash"] != "" {
		t.Fatalf("hitung: %v", q)
	}
	// Sumber dan yang disewa mengikuti listing. Total ketikan dipakai, harga konfigurasi tetap tercatat.
	code, out := book(obj{"listingId": air["id"], "roomId": rooms[2], "source": "Agoda", "commission": 1500, "total": 4500000, "otaCode": " HM123 ", "configTotal": 1})
	if code != 200 {
		t.Fatalf("simpan: %d %v", code, out)
	}
	b := find(out)
	if b["source"] != "Airbnb" || b["roomId"] != nil || b["total"] != 4500000.0 || b["configTotal"] != 5000000.0 || b["commission"] != 1500.0 || b["otaCode"] != "HM123" {
		t.Fatalf("isi: %v", b)
	}
	_, q = do("POST", path+"/hitung", obj{"roomId": rooms[0], "startOn": "2038-01-09", "endOn": "2038-01-11"})
	if q["clash"] == "" {
		t.Fatal("bentrok tidak diberitahukan")
	}
	if _, q = do("POST", path+"/hitung", obj{"id": b["id"], "startOn": "2038-01-09", "endOn": "2038-01-11"}); q["clash"] != "" {
		t.Fatalf("bentrok dengan diri sendiri: %v", q)
	}

	// Konfigurasi berubah dan listing dinonaktifkan: booking lama tetap, dan masih bisa diubah.
	do("PUT", path+"/harga-ota", obj{"listings": []obj{{"id": air["id"], "version": 2, "commission": 100, "setWeekday": 1, "setWeekend": 1}}})
	item := path + "/booking/" + jsonNum(b["id"]) + "?dari=2038-01-05&sampai=2038-01-19"
	b["notes"] = "Datang malam"
	_, out = do("PUT", item, b)
	if b = find(out); b["configTotal"] != 5000000.0 || b["commission"] != 1500.0 {
		t.Fatalf("ikut berubah: %v", out)
	}
	if code, out := do("DELETE", path+"/listing/"+jsonNum(air["id"]), obj{"version": 3}); code != 422 {
		t.Fatalf("hapus listing terpakai: %d %v", code, out)
	}
	air["version"], air["active"] = 3, false
	if code, out := do("PUT", path+"/listing/"+jsonNum(air["id"]), air); code != 200 {
		t.Fatalf("nonaktif: %d %v", code, out)
	}
	if code, _ := book(obj{"listingId": air["id"], "startOn": "2038-02-01", "endOn": "2038-02-02"}); code != 422 {
		t.Fatalf("listing nonaktif: %d", code)
	}
	// Yang disewa mengikuti listing-nya. Harga listing yang belum diisi tidak mengunci.
	if code, out := book(obj{"listingId": agoda["id"], "startOn": "2038-01-10", "endOn": "2038-01-11", "total": 1000}); code != 200 || find(out)["roomId"] != rooms[0] || find(out)["configTotal"] != nil {
		t.Fatalf("kamar: %d %v", code, out)
	}
}
