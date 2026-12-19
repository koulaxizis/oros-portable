package main

// Keep awake in the background (orOS P5, Soffitta tool 6, Chris
// 2026-12-19 «Ναι, με μακριές εργασίες»). The System extension's ping
// (every 10 s, once a minute from a page the browser throttles in the
// background) says whether orOS's Keep awake is on ("awake": screen and
// computer) or a long orOS job runs ("job": a Studio render, a Photo Lab
// batch, a long sync; the computer only, the screen may go dark). The
// host answers one message and exits, so the hold lives in a holder:
// the launcher again, "awake-hold", detached. The host writes the wish
// to data/awake (its time is the last ping) and starts a holder when
// none has said it is alive lately; the holder looks every few seconds,
// holds the OS's own inhibition (awake_windows.go, awake_linux.go) and
// lets go and ends when the wish is gone (Keep awake turned off) or
// older than awakeFresh (orOS closed or stuck).
//
// Shared rules with Soffitta (Gate Claude/Κοινό/shared/soffitta-oros/
// native-keepawake.md): the hold is tied to a living process, so a
// crash lets go; a reason the OS can show ("orOS Keep awake"); the
// power plan and settings are never changed; a closed lid still sleeps.

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	awakeFile = "awake"      // "screen" or "system"; its time = the last ping
	awakeLive = "awake-held" // the running holder's token; its time = its last look
	// awakeFresh: a wish not renewed for this long ends the hold.
	awakeFresh = 150 * time.Second
	// awakeLook: how often the holder looks; a holder silent for
	// awakeGone is taken for gone and a new one starts.
	awakeLook   = 5 * time.Second
	awakeGone   = 20 * time.Second
	awakeReason = "orOS Keep awake"
)

// Tests replace these.
var (
	awakeNow   = time.Now
	awakeStart = func() error {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		return detach(exe, "awake-hold")
	}
	// awakeTake holds the computer ("system") or also the screen
	// ("screen"); the returned function lets go.
	awakeTake = awakeHold
)

// awakeMode is what a ping asks for: "screen", "system" or "".
func awakeMode(awake, job bool) string {
	switch {
	case awake:
		return "screen"
	case job:
		return "system"
	}
	return ""
}

// awakeWish keeps what a ping asked for and makes sure a holder runs.
func awakeWish(lay layout, mode string) {
	p := filepath.Join(lay.data, awakeFile)
	if mode == "" {
		_ = os.Remove(p)
		return
	}
	_ = os.MkdirAll(lay.data, 0o755)
	if b, err := os.ReadFile(p); err != nil || string(b) != mode {
		_ = writeFileAtomic(p, []byte(mode))
	}
	now := awakeNow()
	_ = os.Chtimes(p, now, now)
	if st, err := os.Stat(filepath.Join(lay.data, awakeLive)); err == nil && now.Sub(st.ModTime()) < awakeGone {
		return
	}
	// mark it at once, so the next pings do not start more holders
	_ = os.WriteFile(filepath.Join(lay.data, awakeLive), []byte("starting"), 0o644)
	if err := awakeStart(); err != nil {
		_ = os.Remove(filepath.Join(lay.data, awakeLive))
	}
}

// awakeWanted reads the wish: its mode while it is fresh, else "".
func awakeWanted(lay layout) string {
	p := filepath.Join(lay.data, awakeFile)
	st, err := os.Stat(p)
	if err != nil || awakeNow().Sub(st.ModTime()) >= awakeFresh {
		return ""
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	m := strings.TrimSpace(string(b))
	if m != "screen" && m != "system" {
		return ""
	}
	return m
}

// awakeHoldMain is "orOS awake-hold": it holds what the wish asks for
// until the wish ends. A holder that finds another one alive ends.
func awakeHoldMain(lay layout, sleep func(time.Duration)) int {
	live := filepath.Join(lay.data, awakeLive)
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	token := hex.EncodeToString(b)
	if c, err := os.ReadFile(live); err == nil && string(c) != "starting" && string(c) != token {
		if st, err := os.Stat(live); err == nil && awakeNow().Sub(st.ModTime()) < awakeGone {
			return 0 // another holder is alive
		}
	}
	held, release := "", func() {}
	var retry time.Time // a hold the OS refused is asked again after a minute
	defer func() { release() }()
	for {
		if c, err := os.ReadFile(live); err == nil && string(c) != "starting" && string(c) != token {
			return 0 // a newer holder took over
		}
		want := awakeWanted(lay)
		if want == "" {
			_ = os.Remove(live)
			return 0
		}
		_ = os.WriteFile(live, []byte(token), 0o644)
		if want != held && !awakeNow().Before(retry) {
			release()
			release, held = func() {}, ""
			if r, err := awakeTake(want); err != nil {
				retry = awakeNow().Add(time.Minute)
			} else {
				release, held = r, want
			}
		}
		sleep(awakeLook)
	}
}
