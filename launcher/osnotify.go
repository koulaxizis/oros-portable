package main

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Computer notifications (orOS NOTIF-OS, Chris 2026-11-28 «Όσο τρέχει
// το orOS στο Tray, οι ειδοποιήσεις του να εμφανίζονται και στις
// ειδοποιήσεις του λειτουργικού συστήματος»). orOS (notifications.js)
// sends a notification that nobody is looking at to POST /__oros/notify;
// the launcher shows it as the system's own notification: a toast from
// the tray icon on Windows, a desktop notification over D-Bus on Linux
// (also orOS USB). A click opens the main orOS window at that app.
//
// The launcher never reads orOS data: it shows the title and text the
// page sends, nothing more. orOS decides what may be shown (per-app
// switches, focus modes, private apps without their text).
//
//   - GET  answers {"ok": bool}: whether this launcher can show one now.
//   - POST {"title","body","app","tag"} with X-Oros-Notify: 1 from orOS's
//     own origin (same-origin fetch). 204 when shown, 503 when it cannot
//     be shown (the page then uses the browser's notification).
//   - The same tag within two minutes is shown once (two orOS windows of
//     one profile, a reload); at most 20 a minute.

const (
	notifyPath     = "/__oros/notify"
	notifyTitleMax = 63  // Windows: szInfoTitle holds 64 UTF-16 units
	notifyBodyMax  = 250 // Windows: szInfo holds 256
	notifyTagMax   = 160
	notifyDedupFor = 2 * time.Minute
	notifyPerMin   = 20
)

// osNotifier shows one notification; click is called (on any goroutine)
// when the person clicks it. Platform files set it (nil = none).
type osNotifier interface {
	ready() bool
	show(title, body string, click func()) error
}

type notifyErr string

func (e notifyErr) Error() string { return string(e) }

var sysNotifier osNotifier = newSysNotifier()

type notifyAPI struct {
	n    osNotifier
	mu   sync.Mutex
	seen map[string]time.Time
	sent []time.Time
	now  func() time.Time
}

var notifAPI = &notifyAPI{}

func (a *notifyAPI) notifier() osNotifier {
	if a.n != nil {
		return a.n
	}
	return sysNotifier
}

func (a *notifyAPI) clock() time.Time {
	if a.now != nil {
		return a.now()
	}
	return time.Now()
}

type notifyReq struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	App   string `json:"app"`
	Tag   string `json:"tag"`
}

func (a *notifyAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	n := a.notifier()
	switch r.Method {
	case http.MethodGet:
		ok := n != nil && n.ready()
		if ok {
			_, _ = io.WriteString(w, `{"ok":true}`)
		} else {
			_, _ = io.WriteString(w, `{"ok":false}`)
		}
		return
	case http.MethodPost:
	default:
		http.Error(w, `{"error":"method"}`, http.StatusMethodNotAllowed)
		return
	}
	// Only orOS's own pages: our header (a CORS preflight this server
	// never allows), same origin, a small JSON body.
	if r.Header.Get("X-Oros-Notify") != "1" ||
		(r.Header.Get("Sec-Fetch-Site") != "" && r.Header.Get("Sec-Fetch-Site") != "same-origin") ||
		(r.Header.Get("Origin") != "" && !allowedOrigin(r.Header.Get("Origin"))) {
		http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
		return
	}
	var q notifyReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&q); err != nil {
		http.Error(w, `{"error":"bad"}`, http.StatusBadRequest)
		return
	}
	title := clipText(q.Title, notifyTitleMax)
	body := clipText(q.Body, notifyBodyMax)
	app := q.App
	if title == "" || (app != "" && !openAppRE.MatchString(app)) || len(q.Tag) > notifyTagMax {
		http.Error(w, `{"error":"bad"}`, http.StatusBadRequest)
		return
	}
	if n == nil || !n.ready() {
		http.Error(w, `{"error":"unavailable"}`, http.StatusServiceUnavailable)
		return
	}
	if !a.admit(q.Tag) {
		w.WriteHeader(http.StatusNoContent) // shown already, or too many: nothing more to do
		return
	}
	if err := n.show(title, body, func() { notifyClicked(app) }); err != nil {
		log.Printf("notify: %v", err)
		a.forget(q.Tag)
		http.Error(w, `{"error":"unavailable"}`, http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// admit applies the tag's two-minute dedup and the per-minute limit.
func (a *notifyAPI) admit(tag string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.clock()
	if a.seen == nil {
		a.seen = map[string]time.Time{}
	}
	for k, t := range a.seen {
		if now.Sub(t) >= notifyDedupFor {
			delete(a.seen, k)
		}
	}
	if tag != "" {
		if _, dup := a.seen[tag]; dup {
			return false
		}
	}
	keep := a.sent[:0]
	for _, t := range a.sent {
		if now.Sub(t) < time.Minute {
			keep = append(keep, t)
		}
	}
	a.sent = keep
	if len(a.sent) >= notifyPerMin {
		return false
	}
	a.sent = append(a.sent, now)
	if tag != "" {
		a.seen[tag] = now
	}
	return true
}

func (a *notifyAPI) forget(tag string) {
	if tag == "" {
		return
	}
	a.mu.Lock()
	delete(a.seen, tag)
	a.mu.Unlock()
}

// notifyClicked opens the main orOS window at app (the tray's window);
// without a tray (a plain window launcher) the click does nothing more.
func notifyClicked(app string) {
	if openMain != nil {
		openMain(app)
	}
}

// clipText keeps printable text on one line per paragraph: control
// characters become spaces, and it is cut to max runes with "…".
func clipText(s string, max int) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\n':
			b.WriteRune('\n')
		case unicode.IsControl(r) || r == ' ' || r == ' ':
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	rs := []rune(out)
	if len(rs) > max {
		out = strings.TrimSpace(string(rs[:max-1])) + "…"
	}
	return out
}
