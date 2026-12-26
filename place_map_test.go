package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type fakeWeb func(*http.Request) *http.Response

func (f fakeWeb) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }

func reply(status int, location, body string) *http.Response {
	return &http.Response{StatusCode: status, Status: http.StatusText(status), Header: http.Header{"Location": {location}}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestTitikDariLink(t *testing.T) {
	for link, want := range map[string]*point{
		"https://www.google.com/maps/place/Saujana/@-7.7169763,110.4138959,17z/data=!8m2!3d-7.7169763!4d110.4164708!16s": {-7.7169763, 110.4164708},
		"https://www.google.com/maps/@-7.75,110.38,17z":                                                                  {-7.75, 110.38},
		"https://maps.google.com/?q=-7.75,110.38":                                                                        {-7.75, 110.38},
		"https://www.google.com/maps/search/?api=1&query=-7.75%2C110.38":                                                 {-7.75, 110.38},
		"https://www.google.com/maps/search/-7.75,+110.38?entry=tts":                                                     {-7.75, 110.38},
		"https://www.google.com/maps/@-97.75,110.38,17z":                                                                 nil,
		"https://maps.app.goo.gl/abc":                                                                                    nil,
	} {
		got := pointInLink(link)
		if (got == nil) != (want == nil) || got != nil && *got != *want {
			t.Errorf("%s: %v, seharusnya %v", link, got, want)
		}
	}
}

func TestLinkPendek(t *testing.T) {
	calls := 0
	l := locator{http: fakeWeb(func(r *http.Request) *http.Response {
		calls++
		switch r.URL.Path {
		case "/alamat":
			return reply(302, "https://www.google.com/maps/place/A/data=!3d-7.5!4d110.5", "")
		case "/halaman":
			return reply(302, "https://www.google.com/maps/place/B", "")
		case "/maps/place/B":
			return reply(200, "", `content="https://maps.google.com/maps/api/staticmap?center=-1.0%2C100.0&amp;markers=-7.6%2C110.6"`)
		case "/luar":
			return reply(302, "http://169.254.169.254/rahasia", "")
		}
		if r.URL.Host == "169.254.169.254" {
			t.Error("alamat di luar Google ikut dibuka")
		}
		return reply(200, "", "kosong")
	})}
	ctx := context.Background()
	for path, want := range map[string]*point{"alamat": {-7.5, 110.5}, "halaman": {-7.6, 110.6}, "luar": nil, "kosong": nil} {
		got := l.find(ctx, "https://maps.app.goo.gl/"+path)
		if (got == nil) != (want == nil) || got != nil && *got != *want {
			t.Errorf("%s: %v", path, got)
		}
	}
	before := calls
	l.find(ctx, "https://maps.app.goo.gl/alamat")
	l.find(ctx, "https://maps.app.goo.gl/kosong")
	l.find(ctx, "http://localhost:3100/api/me")
	l.find(ctx, "https://www.google.com.jahat.id/maps")
	if calls != before {
		t.Error("link yang sudah diingat atau bukan Google ikut dibuka")
	}
}
