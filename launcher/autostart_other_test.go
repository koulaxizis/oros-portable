//go:build !windows && !darwin

package main

import (
	"os"
	"strings"
	"testing"
)

func TestAutostartEntry(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if autostartOn() {
		t.Fatal("off by default")
	}
	must(t, setAutostart(true, `/home/u/My "Apps"/$orOS.AppImage`))
	if !autostartOn() {
		t.Fatal("not on")
	}
	p, _ := autostartFile()
	b, err := os.ReadFile(p)
	must(t, err)
	if !strings.Contains(string(b), `Exec="/home/u/My \\"Apps\\"/\\$orOS.AppImage" tray`) {
		t.Fatalf("Exec line:\n%s", b)
	}
	must(t, setAutostart(false, ""))
	if autostartOn() {
		t.Fatal("still on")
	}
	must(t, setAutostart(false, "")) // nothing to remove is fine
}
