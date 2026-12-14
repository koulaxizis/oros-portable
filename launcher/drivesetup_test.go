//go:build linux

package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// PAIR-D: orOS hands its sign-in to orOS Drive through the "This
// computer" API: only the orOS page, only the stick's first user; to the
// running app with its cookie, else to `orosdrive pair` on stdin and
// Drive starts; the bundle never shows up in an answer.
func TestDriveSetUpFromOrOS(t *testing.T) {
	w := newFSWorld(t)
	cfg := filepath.Join(t.TempDir(), "drive")
	must(t, os.MkdirAll(cfg, 0o700))
	t.Setenv("OROS_DRIVE_CONFIG", cfg)
	bundle := `{"v":1,"p":"dropbox","r":"refresh-token-123","pw":"the passphrase"}`
	body := `{"bundle":` + bundle + `,"standard":true}`

	if rec := w.req("POST", fsPrefix+"drive-setup", strings.NewReader(body)); rec.Code != 404 || !strings.Contains(rec.Body.String(), "nodrive") {
		t.Fatalf("no Drive: %d %s", rec.Code, rec.Body.String())
	}
	w.c.driveCLI = func() string { return "/opt/oros/drive/linux/orosdrive" }
	// Another page (no X-Oros-FS, or another site) is refused.
	if rec := w.req("POST", fsPrefix+"drive-setup", strings.NewReader(body), func(r *http.Request) { r.Header.Del(fsHeader) }); rec.Code != 403 {
		t.Fatalf("no header: %d", rec.Code)
	}
	if rec := w.req("POST", fsPrefix+"drive-setup", strings.NewReader(body), func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }); rec.Code != 403 {
		t.Fatalf("cross-site: %d", rec.Code)
	}

	// Drive not running: the command line gets the bundle on stdin.
	var gotIn []byte
	var gotStd, started bool
	oldRun, oldStart := drivePairRun, driveStartBg
	t.Cleanup(func() { drivePairRun, driveStartBg = oldRun, oldStart })
	drivePairRun = func(cli string, stdin []byte, standard bool) ([]byte, error) {
		gotIn, gotStd = stdin, standard
		return []byte(`{"signedIn":true,"account":"chris@example.com"}` + "\n"), nil
	}
	driveStartBg = func(cli string) error { started = true; return nil }
	rec := w.req("POST", fsPrefix+"drive-setup", strings.NewReader(body))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"signedIn":true`) || !gotStd || !started {
		t.Fatalf("%d %s std=%v started=%v", rec.Code, rec.Body.String(), gotStd, started)
	}
	var in struct {
		Bundle json.RawMessage `json:"bundle"`
	}
	if json.Unmarshal(gotIn, &in) != nil || string(in.Bundle) != bundle {
		t.Fatalf("stdin %s", gotIn)
	}
	// A refusal comes back as Drive's word, never with the bundle.
	drivePairRun = func(string, []byte, bool) ([]byte, error) { return nil, fmt.Errorf("pair-other") }
	rec = w.req("POST", fsPrefix+"drive-setup", strings.NewReader(body))
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "pair-other") || strings.Contains(rec.Body.String(), "refresh-token") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if rec := w.req("POST", fsPrefix+"drive-setup", strings.NewReader(`{"bundle":"x"}`)); rec.Code != 400 {
		t.Fatalf("bad body %d", rec.Code)
	}

	// Drive running: POST /api/pair with its cookie and X-OD.
	var pairBody string
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if ck, err := r.Cookie("orosdrive"); err != nil || ck.Value != "tok" || (r.Method == "POST" && r.Header.Get("X-OD") != "1") {
			rw.WriteHeader(403)
			return
		}
		switch r.URL.Path {
		case "/api/summary":
			fmt.Fprint(rw, `{"v":1,"signedIn":false}`)
		case "/api/pair":
			b := make([]byte, 4096)
			n, _ := r.Body.Read(b)
			pairBody = string(b[:n])
			fmt.Fprint(rw, `{"signedIn":true,"standard":{"added":["/home/oros/Documents"]}}`)
		}
	}))
	var port int
	for port = 47811; port <= 47820; port++ {
		l, err := netListen(port)
		if err == nil {
			srv.Listener = l
			break
		}
	}
	if port > 47820 {
		t.Skip("no free port in Drive's range")
	}
	srv.Start()
	defer srv.Close()
	must(t, os.WriteFile(filepath.Join(cfg, "instance.json"), []byte(`{"port":`+strconv.Itoa(port)+`,"token":"tok"}`), 0o600))
	drivePairRun = func(string, []byte, bool) ([]byte, error) {
		t.Fatal("ran the command line while Drive runs")
		return nil, nil
	}
	rec = w.req("POST", fsPrefix+"drive-setup", strings.NewReader(body))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "added") || !strings.Contains(pairBody, "refresh-token-123") || !strings.Contains(pairBody, `"standard":true`) {
		t.Fatalf("%d %s / %s", rec.Code, rec.Body.String(), pairBody)
	}
	if rec := w.req("GET", fsPrefix+"drive-app", nil); !strings.Contains(rec.Body.String(), `"installed":true`) || !strings.Contains(rec.Body.String(), `"running":true`) {
		t.Fatalf("drive-app %s", rec.Body.String())
	}

	// Another user of the stick may not.
	w.c.homes = func() string { return filepath.Join(w.home, "oros", "data", "homes", "u2") }
	if rec := w.req("POST", fsPrefix+"drive-setup", strings.NewReader(body)); rec.Code != 403 || !strings.Contains(rec.Body.String(), "owner") {
		t.Fatalf("second user: %d %s", rec.Code, rec.Body.String())
	}
}

func netListen(port int) (net.Listener, error) {
	return net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
}
