package main

import (
	"errors"
	"strings"
	"testing"
)

func doctorByID(c []doctorCheck) map[string]doctorCheck {
	m := map[string]doctorCheck{}
	for _, x := range c {
		m[x.ID] = x
	}
	return m
}

func TestDoctorHealthyComputerNeedsNoRepair(t *testing.T) {
	c := doctorChecks(doctorInput{Version: "11.16.00", Serving: true, ProfileBytes: 80 << 20, GateWanted: true, GateRunning: true,
		DriveHere: true, DriveSettings: true, Drive: driveSummary{V: 1, State: "ok", SignedIn: true, Unlocked: true},
		BridgeHere: true, BridgeUp: true})
	for _, x := range c {
		if x.Level != "ok" {
			t.Errorf("%s: %s %q", x.ID, x.Level, x.Text)
		}
	}
	if f := doctorFixes(c); len(f) != 0 {
		t.Fatalf("fixes %v", f)
	}
	if !strings.Contains(doctorText(c), "✓ orOS 11.16.00 is installed") && !strings.Contains(doctorText(c), "11.16.00") {
		t.Fatalf("text %q", doctorText(c))
	}
}

// 2026-12-25 cause 2: the window opened in the system browser's profile.
func TestDoctorSeesAnOrOSWindowInTheOtherProfile(t *testing.T) {
	m := doctorByID(doctorChecks(doctorInput{Version: "1", Serving: true, ProfileBytes: 4 << 10, SystemBytes: 90 << 20}))
	if m["profile"].Level != "warn" || m["profile"].Fix != "" {
		t.Fatalf("%+v", m["profile"])
	}
	m = doctorByID(doctorChecks(doctorInput{Version: "1", Serving: true, ProfileBytes: 4 << 10}))
	if m["profile"].Level != "ok" {
		t.Fatalf("a fresh orOS with no other profile is fine: %+v", m["profile"])
	}
	m = doctorByID(doctorChecks(doctorInput{Version: "1", ProfileErr: errors.New("operation not permitted")}))
	if m["profile"].Level != "bad" {
		t.Fatalf("%+v", m["profile"])
	}
}

func TestDoctorRepairsOnlyWhatIsNotRunning(t *testing.T) {
	c := doctorChecks(doctorInput{Version: "", Serving: false, ProfileBytes: 50 << 20, GateWanted: true,
		DriveHere: true, DriveSettings: true, DriveErr: errDriveOff, BridgeHere: true})
	m := doctorByID(c)
	if m["files"].Level != "bad" || m["server"].Fix == "" || m["drive"].Fix == "" || m["bridge"].Fix == "" || m["gate"].Level != "warn" {
		t.Fatalf("%+v", c)
	}
	if len(doctorFixes(c)) != 3 {
		t.Fatalf("fixes %v", doctorFixes(c))
	}
	// Drive not set up: nothing to start; no Drive, no Bridge: no line.
	m = doctorByID(doctorChecks(doctorInput{Version: "1", Serving: true, DriveHere: true, DriveErr: errDriveOff}))
	if m["drive"].Level != "off" || m["drive"].Fix != "" {
		t.Fatalf("%+v", m["drive"])
	}
	if _, ok := doctorByID(doctorChecks(doctorInput{Version: "1"}))["bridge"]; ok {
		t.Fatal("no bridge line without a bridge")
	}
	// held deletions in Drive are worth a look
	m = doctorByID(doctorChecks(doctorInput{Version: "1", DriveHere: true, Drive: driveSummary{V: 1, State: "ok", SignedIn: true, Unlocked: true, Held: 60}}))
	if m["drive"].Level != "warn" {
		t.Fatalf("%+v", m["drive"])
	}
}
