package main

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"regexp"
	"sync"
	"time"
)

// The Gate's link in the tray (orOS GATE-ALIVE, Γλαρόλυκοι inbox
// glarolykoi-20261219-gate-tray, Chris 2026-12-19: on 18/12 orOS was open
// in the tray, yet for 3+ hours Claude reached only orOS's closed copy,
// and nothing said so). Every orOS page with orOS Gate on tells the
// launcher how its link to the gate is (gate/gate.js beat): each ping
// (45 s), on every change, and "bye" as it goes. The tray shows a line
// when Claude cannot reach this orOS: the link has been down for
// gateWarnAfter, or the page that had it stopped telling (frozen,
// crashed) for gateBeatStale. A click on the line opens orOS, which
// reconnects as it comes on screen. One computer notification says it
// once per episode. The launcher keeps the state only, in memory: no
// gate id, no token, no data.
//
//   - POST /__oros/gate-beat {"tab","on","conn","down","bg"} with
//     X-Oros-Gate: 1 from orOS's own origin (as /__oros/gate-host).
//     conn is the page's link: "on", "connecting", "other" (another
//     window of this profile has it), "gone", "off"; down is when it went
//     down (ms since 1970, 0 while on).

const (
	gateBeatPath   = "/__oros/gate-beat"
	gateBeatStale  = 3 * time.Minute  // a page that said nothing for this long froze or crashed
	gateBeatForget = 30 * time.Minute // a silent page is dropped after this long
	gateWarnAfter  = 5 * time.Minute  // a link down for less than this is a reconnect, not a warning
	gateNoteAfter  = 10 * time.Minute // the computer notification, once per episode
)

var gateTabRE = regexp.MustCompile(`^[a-z0-9]{4,16}$`)

var gateConns = map[string]bool{"on": true, "connecting": true, "other": true, "gone": true, "off": true}

type gateBeatMsg struct {
	Tab  string `json:"tab"`
	On   bool   `json:"on"`
	Conn string `json:"conn"`
	Down int64  `json:"down"`
	BG   bool   `json:"bg"`
}

type gateBeatTab struct {
	conn string
	down time.Time // zero while on
	at   time.Time // the last beat
}

type gateBeatHub struct {
	mu    sync.Mutex
	tabs  map[string]gateBeatTab
	noted time.Time // the episode the notification was shown for (its since)
	now   func() time.Time
	onSet func() // the tray repaints (any goroutine)
	note  func(since time.Time)
}

var gateBeats = &gateBeatHub{}

func (h *gateBeatHub) clock() time.Time {
	if h.now != nil {
		return h.now()
	}
	return time.Now()
}

func (h *gateBeatHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method"}`, http.StatusMethodNotAllowed)
		return
	}
	if r.Header.Get("X-Oros-Gate") != "1" ||
		(r.Header.Get("Sec-Fetch-Site") != "" && r.Header.Get("Sec-Fetch-Site") != "same-origin") ||
		(r.Header.Get("Origin") != "" && !allowedOrigin(r.Header.Get("Origin"))) {
		http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
		return
	}
	var m gateBeatMsg
	if err := json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&m); err != nil || !gateTabRE.MatchString(m.Tab) || (m.Conn != "" && !gateConns[m.Conn]) {
		http.Error(w, `{"error":"bad"}`, http.StatusBadRequest)
		return
	}
	h.set(m)
	w.WriteHeader(http.StatusNoContent)
}

func (h *gateBeatHub) set(m gateBeatMsg) {
	h.mu.Lock()
	now := h.clock()
	if h.tabs == nil {
		h.tabs = map[string]gateBeatTab{}
	}
	if !m.On {
		delete(h.tabs, m.Tab) // the Gate is off there, or the page went
	} else {
		t := gateBeatTab{conn: m.Conn, at: now}
		if m.Conn != "on" {
			t.down = now
			if m.Down > 0 {
				if d := time.UnixMilli(m.Down); d.Before(now) && now.Sub(d) < 7*24*time.Hour {
					t.down = d
				}
			}
		}
		h.tabs[m.Tab] = t
	}
	f := h.onSet
	h.mu.Unlock()
	if f != nil {
		f()
	}
}

// down: whether Claude cannot reach this orOS now, and since when. No
// page with the Gate on (orOS closed, the Gate off) is not a warning:
// then orOS answers from its copy, as the owner chose.
func (h *gateBeatHub) down() (bool, time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.clock()
	var since time.Time
	any := false
	for k, t := range h.tabs {
		if now.Sub(t.at) >= gateBeatForget {
			delete(h.tabs, k)
			continue
		}
		any = true
		stale := now.Sub(t.at) >= gateBeatStale
		if t.conn == "on" && !stale {
			return false, time.Time{} // one page has the link: Claude reaches orOS
		}
		if t.conn == "other" && !stale {
			continue // another window of this profile has it; that window tells its own
		}
		s := t.down
		if t.conn == "on" || s.IsZero() { // it froze while on: down since its last word
			s = t.at
		}
		if since.IsZero() || s.Before(since) {
			since = s
		}
	}
	if !any || since.IsZero() || now.Sub(since) < gateWarnAfter {
		return false, time.Time{}
	}
	return true, since
}

// check runs with the tray's repaint: the notification, once per episode.
func (h *gateBeatHub) check() {
	bad, since := h.down()
	if !bad {
		return
	}
	h.mu.Lock()
	due := h.clock().Sub(since) >= gateNoteAfter && !h.noted.Equal(since)
	if due {
		h.noted = since
	}
	f := h.note
	h.mu.Unlock()
	if due && f != nil {
		f(since)
	}
}

func gateDownTitle(since time.Time) string {
	at := since.Local().Format("15:04")
	return word("⚠ orOS Gate: Claude cannot reach orOS since "+at,
		"⚠ orOS Gate: το Claude δεν φτάνει το orOS από τις "+at,
		"⚠ orOS Gate: Claude erreicht orOS seit "+at+" nicht")
}

func gateDownBody() string {
	return word("Claude gets only the closed copy. Click to open orOS: it reconnects.",
		"Το Claude παίρνει μόνο το κλειστό αντίγραφο. Πάτα για να ανοίξει το orOS: ξανασυνδέεται.",
		"Claude bekommt nur die geschlossene Kopie. Klicken, um orOS zu öffnen: es verbindet sich neu.")
}

// gateNote shows the computer notification (osnotify.go's notifier).
func gateNote(since time.Time) {
	n := sysNotifier
	if n == nil || !n.ready() {
		return
	}
	if err := n.show(clipText(gateDownTitle(since), notifyTitleMax), clipText(gateDownBody(), notifyBodyMax), func() { notifyClicked("") }); err != nil {
		log.Printf("gate beat: %v", err)
	}
}
