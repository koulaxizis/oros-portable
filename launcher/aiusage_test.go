package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// made up at run time (a literal looks like a real key to secret scanners)
var testAdminKey = strings.Join([]string{"sk", "ant", "admin01", strings.Repeat("Ab3_", 10)}, "-")

const costPath = "/analytics/cost?starting_at=2026-12-01T00:00:00Z&ending_at=2026-12-21T23:00:00Z"

func linksPCPost(t *testing.T, body string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, linksPCPath, strings.NewReader(body))
	r.Host = "127.0.0.1:47800"
	r.Header.Set("X-Oros-Links", "1")
	for k, v := range hdr {
		if v == "" {
			r.Header.Del(k)
		} else {
			r.Header.Set(k, v)
		}
	}
	w := httptest.NewRecorder()
	newHandler(t.TempDir()).ServeHTTP(w, r)
	return w
}

func TestAdminKeyCallsOnlyTheCostReportFromOrOS(t *testing.T) {
	var got []*http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Clone(r.Context()))
		if r.URL.Path == "/v1/organizations/redirect" {
			http.Redirect(w, r, "https://evil.example/", http.StatusFound)
			return
		}
		_, _ = io.WriteString(w, `{"data":[{"cost":{"amount":"1234.5","currency":"USD"}}],"data_refreshed_at":"2026-12-21T20:00:00Z"}`)
	}))
	defer srv.Close()
	oldBase, oldClient := antBase, antClient
	antBase = srv.URL + "/v1/organizations"
	antClient = &http.Client{Timeout: 5 * time.Second, CheckRedirect: oldClient.CheckRedirect}
	defer func() { antBase, antClient = oldBase, oldClient }()

	body := func(p, key string, paths ...string) string {
		reqs := []map[string]string{}
		for _, x := range paths {
			reqs = append(reqs, map[string]string{"m": "GET", "path": x})
		}
		b, _ := json.Marshal(map[string]any{"p": p, "key": key, "reqs": reqs})
		return string(b)
	}
	w := linksPCPost(t, body("antadm", testAdminKey, costPath, "/me"), nil)
	if w.Code != 200 {
		t.Fatalf("status %d %s", w.Code, w.Body)
	}
	var out struct {
		OK  bool         `json:"ok"`
		Res []linksPCRes `json:"res"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || !out.OK || len(out.Res) != 2 || out.Res[0].Status != 200 || !strings.Contains(out.Res[0].Body, "1234.5") {
		t.Fatalf("answer %s", w.Body)
	}
	if strings.Contains(w.Body.String(), testAdminKey) {
		t.Fatal("the key is echoed")
	}
	if len(got) != 2 || got[0].URL.Path != "/v1/organizations/analytics/cost" || got[0].Header.Get("x-api-key") != testAdminKey ||
		got[0].Header.Get("anthropic-beta") != "analytics-usage-cost-2026-08-24" || got[0].Header.Get("anthropic-version") != "2023-06-01" {
		t.Fatalf("calls %+v", got)
	}
	got = nil

	// refused before anything is sent
	for name, c := range map[string]struct {
		body string
		hdr  map[string]string
		code int
	}{
		"other platform":      {body("cfai", testAdminKey, costPath), nil, 400},
		"ordinary API key":    {body("antadm", "sk-ant-api03-"+strings.Repeat("a", 40), costPath), nil, 400},
		"no header":           {body("antadm", testAdminKey, costPath), map[string]string{"X-Oros-Links": ""}, 403},
		"another site":        {body("antadm", testAdminKey, costPath), map[string]string{"Origin": "https://evil.example"}, 403},
		"cross-site fetch":    {body("antadm", testAdminKey, costPath), map[string]string{"Sec-Fetch-Site": "cross-site"}, 403},
		"api keys":            {body("antadm", testAdminKey, "/api_keys"), nil, 400},
		"users":               {body("antadm", testAdminKey, "/users"), nil, 400},
		"invite":              {body("antadm", testAdminKey, "/invites"), nil, 400},
		"extra query":         {body("antadm", testAdminKey, costPath+"&group_by=api_key_id"), nil, 400},
		"twice":               {body("antadm", testAdminKey, costPath+"&ending_at=2026-12-21T23:00:00Z"), nil, 400},
		"no start":            {body("antadm", testAdminKey, "/analytics/cost?ending_at=2026-12-21T23:00:00Z"), nil, 400},
		"bad time":            {body("antadm", testAdminKey, "/analytics/cost?starting_at=x&ending_at=y"), nil, 400},
		"dots":                {body("antadm", testAdminKey, "/me/../api_keys"), nil, 400},
		"encoded":             {body("antadm", testAdminKey, "/me%2F..%2Fapi_keys"), nil, 400},
		"no requests":         {body("antadm", testAdminKey), nil, 400},
		"too many":            {body("antadm", testAdminKey, "/me", "/me", "/me", "/me"), nil, 400},
		"unknown field":       {`{"p":"antadm","key":"` + testAdminKey + `","reqs":[{"m":"GET","path":"/me"}],"host":"evil.example"}`, nil, 400},
		"a write":             {`{"p":"antadm","key":"` + testAdminKey + `","reqs":[{"m":"POST","path":"/me"}]}`, nil, 400},
		"cost report bad lim": {body("antadm", testAdminKey, "/cost_report?starting_at=2026-12-01T00:00:00Z&limit=99"), nil, 400},
	} {
		w := linksPCPost(t, c.body, c.hdr)
		if w.Code != c.code {
			t.Errorf("%s: status %d, want %d", name, w.Code, c.code)
		}
	}
	if len(got) != 0 {
		t.Fatalf("refused calls reached the service: %d", len(got))
	}
	// GET is not a way in
	r := httptest.NewRequest(http.MethodGet, linksPCPath, nil)
	r.Host = "127.0.0.1:47800"
	r.Header.Set("X-Oros-Links", "1")
	rw := httptest.NewRecorder()
	newHandler(t.TempDir()).ServeHTTP(rw, r)
	if rw.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET: %d", rw.Code)
	}
	// a redirect is never followed, a big answer never passed on
	if res := antCall(testAdminKey, "/redirect"); res.Err != "network" || res.Body != "" {
		t.Fatalf("redirect %+v", res)
	}
	big := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(bytes.Repeat([]byte("x"), antOut+10))
	}))
	defer big.Close()
	antBase = big.URL + "/v1/organizations"
	if res := antCall(testAdminKey, "/me"); res.Err != "too-big" {
		t.Fatalf("big %+v", res)
	}
	// a fault says a code, never its text
	antBase = "http://127.0.0.1:1/v1/organizations"
	if res := antCall(testAdminKey, "/me"); res.Err != "network" || res.Body != "" {
		t.Fatalf("fault %+v", res)
	}
}

func TestStatuslineKeepsOnlyTheLimitsForOrOS(t *testing.T) {
	dir := t.TempDir()
	old := aiUsageDir
	aiUsageDir = func() (string, error) { return dir, nil }
	defer func() { aiUsageDir = old }()
	now := time.Date(2026, 12, 21, 22, 0, 0, 0, time.UTC)
	in := `{"session_id":"s1","transcript_path":"/home/x/secret.jsonl","cwd":"/home/x/work","model":{"id":"m"},
	        "rate_limits":{"five_hour":{"used_percentage":42.5,"resets_at":1766361600},"seven_day":{"used_percentage":61,"resets_at":"2026-12-25T00:00:00Z"}}}`
	var out bytes.Buffer
	if statuslineMain(strings.NewReader(in), &out, now) != 0 || out.String() != "orOS · 5h 42% · 7d 61%\n" {
		t.Fatalf("line %q", out.String())
	}
	b, err := os.ReadFile(filepath.Join(dir, claudeUsageFile))
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"secret", "work", "s1", "model"} {
		if strings.Contains(string(b), leak) {
			t.Fatalf("the file keeps %q: %s", leak, b)
		}
	}
	// orOS reads it, only from its own page
	get := func(hdr string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, aiClaudePath, nil)
		r.Host = "localhost:47800"
		if hdr != "" {
			r.Header.Set("X-Oros-AI", hdr)
		}
		w := httptest.NewRecorder()
		newHandler(t.TempDir()).ServeHTTP(w, r)
		return w
	}
	w := get("1")
	var u claudeUsage
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &u) != nil || u.At != now.UnixMilli() || u.RateLimits.Five == nil || *u.RateLimits.Five.Used != 42.5 {
		t.Fatalf("read %d %s", w.Code, w.Body)
	}
	if get("").Code != http.StatusForbidden {
		t.Fatal("no header: must be refused")
	}
	// no limits (an API-key session): a plain line, the file stays
	out.Reset()
	statuslineMain(strings.NewReader(`{"model":{"id":"m"}}`), &out, now.Add(time.Minute))
	if out.String() != "orOS\n" {
		t.Fatalf("plain %q", out.String())
	}
	// odd numbers are dropped; nothing at all → 204
	_ = os.Remove(filepath.Join(dir, claudeUsageFile))
	statuslineMain(strings.NewReader(`{"rate_limits":{"five_hour":{"used_percentage":-3},"seven_day":{"used_percentage":"9"}}}`), io.Discard, now)
	if w := get("1"); w.Code != http.StatusNoContent {
		t.Fatalf("empty: %d", w.Code)
	}
}

func TestClaudeStatusLineIsAddedOnlyWhereThereIsNone(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, ".claude", "settings.json")
	oldP, oldC := claudeSettingsPath, statuslineCommand
	claudeSettingsPath = func() (string, error) { return p, nil }
	statuslineCommand = func() (string, error) { return `"/opt/orOS/orOS" statusline`, nil }
	defer func() { claudeSettingsPath, statuslineCommand = oldP, oldC }()
	call := func(m string) string {
		r := httptest.NewRequest(m, aiClaudeSetup, nil)
		r.Host = "127.0.0.1:47800"
		r.Header.Set("X-Oros-AI", "1")
		w := httptest.NewRecorder()
		newHandler(t.TempDir()).ServeHTTP(w, r)
		var o map[string]string
		_ = json.Unmarshal(w.Body.Bytes(), &o)
		return o["state"]
	}
	if s := call(http.MethodGet); s != "none" {
		t.Fatalf("no file: %s", s)
	}
	if _, err := os.Stat(p); err == nil {
		t.Fatal("a GET wrote the file")
	}
	// the person's own settings are kept, a copy is made
	_ = os.MkdirAll(filepath.Dir(p), 0o700)
	_ = os.WriteFile(p, []byte(`{"model":"opus","permissions":{"allow":["Bash(ls)"]}}`), 0o600)
	if s := call(http.MethodPost); s != "added" {
		t.Fatalf("add: %s", s)
	}
	b, _ := os.ReadFile(p)
	var m map[string]any
	if json.Unmarshal(b, &m) != nil || m["model"] != "opus" || m["permissions"] == nil || m["statusLine"].(map[string]any)["command"] != `"/opt/orOS/orOS" statusline` {
		t.Fatalf("settings %s", b)
	}
	if bk, _ := os.ReadFile(p + ".oros-backup"); !strings.Contains(string(bk), "opus") {
		t.Fatal("no copy of the old file")
	}
	if s := call(http.MethodPost); s != "ours" {
		t.Fatalf("again: %s", s)
	}
	// someone else's status line is never replaced
	_ = os.WriteFile(p, []byte(`{"statusLine":{"type":"command","command":"my-line.sh"}}`), 0o600)
	if s := call(http.MethodPost); s != "other" {
		t.Fatalf("other: %s", s)
	}
	if b, _ := os.ReadFile(p); !strings.Contains(string(b), "my-line.sh") || strings.Contains(string(b), "orOS") {
		t.Fatalf("replaced: %s", b)
	}
	// a file that is not JSON is never rewritten
	_ = os.WriteFile(p, []byte(`{"model": "opus", // a comment`), 0o600)
	if s := call(http.MethodPost); s != "error" {
		t.Fatalf("broken: %s", s)
	}
	if b, _ := os.ReadFile(p); string(b) != `{"model": "opus", // a comment` {
		t.Fatalf("broken file changed: %s", b)
	}
}
