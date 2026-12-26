package main

import (
	"testing"
	"time"
)

func TestArusKas(t *testing.T) {
	db, do, path, _ := setupUnit(t)
	at := func(days int) string {
		return time.Now().In(time.FixedZone("WIB", 7*3600)).AddDate(0, 0, days).Format(time.DateOnly)
	}
	send := func(method, to string, in any, want int) obj {
		t.Helper()
		code, out := do(method, path+to, in)
		if code != want {
			t.Fatalf("%s %s %v: %d %v", method, to, in, code, out)
		}
		return out
	}
	book := func() obj { t.Helper(); return send("GET", "/arus-kas", nil, 200)["cash"].(obj) }
	pocket := func(name string) obj {
		t.Helper()
		for _, p := range book()["pockets"].([]any) {
			if p.(obj)["name"] == name {
				return p.(obj)
			}
		}
		t.Fatalf("pocket %s tidak ada", name)
		return nil
	}
	expect := func(step string, want map[string]float64) {
		t.Helper()
		for name, balance := range want {
			if got := pocket(name)["balance"]; got != balance {
				t.Fatalf("%s: saldo %s = %.0f, seharusnya %.0f", step, name, got, balance)
			}
		}
	}

	// Listing OTA otomatis membuat Dompet, satu per OTA.
	for _, url := range []string{"https://t.id/1", "https://t.id/2"} {
		send("POST", "/listing", obj{"ota": "Traveloka", "url": url, "active": true}, 200)
	}
	mustExec(t, db, `UPDATE unit_listings SET commission = 1500, set_weekday = 1000000, set_weekend = 1000000`)
	mustExec(t, db, `UPDATE unit_configs SET rent_mode = 'utuh'`)
	if n := len(book()["pockets"].([]any)); n != 1 {
		t.Fatalf("jumlah dompet: %d", n)
	}
	unit := send("GET", "", nil, 200)["property"].(obj)
	ownerID := unit["profile"].(obj)["ownerId"]
	send("POST", "/pocket", obj{"party": "manajemen", "kind": "bank", "name": "Rekening Operasional Manajemen", "bank": "BCA", "number": "7654321", "holder": "Mesvara"}, 200)
	send("POST", "/pocket", obj{"party": "manajemen", "kind": "kas", "name": "Kas Operasional Manajemen"}, 200)
	send("POST", "/pocket", obj{"party": "pemilik", "kind": "bank", "bank": "BCA", "number": "1234567890", "holder": "Budi"}, 422) // pemilik tidak punya dompet
	send("POST", "/rekening", obj{"bank": "BCA", "number": "1234567890", "holder": "Budi", "ownerId": ownerID}, 200)
	account := count(t, db, `SELECT id FROM owner_accounts`)
	const ota, bank, cash = "Dompet Traveloka", "Rekening Operasional Manajemen", "Kas Operasional Manajemen"
	id := func(name string) any { t.Helper(); return pocket(name)["id"] }
	listing := count(t, db, `SELECT min(id) FROM unit_listings`)

	send("POST", "/transaksi", obj{"kind": "masuk", "doneOn": at(0), "amount": 1, "toId": id(bank), "description": "x"}, 422) // belum dimulai
	send("PUT", "/arus-kas", obj{"startedOn": at(1)}, 422)
	send("PUT", "/arus-kas", obj{"startedOn": at(-30), "openings": obj{jsonNum(id(bank)): 5000000, jsonNum(id(cash)): 200000}}, 200)
	send("PUT", "/arus-kas", obj{"startedOn": at(-30)}, 409) // sudah dimulai, versinya harus disebut
	expect("saldo awal", map[string]float64{bank: 5000000, cash: 200000, ota: 0})

	range_ := "?dari=" + at(-200) + "&sampai=" + at(200)
	booking := func(name string, from int, source bool) obj {
		t.Helper()
		in := obj{"kind": "tamu", "guestName": name, "startOn": at(from), "endOn": at(from + 1), "rate": "harian", "total": 1000000, "source": "Langsung"}
		if source {
			in["listingId"], in["commission"] = listing, 1500
		}
		out := send("POST", "/booking"+range_, in, 200)
		for _, b := range out["bookings"].([]any) {
			if b.(obj)["id"] == out["saved"] {
				return b.(obj)
			}
		}
		t.Fatal("booking tidak ada")
		return nil
	}
	cancel := func(b obj, want int, in obj) {
		t.Helper()
		in["version"], in["cancelReason"] = b["version"], "Tamu batal"
		send("DELETE", "/booking/"+jsonNum(b["id"])+range_, in, want)
	}

	// Uang OTA masuk di tanggal check-in setelah komisi. Yang akan datang dan yang sebelum mulai tidak mengubah saldo.
	a := booking("A", -10, true)
	b := booking("B", -8, true)
	future := booking("C", 20, true)
	booking("Lama", -40, true)
	expect("booking", map[string]float64{ota: 1700000})
	if n := len(book()["pending"].([]any)); n != 3 {
		t.Fatalf("belum cair: %d", n)
	}

	// Pencairan: 850.000 dengan biaya 6.500 dan potongan 20.000.
	send("POST", "/transaksi", obj{"kind": "pindah", "doneOn": at(0), "amount": 1000, "fromId": id(ota), "toId": id(bank)}, 422)
	send("POST", "/transaksi", obj{"kind": "cair", "doneOn": at(-5), "fromId": id(bank), "toId": id(cash), "other": 5, "received": 5}, 422)
	payout := obj{"kind": "cair", "doneOn": at(-5), "fromId": id(ota), "toId": id(bank), "bookingIds": []any{a["id"]}, "fee": 6500, "received": 823500}
	send("POST", "/transaksi", payout, 200)
	send("POST", "/transaksi", payout, 422) // tidak bisa dicairkan dua kali
	expect("cair", map[string]float64{ota: 850000, bank: 5823500})
	for _, r := range send("GET", "/arus-kas", nil, 200)["cash"].(obj)["rows"].([]any) {
		if r.(obj)["kind"] == "cair" {
			if p := r.(obj)["paid"].([]any); len(p) != 1 || p[0].(obj)["amount"] != r.(obj)["amount"] || p[0].(obj)["total"] == nil {
				t.Fatalf("booking di pencairan: %v", p)
			}
		}
	}
	if n := count(t, db, `SELECT cut FROM cash_entries WHERE kind = 'cair'`); n != 20000 {
		t.Fatalf("potongan: %d", n)
	}
	edit := func(b obj, change obj) obj {
		in := obj{}
		for k, v := range b {
			in[k] = v
		}
		for k, v := range change {
			in[k] = v
		}
		return in
	}
	send("PUT", "/booking/"+jsonNum(a["id"])+range_, edit(a, obj{"total": 900000}), 422)
	send("PUT", "/booking/"+jsonNum(a["id"])+range_, edit(a, obj{"notes": "catatan"}), 200)

	// Batal: sebelum check-in hanya bagian yang diterima, sesudahnya dikembalikan dari pocket pilihan.
	cancel(future, 422, obj{"kept": 900000})
	cancel(future, 200, obj{"kept": 425000})
	expect("batal sebelum check-in", map[string]float64{ota: 850000})
	if n := count(t, db, `SELECT count(*) FROM cash_entries WHERE kind = 'kembali'`); n != 0 {
		t.Fatalf("pengembalian: %d", n)
	}
	cancel(b, 422, obj{"kept": 425000})
	cancel(b, 200, obj{"kept": 425000, "pocketId": id(ota)})
	expect("batal sesudah check-in", map[string]float64{ota: 425000})
	for _, p := range book()["pending"].([]any) {
		if p.(obj)["guest"] == "B" && p.(obj)["amount"] != 425000.0 {
			t.Fatalf("sisa B: %v", p)
		}
	}
	a["version"] = 2
	cancel(a, 200, obj{"kept": 0, "pocketId": id(bank)}) // sudah cair, jadi keluar dari rekening
	expect("batal setelah cair", map[string]float64{bank: 4973500})
	send("DELETE", "/transaksi/"+jsonNum(count(t, db, `SELECT id FROM cash_entries WHERE kind = 'cair'`)), obj{"version": 1}, 422)

	// Langsung: DP dan pelunasan, lalu batal dengan pengembalian sebagian.
	d := booking("D", 30, false)
	pay := func(amount int, want int) {
		t.Helper()
		send("POST", "/transaksi", obj{"kind": "bayar", "doneOn": at(-1), "amount": amount, "toId": id(bank), "bookingId": d["id"]}, want)
	}
	pay(300000, 200)
	pay(800000, 422)
	pay(700000, 200)
	pay(1, 422)
	expect("lunas", map[string]float64{bank: 5973500})
	send("PUT", "/booking/"+jsonNum(d["id"])+range_, edit(d, obj{"total": 500000}), 422)
	cancel(d, 200, obj{"kept": 300000, "pocketId": id(bank)})
	expect("langsung batal", map[string]float64{bank: 5273500})

	// Pengeluaran, kegiatan, pindah pocket dengan biaya, bagi hasil, dan titipan.
	spend := obj{"kind": "keluar", "doneOn": at(0), "category": "Laundry", "amount": 100000, "payer": ownPayer}
	send("POST", "/transaksi", spend, 422)
	spend["fromId"] = id(cash)
	send("POST", "/transaksi", spend, 200)
	send("POST", "/kegiatan", obj{"doneOn": at(0), "description": "Servis AC", "cost": 50000, "payer": ownPayer, "pocketId": id(cash)}, 200)
	send("POST", "/kegiatan", obj{"doneOn": at(-60), "description": "Servis lama", "cost": 50000, "payer": ownPayer, "pocketId": id(cash)}, 200)
	send("POST", "/kegiatan", obj{"doneOn": at(0), "description": "x", "cost": 50000, "payer": ownPayer, "pocketId": id(ota)}, 422)
	send("POST", "/transaksi", obj{"kind": "pindah", "doneOn": at(0), "amount": 506500, "fee": 6500, "fromId": id(bank), "toId": id(cash)}, 200)
	expect("pindah", map[string]float64{bank: 4767000, cash: 550000})
	send("POST", "/transaksi", obj{"kind": "bagi", "doneOn": at(0), "category": "Pemilik", "amount": 1000000, "fromId": id(bank)}, 422) // penerimanya wajib
	send("POST", "/transaksi", obj{"kind": "bagi", "doneOn": at(0), "category": "Pemilik", "amount": 1000000, "fromId": id(bank), "accountId": 999999}, 422)
	send("POST", "/transaksi", obj{"kind": "bagi", "doneOn": at(0), "category": "Pemilik", "amount": 1000000, "fromId": id(bank), "accountId": account}, 200)
	send("POST", "/transaksi", obj{"kind": "titip", "doneOn": at(0), "category": "Deposit Tamu", "amount": 200000, "toId": id(cash)}, 200)
	send("POST", "/transaksi", obj{"kind": "titip_kembali", "doneOn": at(0), "category": "Deposit Tamu", "amount": 150000, "fromId": id(cash)}, 200)
	send("POST", "/transaksi", obj{"kind": "titip_pakai", "doneOn": at(0), "category": "Deposit Tamu", "amount": 60000}, 422)
	expect("titipan", map[string]float64{bank: 3767000, cash: 600000})

	send("POST", "/transaksi", obj{"kind": "keluar", "doneOn": at(0), "category": "Lainnya", "amount": 1, "payer": ownPayer, "fromId": id(cash)}, 422)
	mustExec(t, db, `INSERT INTO agreements (villa_id, valid_from, valid_until, owner_share) SELECT id, '2026-01-01', '2026-12-31', 70 FROM villas`)
	if shares := book()["shares"].([]any); len(shares) != 1 || shares[0].(obj)["owner"] != 70.0 {
		t.Fatalf("bagi hasil PKS: %v", shares)
	}
	for _, r := range book()["rows"].([]any) {
		if r := r.(obj); r["kind"] == "booking" && r["guest"] == "A" && r["gross"] != 1000000.0 || r["kind"] == "bayar" && r["category"] != "Langsung" {
			t.Fatalf("baris: %v", r)
		}
	}

	// Mengubah dan menghapus catatan.
	laundry := count(t, db, `SELECT id FROM cash_entries WHERE category = 'Laundry'`)
	spend["amount"], spend["version"] = 120000, 1
	send("PUT", "/transaksi/"+jsonNum(laundry), spend, 200)
	send("PUT", "/transaksi/"+jsonNum(laundry), spend, 409)
	expect("ubah", map[string]float64{cash: 580000})
	send("DELETE", "/transaksi/"+jsonNum(laundry), obj{"version": 2}, 200)
	expect("hapus", map[string]float64{cash: 700000})

	// Sesuaikan saldo: selisihnya tercatat dan tidak bisa dihapus.
	send("POST", "/transaksi", obj{"kind": "penyesuaian", "toId": id(cash), "actual": 650000}, 422)
	send("POST", "/transaksi", obj{"kind": "penyesuaian", "toId": id(cash), "actual": 650000, "description": "Selisih hitung kas"}, 200)
	expect("penyesuaian", map[string]float64{cash: 650000})
	send("DELETE", "/transaksi/"+jsonNum(count(t, db, `SELECT min(id) FROM cash_entries WHERE kind = 'penyesuaian'`)), obj{"version": 1}, 422)

	// Uang keluar dan pindah tidak boleh melebihi saldo pocket asal (kas 650.000, Dompet 425.000).
	refuse := func(in obj, field, want string) {
		t.Helper()
		if got := send("POST", "/transaksi", in, 422)["fields"].(obj)[field]; got != want {
			t.Fatalf("pesan %s: %v", field, got)
		}
	}
	refuse(obj{"kind": "cair", "doneOn": at(-2), "fromId": id(ota), "toId": id(bank), "other": 500000000000, "received": 500000000000}, "amount", "Saldo Dompet Traveloka cuma Rp 425.000.")
	refuse(obj{"kind": "cair", "doneOn": at(0), "fromId": id(ota), "toId": id(bank), "other": 1000, "received": 500000}, "received", "Tidak boleh lebih besar dari nominalnya.")
	refuse(obj{"kind": "pindah", "doneOn": at(0), "amount": 650001, "fromId": id(cash), "toId": id(bank)}, "amount", "Saldo Kas Operasional Manajemen cuma Rp 650.000.")
	refuse(obj{"kind": "pindah", "doneOn": at(3), "amount": 650001, "fromId": id(cash), "toId": id(bank)}, "amount", "Saldo Kas Operasional Manajemen cuma Rp 650.000.")
	delete(spend, "version")
	spend["amount"] = 650001
	refuse(spend, "amount", "Saldo Kas Operasional Manajemen cuma Rp 650.000.")
	expect("ditolak", map[string]float64{cash: 650000, ota: 425000})
	spend["amount"], spend["description"] = 650000, "pas habis"
	send("POST", "/transaksi", spend, 200)
	entry := "/transaksi/" + jsonNum(count(t, db, `SELECT id FROM cash_entries WHERE description = 'pas habis'`))
	spend["amount"], spend["version"] = 650001, 1
	send("PUT", entry, spend, 422)
	mustExec(t, db, `UPDATE cash_entries SET amount = 900000 WHERE description = 'pas habis'`) // sudah telanjur minus
	spend["amount"] = 800000
	send("PUT", entry, spend, 200) // mengecilkan boleh
	send("DELETE", entry, obj{"version": 2}, 200)
	spend["doneOn"], spend["amount"], spend["description"] = at(-40), 900000, "sebelum mulai"
	delete(spend, "version")
	send("POST", "/transaksi", spend, 200)
	expect("sesudah dicek", map[string]float64{cash: 650000})

	// Pocket tambahan, dan yang masih bersaldo tidak bisa dinonaktifkan.
	send("POST", "/pocket", obj{"party": "manajemen", "kind": "bank", "name": "Rekening Cadangan", "bank": "BCA", "number": "12"}, 422)
	send("POST", "/pocket", obj{"party": "manajemen", "kind": "bank", "name": "Rekening Cadangan", "bank": "BCA", "number": "1234599", "holder": "Contoh"}, 200)
	send("POST", "/pocket", obj{"party": "manajemen", "kind": "kas", "name": "rekening cadangan"}, 422)
	extra := pocket(cash)
	extra["active"] = false
	send("PUT", "/pocket/"+jsonNum(extra["id"]), extra, 422)
	extra = pocket("Rekening Cadangan")
	extra["active"] = false
	send("PUT", "/pocket/"+jsonNum(extra["id"]), extra, 200)
	send("POST", "/transaksi", obj{"kind": "masuk", "doneOn": at(0), "amount": 1, "toId": extra["id"], "description": "x"}, 422)
}

