package main

// Shut down later (orOS PWR-AT, Soffitta tool 1 = orOS proposal P1,
// Chris 2026-12-19 «Ναι, όπως προτείνεται»): orOS's Quick settings ›
// Power › Later… asks the System extension for "power.at" with an
// action and a delay; this host keeps the timer in a small file in the
// data folder and starts a waiter (the launcher again, "power-wait",
// detached) that runs the action when the time comes. The host itself
// answers one message and exits, so the timer cannot live in it.
//
// Shared rules with Soffitta (Gate Claude/Κοινό/shared/soffitta-oros/
// native-shutdown.md):
//   - the page sends only an action name from a fixed set and a number
//     of seconds (60..86400); nothing from the page reaches a command
//     line; programs run without a shell and without forcing apps
//     closed (unsaved work may stop a shutdown, and that is right);
//   - the extension and orOS show the end time and a notice with a big
//     Cancel one minute before.
// Cancel removes the file; the waiter looks at it every few seconds and
// ends when the file is gone or holds another timer. A timer from
// before a restart of the computer (another boot) or more than two
// minutes late (the computer slept through it) is dropped, never run.

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

const (
	powerAtFile = "power-at.json"
	powerAtMin  = 60
	powerAtMax  = 86400
	// powerAtLate: a waiter that wakes up later than this after the
	// time (the computer slept) drops the timer instead of running it.
	powerAtLate = 2 * time.Minute
	powerAtPoll = 5 * time.Second
)

type powerAt struct {
	Action string `json:"action"`
	At     int64  `json:"at"` // Unix ms
	Token  string `json:"token"`
	Boot   string `json:"boot"`
}

// Tests replace these.
var (
	powerAtNow   = time.Now
	powerAtStart = func(token string) error {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		return detach(exe, "power-wait", token)
	}
	powerAtRun = func(action string) error {
		if action == "hibernate" {
			return hibernate()
		}
		return sysPlatform.power(action)
	}
	powerAtBoot      = bootMark
	powerAtHibernate = canHibernate
)

// powerAtActions are the actions this computer offers, in menu order.
func powerAtActions() []string {
	a := []string{"off", "reboot", "sleep"}
	if powerAtHibernate() {
		a = append(a, "hibernate")
	}
	return a
}

func powerAtPath(lay layout) string { return filepath.Join(lay.data, powerAtFile) }

func readPowerAt(lay layout) (powerAt, bool) {
	b, err := os.ReadFile(powerAtPath(lay))
	if err != nil {
		return powerAt{}, false
	}
	var p powerAt
	if json.Unmarshal(b, &p) != nil || p.Token == "" || p.At <= 0 {
		return powerAt{}, false
	}
	return p, true
}

func writePowerAt(lay layout, p powerAt) error {
	b, _ := json.Marshal(p)
	if err := os.MkdirAll(lay.data, 0o755); err != nil {
		return err
	}
	tmp := powerAtPath(lay) + ".new"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, powerAtPath(lay))
}

// powerAtSchedule starts a timer, replacing one that runs.
func powerAtSchedule(lay layout, action string, secs int) (powerAt, error) {
	ok := false
	for _, a := range powerAtActions() {
		ok = ok || a == action
	}
	if !ok {
		return powerAt{}, errors.New("unknown action")
	}
	if secs < powerAtMin || secs > powerAtMax {
		return powerAt{}, errors.New("delay out of range")
	}
	var r [12]byte
	if _, err := rand.Read(r[:]); err != nil {
		return powerAt{}, err
	}
	p := powerAt{Action: action, At: powerAtNow().Add(time.Duration(secs) * time.Second).UnixMilli(),
		Token: hex.EncodeToString(r[:]), Boot: powerAtBoot()}
	if err := writePowerAt(lay, p); err != nil {
		return powerAt{}, err
	}
	if err := powerAtStart(p.Token); err != nil {
		os.Remove(powerAtPath(lay))
		return powerAt{}, err
	}
	return p, nil
}

// powerAtStatus is the timer that runs, if any; a stale one is removed.
func powerAtStatus(lay layout) (powerAt, bool) {
	p, ok := readPowerAt(lay)
	if !ok {
		return powerAt{}, false
	}
	late := powerAtNow().Sub(time.UnixMilli(p.At))
	if !sameBoot(p.Boot, powerAtBoot()) || late > powerAtLate {
		os.Remove(powerAtPath(lay))
		return powerAt{}, false
	}
	return p, true
}

func powerAtCancel(lay layout) error {
	err := os.Remove(powerAtPath(lay))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// powerWaitMain is "orOS power-wait <token>": it waits for its own timer
// and runs it, or ends when the timer is cancelled or replaced.
func powerWaitMain(lay layout, args []string, sleep func(time.Duration)) int {
	if len(args) != 1 || args[0] == "" {
		return 2
	}
	token := args[0]
	for {
		p, ok := readPowerAt(lay)
		if !ok || p.Token != token || !sameBoot(p.Boot, powerAtBoot()) {
			return 0
		}
		left := time.UnixMilli(p.At).Sub(powerAtNow())
		if left <= 0 {
			os.Remove(powerAtPath(lay))
			if -left > powerAtLate {
				return 0 // the computer slept through it: never run late
			}
			if err := powerAtRun(p.Action); err != nil {
				return 1
			}
			return 0
		}
		sleep(min(left, powerAtPoll))
	}
}

func powerAtReply(p powerAt, on bool) sysReply {
	if !on {
		return ok(sysReply{"action": "", "actions": powerAtActions()})
	}
	return ok(sysReply{"action": p.Action, "at": p.At, "actions": powerAtActions()})
}

// sameBoot: boot marks are equal, or minute marks (Windows) one apart.
func sameBoot(a, b string) bool {
	if a == b {
		return true
	}
	x, err1 := strconv.ParseInt(a, 10, 64)
	y, err2 := strconv.ParseInt(b, 10, 64)
	if err1 != nil || err2 != nil {
		return false
	}
	d := x - y
	return d >= -1 && d <= 1
}
