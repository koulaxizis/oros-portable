package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestMain lets the test binary stand in for a browser: with
// OROS_FAKE_BROWSER_LOG set it appends its --user-data-dir to that file
// and exits with the code listed for that start in OROS_FAKE_BROWSER_CODES
// ("21,0": the first start exits 21, the second 0; the last code repeats).
func TestMain(m *testing.M) {
	if logPath := os.Getenv("OROS_FAKE_BROWSER_LOG"); logPath != "" {
		os.Exit(fakeChromium(logPath))
	}
	os.Exit(m.Run())
}

func fakeChromium(logPath string) int {
	profile := ""
	for _, a := range os.Args[1:] {
		if strings.HasPrefix(a, "--user-data-dir=") {
			profile = strings.TrimPrefix(a, "--user-data-dir=")
		}
	}
	old, _ := os.ReadFile(logPath)
	n := 0
	if len(old) > 0 {
		n = strings.Count(string(old), "\n")
	}
	_ = os.WriteFile(logPath, append(old, []byte(profile+"\n")...), 0o600)
	codes := strings.Split(os.Getenv("OROS_FAKE_BROWSER_CODES"), ",")
	if n >= len(codes) {
		n = len(codes) - 1
	}
	code, _ := strconv.Atoi(codes[n])
	return code
}

func fakeBrowserLay(t *testing.T, codes string) (layout, string) {
	t.Helper()
	d := t.TempDir()
	exe, err := os.Executable()
	must(t, err)
	logPath := filepath.Join(d, "starts.log")
	t.Setenv("OROS_PORTABLE_BROWSER", exe)
	t.Setenv("OROS_FAKE_BROWSER_LOG", logPath)
	t.Setenv("OROS_FAKE_BROWSER_CODES", codes)
	t.Setenv("OROS_NO_GATE_HOST", "1")
	old := profileWaitFor
	profileWaitFor = 2 * time.Second
	t.Cleanup(func() { profileWaitFor = old })
	return layout{root: d, data: d, updates: d}, logPath
}

func starts(t *testing.T, logPath string) []string {
	t.Helper()
	b, err := os.ReadFile(logPath)
	must(t, err)
	return strings.Fields(strings.TrimSpace(string(b)))
}

// EMPTY-PROFILE: a profile in use (Chromium exit 21) is waited for; the
// window never moves to another browser's profile.
func TestProfileInUseNeverFallsBackToAnotherProfile(t *testing.T) {
	lay, logPath := fakeBrowserLay(t, "21")
	err := launchBrowser(lay, appURL)
	if err == nil || err.Error() != errProfileBusy().Error() {
		t.Fatalf("launchBrowser = %v, want the profile-busy error", err)
	}
	want := filepath.Join(lay.userFolder(), "profile")
	got := starts(t, logPath)
	if len(got) != 2 {
		t.Fatalf("starts = %q, want the same browser twice", got)
	}
	for _, p := range got {
		if p != want {
			t.Fatalf("a start used profile %q, want only %q", p, want)
		}
	}
}

func TestStartBrowserRetriesTheSameProfileAfterItIsFree(t *testing.T) {
	lay, logPath := fakeBrowserLay(t, "21,0")
	if err := startBrowser(lay, appURL); err != nil {
		t.Fatalf("startBrowser = %v", err)
	}
	want := filepath.Join(lay.userFolder(), "profile")
	got := starts(t, logPath)
	if len(got) != 2 || got[0] != want || got[1] != want {
		t.Fatalf("starts = %q, want %q twice", got, want)
	}
}

func TestStartBrowserProfileStillBusy(t *testing.T) {
	lay, logPath := fakeBrowserLay(t, "21")
	err := startBrowser(lay, appURL)
	if err == nil || err.Error() != errProfileBusy().Error() {
		t.Fatalf("startBrowser = %v, want the profile-busy error", err)
	}
	if got := starts(t, logPath); len(got) != 2 {
		t.Fatalf("starts = %q, want 2", got)
	}
}