// Dompet di Profile: jenis, rekening pemilik, dompet OTA otomatis, dan rekening manajemen yang dipakai bersama.
func TestDompet(t *testing.T) {
	db, do, path, _ := setupUnit(t)
	_, out := do("GET", path, nil)
	owner := out["property"].(obj)["profile"].(obj)["ownerId"]
	send := func(method, to string, in obj, want int) obj {
		t.Helper()
		code, out := do(method, to, in)
		if code != want {
			t.Fatalf("%s %s %v: %d %v", method, to, in, code, out)
		}
		return out
	}
	wallets := func(path string) map[string]obj {
		t.Helper()
		m := map[string]obj{}
		for _, p := range send("GET", path+"/arus-kas", nil, 200)["cash"].(obj)["pockets"].([]any) {
			m[p.(obj)["name"].(string)] = p.(obj)
		}
		return m
	}
	with := func(p obj, change obj) obj {
		in := obj{"ownerId": owner}
		for _, from := range []obj{p, change} {
			for k, v := range from {
				in[k] = v
			}
		}
		return in
	}
	at := func(p obj) string { return path + "/pocket/" + jsonNum(p["id"]) }

	// Tiga OTA jadi tiga dompet, walau salah satunya punya dua listing. Saldo awalnya belum diisi.
	for n, ota := range []string{"Airbnb", "Airbnb", "Traveloka", "Agoda"} {
		send("POST", path+"/listing", obj{"ota": ota, "url": "https://t.id/" + jsonNum(n), "active": true}, 200)
	}
	m := wallets(path)
	if len(m) != 3 || m["Dompet Airbnb"]["opening"] != nil || m["Dompet Airbnb"]["party"] != "ota" {
		t.Fatalf("OTA: %v", m)
	}
	send("PUT", at(m["Dompet Airbnb"]), with(m["Dompet Airbnb"], obj{"opening": 3000000, "name": "X"}), 200)
	send("PUT", at(m["Dompet Airbnb"]), with(m["Dompet Airbnb"], nil), 409)
	send("POST", path+"/pocket", obj{"party": "ota", "kind": "ota"}, 422)
	send("DELETE", at(m["Dompet Agoda"]), obj{"version": 1}, 409)

	// Rekening pemilik hanya jadi tujuan transfer, tanpa dompet dan saldo.
	send("POST", path+"/rekening", obj{"bank": "BCA", "number": "11111", "holder": "Budi", "ownerId": owner}, 200)
	send("POST", path+"/pocket", obj{"party": "pemilik", "kind": "ewallet", "bank": "OVO", "number": "0812 3456 7890", "holder": "Budi"}, 422)
	cash := send("GET", path+"/arus-kas", nil, 200)["cash"].(obj)
	if list := cash["owners"].([]any); len(list) != 1 || list[0].(obj)["name"] != "BCA 11111 a.n. Budi" || list[0].(obj)["main"] != true || len(cash["pockets"].([]any)) != 3 {
		t.Fatalf("rekening pemilik: %v", cash)
	}
	if m = wallets(path); m["Dompet Airbnb"]["balance"] != 3000000.0 {
		t.Fatalf("saldo awal: %v", m)
	}

	// Manajemen: tiga jenis, dan rekening yang sama ditawarkan ke property lain.
	for _, in := range []obj{{"kind": "bank", "bank": "BCA"}, {"kind": "ewallet", "bank": "GoPay", "holder": "A"}, {"kind": "kas"}, {"kind": "emas", "name": "x"}, {"kind": "bank", "bank": "GoPay", "number": "12345", "holder": "A"}} {
		in["party"] = "manajemen"
		send("POST", path+"/pocket", in, 422)
	}
	send("POST", path+"/pocket", obj{"party": "manajemen", "kind": "kas", "name": "Petty cash", "opening": 500000}, 200)
	send("POST", path+"/pocket", obj{"party": "manajemen", "kind": "bank", "bank": "BCA", "number": "55555", "holder": "Mesvara", "opening": 3500000}, 200)
	mustExec(t, db, `INSERT INTO villa_units (villa_id, pos, name, kind, rooms) SELECT villa_id, 9, 'Villa Dua', 'Villa', 1 FROM villa_units LIMIT 1`)
	other := "/api/property/" + jsonNum(count(t, db, `SELECT id FROM villa_units WHERE name = 'Villa Dua'`))
	send("GET", other, nil, 200)
	if list := send("GET", other+"/arus-kas", nil, 200)["cash"].(obj)["accounts"].([]any); len(list) != 1 || list[0].(obj)["number"] != "55555" {
		t.Fatalf("ditawarkan: %v", list)
	}
	send("POST", other+"/pocket", obj{"party": "manajemen", "kind": "bank", "bank": "BCA", "number": "55555", "holder": "Mesvara", "opening": 1}, 200)
	p := wallets(path)["BCA 55555"]
	if p["sharedWith"] != "Villa Dua" {
		t.Fatalf("dipakai bersama: %v", p)
	}
	send("PUT", at(p), with(p, obj{"number": "66666", "name": ""}), 200)
	if q := wallets(other)["BCA 66666"]; q["balance"] != 1.0 || wallets(path)["BCA 66666"]["balance"] != 3500000.0 {
		t.Fatalf("ikut berubah: %v", q)
	}

	// Yang belum punya transaksi bisa dihapus, yang sudah punya tidak.
	send("PUT", path+"/arus-kas", obj{"startedOn": "2026-01-01"}, 200)
	m = wallets(path)
	send("POST", path+"/transaksi", obj{"kind": "pindah", "doneOn": "2026-02-01", "amount": 1000, "fromId": m["Petty cash"]["id"], "toId": m["BCA 66666"]["id"]}, 200)
	send("DELETE", at(m["Petty cash"]), obj{"version": 1}, 422)
	send("POST", path+"/pocket", obj{"party": "manajemen", "kind": "kas", "name": "Sementara"}, 200)
	send("DELETE", at(wallets(path)["Sementara"]), obj{"version": 1}, 200)
}

