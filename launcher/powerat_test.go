package main

import (
	"os"
	"testing"
	"time"
)

// powerAtFakes: a clock the test moves, a waiter that is not started,
// actions that are only written down, this boot, hibernate on.
func powerAtFakes(t *testing.T) (*time.Time, *[]string, *[]string) {
	t.Helper()
	now := time.Date(2026, 12, 19, 22, 0, 0, 0, time.UTC)
	var started, ran []string
	oldNow, oldStart, oldRun, oldBoot, oldHib := powerAtNow, powerAtStart, powerAtRun, powerAtBoot, powerAtHibernate
	powerAtNow = func() time.Time { return now }
	powerAtStart = func(tok string) error { started = append(started, tok); return nil }
	powerAtRun = func(a string) error { ran = append(ran, a); return nil }
	powerAtBoot = func() string { return "boot-1" }
	powerAtHibernate = func() bool { return true }
	t.Cleanup(func() {
		powerAtNow, powerAtStart, powerAtRun, powerAtBoot, powerAtHibernate = oldNow, oldStart, oldRun, oldBoot, oldHib
	})
	return &now, &started, &ran
}

func TestShutDownLaterRunsOnceAtItsTime(t *testing.T) {
	lay := portableLayout(t)
	now, started, ran := powerAtFakes(t)
	r := handleSys(lay, sysRequest{Cmd: "power.at", Kind: "off", Value: 1800})
	if r["ok"] != true || r["action"] != "off" || r["at"] != now.Add(30*time.Minute).UnixMilli() {
		t.Fatalf("power.at: %v", r)
	}
	if len(*started) != 1 {
		t.Fatalf("one waiter: %v", *started)
	}
	if r := handleSys(lay, sysRequest{Cmd: "power.timer"}); r["action"] != "off" {
		t.Fatalf("status: %v", r)
	}
	// The waiter sleeps in steps until the time, then runs it once.
	steps := 0
	code := powerWaitMain(lay, []string{(*started)[0]}, func(d time.Duration) {
		if d <= 0 || d > powerAtPoll {
			t.Fatalf("bad step %v", d)
		}
		steps++
		*now = now.Add(d)
	})
	if code != 0 || len(*ran) != 1 || (*ran)[0] != "off" {
		t.Fatalf("ran %v code %d", *ran, code)
	}
	if steps < 300 {
		t.Fatalf("woke up too few times: %d", steps)
	}
	if _, err := os.Stat(powerAtPath(lay)); !os.IsNotExist(err) {
		t.Fatal("the timer file stays after the run")
	}
	if r := handleSys(lay, sysRequest{Cmd: "power.timer"}); r["action"] != "" {
		t.Fatalf("no timer after the run: %v", r)
	}
}

func TestCancelAndReplaceEndTheOldWaiter(t *testing.T) {
	lay := portableLayout(t)
	now, started, ran := powerAtFakes(t)
	handleSys(lay, sysRequest{Cmd: "power.at", Kind: "reboot", Value: 600})
	handleSys(lay, sysRequest{Cmd: "power.at", Kind: "sleep", Value: 900})
	old, cur := (*started)[0], (*started)[1]
	if code := powerWaitMain(lay, []string{old}, func(time.Duration) { t.Fatal("the replaced waiter must not wait") }); code != 0 {
		t.Fatal(code)
	}
	if r := handleSys(lay, sysRequest{Cmd: "power.cancel"}); r["ok"] != true || r["action"] != "" {
		t.Fatalf("cancel: %v", r)
	}
	powerWaitMain(lay, []string{cur}, func(d time.Duration) { *now = now.Add(d) })
	if len(*ran) != 0 {
		t.Fatalf("a cancelled timer ran: %v", *ran)
	}
	if r := handleSys(lay, sysRequest{Cmd: "power.cancel"}); r["ok"] != true {
		t.Fatalf("cancel with nothing running: %v", r)
	}
}

func TestShutDownLaterRefusesWhatThePageMayNotAsk(t *testing.T) {
	lay := portableLayout(t)
	_, started, _ := powerAtFakes(t)
	for _, req := range []sysRequest{
		{Cmd: "power.at", Kind: "off", Value: 59},
		{Cmd: "power.at", Kind: "off", Value: 86401},
		{Cmd: "power.at", Kind: "format", Value: 600},
		{Cmd: "power.at", Kind: "off; rm -rf /", Value: 600},
		{Cmd: "power.at", Kind: "", Value: 600},
	} {
		if r := handleSys(lay, req); r["ok"] != false {
			t.Fatalf("%+v was taken: %v", req, r)
		}
	}
	powerAtHibernate = func() bool { return false }
	if r := handleSys(lay, sysRequest{Cmd: "power.at", Kind: "hibernate", Value: 600}); r["ok"] != false {
		t.Fatalf("hibernate where the computer cannot: %v", r)
	}
	if len(*started) != 0 {
		t.Fatal("a refused timer started a waiter")
	}
	if a := powerAtActions(); len(a) != 3 {
		t.Fatalf("actions without hibernate: %v", a)
	}
}

func TestATimerFromAnotherBootOrSleptThroughNeverRuns(t *testing.T) {
	lay := portableLayout(t)
	now, started, ran := powerAtFakes(t)
	handleSys(lay, sysRequest{Cmd: "power.at", Kind: "off", Value: 600})
	powerAtBoot = func() string { return "boot-2" } // the computer restarted
	if r := handleSys(lay, sysRequest{Cmd: "power.timer"}); r["action"] != "" {
		t.Fatalf("another boot's timer shows: %v", r)
	}
	powerAtBoot = func() string { return "boot-1" }
	handleSys(lay, sysRequest{Cmd: "power.at", Kind: "off", Value: 600})
	tok := (*started)[1]
	// The computer slept from 22:05 to 23:00: the waiter wakes late.
	first := true
	powerWaitMain(lay, []string{tok}, func(d time.Duration) {
		if first {
			first = false
			*now = now.Add(time.Hour)
			return
		}
		*now = now.Add(d)
	})
	if len(*ran) != 0 {
		t.Fatalf("ran late: %v", *ran)
	}
	if !sameBoot("29455000", "29455001") || sameBoot("29455000", "29455003") || sameBoot("a", "b") {
		t.Fatal("sameBoot")
	}
}

func TestStatusOffersShutDownLater(t *testing.T) {
	lay := portableLayout(t)
	withFake(t)
	r := handleSys(lay, sysRequest{Cmd: "status"})
	caps := r["caps"].(map[string]bool)
	if _, has := caps["powerAt"]; !has {
		t.Fatalf("caps: %v", caps)
	}
}
