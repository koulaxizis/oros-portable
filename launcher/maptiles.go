package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"sync"
	"time"
)

// Offline map packs through the launcher (orOS Maps, MAPS-CORS, 2026-12-22).
// orOS Maps cuts an offline pack out of the newest Protomaps daily build
// (build.protomaps.com/<YYYYMMDD>.pmtiles) with HTTP range requests. That
// host answers ranges without Access-Control-Allow-Origin (and refuses the
// preflight), so a page cannot read them. Through
// http://localhost:47800/__oros/maptiles?d=<YYYYMMDD> the bytes are orOS's
// own origin.
//
// Rules:
//   - Only orOS's own pages: a cookie set on orOS's pages (HttpOnly,
//     SameSite=Strict) and Sec-Fetch-Site same-origin, like the station
//     pass-through (stream.go), so another web site cannot use it.
//   - One fixed host and file name pattern: the address is built here from
//     an 8-digit date, never taken from the page.
//   - GET or HEAD with one closed byte range of at most mapTilesMaxRange; the
//     answer is application/octet-stream, nothing is stored, no cookies
//     either way, at most mapTilesMax at once.
const (
	mapTilesPath     = "/__oros/maptiles"
	mapTilesCookie   = "oros_maptiles"
	mapTilesMax      = 6
	mapTilesMaxRange = 16 << 20
	mapTilesBase     = "https://build.protomaps.com/"
)

var (
	mapTilesDate  = regexp.MustCompile(`^20\d{6}$`)
	mapTilesRange = regexp.MustCompile(`^bytes=(\d{1,15})-(\d{1,15})$`)
)

type mapTilesAPI struct {
	token  string
	base   string
	client *http.Client
	mu     sync.Mutex
	open   int
}

var mapTilesHub = newMapTilesAPI()

func newMapTilesAPI() *mapTilesAPI {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.ResponseHeaderTimeout = 30 * time.Second
	tr.DisableCompression = true
	return &mapTilesAPI{
		token: base64.RawURLEncoding.EncodeToString(b),
		base:  mapTilesBase,
		client: &http.Client{
			Transport: tr,
			Jar:       nil,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return errors.New("no redirects")
			},
		},
	}
}

func (s *mapTilesAPI) setCookie(w http.ResponseWriter) {
	w.Header().Add("Set-Cookie", mapTilesCookie+"="+s.token+"; Path="+mapTilesPath+"; HttpOnly; SameSite=Strict")
}

func (s *mapTilesAPI) allowed(r *http.Request) bool {
	ck, err := r.Cookie(mapTilesCookie)
	if err != nil || subtle.ConstantTimeCompare([]byte(ck.Value), []byte(s.token)) != 1 {
		return false
	}
	return r.Header.Get("Sec-Fetch-Site") == "same-origin" &&
		(r.Header.Get("Origin") == "" || allowedOrigin(r.Header.Get("Origin")))
}

// mapTilesRangeOK: one closed range, start <= end, at most mapTilesMaxRange.
// It returns the range's first byte and length, length 0 when it is not
// allowed.
func mapTilesRangeOK(v string) (int64, int64) {
	m := mapTilesRange.FindStringSubmatch(v)
	if m == nil {
		return 0, 0
	}
	a, err1 := strconv.ParseInt(m[1], 10, 64)
	b, err2 := strconv.ParseInt(m[2], 10, 64)
	if err1 != nil || err2 != nil || a > b || b-a >= mapTilesMaxRange {
		return 0, 0
	}
	return a, b - a + 1
}

var mapTilesContentRange = regexp.MustCompile(`^bytes (\d{1,15})-\d{1,15}/`)

func mapTilesStartsAt(cr string, start int64) bool {
	m := mapTilesContentRange.FindStringSubmatch(cr)
	if m == nil {
		return false
	}
	a, err := strconv.ParseInt(m[1], 10, 64)
	return err == nil && a == start
}

func (s *mapTilesAPI) take() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.open >= mapTilesMax {
		return false
	}
	s.open++
	return true
}

func (s *mapTilesAPI) done() {
	s.mu.Lock()
	s.open--
	s.mu.Unlock()
}

func (s *mapTilesAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	d := r.URL.Query().Get("d")
	if d == "" && r.Header.Get("Sec-Fetch-Site") == "same-origin" {
		w.Header().Set("Content-Type", "application/json")
		if s.allowed(r) {
			_, _ = io.WriteString(w, `{"ok":true}`)
		} else {
			_, _ = io.WriteString(w, `{"ok":false}`)
		}
		return
	}
	if !s.allowed(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	rg := r.Header.Get("Range")
	start, n := mapTilesRangeOK(rg)
	if !mapTilesDate.MatchString(d) || n == 0 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if !s.take() {
		http.Error(w, "busy", http.StatusServiceUnavailable)
		return
	}
	defer s.done()
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	out, err := http.NewRequestWithContext(ctx, r.Method, s.base+d+".pmtiles", nil)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	out.Header.Set("User-Agent", "orOS")
	out.Header.Set("Range", rg)
	res, err := s.client.Do(out)
	if err != nil {
		http.Error(w, "unreachable", http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		http.Error(w, "gone", http.StatusNotFound) // that day's build is gone
		return
	case res.StatusCode != http.StatusPartialContent && res.StatusCode != http.StatusOK,
		// a 200 (range ignored) starts at byte 0: right only for a range from 0
		res.StatusCode == http.StatusOK && start != 0,
		// a 206 must start where it was asked
		res.StatusCode == http.StatusPartialContent && !mapTilesStartsAt(res.Header.Get("Content-Range"), start):
		http.Error(w, "upstream", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	hs := []string{"Content-Range", "ETag", "Last-Modified"}
	if res.StatusCode == http.StatusPartialContent {
		hs = append(hs, "Content-Length")
	}
	for _, h := range hs {
		if v := res.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
	w.WriteHeader(res.StatusCode)
	if r.Method == http.MethodHead {
		return
	}
	// A 200 (a server that ignored the range, asked from byte 0) is cut
	// at the asked length.
	_, _ = io.Copy(w, io.LimitReader(res.Body, n))
}
