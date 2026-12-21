package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// mirrorRT answers every request from a map, as if it were GitHub Pages.
type mirrorRT map[string]string

func (m mirrorRT) RoundTrip(r *http.Request) (*http.Response, error) {
	body, ok := m[r.URL.String()]
	code := 200
	if !ok {
		code, body = 404, "nope"
	}
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}, Request: r}, nil
}

func sum(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

func testPacks(t *testing.T, files mirrorRT) (*packsServer, func(method, path, body string, auth bool) *httptest.ResponseRecorder) {
	p := newPacksServer()
	p.setDir(t.TempDir())
	p.client = &http.Client{Transport: files}
	do := func(method, path, body string, auth bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://127.0.0.1:47800"+path, strings.NewReader(body))
		if auth {
			r.AddCookie(&http.Cookie{Name: packsCookie, Value: p.token})
			r.Header.Set("Sec-Fetch-Site", "same-origin")
		}
		w := httptest.NewRecorder()
		p.ServeHTTP(w, r)
		return w
	}
	return p, do
}

func waitIdle(t *testing.T, p *packsServer) {
	for i := 0; i < 200; i++ {
		p.mu.Lock()
		b := p.busy
		p.mu.Unlock()
		if !b {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("still busy")
}

func TestPackAddressesAreOnlyOurMirrors(t *testing.T) {
	for u, ok := range map[string]bool{
		"https://koulaxizis.github.io/oros-models-vision/yunet/a.onnx":          true,
		"https://koulaxizis.github.io/oros-models/translate/el-en/X_1/m.bin.gz": true,
		"https://koulaxizis.github.io/oros-models-large/w.onnx.part00":          true,
		"https://koulaxizis.github.io/oros-tools/pandoc/3.14/pandoc.wasm":       true,
		"https://koulaxizis.github.io/oros/app.js":                              false,
		"https://evil.example/oros-models/a":                                    false,
		"http://koulaxizis.github.io/oros-models/a":                             false,
		"https://koulaxizis.github.io/oros-models/../x":                         false,
		"https://koulaxizis.github.io/oros-models//x":                           false,
		"https://koulaxizis.github.io/oros-models/a?x=1":                        false,
	} {
		if packURLOK(u) != ok {
			t.Errorf("%s: want %v", u, ok)
		}
	}
}

func TestPacksDownloadCheckedServeAndDrop(t *testing.T) {
	good := "https://koulaxizis.github.io/oros-models-vision/m/a.onnx"
	bad := "https://koulaxizis.github.io/oros-models-vision/m/b.onnx"
	p, do := testPacks(t, mirrorRT{good: "model-bytes", bad: "tampered"})

	if w := do("POST", "/__oros/packs/get", `{"files":[]}`, false); w.Code != 403 {
		t.Fatalf("no cookie: %d", w.Code)
	}
	body := fmt.Sprintf(`{"files":[{"url":%q,"size":11,"sha":%q}]}`, good, sum("model-bytes"))
	if w := do("POST", "/__oros/packs/get", body, true); w.Code != 200 {
		t.Fatalf("get: %d %s", w.Code, w.Body)
	}
	waitIdle(t, p)
	w := do("GET", "/__oros/packs/f/koulaxizis.github.io/oros-models-vision/m/a.onnx", "", false)
	if w.Code != 200 || w.Body.String() != "model-bytes" {
		t.Fatalf("serve: %d %q", w.Code, w.Body)
	}

	// A file whose SHA-256 is not the one asked for is never kept.
	body = fmt.Sprintf(`{"files":[{"url":%q,"size":8,"sha":%q}]}`, bad, sum("original"))
	do("POST", "/__oros/packs/get", body, true)
	waitIdle(t, p)
	var st struct {
		Have  []string `json:"have"`
		Error string   `json:"error"`
	}
	_ = json.Unmarshal(do("GET", "/__oros/packs/state", "", true).Body.Bytes(), &st)
	if st.Error != "hash" || len(st.Have) != 1 || st.Have[0] != good {
		t.Fatalf("state after a bad file: %+v", st)
	}
	if _, err := os.Stat(p.path(bad) + ".part-tmp"); err == nil {
		t.Fatal("temporary file left")
	}

	// Only our mirrors, and nothing outside the packs folder.
	if w := do("POST", "/__oros/packs/get", `{"files":[{"url":"https://evil.example/x","size":1}]}`, true); w.Code != 400 {
		t.Fatalf("other address: %d", w.Code)
	}
	if w := do("GET", "/__oros/packs/f/koulaxizis.github.io/oros-models-vision/../../etc/passwd", "", false); w.Code != 404 {
		t.Fatalf("traversal: %d", w.Code)
	}

	do("POST", "/__oros/packs/drop", fmt.Sprintf(`{"urls":[%q]}`, good), true)
	if _, err := os.Stat(filepath.Join(p.dir, "koulaxizis.github.io", "oros-models-vision", "m", "a.onnx")); err == nil {
		t.Fatal("drop kept the file")
	}
}

func TestPacksRouteNeedsTheLauncherHost(t *testing.T) {
	h := newHandler(t.TempDir())
	r := httptest.NewRequest("GET", "http://evil.example/__oros/packs/state", nil)
	r.Host = "evil.example"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("other host: %d", w.Code)
	}
}
