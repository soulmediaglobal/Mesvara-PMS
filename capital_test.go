package main

import "testing"

func TestModalPemilik(t *testing.T) {
	db, do, path, _ := setupUnit(t)
	send := func(method, to string, in any, want int) obj {
		t.Helper()
		code, out := do(method, path+to, in)
		if code != want {
			t.Fatalf("%s %s %v: %d %v", method, to, in, code, out)
		}
		return out
	}
	book := func() obj { t.Helper(); return send("GET", "/arus-kas", nil, 200)["cash"].(obj) }
	list := func() []any { t.Helper(); return book()["investments"].([]any) }
	check := func(step string, want obj) {
		t.Helper()
		got := book()
		for key, n := range want {
			if got[key] != n {
				t.Errorf("%s: %s = %v, seharusnya %v", step, key, got[key], n)
			}
		}
	}
	check("kosong", obj{"openingShared": nil, "capital": 0.0, "siblings": 0.0})

	// Wajib cuma jumlah dan tanggal. Sebelum tanggal mulai diisi pun boleh dicatat.
	send("POST", "/modal", obj{"amount": 1000000}, 422)
	send("POST", "/modal", obj{"doneOn": "2024-12-01"}, 422)
	send("POST", "/modal", obj{"doneOn": "2099-01-01", "amount": 1}, 422)
	send("POST", "/modal", obj{"doneOn": "2024-12-01", "amount": 1, "bank": "Bank Karangan"}, 422)
	send("POST", "/modal", obj{"doneOn": "2024-12-01", "amount": 1, "number": "abc"}, 422)
	send("POST", "/modal", obj{"doneOn": "2024-12-01", "amount": 80000000}, 200)
	send("PUT", "/bagi-hasil-awal", obj{"openingShared": 5}, 409) // pencatatan belum dimulai

	send("PUT", "/arus-kas", obj{"startedOn": "2024-12-01"}, 422) // modal awal harus sebelum tanggal mulai
	send("PUT", "/arus-kas", obj{"startedOn": "2025-01-01"}, 200)
	send("POST", "/modal", obj{"doneOn": "2025-01-01", "amount": 1}, 422) // sesudah mulai lewat Arus Kas
	send("PUT", "/bagi-hasil-awal", obj{"openingShared": -1, "version": 1}, 422)
	send("PUT", "/bagi-hasil-awal", obj{"openingShared": 3000000, "version": 1}, 200)
	send("PUT", "/arus-kas", obj{"startedOn": "2025-01-02", "version": 2}, 200) // mengganti tanggal tidak menghapus bagi hasil awal
	check("bagi hasil awal", obj{"openingShared": 3000000.0})

	// Melengkapi belakangan, dengan bukti.
	mustExec(t, db, `INSERT INTO villa_files (villa_id, file_name, created_by, content_type) SELECT v.id, 'modal-tes.jpg', u.id, 'image/jpeg' FROM villas v, users u LIMIT 1`)
	proof := count(t, db, `SELECT max(id) FROM villa_files`)
	one := list()[0].(obj)
	item := "/modal/" + jsonNum(one["id"])
	full := obj{"doneOn": "2024-11-20", "amount": 90000000, "note": "Perabot", "sender": " Budi  Santoso ", "bank": "BCA", "number": "1234-567", "holder": "Mesvara", "proof": proof, "version": 1}
	send("PUT", item, full, 200)
	send("PUT", item, full, 409) // versi lama
	one = list()[0].(obj)
	if one["sender"] != "Budi Santoso" || one["number"] != "1234567" || one["proof"] != float64(proof) || one["amount"] != 90000000.0 {
		t.Errorf("setelah dilengkapi: %v", one)
	}
	send("POST", "/modal", obj{"doneOn": "2024-11-20", "amount": 1, "proof": proof}, 422) // bukti sudah dipakai

	// Tambahan lewat Arus Kas: pengirim tersimpan, dan hanya untuk kategori ini.
	send("POST", "/pocket", obj{"party": "manajemen", "kind": "kas", "name": "Kas"}, 200)
	var pocket any
	for _, p := range book()["pockets"].([]any) {
		pocket = p.(obj)["id"]
	}
	for _, category := range []string{"Investasi Tambahan", "Deposit Tamu"} {
		send("POST", "/transaksi", obj{"kind": "titip", "category": category, "doneOn": "2025-02-01", "amount": 2000000, "toId": pocket, "sender": "Budi Santoso"}, 200)
	}
	for _, r := range book()["rows"].([]any) {
		want := ""
		if r.(obj)["category"] == "Investasi Tambahan" {
			want = "Budi Santoso"
		}
		if r.(obj)["sender"] != want {
			t.Errorf("pengirim %v: %v", r.(obj)["category"], r.(obj)["sender"])
		}
	}

	// Tahap 3: transfer 5 juta + dibeli pemilik 2 juta. Dengan dua property, jumlah catatannya tidak boleh melebihi itu.
	mustExec(t, db, `INSERT INTO owner_transfers (villa_id, pos, amount, created_by) SELECT v.id, 0, 5000000, u.id FROM villas v, users u LIMIT 1`)
	mustExec(t, db, `INSERT INTO proposal_items (villa_id, pos, name, status, actual_status, actual_qty, actual_price)
		SELECT v.id, x.pos, 'Barang', 'manajemen', x.status, 2, 1000000 FROM villas v, (VALUES (0, 'owner'), (1, 'manajemen'), (2, 'batal'), (3, NULL)) x (pos, status)`)
	check("tahap 3", obj{"capital": 7000000.0})
	mustExec(t, db, `INSERT INTO villa_units (villa_id, pos, name) SELECT id, 1, 'Villa Dua' FROM villas`)
	mustExec(t, db, `INSERT INTO owner_investments (unit_id, amount, created_by, updated_by) SELECT x.id, 4000000, u.id, u.id FROM villa_units x, users u WHERE x.name = 'Villa Dua' LIMIT 1`)
	full["version"], full["amount"] = 2, 3000001
	send("PUT", item, full, 422)
	full["amount"] = 3000000
	send("PUT", item, full, 200)
	check("dua property", obj{"siblings": 1.0, "siblingInvest": 4000000.0})

	send("DELETE", item, obj{"version": 2}, 409)
	send("DELETE", item, obj{"version": 3}, 200)
	if n := len(list()); n != 0 {
		t.Errorf("sisa catatan: %d", n)
	}
}