// Biaya di tiap jenis transaksi, dan dana dari pemilik sampai dibelanjakan.
func TestBiayaDanDanaPemilik(t *testing.T) {
	_, do, path, _ := setupUnit(t)
	_, out := do("GET", path, nil)
	ownerID := out["property"].(obj)["profile"].(obj)["ownerId"]
	send := func(method, to string, in obj, want int) obj {
		t.Helper()
		code, out := do(method, path+to, in)
		if code != want {
			t.Fatalf("%s %s %v: %d %v", method, to, in, code, out)
		}
		return out
	}
	send("POST", "/pocket", obj{"party": "manajemen", "kind": "kas", "name": "Kas", "opening": 1000000}, 200)
	send("POST", "/pocket", obj{"party": "manajemen", "kind": "kas", "name": "Bank", "opening": 0}, 200)
	send("POST", "/rekening", obj{"bank": "BCA", "number": "12345", "holder": "Budi", "ownerId": ownerID}, 200)
	send("PUT", "/arus-kas", obj{"startedOn": "2026-01-01"}, 200)
	pocket := func(name string) obj {
		t.Helper()
		for _, p := range send("GET", "/arus-kas", nil, 200)["cash"].(obj)["pockets"].([]any) {
			if p.(obj)["name"] == name {
				return p.(obj)
			}
		}
		t.Fatalf("dompet %s tidak ada", name)
		return nil
	}
	kas, bank := pocket("Kas")["id"], pocket("Bank")["id"]
	account := send("GET", "/arus-kas", nil, 200)["cash"].(obj)["owners"].([]any)[0].(obj)["id"]
	step := func(name string, in obj, want int, balances ...float64) obj {
		t.Helper()
		in["doneOn"] = "2026-02-01"
		out := send("POST", "/transaksi", in, want)
		for n, w := range []string{"Kas", "Bank"}[:len(balances)] {
			if got := pocket(w)["balance"]; got != balances[n] {
				t.Fatalf("%s: %s %.0f, seharusnya %.0f", name, w, got, balances[n])
			}
		}
		return out
	}
	// Ditambahkan: nominal 500.000 dan biaya 6.500, jadi yang keluar 506.500. Dipotong: yang keluar 500.000, diterima 493.500.
	step("ditambahkan", obj{"kind": "pindah", "amount": 506500, "fee": 6500, "feeAdded": true, "fromId": kas, "toId": bank}, 200, 493500, 500000)
	step("dipotong", obj{"kind": "pindah", "amount": 500000, "fee": 6500, "fromId": bank, "toId": kas}, 200, 987000, 0)
	step("biaya melebihi saldo", obj{"kind": "pindah", "amount": 993500, "fee": 6500, "feeAdded": true, "fromId": kas, "toId": bank}, 422, 987000)
	step("biaya kebesaran", obj{"kind": "keluar", "category": "Gaji", "payer": ownPayer, "amount": 100, "fee": 100, "fromId": kas}, 422)
	step("biaya minus", obj{"kind": "keluar", "category": "Gaji", "payer": ownPayer, "amount": 100, "fee": -1, "fromId": kas}, 422)
	step("pengeluaran", obj{"kind": "keluar", "category": "Gaji", "payer": ownPayer, "amount": 107000, "fee": 7000, "feeAdded": true, "fromId": kas}, 200, 880000)
	step("masuk", obj{"kind": "masuk", "description": "Sewa sepeda", "amount": 100000, "fee": 1000, "feeAdded": true, "toId": kas}, 200, 979000)

	// Investasi pemilik dibelanjakan, lalu sisanya dikembalikan.
	step("kategori lama", obj{"kind": "titip", "category": "Dana Pemilik", "amount": 1000, "toId": kas}, 422)
	step("investasi awal", obj{"kind": "titip", "category": "Investasi Awal", "amount": 3006500, "fee": 6500, "toId": kas}, 200, 3979000, 0)
	step("tambahan investasi", obj{"kind": "titip", "category": "Investasi Tambahan", "amount": 2000000, "toId": kas}, 200, 5979000, 0)
	step("belanja pemilik", obj{"kind": "keluar", "category": "Lainnya", "description": "Kulkas", "payer": "Pemilik", "amount": 4200000, "fromId": kas}, 200, 1779000)
	if out := step("kembali kebanyakan", obj{"kind": "titip_kembali", "category": "Dana Pemilik", "amount": 800001, "fromId": kas}, 422); out["fields"].(obj)["amount"] != "Sisa dana pemilik cuma Rp 800.000." {
		t.Fatalf("sisa: %v", out)
	}
	step("sisa kembali", obj{"kind": "titip_kembali", "category": "Dana Pemilik", "amount": 806500, "fee": 6500, "feeAdded": true, "fromId": kas, "accountId": account}, 200, 972500, 0)
	step("bagi hasil", obj{"kind": "bagi", "category": "Pemilik", "amount": 106500, "fee": 6500, "feeAdded": true, "fromId": kas, "accountId": account}, 200, 866000, 0)
	for _, r := range send("GET", "/arus-kas", nil, 200)["cash"].(obj)["rows"].([]any) {
		if r := r.(obj); r["category"] == "Gaji" {
			if r["feeAdded"] != true || r["fee"] != 7000.0 {
				t.Fatalf("baris: %v", r)
			}
			r["amount"], r["fee"], r["feeAdded"] = 100000, 0, false
			send("PUT", "/transaksi/"+jsonNum(r["id"]), r, 200)
		}
	}
	if b := pocket("Kas")["balance"]; b != 873000.0 {
		t.Fatalf("sesudah biaya dihapus: %v", b)
	}
}

