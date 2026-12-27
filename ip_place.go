package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// ipFinder mencari perkiraan kota dari IP lewat ipwhois.io. Yang dikirim hanya IP-nya.
// Jalan di belakang layar: tidak ada halaman atau login yang menunggu, dan kalau layanannya mati yang tampil cukup IP.
type ipFinder struct {
	db    *sql.DB
	base  string
	http  *http.Client
	queue chan string
}

// Paket gratisnya 1.000 per hari. Disisakan jauh, supaya percobaan login dari banyak IP tidak menghabiskannya.
const maxPlacesPerDay = 500

func newIPFinder(db *sql.DB, base string) *ipFinder {
	return &ipFinder{db: db, base: base, http: &http.Client{Timeout: 8 * time.Second}, queue: make(chan string, 100)}
}

var sharedAddress = netip.MustParsePrefix("100.64.0.0/10") // dipakai jaringan di dalam Railway

// publicIP merapikan IP, dan menolak alamat lokal yang memang tidak punya kota.
func publicIP(s string) (string, bool) {
	ip, err := netip.ParseAddr(s)
	if err != nil {
		return "", false
	}
	ip = ip.Unmap().WithZone("")
	return ip.String(), ip.IsGlobalUnicast() && !ip.IsPrivate() && !sharedAddress.Contains(ip)
}

// want menitipkan IP untuk dicari. Kalau antreannya penuh dilewati saja, dan dicoba lagi saat log dibuka.
func (f *ipFinder) want(ip string) {
	if f == nil {
		return
	}
	if _, ok := publicIP(ip); !ok {
		return
	}
	select {
	case f.queue <- ip:
	default:
	}
}

func (f *ipFinder) run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case ip := <-f.queue:
			asked, err := f.find(ctx, ip)
			if err != nil && ctx.Err() == nil {
				log.Printf("perkiraan kota belum ketemu: %v", err)
			}
			if asked {
				select {
				case <-ctx.Done():
					return
				case <-time.After(time.Second):
				}
			}
		}
	}
}

// find mencari satu IP. Yang sudah ketemu tidak dicari lagi, yang gagal dicoba lagi paling cepat sehari kemudian.
func (f *ipFinder) find(ctx context.Context, ip string) (asked bool, err error) {
	clean, ok := publicIP(ip)
	if !ok {
		return false, nil
	}
	// Dicatat dulu sebelum bertanya, supaya layanan yang mati tidak dipanggil berulang.
	res, err := f.db.ExecContext(ctx, `INSERT INTO ip_places (ip) SELECT $1 WHERE (SELECT count(*) FROM ip_places WHERE tried_at > now() - interval '1 day') < $2
		ON CONFLICT (ip) DO UPDATE SET tried_at = now() WHERE ip_places.place IS NULL AND ip_places.tried_at < now() - interval '1 day'`, ip, maxPlacesPerDay)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, nil
	}
	place, err := f.ask(ctx, clean)
	if err != nil || place == "" {
		return true, err
	}
	_, err = f.db.ExecContext(ctx, `UPDATE ip_places SET place = $2 WHERE ip = $1`, ip, place)
	return true, err
}

func (f *ipFinder) ask(ctx context.Context, ip string) (string, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, f.base+url.PathEscape(ip), nil)
	if err != nil {
		return "", err
	}
	res, err := f.http.Do(r)
	if err != nil {
		return "", fmt.Errorf("layanan lokasi tidak terjangkau")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("layanan lokasi menjawab %d", res.StatusCode)
	}
	var out struct {
		Success               bool
		City, Region, Country string
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&out); err != nil {
		return "", fmt.Errorf("jawaban layanan lokasi tidak terbaca")
	}
	if !out.Success {
		return "", nil
	}
	place := out.City
	if place == "" {
		place = out.Region
	}
	if out.Country != "" && out.Country != "Indonesia" {
		place = strings.TrimPrefix(place+", "+out.Country, ", ")
	} else if place == "" {
		place = out.Country
	}
	place = strings.ReplaceAll(strings.ToValidUTF8(place, ""), "\x00", "")
	if utf8.RuneCountInString(place) > 100 {
		place = string([]rune(place)[:100])
	}
	return strings.TrimSpace(place), nil
}
