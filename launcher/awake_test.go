package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// awakeFakes: a clock the test moves, a holder that is not started, and
// holds that are only written down ("+screen", "-screen").
func awakeFakes(t *testing.T) (*time.Time, *int, *[]string) {
	t.Helper()
	now := time.Now().Truncate(time.Second)
	starts, holds := 0, []string{}
	oldNow, oldStart, oldTake := awakeNow, awakeStart, awakeTake
	awakeNow = func() time.Time { return now }
	awakeStart = func() error { starts++; return nil }
	awakeTake = func(m string) (func(), error) {
		holds = append(holds, "+"+m)
		return func() { holds = append(holds, "-"+m) }, nil
	}
	t.Cleanup(func() { awakeNow, awakeStart, awakeTake = oldNow, oldStart, oldTake })
	return &now, &starts, &holds
}

func TestKeepAwakePingStartsOneHolder(t *testing.T) {
	lay := portableLayout(t)
	now, starts, _ := awakeFakes(t)
	handleSys(lay, sysRequest{Cmd: "ping"})
	if *starts != 0 || awakeWanted(lay) != "" {
		t.Fatal("a plain ping holds nothing")
	}
	handleSys(lay, sysRequest{Cmd: "ping", Awake: true, Job: true})
	if *starts != 1 || awakeWanted(lay) != "screen" {
		t.Fatalf("Keep awake: one holder, screen (%d, %q)", *starts, awakeWanted(lay))
	}
	*now = now.Add(10 * time.Second)
	handleSys(lay, sysRequest{Cmd: "ping", Job: true})
	if *starts != 1 || awakeWanted(lay) != "system" {
		t.Fatalf("a job alone: the computer only, no second holder (%d, %q)", *starts, awakeWanted(lay))
	}
	// A holder silent for awakeGone is taken for gone.
	*now = now.Add(awakeGone)
	handleSys(lay, sysRequest{Cmd: "ping", Job: true})
	if *starts != 2 {
		t.Fatalf("a new holder after the old one went quiet: %d", *starts)
	}
	*now = now.Add(awakeFresh)
	if awakeWanted(lay) != "" {
		t.Fatal("pings that stop end the wish")
	}
	handleSys(lay, sysRequest{Cmd: "ping", Awake: true})
	handleSys(lay, sysRequest{Cmd: "ping"})
	if awakeWanted(lay) != "" {
		t.Fatal("turning it off ends the wish at once")
	}
}

func TestKeepAwakeHolderFollowsTheWish(t *testing.T) {
	lay := portableLayout(t)
	now, _, holds := awakeFakes(t)
	handleSys(lay, sysRequest{Cmd: "ping", Awake: true})
	looks := 0
	code := awakeHoldMain(lay, func(time.Duration) {
		looks++
		*now = now.Add(awakeLook)
		switch looks {
		case 2: // Keep awake off, a render still runs
			handleSys(lay, sysRequest{Cmd: "ping", Job: true})
		case 4: // the render ended
			handleSys(lay, sysRequest{Cmd: "ping"})
		}
	})
	want := []string{"+screen", "-screen", "+system", "-system"}
	if code != 0 || len(*holds) != len(want) {
		t.Fatalf("holds %v (code %d)", *holds, code)
	}
	for i := range want {
		if (*holds)[i] != want[i] {
			t.Fatalf("holds %v, want %v", *holds, want)
		}
	}
	if _, err := os.Stat(filepath.Join(lay.data, awakeLive)); err == nil {
		t.Fatal("a holder that ends says so")
	}
}

func TestKeepAwakeHolderEndsWhenPingsStop(t *testing.T) {
	lay := portableLayout(t)
	now, _, holds := awakeFakes(t)
	handleSys(lay, sysRequest{Cmd: "ping", Job: true})
	looks := 0
	awakeHoldMain(lay, func(time.Duration) { looks++; *now = now.Add(awakeLook) })
	if looks != int(awakeFresh/awakeLook) || len(*holds) != 2 || (*holds)[1] != "-system" {
		t.Fatalf("let go after awakeFresh: %d looks, %v", looks, *holds)
	}
}

func TestKeepAwakeOneHolderAndRefusals(t *testing.T) {
	lay := portableLayout(t)
	now, _, holds := awakeFakes(t)
	handleSys(lay, sysRequest{Cmd: "ping", Awake: true})
	// another holder is alive: this one ends without holding
	must(t, os.WriteFile(filepath.Join(lay.data, awakeLive), []byte("other"), 0o644))
	must(t, os.Chtimes(filepath.Join(lay.data, awakeLive), *now, *now))
	if awakeHoldMain(lay, func(time.Duration) { t.Fatal("must not loop") }) != 0 || len(*holds) != 0 {
		t.Fatal("a second holder ends at once")
	}
	// the OS refuses: asked again after a minute, not every look
	must(t, os.Remove(filepath.Join(lay.data, awakeLive)))
	tries := 0
	awakeTake = func(string) (func(), error) { tries++; return nil, errors.New("no logind") }
	looks := 0
	awakeHoldMain(lay, func(time.Duration) {
		looks++
		*now = now.Add(awakeLook)
		handleSys(lay, sysRequest{Cmd: "ping", Awake: true})
		if looks == 24 {
			handleSys(lay, sysRequest{Cmd: "ping"})
		}
	})
	if tries != 2 {
		t.Fatalf("two tries in two minutes, got %d", tries)
	}
}
