package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakeNotifier struct {
	ok    bool
	err   error
	shown []string
	click func()
}

func (f *fakeNotifier) ready() bool { return f.ok }
func (f *fakeNotifier) show(title, body string, click func()) error {
	if f.err != nil {
		return f.err
	}
	f.shown = append(f.shown, title+"|"+body)
	f.click = click
	return nil
}

func notifyDo(a *notifyAPI, method, body string, hdr map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://localhost:47800"+notifyPath, strings.NewReader(body))
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	return w
}

var notifyOK = map[string]string{"X-Oros-Notify": "1", "Origin": "http://localhost:47800", "Sec-Fetch-Site": "same-origin"}

func TestNotifyGet(t *testing.T) {
	f := &fakeNotifier{ok: true}
	a := &notifyAPI{n: f}
	if w := notifyDo(a, "GET", "", nil); w.Body.String() != `{"ok":true}` {
		t.Fatalf("GET = %q", w.Body.String())
	}
	f.ok = false
	if w := notifyDo(a, "GET", "", nil); w.Body.String() != `{"ok":false}` {
		t.Fatalf("GET = %q", w.Body.String())
	}
	if w := notifyDo(&notifyAPI{n: nil}, "GET", "", nil); sysNotifier == nil && w.Body.String() != `{"ok":false}` {
		t.Fatalf("GET without notifier = %q", w.Body.String())
	}
}

func TestNotifyRefusesOtherPages(t *testing.T) {
	f := &fakeNotifier{ok: true}
	a := &notifyAPI{n: f}
	body := `{"title":"Calendar","body":"Dentist at 10:00","app":"calendar","tag":"c1"}`
	for _, h := range []map[string]string{
		nil, // no header
		{"X-Oros-Notify": "1", "Origin": "https://evil.example"},
		{"X-Oros-Notify": "1", "Sec-Fetch-Site": "cross-site"},
		{"X-Oros-Notify": "0", "Origin": "http://localhost:47800"},
	} {
		if w := notifyDo(a, "POST", body, h); w.Code != http.StatusForbidden {
			t.Fatalf("%v: code %d, want 403", h, w.Code)
		}
	}
	if w := notifyDo(a, "PUT", body, notifyOK); w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("PUT: %d", w.Code)
	}
	if len(f.shown) != 0 {
		t.Fatalf("shown %v", f.shown)
	}
}

func TestNotifyShowsAndOpensTheApp(t *testing.T) {
	f := &fakeNotifier{ok: true}
	a := &notifyAPI{n: f}
	if w := notifyDo(a, "POST", `{"title":"Calendar","body":"Dentist <10:00>","app":"calendar","tag":"c1"}`, notifyOK); w.Code != http.StatusNoContent {
		t.Fatalf("code %d %s", w.Code, w.Body.String())
	}
	if len(f.shown) != 1 || f.shown[0] != "Calendar|Dentist <10:00>" {
		t.Fatalf("shown %v", f.shown)
	}
	var got []string
	openMain = func(app string) { got = append(got, app) }
	defer func() { openMain = nil }()
	f.click()
	if len(got) != 1 || got[0] != "calendar" {
		t.Fatalf("opened %v", got)
	}
	// No tray (openMain nil): a click does nothing, and nothing breaks.
	openMain = nil
	f.click()
}

func TestNotifyBadInput(t *testing.T) {
	f := &fakeNotifier{ok: true}
	a := &notifyAPI{n: f}
	for _, b := range []string{
		`{"title":"","body":"x"}`,
		`{"title":"x","app":"../etc"}`,
		`{"title":"x","app":"Calendar"}`,
		`{"title":"x","tag":"` + strings.Repeat("t", notifyTagMax+1) + `"}`,
		`not json`,
	} {
		if w := notifyDo(a, "POST", b, notifyOK); w.Code != http.StatusBadRequest {
			t.Fatalf("%s: code %d", b, w.Code)
		}
	}
	if len(f.shown) != 0 {
		t.Fatalf("shown %v", f.shown)
	}
}

func TestNotifyUnavailable(t *testing.T) {
	f := &fakeNotifier{ok: false}
	a := &notifyAPI{n: f}
	if w := notifyDo(a, "POST", `{"title":"x","tag":"a"}`, notifyOK); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("not ready: %d", w.Code)
	}
	f.ok, f.err = true, notifyErr("boom")
	if w := notifyDo(a, "POST", `{"title":"x","tag":"a"}`, notifyOK); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("failed show: %d", w.Code)
	}
	// A failed show does not count as shown: the next try goes through.
	f.err = nil
	if w := notifyDo(a, "POST", `{"title":"x","tag":"a"}`, notifyOK); w.Code != http.StatusNoContent || len(f.shown) != 1 {
		t.Fatalf("retry: %d %v", w.Code, f.shown)
	}
}

func TestNotifyDedupAndLimit(t *testing.T) {
	f := &fakeNotifier{ok: true}
	now := time.Unix(1_800_000_000, 0)
	a := &notifyAPI{n: f, now: func() time.Time { return now }}
	post := func(tag string) {
		if w := notifyDo(a, "POST", `{"title":"x","tag":"`+tag+`"}`, notifyOK); w.Code != http.StatusNoContent {
			t.Fatalf("code %d", w.Code)
		}
	}
	post("same")
	post("same") // a second window of the same profile
	if len(f.shown) != 1 {
		t.Fatalf("dedup: shown %d", len(f.shown))
	}
	now = now.Add(notifyDedupFor)
	post("same")
	if len(f.shown) != 2 {
		t.Fatalf("after two minutes: shown %d", len(f.shown))
	}
	for i := 0; i < notifyPerMin+5; i++ {
		post("t" + string(rune('a'+i)))
	}
	// One from before the two minutes, then 20 in this minute.
	if len(f.shown) != notifyPerMin+1 {
		t.Fatalf("limit: shown %d, want %d", len(f.shown), notifyPerMin+1)
	}
	now = now.Add(time.Minute)
	post("later")
	if len(f.shown) != notifyPerMin+2 {
		t.Fatalf("after a minute: shown %d", len(f.shown))
	}
}

func TestNotifyClipText(t *testing.T) {
	if got := clipText("  a\tb\x00c\nd  ", 50); got != "a b c\nd" {
		t.Fatalf("clip = %q", got)
	}
	if got := clipText(strings.Repeat("α", 70), notifyTitleMax); len([]rune(got)) != notifyTitleMax || !strings.HasSuffix(got, "…") {
		t.Fatalf("cut = %q (%d)", got, len([]rune(got)))
	}
}

func TestNotifyRouteServed(t *testing.T) {
	h := newHandler(t.TempDir())
	r := httptest.NewRequest("GET", "http://localhost:47800"+notifyPath, nil)
	r.Host = "localhost:47800"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || !strings.HasPrefix(w.Body.String(), `{"ok":`) {
		t.Fatalf("route: %d %q", w.Code, w.Body.String())
	}
}
