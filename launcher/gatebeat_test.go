package main

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// GATE-ALIVE: the tray says when Claude cannot reach this orOS (Γλαρόλυκοι
// inbox glarolykoi-20261219-gate-tray: on 18/12 the link was down 3+ hours
// with orOS open in the tray, and nothing said so).
func TestGateBeatWarnsWhenClaudeCannotReachOrOS(t *testing.T) {
	now := time.Date(2026, 12, 18, 18, 30, 0, 0, time.UTC)
	h := &gateBeatHub{now: func() time.Time { return now }}
	var notes []time.Time
	h.note = func(s time.Time) { notes = append(notes, s) }
	post := func(body string, hdr map[string]string) int {
		r := httptest.NewRequest(http.MethodPost, gateBeatPath, strings.NewReader(body))
		r.Header.Set("X-Oros-Gate", "1")
		for k, v := range hdr {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	ms := func(t time.Time) string { return strconv.FormatInt(t.UnixMilli(), 10) }

	// only orOS's own pages, and the state only
	if c := post(`{"tab":"abcd1234","on":true,"conn":"on","down":0}`, map[string]string{"X-Oros-Gate": ""}); c != http.StatusForbidden {
		t.Fatalf("no header: %d", c)
	}
	if c := post(`{"tab":"abcd1234","on":true,"conn":"on"}`, map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"}); c != http.StatusForbidden {
		t.Fatalf("another site: %d", c)
	}
	if c := post(`{"tab":"../x","on":true,"conn":"on"}`, nil); c != http.StatusBadRequest {
		t.Fatalf("bad tab: %d", c)
	}
	if c := post(`{"tab":"abcd1234","on":true,"conn":"weird"}`, nil); c != http.StatusBadRequest {
		t.Fatalf("bad conn: %d", c)
	}

	// no page with the Gate on: orOS closed or the Gate off, not a warning
	if bad, _ := h.down(); bad {
		t.Fatal("nothing told: no warning")
	}
	// the link on: fine
	if c := post(`{"tab":"abcd1234","on":true,"conn":"on","down":0}`, nil); c != http.StatusNoContent {
		t.Fatalf("beat: %d", c)
	}
	if bad, _ := h.down(); bad {
		t.Fatal("on: no warning")
	}
	// it goes down: a short reconnect is no warning, five minutes are
	since := now
	post(`{"tab":"abcd1234","on":true,"conn":"connecting","down":`+ms(since)+`}`, nil)
	now = now.Add(2 * time.Minute)
	post(`{"tab":"abcd1234","on":true,"conn":"connecting","down":`+ms(since)+`}`, nil)
	if bad, _ := h.down(); bad {
		t.Fatal("a reconnect of two minutes is no warning")
	}
	now = now.Add(4 * time.Minute)
	post(`{"tab":"abcd1234","on":true,"conn":"connecting","down":`+ms(since)+`}`, nil)
	bad, s := h.down()
	if !bad || !s.Equal(since) {
		t.Fatalf("down six minutes: %v %v", bad, s)
	}
	h.check()
	if len(notes) != 0 {
		t.Fatal("the notification waits ten minutes")
	}
	now = now.Add(5 * time.Minute)
	post(`{"tab":"abcd1234","on":true,"conn":"connecting","down":`+ms(since)+`}`, nil)
	h.check()
	h.check()
	if len(notes) != 1 || !notes[0].Equal(since) {
		t.Fatalf("one notification per episode: %v", notes)
	}
	// another window of the profile has the link: fine
	post(`{"tab":"wxyz9876","on":true,"conn":"on","down":0}`, nil)
	if bad, _ := h.down(); bad {
		t.Fatal("one page on: no warning")
	}
	// a window with the Gate on that went quiet (frozen) while «on»: down since its last word
	post(`{"tab":"abcd1234","on":false}`, nil) // the first page goes (bye)
	last := now
	now = now.Add(gateBeatStale + gateWarnAfter)
	bad, s = h.down()
	if !bad || !s.Equal(last) {
		t.Fatalf("a page frozen while on: %v %v", bad, s)
	}
	// the title names the time in the computer's zone
	if !strings.Contains(gateDownTitle(s), s.Local().Format("15:04")) {
		t.Fatal(gateDownTitle(s))
	}
	// a page silent for half an hour is forgotten (orOS closed without a bye)
	now = now.Add(gateBeatForget)
	if bad, _ := h.down(); bad {
		t.Fatal("forgotten after half an hour")
	}
	// «other» alone (another window will take over) is no warning by itself
	post(`{"tab":"other123","on":true,"conn":"other","down":`+ms(now)+`}`, nil)
	now = now.Add(10 * time.Minute)
	post(`{"tab":"other123","on":true,"conn":"other","down":`+ms(now.Add(-10*time.Minute))+`}`, nil)
	if bad, _ := h.down(); bad {
		t.Fatal("other: no warning")
	}
}