// Uang yang diterima atau dibayar pemilik tidak mengubah saldo dompet, dan OTA yang cair ke pemilik tidak punya dompet.
func TestCairKePemilik(t *testing.T) {
	db, do, path, _ := setupUnit(t)
	at := func(days int) string {
		return time.Now().In(time.FixedZone("WIB", 7*3600)).AddDate(0, 0, days).Format(time.DateOnly)
	}
	send := func(method, to string, in any, want int) obj {
		t.Helper()
		code, out := do(method, path+to, in)
		if code != want {
			t.Fatalf("%s %s %v: %d %v", method, to, in, code, out)
		}
		return out
	}
	book := func() obj { t.Helper(); return send("GET", "/arus-kas", nil, 200)["cash"].(obj) }
	row := func(kind string) obj {
		t.Helper()
		for _, r := range book()["rows"].([]any) {
			if r.(obj)["kind"] == kind {
				return r.(obj)
			}
		}
		t.Fatalf("baris %s tidak ada", kind)
		return nil
	}
	balance := func(want float64) {
		t.Helper()
		if p := book()["pockets"].([]any); len(p) != 1 || p[0].(obj)["balance"] != want {
			t.Fatalf("dompet: %v, seharusnya satu dengan saldo %.0f", p, want)
		}
	}
	send("POST", "/listing", obj{"ota": "Traveloka", "url": "https://t.id/1", "active": true, "payOwner": true}, 200)
	mustExec(t, db, `UPDATE unit_configs SET rent_mode = 'utuh'`)
	send("POST", "/pocket", obj{"party": "manajemen", "kind": "kas", "name": "Kas", "opening": 1000000}, 200)
	send("PUT", "/arus-kas", obj{"startedOn": at(-30), "openingDue": -250000}, 200)
	if n := book()["openingDue"]; n != -250000.0 {
		t.Fatalf("tagihan awal: %v", n)
	}
	kas := book()["pockets"].([]any)[0].(obj)["id"]
	range_ := "?dari=" + at(-200) + "&sampai=" + at(200)
	booking := func(from int, listing any, payOwner bool) obj {
		t.Helper()
		out := send("POST", "/booking"+range_, obj{"kind": "tamu", "guestName": "A", "startOn": at(from), "endOn": at(from + 1), "rate": "harian", "total": 1000000, "source": "Langsung", "listingId": listing, "commission": 1500, "payOwner": payOwner}, 200)
		for _, b := range out["bookings"].([]any) {
			if b.(obj)["id"] == out["saved"] {
				return b.(obj)
			}
		}
		return nil
	}
	listing := count(t, db, `SELECT id FROM unit_listings`)
	b := booking(-5, listing, true)
	if r := row("booking"); r["ownerSide"] != true || r["toId"] != nil || r["amount"] != 850000.0 || len(book()["pending"].([]any)) != 0 {
		t.Fatalf("booking: %v", r)
	}
	balance(1000000)
	send("DELETE", "/booking/"+jsonNum(b["id"])+range_, obj{"version": 1, "cancelReason": "Batal", "kept": 100000}, 200) // tanpa memilih dompet
	if r := row("booking"); r["amount"] != 100000.0 || count(t, db, `SELECT count(*) FROM cash_entries`) != 0 {
		t.Fatalf("batal: %v", r)
	}

	// Setoran masuk ke dompet, OPEX dan pembayaran tamu di sisi pemilik tidak.
	send("POST", "/transaksi", obj{"kind": "setor", "doneOn": at(0), "amount": 500000}, 422)
	send("POST", "/transaksi", obj{"kind": "setor", "doneOn": at(0), "amount": 500000, "toId": kas}, 200)
	balance(1500000)
	send("POST", "/transaksi", obj{"kind": "keluar", "doneOn": at(0), "category": "Listrik", "payer": ownPayer, "amount": 200000, "ownerSide": true, "fromId": kas}, 200)
	if r := row("keluar"); r["ownerSide"] != true || r["fromId"] != nil {
		t.Fatalf("OPEX pemilik: %v", r)
	}
	d := booking(3, nil, true)
	if d["payOwner"] != false {
		t.Fatal("booking langsung tidak punya tujuan cair")
	}
	send("POST", "/transaksi", obj{"kind": "bayar", "doneOn": at(0), "amount": 1000000, "bookingId": d["id"], "ownerSide": true, "toId": kas}, 200)
	send("DELETE", "/booking/"+jsonNum(d["id"])+range_, obj{"version": 1, "cancelReason": "Batal", "kept": 0}, 422)
	send("DELETE", "/booking/"+jsonNum(d["id"])+range_, obj{"version": 1, "cancelReason": "Batal", "kept": 0, "ownerSide": true}, 200)
	if r := row("kembali"); r["ownerSide"] != true || r["fromId"] != nil || r["amount"] != 1000000.0 {
		t.Fatalf("dikembalikan pemilik: %v", r)
	}
	send("POST", "/kegiatan", obj{"doneOn": at(0), "description": "Servis AC", "cost": 50000, "payer": ownPayer, "ownerSide": true, "pocketId": kas}, 200)
	if a := send("GET", "/kegiatan", nil, 200)["activities"].([]any)[0].(obj); a["ownerSide"] != true || a["pocketId"] != nil {
		t.Fatalf("kegiatan: %v", a)
	}
	balance(1500000)

	// Biaya transfer di kegiatan: ditambahkan mengurangi saldo 156.500, dipotong hanya 150.000.
	task := obj{"doneOn": at(0), "description": "Servis kolam", "cost": 150000, "payer": ownPayer, "pocketId": kas, "fee": 6500, "feeAdded": true}
	send("POST", "/kegiatan", task, 200)
	balance(1343500)
	act := func() obj {
		for _, a := range send("GET", "/kegiatan", nil, 200)["activities"].([]any) {
			if a.(obj)["description"] == "Servis kolam" {
				return a.(obj)
			}
		}
		return nil
	}
	a := act()
	if a["cost"] != 150000.0 || a["fee"] != 6500.0 || a["feeAdded"] != true {
		t.Fatalf("biaya kegiatan: %v", a)
	}
	a["feeAdded"] = false
	send("PUT", "/kegiatan/"+jsonNum(a["id"]), a, 200)
	balance(1350000)
	a = act()
	a["fee"] = 150000
	send("PUT", "/kegiatan/"+jsonNum(a["id"]), a, 422)
	a["fee"] = -1
	send("PUT", "/kegiatan/"+jsonNum(a["id"]), a, 422)
	send("DELETE", "/kegiatan/"+jsonNum(a["id"]), obj{"version": a["version"]}, 200)
	balance(1500000)

	// Jatah manajemen pindah ke dompet penampung, dan hanya ke sana.
	send("POST", "/pocket", obj{"party": "manajemen", "kind": "kas", "name": "Penampung", "forShare": true}, 200)
	send("POST", "/transaksi", obj{"kind": "bagi", "category": "Manajemen", "doneOn": at(0), "amount": 100000, "fromId": kas}, 422)
	send("POST", "/transaksi", obj{"kind": "bagi", "category": "Manajemen", "doneOn": at(0), "amount": 100000, "fromId": kas, "toId": kas}, 422)
	var box obj
	for _, p := range book()["pockets"].([]any) {
		if p.(obj)["forShare"] == true {
			box = p.(obj)
		}
	}
	send("POST", "/transaksi", obj{"kind": "bagi", "category": "Manajemen", "doneOn": at(0), "amount": 100000, "fromId": kas, "toId": box["id"]}, 200)
	for _, p := range book()["pockets"].([]any) {
		if want := map[any]float64{kas: 1400000, box["id"]: 100000}[p.(obj)["id"]]; p.(obj)["balance"] != want {
			t.Fatalf("penampung: %v, seharusnya %.0f", p, want)
		}
	}
	g := row("bagi")
	send("DELETE", "/transaksi/"+jsonNum(g["id"]), obj{"version": g["version"]}, 200)
	send("DELETE", "/pocket/"+jsonNum(box["id"]), obj{"version": box["version"]}, 200)
	balance(1500000)

	// Tujuan cair yang salah bisa diperbaiki per booking, dan dompet OTA-nya baru muncul.
	e := booking(-2, listing, true)
	e["payOwner"] = false
	send("PUT", "/booking/"+jsonNum(e["id"])+range_, e, 200)
	if p := book()["pockets"].([]any); len(p) != 2 || p[1].(obj)["balance"] != 850000.0 || len(book()["pending"].([]any)) != 1 {
		t.Fatalf("pindah ke manajemen: %v", p)
	}
}
