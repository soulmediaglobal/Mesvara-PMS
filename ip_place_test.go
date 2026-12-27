package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPerkiraanKota(t *testing.T) {
	db, _, _ := setup(t)
	mustExec(t, db, `DELETE FROM ip_places`)
	t.Cleanup(func() { mustExec(t, db, `DELETE FROM ip_places`) })
	asked := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked[r.URL.Path]++
		switch r.URL.Path {
		case "/203.0.113.1":
			w.Write([]byte(`{"success":true,"city":"Yogyakarta","region":"Yogyakarta","country":"Indonesia"}`))
		case "/203.0.113.2":
			w.Write([]byte(`{"success":true,"city":"","region":"Tokyo","country":"Japan"}`))
		case "/203.0.113.3":
			w.Write([]byte(`{"success":false,"message":"reserved"}`))
		default:
			w.WriteHeader(http.StatusTooManyRequests)
		}
	}))
	defer srv.Close()
	f, ctx := newIPFinder(db, srv.URL+"/"), context.Background()
	place := func(ip string) (s string) {
		db.QueryRow(`SELECT COALESCE(place, '') FROM ip_places WHERE ip = $1`, ip).Scan(&s)
		return s
	}
	for ip, want := range map[string]string{"203.0.113.1": "Yogyakarta", "203.0.113.2": "Tokyo, Japan", "203.0.113.3": "", "203.0.113.4": ""} {
		f.find(ctx, ip)
		f.find(ctx, ip) // yang sudah dicari hari ini tidak ditanyakan lagi
		if got := place(ip); got != want || asked["/"+ip] != 1 {
			t.Errorf("%s: %q, mau %q, ditanya %d kali", ip, got, want, asked["/"+ip])
		}
	}
	// Yang gagal dicoba lagi keesokan harinya, yang sudah ketemu tidak.
	mustExec(t, db, `UPDATE ip_places SET tried_at = now() - interval '2 days'`)
	f.find(ctx, "203.0.113.1")
	f.find(ctx, "203.0.113.4")
	if asked["/203.0.113.1"] != 1 || asked["/203.0.113.4"] != 2 {
		t.Errorf("percobaan ulang: %v", asked)
	}
	// Alamat lokal dan alamat di dalam Railway tidak pernah dikirim ke luar.
	n := len(asked)
	for _, ip := range []string{"127.0.0.1", "::1", "10.0.0.1", "192.168.1.5", "100.64.0.7", "", "bukan ip"} {
		if ask, err := f.find(ctx, ip); ask || err != nil || len(asked) != n {
			t.Errorf("%q ikut dikirim: %v %v", ip, ask, err)
		}
	}
	(*ipFinder)(nil).want("203.0.113.9") // tanpa pencari kota tidak apa-apa

	// Batas per hari.
	mustExec(t, db, `INSERT INTO ip_places (ip) SELECT 'uji-' || g FROM generate_series(1, 500) g`)
	if ask, _ := f.find(ctx, "203.0.113.8"); ask {
		t.Error("batas per hari tidak berlaku")
	}
}
