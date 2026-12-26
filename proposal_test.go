package main

import (
	"bytes"
	"maps"
	"os"
	"testing"
)

func TestFormatExcel(t *testing.T) {
	if _, err := parseItems(itemTemplate); err != errNoRows {
		t.Fatalf("format kosong: %v", err)
	}
	if _, err := parseItems([]byte("bukan excel")); err != errNotExcel {
		t.Fatalf("bukan excel: %v", err)
	}
	data, err := os.ReadFile("testdata/kebutuhan-uji.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	got, err := parseItems(data)
	if err != nil || len(got) != 7 {
		t.Fatalf("%d baris, %v", len(got), err)
	}
	if got[0].Status != "ada" || *got[0].Qty != 2 || got[0].Price != nil || got[0].Note != "Kondisi baik" || got[0].Row != 2 ||
		*got[1].Price != 4000000 || got[1].Status != "owner" || got[2].Row != 5 || *got[2].Price != 75000 || got[2].Status != "manajemen" ||
		*got[6].Price != 100000 {
		t.Fatalf("isi salah: %s", jsonNum(got))
	}
	for i, bad := range []bool{false, false, false, true, true, true, false} {
		if (len(got[i].Problems) > 0) != bad {
			t.Errorf("baris %d: %v", got[i].Row, got[i].Problems)
		}
	}
	// File terpotong.
	if _, err := parseItems(bytes.Clone(data[:len(data)-30])); err != errNotExcel {
		t.Fatalf("file rusak: %v", err)
	}
	for in, want := range map[string]int64{"Rp 1.500.000": 1500000, "Rp. 75.000,-": 75000, "1,500,000": 1500000, "1.500.000,00": 1500000, "2500": 2500} {
		if n, ok := (sheetCell{text: in}).whole(); !ok || n != want {
			t.Errorf("%q: %d %v", in, n, ok)
		}
	}
	for _, in := range []string{"1.5 juta", "75rb", "1,5", "-", "NaN"} {
		if n, ok := (sheetCell{text: in}).whole(); ok {
			t.Errorf("%q diterima: %d", in, n)
		}
	}
	if n, ok := (sheetCell{text: "1.5E6", number: true}).whole(); !ok || n != 1500000 {
		t.Errorf("angka ilmiah: %d", n)
	}
}

func TestProposal(t *testing.T) {
	db, do := setupVilla(t)
	_, v := do("POST", "/api/villa", obj{"form": fullForm(nil), "advance": true})
	act := func(p obj, action string) (int, obj) {
		return do("PUT", pathOf(v)+"/proposal", obj{"proposal": p, "version": v["version"], action: true})
	}
	put := func(p obj, advance bool) (int, obj) {
		if advance {
			return act(p, "advance")
		}
		return act(p, "")
	}
	if code, _ := put(obj{}, false); code != 409 {
		t.Fatalf("proposal sebelum tahap 2 selesai: %d", code)
	}
	photo := func() any {
		_, out := do("POST", pathOf(v)+"/foto", photoBytes(20))
		return out["id"]
	}
	code, v2 := do("PUT", pathOf(v)+"/visit", obj{"version": v["version"], "advance": true, "visit": obj{"heldOn": "2026-12-20",
		"ownerShare": "60", "people": []string{"Agastya"}, "rooms": []obj{{"name": "A", "photos": []any{photo()}}}}})
	if code != 200 {
		t.Fatalf("visit: %d %v", code, v2)
	}
	v = v2

	code, out := put(obj{}, true)
	if code != 422 || out["fields"].(obj)["items"] == nil {
		t.Fatalf("lanjut tanpa isi: %d %v", code, out)
	}
	code, out = put(obj{"items": []obj{{"name": "AC"}}, "transfers": []obj{{"sender": "Budi"}}}, true)
	if code != 422 || len(out["fields"].(obj)) != 7 {
		t.Fatalf("lanjut setengah jadi: %d %v", code, out)
	}
	if code, out = act(obj{"items": []obj{{"name": "AC"}}}, "lock"); code != 422 || len(out["fields"].(obj)) != 3 {
		t.Fatalf("simpan estimasi belum lengkap: %d %v", code, out)
	}
	transfer := obj{"sentOn": "2026-12-23", "amount": 1000000, "sender": "Budi", "bank": "BCA", "accountNumber": "012-345 6789",
		"accountHolder": "Mesvara", "proof": photo()}
	full := obj{"items": []obj{{"name": "Kasur", "qty": 2, "price": 500, "status": "ada"}, {}, {"name": "Handuk", "qty": 20, "price": 75000, "status": "manajemen"}},
		"transfers": []obj{transfer}}
	for key, p := range map[string]obj{
		"items.0.status":            {"items": []obj{{"name": "A", "status": "pinjam"}}},
		"items.0.qty":               {"items": []obj{{"name": "A", "qty": 0}}},
		"items.0.price":             {"items": []obj{{"name": "A", "qty": 100000, "price": 999999999999}}},
		"transfers.0.bank":          {"transfers": []obj{{"bank": "Bank Karangan"}}},
		"transfers.0.accountNumber": {"transfers": []obj{{"accountNumber": "12AB"}}},
		"transfers.0.amount":        {"transfers": []obj{{"amount": -1}}},
		"form":                      {"transfers": []obj{{"proof": 999999}}},
	} {
		code, out := put(p, false)
		if f, _ := out["fields"].(obj); code != 422 || f[key] == nil || len(f) != 1 {
			t.Errorf("%s: %d %v", key, code, out)
		}
	}

	code, v = put(full, false)
	p := v["proposal"].(obj)
	items := p["items"].([]any)
	first := p["transfers"].([]any)[0].(obj)
	if code != 200 || len(items) != 2 || items[0].(obj)["price"] != nil || first["accountNumber"] != "0123456789" {
		t.Fatalf("simpan: %d %v", code, p)
	}
	// Baris lama tetap memakai id yang sama, transfer kedua ditambahkan, dan bukti boleh ditukar.
	second := maps.Clone(transfer)
	second["proof"], first["proof"] = first["proof"], photo()
	body := obj{"items": []any{items[1]}, "transfers": []any{first, second}}
	if code, _ := put(body, true); code != 422 {
		t.Fatalf("lanjut sebelum estimasi disimpan: %d", code)
	}
	if code, v = act(body, "lock"); code != 200 || v["proposal"].(obj)["lockedAt"] == nil {
		t.Fatalf("simpan estimasi: %d %v", code, v)
	}
	code, v = put(obj{"items": v["proposal"].(obj)["items"], "transfers": v["proposal"].(obj)["transfers"]}, true)
	if code != 200 || v["stage"] != 4.0 {
		t.Fatalf("lanjut: %d %v", code, v)
	}
	p = v["proposal"].(obj)
	if len(p["items"].([]any)) != 1 || p["items"].([]any)[0].(obj)["id"] != items[1].(obj)["id"] || len(p["transfers"].([]any)) != 2 ||
		p["transfers"].([]any)[0].(obj)["id"] != first["id"] {
		t.Fatalf("baris: %v", p)
	}
	_, opt := do("GET", "/api/pilihan", nil)
	if len(opt["accounts"].([]any)) != 1 || opt["accounts"].([]any)[0].(obj)["number"] != "0123456789" {
		t.Fatalf("rekening: %v", opt["accounts"])
	}

	// Baris villa lain tidak bisa diambil alih.
	id := count(t, db, `SELECT min(id) FROM proposal_items`)
	mustExec(t, db, `INSERT INTO villas (name, created_by, updated_by) SELECT 'Lain', id, id FROM users`)
	mustExec(t, db, `UPDATE proposal_items SET villa_id = (SELECT max(id) FROM villas)`)
	if code, _ := put(obj{"items": []obj{{"id": id, "name": "X", "qty": 1, "price": 1, "status": "owner"}}}, false); code != 409 {
		t.Fatalf("baris villa lain: %d", code)
	}
	if code, _ := do("POST", "/api/kebutuhan/baca", []byte("x")); code != 422 {
		t.Fatalf("baca excel rusak: %d", code)
	}
}

func TestAktual(t *testing.T) {
	db, do := setupVilla(t)
	mustExec(t, db, `INSERT INTO villas (name, created_by, updated_by) SELECT 'A', id, id FROM users`)
	mustExec(t, db, `INSERT INTO villa_stages (villa_id, stage, started_by) SELECT id, 3, created_by FROM villas`)
	_, v := do("GET", "/api/villa/"+jsonNum(count(t, db, `SELECT id FROM villas`)), nil)
	put := func(items any, action string) (int, obj) {
		return do("PUT", pathOf(v)+"/proposal", obj{"proposal": obj{"items": items}, "version": v["version"], action: true})
	}
	items := func() []any { return v["proposal"].(obj)["items"].([]any) }
	must := func(what string, list any, action string) {
		t.Helper()
		code, out := put(list, action)
		if code != 200 {
			t.Fatalf("%s: %d %v", what, code, out)
		}
		v = out
	}
	_, up := do("POST", pathOf(v)+"/foto", photoBytes(20))

	must("simpan estimasi", []obj{{"name": "Handuk", "qty": 20, "price": 75000, "status": "manajemen"},
		{"name": "AC", "qty": 2, "price": 4000000, "status": "manajemen"}}, "lock")
	if code, _ := put(items(), "lock"); code != 409 {
		t.Fatalf("disimpan dua kali: %d", code)
	}

	// Status akhir berbeda dari estimasi, dan estimasi tidak ikut berubah walau dikirim berbeda.
	list := items()
	maps.Copy(list[0].(obj), obj{"actualStatus": "ada", "actualQty": 20, "actualPrice": 1, "status": "ada", "qty": 1, "name": "Lain"})
	maps.Copy(list[1].(obj), obj{"actualStatus": "owner", "actualQty": 2, "actualPrice": 3800000, "receipt": up["id"]})
	must("isi aktual", append(list, obj{"name": "Lampu", "qty": 5, "price": 9, "status": "owner", "actualStatus": "manajemen"}), "")
	list = items()
	a, b, c := list[0].(obj), list[1].(obj), list[2].(obj)
	if a["name"] != "Handuk" || a["status"] != "manajemen" || a["qty"] != 20.0 || a["actualStatus"] != "ada" || a["actualPrice"] != nil ||
		b["status"] != "manajemen" || b["price"] != 4000000.0 || b["actualPrice"] != 3800000.0 || b["receipt"] != up["id"] ||
		c["extra"] != true || c["qty"] != nil || c["status"] != "" || c["actualStatus"] != "manajemen" {
		t.Fatalf("isi: %s", jsonNum(list))
	}

	if code, _ := put(list[1:], ""); code != 409 {
		t.Fatalf("baris estimasi terhapus saat terkunci: %d", code)
	}
	b["actualStatus"] = "hilang"
	if code, out := put(list, ""); code != 422 || out["fields"].(obj)["items.1.actualStatus"] == nil {
		t.Fatalf("status asing: %d %v", code, out)
	}
	b["actualStatus"] = "owner"
	must("barang susulan boleh dihapus", list[:2], "")

	// Ubah estimasi: kolomnya terbuka lagi, aktual tetap ada.
	must("ubah estimasi", items(), "unlock")
	list = items()
	list[1].(obj)["price"] = 4500000
	must("simpan estimasi lagi", list, "lock")
	if b := items()[1].(obj); b["price"] != 4500000.0 || b["actualPrice"] != 3800000.0 {
		t.Fatalf("setelah revisi: %v", b)
	}
	must("lanjut", items(), "advance")
	list = items()
	list[0].(obj)["actualStatus"] = "batal"
	must("aktual tetap bisa diisi setelah lanjut", list, "")
}
