package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func mapTilesAsk(s *mapTilesAPI, target string, own bool, hdr map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", target, nil)
	if own {
		r.AddCookie(&http.Cookie{Name: mapTilesCookie, Value: s.token})
		r.Header.Set("Sec-Fetch-Site", "same-origin")
	}
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func TestMapTilesPassRangesToOrOSOnly(t *testing.T) {
	var gotPath, gotRange, gotCookie string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotRange, gotCookie = r.URL.Path, r.Header.Get("Range"), r.Header.Get("Cookie")
		switch r.URL.Path {
		case "/20261221.pmtiles":
			w.Header().Set("Content-Type", "application/vnd.pmtiles")
			w.Header().Set("Content-Range", "bytes 0-6/1000")
			w.Header().Set("Set-Cookie", "x=1")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = io.WriteString(w, "PMTiles")
		case "/20261223.pmtiles":
			w.Header().Set("Content-Range", "bytes 0-99/1000")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = io.WriteString(w, strings.Repeat("y", 100))
		case "/20261222.pmtiles":
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, "PMTiles and much more than asked")
		default:
			http.NotFound(w, r)
		}
	}))
	defer up.Close()
	s := newMapTilesAPI()
	s.base = up.URL + "/"

	// a probe tells orOS whether its cookie works
	if w := mapTilesAsk(s, mapTilesPath, true, nil); !strings.Contains(w.Body.String(), `"ok":true`) {
		t.Fatalf("probe: %q", w.Body.String())
	}
	w := mapTilesAsk(s, mapTilesPath+"?d=20261221", true, map[string]string{"Range": "bytes=0-6", "Origin": "http://localhost:47800"})
	if w.Code != http.StatusPartialContent || w.Body.String() != "PMTiles" {
		t.Fatalf("range: %d %q", w.Code, w.Body.String())
	}
	if gotPath != "/20261221.pmtiles" || gotRange != "bytes=0-6" || gotCookie != "" {
		t.Fatalf("upstream got %q %q %q", gotPath, gotRange, gotCookie)
	}
	if w.Header().Get("Content-Type") != "application/octet-stream" || w.Header().Get("Set-Cookie") != "" ||
		w.Header().Get("Content-Range") != "bytes 0-6/1000" {
		t.Fatalf("headers: %v", w.Header())
	}
	// a server that ignores the range: cut at the asked length
	w = mapTilesAsk(s, mapTilesPath+"?d=20261222", true, map[string]string{"Range": "bytes=0-6"})
	if w.Code != http.StatusOK || w.Body.String() != "PMTiles" || w.Header().Get("Content-Type") != "application/octet-stream" {
		t.Fatalf("200: %d %q %v", w.Code, w.Body.String(), w.Header())
	}
	// a 200 starts at byte 0: wrong bytes for a range from elsewhere
	if w = mapTilesAsk(s, mapTilesPath+"?d=20261222", true, map[string]string{"Range": "bytes=100-199"}); w.Code != http.StatusBadGateway {
		t.Fatalf("200 for a range from 100: %d", w.Code)
	}
	// a 206 must start where it was asked
	if w = mapTilesAsk(s, mapTilesPath+"?d=20261223", true, map[string]string{"Range": "bytes=100-199"}); w.Code != http.StatusBadGateway {
		t.Fatalf("206 from the wrong byte: %d", w.Code)
	}
	// a build that is gone
	if w = mapTilesAsk(s, mapTilesPath+"?d=20260101", true, map[string]string{"Range": "bytes=0-6"}); w.Code != http.StatusNotFound {
		t.Fatalf("gone: %d", w.Code)
	}

	// other sites, other addresses, no or huge ranges are refused
	gotPath = ""
	for _, c := range []struct {
		target string
		own    bool
		hdr    map[string]string
		code   int
	}{
		{mapTilesPath + "?d=20261221", false, map[string]string{"Range": "bytes=0-6"}, http.StatusForbidden},
		{mapTilesPath + "?d=20261221", true, map[string]string{"Range": "bytes=0-6", "Origin": "https://evil.example"}, http.StatusForbidden},
		{mapTilesPath + "?d=20261221", true, map[string]string{"Range": "bytes=0-6", "Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{mapTilesPath + "?d=../etc", true, map[string]string{"Range": "bytes=0-6"}, http.StatusBadRequest},
		{mapTilesPath + "?d=https://evil.example/x", true, map[string]string{"Range": "bytes=0-6"}, http.StatusBadRequest},
		{mapTilesPath + "?d=20261221", true, nil, http.StatusBadRequest},
		{mapTilesPath + "?d=20261221", true, map[string]string{"Range": "bytes=0-"}, http.StatusBadRequest},
		{mapTilesPath + "?d=20261221", true, map[string]string{"Range": "bytes=9-1"}, http.StatusBadRequest},
		{mapTilesPath + "?d=20261221", true, map[string]string{"Range": "bytes=0-1,5-9"}, http.StatusBadRequest},
		{mapTilesPath + "?d=20261221", true, map[string]string{"Range": "bytes=0-16777216"}, http.StatusBadRequest},
	} {
		if w := mapTilesAsk(s, c.target, c.own, c.hdr); w.Code != c.code {
			t.Errorf("%s %v: %d, want %d", c.target, c.hdr, w.Code, c.code)
		}
	}
	if gotPath != "" {
		t.Fatalf("a refused request reached the server: %q", gotPath)
	}
	r := httptest.NewRequest("POST", mapTilesPath+"?d=20261221", nil)
	r.AddCookie(&http.Cookie{Name: mapTilesCookie, Value: s.token})
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST: %d", w.Code)
	}
}

func TestMapTilesCookieComesWithOrOSPages(t *testing.T) {
	w := httptest.NewRecorder()
	mapTilesHub.setCookie(w)
	c := w.Header().Get("Set-Cookie")
	for _, want := range []string{mapTilesCookie + "=", "Path=" + mapTilesPath, "HttpOnly", "SameSite=Strict"} {
		if !strings.Contains(c, want) {
			t.Fatalf("cookie %q lacks %q", c, want)
		}
	}
}
