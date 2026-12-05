package main

import (
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// What plays in orOS, in the tray menu (orOS AUDIO-1 K7, Chris
// 2026-12-05: playback in the tray icon's menu). orOS's «Now playing»
// chip (nowplaying.js) tells the launcher what plays and takes the
// tray's Play/Pause, Previous, Next and Stop back:
//
//   - GET  /__oros/media            {"ok": true}: this launcher has the menu.
//   - POST /__oros/media            {"id","app","title","sub","playing",
//     "prev","next"} with X-Oros-Media: 1 from orOS's own origin (same
//     origin, as /__oros/notify). An empty title clears that window.
//   - GET  /__oros/media?id=<id>&after=<seq>  waits up to mediaWait for a
//     command newer than seq for that window: {"seq": n, "cmd": "toggle" |
//     "prev" | "next" | "stop"}, or {"seq": n} when none came.
//
// Several orOS windows can play: the menu follows the one that started
// playing last (the owner), and commands go to it alone. A window that
// stops telling (closed, crashed) leaves the menu after mediaStale.
// The launcher keeps only the title and line the page sends, in memory.

const (
	mediaPath    = "/__oros/media"
	mediaTextMax = 120
	mediaWait    = 25 * time.Second
	mediaStale   = 90 * time.Second
)

var mediaIDRE = regexp.MustCompile(`^[a-z0-9]{8,32}$`)

// mediaApps: the sources of orOS's «Now playing» chip.
var mediaApps = map[string]bool{"music": true, "radio": true, "podcasts": true}

// mediaCmds: what the tray may ask the page to do.
var mediaCmds = map[string]bool{"toggle": true, "prev": true, "next": true, "stop": true}

type mediaState struct {
	ID      string `json:"id"`
	App     string `json:"app"`
	Title   string `json:"title"`
	Sub     string `json:"sub"`
	Playing bool   `json:"playing"`
	Prev    bool   `json:"prev"`
	Next    bool   `json:"next"`
}

type mediaAPI struct {
	mu     sync.Mutex
	cur    mediaState
	at     time.Time
	seq    int
	cmd    string
	cmdFor string
	wake   chan struct{} // closed and replaced on every new command
	wait   time.Duration
	now    func() time.Time
	onSet  func() // the tray repaints (any goroutine)
}

var mediaHub = newMediaAPI()

func newMediaAPI() *mediaAPI { return &mediaAPI{wake: make(chan struct{}), wait: mediaWait} }

func (a *mediaAPI) clock() time.Time {
	if a.now != nil {
		return a.now()
	}
	return time.Now()
}

// current: what plays now, and false when nothing does (or its window
// went quiet).
func (a *mediaAPI) current() (mediaState, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cur.ID == "" || a.cur.Title == "" || a.clock().Sub(a.at) > mediaStale {
		return mediaState{}, false
	}
	return a.cur, true
}

// send: a command from the tray for the window that plays.
func (a *mediaAPI) send(cmd string) bool {
	if !mediaCmds[cmd] {
		return false
	}
	if _, ok := a.current(); !ok {
		return false
	}
	a.mu.Lock()
	a.seq++
	a.cmd = cmd
	a.cmdFor = a.cur.ID
	close(a.wake)
	a.wake = make(chan struct{})
	a.mu.Unlock()
	return true
}

func (a *mediaAPI) set(s mediaState) {
	a.mu.Lock()
	changed := false
	switch {
	case s.Title == "":
		if a.cur.ID == s.ID { // that window has nothing loaded any more
			a.cur = mediaState{}
			changed = true
		}
	case a.cur.ID == "" || a.cur.ID == s.ID || s.Playing || a.clock().Sub(a.at) > mediaStale:
		changed = a.cur != s
		a.cur = s
		a.at = a.clock()
	}
	f := a.onSet
	a.mu.Unlock()
	if changed && f != nil {
		f()
	}
}

// oneLine: a menu line has no line breaks.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func mediaJSON(w http.ResponseWriter, v any) {
	_ = json.NewEncoder(w).Encode(v)
}

func (a *mediaAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	// Only orOS's own pages: our header (a CORS preflight this server
	// never allows), same origin.
	own := r.Header.Get("X-Oros-Media") == "1" &&
		(r.Header.Get("Sec-Fetch-Site") == "" || r.Header.Get("Sec-Fetch-Site") == "same-origin") &&
		(r.Header.Get("Origin") == "" || allowedOrigin(r.Header.Get("Origin")))
	switch r.Method {
	case http.MethodGet:
		id := r.URL.Query().Get("id")
		if id == "" {
			_, _ = io.WriteString(w, `{"ok":true}`)
			return
		}
		if !own || !mediaIDRE.MatchString(id) {
			http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
			return
		}
		after, _ := strconv.Atoi(r.URL.Query().Get("after"))
		mediaJSON(w, a.next(r, id, after))
	case http.MethodPost:
		if !own {
			http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
			return
		}
		var s mediaState
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&s); err != nil ||
			!mediaIDRE.MatchString(s.ID) || (s.Title != "" && !mediaApps[s.App]) {
			http.Error(w, `{"error":"bad"}`, http.StatusBadRequest)
			return
		}
		s.Title = oneLine(clipText(s.Title, mediaTextMax))
		s.Sub = oneLine(clipText(s.Sub, mediaTextMax))
		a.set(s)
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, `{"error":"method"}`, http.StatusMethodNotAllowed)
	}
}

type mediaNext struct {
	Seq int    `json:"seq"`
	Cmd string `json:"cmd,omitempty"`
}

// next waits for a command newer than after for window id. A first ask
// (after < 0 or a seq from before a launcher restart) learns the seq.
func (a *mediaAPI) next(r *http.Request, id string, after int) mediaNext {
	t := time.NewTimer(a.wait)
	defer t.Stop()
	for {
		a.mu.Lock()
		seq, cmd, to, wake := a.seq, a.cmd, a.cmdFor, a.wake
		a.mu.Unlock()
		if after < 0 || after > seq {
			return mediaNext{Seq: seq}
		}
		if seq > after && to == id {
			return mediaNext{Seq: seq, Cmd: cmd}
		}
		after = seq
		select {
		case <-wake:
		case <-t.C:
			return mediaNext{Seq: seq}
		case <-r.Context().Done():
			return mediaNext{Seq: seq}
		}
	}
}
