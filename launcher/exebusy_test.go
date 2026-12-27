package main

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
)

// busyBrowser copies the fake browser (this test binary) to a file that is
// held open for writing, so starting it fails with ETXTBSY, as a chrome.exe
// held by the installer or a scan does on Windows. release lets it go.
func busyBrowser(t *testing.T, lay layout) (release func()) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("a program file held for writing fails with ETXTBSY on Linux")
	}
	src, err := os.Executable()
	must(t, err)
	in, err := os.Open(src)
	must(t, err)
	defer in.Close()
	exe := filepath.Join(lay.root, "busy-chrome")
	f, err := os.OpenFile(exe, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	must(t, err)
	_, err = io.Copy(f, in)
	must(t, err)
	t.Setenv("OROS_PORTABLE_BROWSER", exe)
	var once bool
	release = func() {
		if !once {
			once = true
			f.Close()
		}
	}
	t.Cleanup(release)
	return release
}

func TestExeBusyKnowsAHeldProgramFile(t *testing.T) {
	if exeBusy(nil) || exeBusy(os.ErrNotExist) {
		t.Fatal("a missing file or no error is not a busy file")
	}
	busy := syscall.ETXTBSY
	if runtime.GOOS == "windows" {
		busy = syscall.Errno(32) // ERROR_SHARING_VIOLATION
	}
	if !exeBusy(&os.PathError{Op: "fork/exec", Path: "chrome.exe", Err: busy}) {
		t.Fatal("a held program file must count as busy")
	}
}

// EXE-BUSY: a browser file that is busy (right after an update) is waited
// for; the window never moves to another browser and its profile.
func TestBusyBrowserFileIsWaitedFor(t *testing.T) {
	lay, logPath := fakeBrowserLay(t, "0")
	release := busyBrowser(t, lay)
	go func() { time.Sleep(700 * time.Millisecond); release() }()
	if err := startBrowser(lay, appURL); err != nil {
		t.Fatalf("startBrowser = %v, want the same browser once its file is free", err)
	}
	want := filepath.Join(lay.userFolder(), "profile")
	got := starts(t, logPath)
	if len(got) != 1 || got[0] != want {
		t.Fatalf("starts = %q, want one start on %q", got, want)
	}
}

func TestBrowserFileStillBusyGivesUpWithoutAnotherBrowser(t *testing.T) {
	for _, tc := range []struct {
		name  string
		start func(layout) error
	}{
		{"window", func(l layout) error { return launchBrowser(l, appURL) }},
		{"tray", func(l layout) error { return startBrowser(l, appURL) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lay, logPath := fakeBrowserLay(t, "0")
			busyBrowser(t, lay)
			profileWaitFor = time.Second
			err := tc.start(lay)
			if err == nil || err.Error() != errExeBusy().Error() {
				t.Fatalf("start = %v, want the still-updating error", err)
			}
			if _, err := os.Stat(logPath); err == nil {
				t.Fatalf("a browser started: %q", starts(t, logPath))
			}
			if _, err := os.Stat(filepath.Join(lay.userFolder(), "profile-system")); err == nil {
				t.Fatal("profile-system was made")
			}
		})
	}
}
