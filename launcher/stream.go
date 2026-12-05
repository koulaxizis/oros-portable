package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Station streams through the launcher (orOS AUDIO-1 K7, Chris
// 2026-12-05: local stream pass-through, installed orOS only, never a
// cloud relay). Most radio stations send no CORS headers, so a browser
// page can play them but never read them: no light show, no beat for the
// wallpaper, no equalizer, no song titles from the stream. Played
// through http://localhost:47800/__oros/stream?u=<address> the stream is
// orOS's own origin and readable.
//
// Rules:
//   - Only orOS's own pages: a cookie set on orOS's pages (HttpOnly,
//     SameSite=Strict, like Mail's) and Sec-Fetch-Site same-origin, so
//     another web site cannot use this computer as a proxy.
//   - Only https addresses without a user name, and never a private
//     address: this computer (127/8, ::1), the home or office network
//     (10/8, 172.16/12, 192.168/16, 100.64/10, fc00::/7), link-local
//     (169.254/16 with the clouds' metadata address, fe80::/10),
//     unspecified or multicast; checked on every connection, redirects
//     included, so a name that resolves there later is refused too
//     (the approved design: "only https, no private addresses").
//   - Only sound comes back: audio/*, application/ogg, or
//     application/octet-stream and video/mp2t (some stations); never a
//     page, script or playlist. Nothing is stored; no cookies go either
//     way; at most streamMax at once.

const (
	streamPath   = "/__oros/stream"
	streamCookie = "oros_stream"
	streamMax    = 6
)

type streamAPI struct {
	token  string
	client *http.Client
	mu     sync.Mutex
	open   int
}

var streamHub = newStreamAPI()

func newStreamAPI() *streamAPI {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return &streamAPI{token: base64.RawURLEncoding.EncodeToString(b), client: streamClient(streamDialGuard)}
}

func (s *streamAPI) setCookie(w http.ResponseWriter) {
	w.Header().Add("Set-Cookie", streamCookie+"="+s.token+"; Path="+streamPath+"; HttpOnly; SameSite=Strict")
}

var errStreamAddr = errors.New("address not allowed")

// streamCGNAT: carrier-grade NAT, private too (net.IP.IsPrivate leaves it out).
var streamCGNAT = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}

// streamBlocked: addresses the pass-through never connects to.
func streamBlocked(ip net.IP) bool {
	return ip == nil || ip.IsLoopback() || ip.IsPrivate() || streamCGNAT.Contains(ip) || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified()
}

// streamDialGuard runs on every connection, after the name is resolved.
func streamDialGuard(network, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	if streamBlocked(net.ParseIP(host)) {
		return errStreamAddr
	}
	return nil
}

func streamClient(guard func(string, string, syscall.RawConn) error) *http.Client {
	d := &net.Dialer{Timeout: 15 * time.Second, Control: guard}
	tr := &http.Transport{
		Proxy:                 nil, // straight to the station: a system proxy would see past the address check
		DialContext:           d.DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
		MaxIdleConns:          4,
		IdleConnTimeout:       30 * time.Second,
		DisableCompression:    true,
	}
	return &http.Client{
		Transport: tr,
		Jar:       nil,
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if !streamURLOK(r.URL) {
				return errStreamAddr
			}
			return nil
		},
	}
}

func streamURLOK(u *url.URL) bool {
	if u == nil || u.Scheme != "https" || u.User != nil || u.Host == "" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return false
	}
	if ip := net.ParseIP(h); ip != nil && streamBlocked(ip) {
		return false
	}
	return true
}

// streamTypeOK: only sound comes back.
func streamTypeOK(ct string) (string, bool) {
	mt, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return "", false
	}
	switch {
	case strings.HasPrefix(mt, "audio/") && !strings.Contains(mt, "mpegurl") && mt != "audio/x-scpls":
		return mt, true
	case mt == "application/ogg", mt == "application/octet-stream", mt == "video/mp2t":
		return mt, true
	}
	return "", false
}

func (s *streamAPI) allowed(r *http.Request) bool {
	ck, err := r.Cookie(streamCookie)
	if err != nil || subtle.ConstantTimeCompare([]byte(ck.Value), []byte(s.token)) != 1 {
		return false
	}
	return r.Header.Get("Sec-Fetch-Site") == "same-origin" &&
		(r.Header.Get("Origin") == "" || allowedOrigin(r.Header.Get("Origin")))
}

func (s *streamAPI) take() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.open >= streamMax {
		return false
	}
	s.open++
	return true
}

func (s *streamAPI) done() {
	s.mu.Lock()
	s.open--
	s.mu.Unlock()
}

func (s *streamAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query().Get("u")
	if q == "" && r.Header.Get("Sec-Fetch-Site") == "same-origin" {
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
	u, err := url.Parse(q)
	if err != nil || len(q) > 2048 || !streamURLOK(u) {
		http.Error(w, "bad address", http.StatusBadRequest)
		return
	}
	if !s.take() {
		http.Error(w, "busy", http.StatusServiceUnavailable)
		return
	}
	defer s.done()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	out, err := http.NewRequestWithContext(ctx, r.Method, u.String(), nil)
	if err != nil {
		http.Error(w, "bad address", http.StatusBadRequest)
		return
	}
	out.Header.Set("User-Agent", "orOS")
	out.Header.Set("Accept", "audio/*, application/ogg;q=0.9, */*;q=0.1")
	for _, h := range []string{"Range", "Icy-MetaData"} {
		if v := r.Header.Get(h); v != "" && len(v) < 100 {
			out.Header.Set(h, v)
		}
	}
	res, err := s.client.Do(out)
	if err != nil {
		http.Error(w, "unreachable", http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	ct, ok := streamTypeOK(res.Header.Get("Content-Type"))
	if res.StatusCode >= 400 || !ok {
		http.Error(w, "not a sound stream", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", ct)
	for _, h := range []string{"Content-Length", "Content-Range", "Accept-Ranges", "Icy-Metaint", "Icy-Name"} {
		if v := res.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
	w.WriteHeader(res.StatusCode)
	if r.Method == http.MethodHead {
		return
	}
	buf := make([]byte, 16*1024)
	fl, _ := w.(http.Flusher)
	for {
		n, err := res.Body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return
			}
			if fl != nil {
				fl.Flush()
			}
		}
		if err != nil {
			return
		}
	}
}
