package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"syscall"
	"testing"
)

// streamTestAPI: every name reaches the test station (on 127.0.0.1,
// which the real guard refuses).
func streamTestAPI(addr string) *streamAPI {
	s := newStreamAPI()
	s.client = streamClient(func(string, string, syscall.RawConn) error { return nil })
	s.client.Transport.(*http.Transport).DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}
	return s
}

func streamAsk(s *streamAPI, target string, own bool, hdr map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", target, nil)
	if own {
		r.AddCookie(&http.Cookie{Name: streamCookie, Value: s.token})
		r.Header.Set("Sec-Fetch-Site", "same-origin")
	}
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func TestStreamPassesSoundToOrOSOnly(t *testing.T) {
	var gotIcy, gotCookie string
	st := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotIcy = r.Header.Get("Icy-MetaData")
		gotCookie = r.Header.Get("Cookie")
		switch r.URL.Path {
		case "/live":
			w.Header().Set("Content-Type", "audio/mpeg")
			w.Header().Set("Icy-Metaint", "16000")
			w.Header().Set("Set-Cookie", "track=1")
			_, _ = io.WriteString(w, "ID3sound")
		case "/page":
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, "<script>alert(1)</script>")
		case "/list":
			w.Header().Set("Content-Type", "audio/x-mpegurl")
			_, _ = io.WriteString(w, "#EXTM3U")
		case "/hop":
			http.Redirect(w, r, "/live", http.StatusFound)
		}
	}))
	defer st.Close()
	s := streamTestAPI(strings.TrimPrefix(st.URL, "http://"))
	base := "http://station.example:8000"
	q := streamPath + "?u=" + url.QueryEscape(base+"/live")
	w := streamAsk(s, q, true, map[string]string{"Icy-MetaData": "1", "Cookie": streamCookie + "=" + s.token + "; other=x"})
	if w.Code != 200 || w.Body.String() != "ID3sound" || w.Header().Get("Content-Type") != "audio/mpeg" {
		t.Fatalf("%d %q %v", w.Code, w.Body, w.Header())
	}
	if w.Header().Get("Icy-Metaint") != "16000" || w.Header().Get("Set-Cookie") != "" || gotIcy != "1" || gotCookie != "" {
		t.Fatalf("headers: %v icy=%q cookie=%q", w.Header(), gotIcy, gotCookie)
	}
	if w := streamAsk(s, streamPath+"?u="+url.QueryEscape(base+"/hop"), true, nil); w.Body.String() != "ID3sound" {
		t.Fatalf("redirect: %d %q", w.Code, w.Body)
	}
	for _, p := range []string{"/page", "/list"} {
		if w := streamAsk(s, streamPath+"?u="+url.QueryEscape(base+p), true, nil); w.Code != http.StatusBadGateway || strings.Contains(w.Body.String(), "EXTM3U") || strings.Contains(w.Body.String(), "script") {
			t.Fatalf("%s came back: %d %q", p, w.Code, w.Body)
		}
	}
	// Another site (no cookie, cross-site) gets nothing
	if w := streamAsk(s, q, false, nil); w.Code != http.StatusForbidden {
		t.Fatalf("no cookie: %d", w.Code)
	}
	if w := streamAsk(s, q, true, map[string]string{"Sec-Fetch-Site": "cross-site"}); w.Code != http.StatusForbidden {
		t.Fatalf("cross-site: %d", w.Code)
	}
	if w := streamAsk(s, streamPath, true, nil); w.Body.String() != `{"ok":true}` {
		t.Fatalf("probe: %q", w.Body)
	}
}

func TestStreamNeverReachesThisComputer(t *testing.T) {
	for _, u := range []string{"http://127.0.0.1:47800/__oros/fs/", "http://localhost/x", "http://a.localhost/x", "http://[::1]/x",
		"http://169.254.169.254/latest/meta-data", "http://0.0.0.0/x", "file:///etc/passwd", "ftp://x/y", "http://user:pw@radio.example/x", "http:///x"} {
		p, _ := url.Parse(u)
		if streamURLOK(p) {
			t.Errorf("%s allowed", u)
		}
	}
	for _, u := range []string{"https://stream.example.org:8000/live", "http://192.168.1.20:8000/radio"} {
		p, _ := url.Parse(u)
		if !streamURLOK(p) {
			t.Errorf("%s refused", u)
		}
	}
	// The real guard refuses a name that resolves to this computer, at connect time
	for _, a := range []string{"127.0.0.1:80", "[::1]:80", "169.254.169.254:80", "[fe80::1]:80"} {
		if streamDialGuard("tcp", a, nil) == nil {
			t.Errorf("%s dialled", a)
		}
	}
	if streamDialGuard("tcp", "93.184.216.34:443", nil) != nil {
		t.Error("public address refused")
	}
	st := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
	}))
	defer st.Close()
	s := newStreamAPI() // the real guard
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(st.URL, "http://"))
	if w := streamAsk(s, streamPath+"?u="+url.QueryEscape("http://loopback.test.:"+port+"/"), true, nil); w.Code == 200 {
		t.Fatal("reached this computer")
	}
}

func TestStreamTypes(t *testing.T) {
	for ct, ok := range map[string]bool{"audio/mpeg": true, "audio/aacp": true, "application/ogg": true, "audio/ogg; codecs=opus": true,
		"application/octet-stream": true, "video/mp2t": true, "audio/x-mpegurl": false, "application/vnd.apple.mpegurl": false,
		"audio/x-scpls": false, "text/html": false, "": false, "application/javascript": false} {
		if _, got := streamTypeOK(ct); got != ok {
			t.Errorf("%q: %v", ct, got)
		}
	}
}
