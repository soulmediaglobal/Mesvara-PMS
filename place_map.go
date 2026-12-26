package main

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Titik villa untuk peta Dashboard dibaca dari link Google Maps yang sudah diisi staf.
// Hasilnya hanya diingat selama aplikasi menyala, jadi tidak ada yang ditulis ke database.

type point struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

// Urutannya penting: titik tempatnya dulu, dan tengah layar (@) paling akhir.
var pointPatterns = []*regexp.Regexp{
	regexp.MustCompile(`!3d(-?\d+(?:\.\d+)?)!4d(-?\d+(?:\.\d+)?)`),
	regexp.MustCompile(`[?&](?:q|query|ll|destination|daddr)=(?:loc:)?(-?\d+\.\d+),[\s+]*(-?\d+\.\d+)`),
	regexp.MustCompile(`/(?:place|search)/(-?\d+\.\d+),[\s+]*(-?\d+\.\d+)`),
	regexp.MustCompile(`/@(-?\d+\.\d+),(-?\d+\.\d+)`),
}

// Penanda tempat di halaman Maps, untuk link yang alamatnya tidak memuat titik.
var pagePoint = regexp.MustCompile(`markers=(-?\d+\.\d+)(?:%2C|,)(-?\d+\.\d+)`)

func findPoint(text string, patterns ...*regexp.Regexp) *point {
	for _, p := range patterns {
		found := p.FindAllStringSubmatch(text, -1)
		if len(found) == 0 {
			continue
		}
		last := found[len(found)-1] // rute memuat beberapa titik, tujuannya yang terakhir
		lat, err1 := strconv.ParseFloat(last[1], 64)
		lng, err2 := strconv.ParseFloat(last[2], 64)
		if err1 == nil && err2 == nil && lat >= -90 && lat <= 90 && lng >= -180 && lng <= 180 && (lat != 0 || lng != 0) {
			return &point{lat, lng}
		}
	}
	return nil
}

func pointInLink(link string) *point {
	if plain, err := url.PathUnescape(link); err == nil {
		link = plain
	}
	return findPoint(link, pointPatterns...)
}

// googleMaps memastikan server hanya membuka alamat Google, bukan alamat lain yang diketik di kolom link.
func googleMaps(u *url.URL) bool {
	host := strings.ToLower(u.Host)
	switch host {
	case "goo.gl", "maps.app.goo.gl", "google.com", "www.google.com", "maps.google.com", "google.co.id", "www.google.co.id", "maps.google.co.id":
		return u.Scheme == "https"
	}
	return false
}

type locator struct {
	mu    sync.Mutex
	known map[string]located
	http  http.RoundTripper // hanya diganti di tes
}

type located struct {
	point *point
	until time.Time // kosong berarti berlaku terus
}

// find membaca titik dari link. nil berarti belum terbaca.
func (l *locator) find(ctx context.Context, link string) *point {
	if p := pointInLink(link); p != nil {
		return p
	}
	l.mu.Lock()
	got, ok := l.known[link]
	l.mu.Unlock()
	if ok && (got.until.IsZero() || time.Now().Before(got.until)) {
		return got.point
	}
	p, err := l.follow(ctx, link)
	if ctx.Err() != nil && p == nil {
		return nil // halaman ditutup sebelum selesai, jangan diingat sebagai gagal
	}
	got = located{point: p}
	if p == nil {
		log.Printf("titik peta belum terbaca dari link Maps: %v", err)
		got.until = time.Now().Add(10 * time.Minute)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.known == nil || len(l.known) > 2000 {
		l.known = map[string]located{}
	}
	l.known[link] = got
	return p
}

var errNotMaps = errors.New("bukan alamat Google Maps")

func (l *locator) follow(ctx context.Context, link string) (*point, error) {
	u, err := url.Parse(link)
	if err != nil {
		return nil, errNotMaps
	}
	if u.Scheme == "http" {
		u.Scheme = "https"
	}
	if !googleMaps(u) {
		return nil, errNotMaps
	}
	var passed *point
	client := http.Client{Timeout: 8 * time.Second, Transport: l.http, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if passed = pointInLink(r.URL.String()); passed != nil || len(via) >= 6 {
			return http.ErrUseLastResponse
		}
		if !googleMaps(r.URL) {
			return errNotMaps
		}
		return nil
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; PMS-Mesvara)")
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if passed != nil {
		return passed, nil
	}
	page, err := io.ReadAll(io.LimitReader(res.Body, 3<<20))
	if p := findPoint(string(page), pagePoint); p != nil {
		return p, nil
	}
	if err == nil {
		err = errors.New("halaman tidak memuat titik, status " + res.Status)
	}
	return nil, err
}

type villaPlace struct {
	ID      int64  `json:"id"`
	Wilayah string `json:"wilayah"` // dipakai untuk titik perkiraan kalau link belum terbaca
	Point   *point `json:"point"`
	Link    string `json:"link"`
}

// villaMap mengirim titik semua property yang link Maps-nya sudah diisi.
func (s *server) villaMap(w http.ResponseWriter, r *http.Request, _ User) {
	places := []*villaPlace{}
	rows, err := s.villas().db.QueryContext(r.Context(), `SELECT id, COALESCE(wilayah, ''), map_url FROM villa_units WHERE COALESCE(map_url, '') <> '' ORDER BY id`)
	if err != nil {
		serverError(w, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		p := &villaPlace{}
		if err := rows.Scan(&p.ID, &p.Wilayah, &p.Link); err != nil {
			serverError(w, err)
			return
		}
		places = append(places, p)
	}
	if err := rows.Err(); err != nil {
		serverError(w, err)
		return
	}
	rows.Close() // koneksi database tidak ditahan selama membuka link
	var wait sync.WaitGroup
	slots := make(chan struct{}, 6)
	for _, p := range places {
		wait.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			p.Point = s.places.find(r.Context(), p.Link)
		})
	}
	wait.Wait()
	writeJSON(w, http.StatusOK, map[string]any{"places": places})
}
