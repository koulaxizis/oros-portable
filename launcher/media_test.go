package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func mediaReq(method, target, body string, own bool) *http.Request {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	if own {
		r.Header.Set("X-Oros-Media", "1")
		r.Header.Set("Sec-Fetch-Site", "same-origin")
	}
	return r
}

func mediaPost(t *testing.T, a *mediaAPI, body string) int {
	t.Helper()
	w := httptest.NewRecorder()
	a.ServeHTTP(w, mediaReq("POST", mediaPath, body, true))
	return w.Code
}

func TestMediaOnlyFromOrOSPages(t *testing.T) {
	a := newMediaAPI()
	w := httptest.NewRecorder()
	a.ServeHTTP(w, mediaReq("GET", mediaPath, "", false))
	if w.Body.String() != `{"ok":true}` {
		t.Fatalf("GET: %s", w.Body)
	}
	body := `{"id":"abcdefgh12","app":"music","title":"Song","playing":true}`
	for _, r := range []*http.Request{
		mediaReq("POST", mediaPath, body, false),
		func() *http.Request {
			r := mediaReq("POST", mediaPath, body, true)
			r.Header.Set("Sec-Fetch-Site", "cross-site")
			return r
		}(),
		func() *http.Request {
			r := mediaReq("POST", mediaPath, body, true)
			r.Header.Set("Origin", "https://evil.example")
			return r
		}(),
		mediaReq("GET", mediaPath+"?id=abcdefgh12&after=0", "", false),
	} {
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden {
			t.Fatalf("%s %s: %d, want 403", r.Method, r.URL, w.Code)
		}
	}
	if _, ok := a.current(); ok {
		t.Fatal("a refused post was kept")
	}
	for _, bad := range []string{`{"id":"x","app":"music","title":"S"}`, `{"id":"abcdefgh12","app":"notes","title":"S"}`, `nope`} {
		if c := mediaPost(t, a, bad); c != http.StatusBadRequest {
			t.Fatalf("%s: %d", bad, c)
		}
	}
}

func TestMediaFollowsThePlayingWindowAndClears(t *testing.T) {
	a := newMediaAPI()
	now := time.Unix(1_800_000_000, 0)
	a.now = func() time.Time { return now }
	sets := 0
	a.onSet = func() { sets++ }
	mediaPost(t, a, `{"id":"window0001","app":"music","title":"Song\nOne","sub":"Artist","playing":true,"next":true}`)
	s, ok := a.current()
	if !ok || s.Title != "Song One" || !s.Next || s.Prev || sets != 1 {
		t.Fatalf("%+v %v %d", s, ok, sets)
	}
	// A paused window elsewhere does not take the menu; a playing one does
	mediaPost(t, a, `{"id":"window0002","app":"radio","title":"Station","playing":false}`)
	if s, _ := a.current(); s.ID != "window0001" {
		t.Fatalf("paused window took over: %+v", s)
	}
	mediaPost(t, a, `{"id":"window0002","app":"radio","title":"Station","playing":true}`)
	if s, _ := a.current(); s.ID != "window0002" || s.App != "radio" {
		t.Fatalf("%+v", s)
	}
	// The other window clearing changes nothing; the owner clearing empties it
	mediaPost(t, a, `{"id":"window0001","title":""}`)
	if _, ok := a.current(); !ok {
		t.Fatal("another window cleared the menu")
	}
	mediaPost(t, a, `{"id":"window0002","title":""}`)
	if _, ok := a.current(); ok {
		t.Fatal("not cleared")
	}
	// A window that goes quiet leaves the menu
	mediaPost(t, a, `{"id":"window0001","app":"podcasts","title":"Ep","playing":true}`)
	now = now.Add(mediaStale + time.Second)
	if _, ok := a.current(); ok {
		t.Fatal("stale state kept")
	}
	if a.send("toggle") {
		t.Fatal("a command for nothing")
	}
}

func TestMediaCommandsReachTheOwnerOnly(t *testing.T) {
	a := newMediaAPI()
	a.wait = 2 * time.Second
	mediaPost(t, a, `{"id":"window0001","app":"music","title":"Song","playing":true}`)
	ask := func(id string, after int) mediaNext {
		w := httptest.NewRecorder()
		a.ServeHTTP(w, mediaReq("GET", mediaPath+"?id="+id+"&after="+itoa(after), "", true))
		var n mediaNext
		if err := json.Unmarshal(w.Body.Bytes(), &n); err != nil {
			t.Fatalf("%s: %v", w.Body, err)
		}
		return n
	}
	if n := ask("window0001", -1); n.Seq != 0 || n.Cmd != "" {
		t.Fatalf("first ask: %+v", n)
	}
	got := make(chan mediaNext, 1)
	go func() { got <- ask("window0001", 0) }()
	other := make(chan mediaNext, 1)
	go func() { other <- ask("window0002", 0) }()
	time.Sleep(100 * time.Millisecond)
	if a.send("eject") {
		t.Fatal("unknown command sent")
	}
	if !a.send("next") {
		t.Fatal("not sent")
	}
	select {
	case n := <-got:
		if n.Seq != 1 || n.Cmd != "next" {
			t.Fatalf("%+v", n)
		}
	case <-time.After(time.Second):
		t.Fatal("the owner did not get the command")
	}
	if n := <-other; n.Cmd != "" {
		t.Fatalf("another window got %+v", n)
	}
	// A command already sent is not given twice
	a.wait = 50 * time.Millisecond
	if n := ask("window0001", 1); n.Cmd != "" || n.Seq != 1 {
		t.Fatalf("%+v", n)
	}
}

func TestMediaMenuLines(t *testing.T) {
	if got := mediaTitle(mediaState{Title: "Song", Sub: "Artist", Playing: true}); !strings.HasSuffix(got, "Song · Artist") {
		t.Fatal(got)
	}
	if mediaOpenTitle("radio") == mediaOpenTitle("music") || mediaOpenTitle("podcasts") == mediaOpenTitle("music") {
		t.Fatal("open lines")
	}
}
