package main

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// orOS's light or dark for the browser around it (theme.set; the System
// extension sends it when orOS loads and whenever the theme changes).
// Chromium draws its own windows, and offers the pages in them
// (prefers-color-scheme), in the colours of the computer's theme unless
// the profile's colour mode (Settings › Appearance › Mode, the pref
// browser.theme.color_scheme2: 0 the computer's, 1 light, 2 dark) says
// otherwise. So the Internet window (sysweb.go), which opens in the orOS
// window's profile, was light on a light Windows under a dark orOS
// (Chris 2026-11-29). The launcher keeps orOS's last theme next to the
// profile and writes the colour mode into the profile before a browser
// starts on it. A browser that is already running keeps its own copy of
// the settings (and writes it back), so a change of theme reaches the
// Internet window at the browser's next start. orOS USB has the desktop's
// colour scheme instead, which Chromium follows at once (oros-usb
// system/theme.go); there the launcher is not the System extension's host
// and never writes this.

const themeFile = "theme" // in the user folder: "light" or "dark"

// colorSchemePref: Chromium's ThemeService::BrowserColorScheme.
var colorSchemePref = map[string]int{"light": 1, "dark": 2}

func saveTheme(lay layout, theme string) error {
	if _, ok := colorSchemePref[theme]; !ok {
		return errors.New("unknown theme")
	}
	if b, err := os.ReadFile(filepath.Join(lay.userFolder(), themeFile)); err == nil && strings.TrimSpace(string(b)) == theme {
		return nil
	}
	if err := os.MkdirAll(lay.userFolder(), 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(lay.userFolder(), themeFile), []byte(theme+"\n"), 0o644)
}

// seedColorScheme writes orOS's last theme into the profile (in the user
// folder, next to the theme file) before a browser starts on it. Without
// a theme from orOS yet, the profile is left as it is.
func seedColorScheme(profile string) {
	b, err := os.ReadFile(filepath.Join(filepath.Dir(profile), themeFile))
	if err != nil {
		return
	}
	want, ok := colorSchemePref[strings.TrimSpace(string(b))]
	if !ok || profileInUse(profile) {
		return
	}
	err = editPrefs(profile, func(prefs map[string]any) bool {
		theme := child(child(prefs, "browser"), "theme")
		if theme["color_scheme2"] == json.Number(strconv.Itoa(want)) {
			return false
		}
		theme["color_scheme2"] = want
		return true
	})
	if err != nil {
		log.Printf("colour mode: %v", err)
	}
}
