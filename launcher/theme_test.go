package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func colorScheme2(t *testing.T, profile string) any {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(profile, "Default", "Preferences"))
	if err != nil {
		t.Fatal(err)
	}
	var prefs map[string]any
	if err := json.Unmarshal(b, &prefs); err != nil {
		t.Fatal(err)
	}
	theme, _ := prefs["browser"].(map[string]any)["theme"].(map[string]any)
	return theme["color_scheme2"]
}

// orOS's light or dark reaches the browser profile's colour mode before
// the next browser start (theme.go), for orOS's window and the Internet
// window, keeping the profile's other settings.
func TestThemeSeedsTheProfileColourMode(t *testing.T) {
	lay := portableLayout(t)
	profile := filepath.Join(lay.userFolder(), webProfile)
	if err := os.MkdirAll(filepath.Join(profile, "Default"), 0o700); err != nil {
		t.Fatal(err)
	}
	keep := `{"browser":{"theme":{"color_scheme2":0},"window_placement":{"left":1}},"intl":{"accept_languages":"el"}}`
	if err := os.WriteFile(filepath.Join(profile, "Default", "Preferences"), []byte(keep), 0o600); err != nil {
		t.Fatal(err)
	}

	// No theme from orOS yet: the profile stays as it is.
	seedColorScheme(profile)
	if v := colorScheme2(t, profile); v != float64(0) {
		t.Fatalf("without a theme the colour mode changed to %v", v)
	}

	if r := handleSys(lay, sysRequest{Cmd: "theme.set", Theme: "dark"}); r["ok"] != true {
		t.Fatal(r)
	}
	windowArgs(profile, appURL, nil)
	if v := colorScheme2(t, profile); v != float64(2) {
		t.Fatalf("dark orOS: color_scheme2 = %v, want 2", v)
	}
	b, _ := os.ReadFile(filepath.Join(profile, "Default", "Preferences"))
	var prefs map[string]any
	_ = json.Unmarshal(b, &prefs)
	if prefs["intl"].(map[string]any)["accept_languages"] != "el" || prefs["browser"].(map[string]any)["window_placement"] == nil {
		t.Fatalf("other settings lost: %s", b)
	}

	if r := handleSys(lay, sysRequest{Cmd: "theme.set", Theme: "light"}); r["ok"] != true {
		t.Fatal(r)
	}
	t.Setenv("OROS_PORTABLE_BROWSER", "/stick/browser/chrome")
	old := webStart
	webStart = func(string, ...string) error { return nil }
	defer func() { webStart = old }()
	if r := handleSys(lay, sysRequest{Cmd: "web.open"}); r["ok"] != true {
		t.Fatal(r)
	}
	if v := colorScheme2(t, profile); v != float64(1) {
		t.Fatalf("light orOS, Internet window: color_scheme2 = %v, want 1", v)
	}

	if r := handleSys(lay, sysRequest{Cmd: "theme.set", Theme: "purple"}); r["ok"] != false {
		t.Fatalf("an unknown theme was kept: %v", r)
	}
	if b, _ := os.ReadFile(filepath.Join(lay.userFolder(), themeFile)); string(b) != "light\n" {
		t.Fatalf("theme file %q", b)
	}
}
