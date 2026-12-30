package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
)

// Window placement (orOS Bible "Quick window"). Chromium keeps the size,
// place and maximised state of an --app window in the profile under a
// name made from the address without its fragment ("localhost_/"), and
// --start-maximized would maximise every app window of that browser,
// the small one too. So:
//   - the small window has an address of its own (quickPath, which the
//     server sends on to "/"), so its size never becomes the main
//     window's and a maximised main window does not maximise it;
//   - before a browser starts on the profile (for either window), the
//     main window's saved placement is marked maximised (seedMaximized),
//     so it opens maximised every time, also when the small window was
//     open first and the browser hands the main window to itself;
//   - the small window opens centred on the screen: where the launcher
//     knows the work area (Windows) it passes --window-position, and the
//     orOS page centres "#quick-win" itself everywhere else.

const (
	quickPath = "/__oros-quick"
	quickW    = 640
	quickH    = 460
	// mainPlacement and quickPlacement are Chromium's names for the
	// two windows (GenerateApplicationNameFromURL: host + "_" + path).
	mainPlacement  = "localhost_/"
	quickPlacement = "localhost_" + quickPath
)

// quickArgs: the size of the small window (px at 100% scale) and, where
// the work area is known, the place that centres it.
func quickArgs() []string {
	args := []string{fmt.Sprintf("--window-size=%d,%d", quickW, quickH)}
	if x, y, w, h, ok := workArea(); ok {
		args = append(args, fmt.Sprintf("--window-position=%d,%d", x+(w-quickW)/2, y+(h-quickH)/2))
	}
	return args
}

// windowArgs prepares the profile for the window at url: the main
// window is marked maximised while no browser holds the profile (a
// running browser keeps its own copy and writes it back).
func windowArgs(profile, url string, extra []string) []string {
	// A window and the background orOS cannot share the profile: the
	// background one goes first (gatehost.go).
	gateHostYield(filepath.Dir(profile))
	url = gateHostURL(filepath.Dir(profile), url)
	if !profileInUse(profile) {
		if err := seedMaximized(profile); err != nil {
			log.Printf("window placement: %v", err)
		}
	}
	seedNoSaving(profile)
	seedColorScheme(profile) // orOS's light or dark (theme.go)
	return browserArgs(profile, url, append(append([]string{}, awakeArgs...), extra...)...)
}

// awakeArgs (GATE-BACK, Γλαρόλυκοι 2026-12-26): an orOS window behind
// others or minimised is slowed down by Chromium (timers once a minute,
// low priority), so orOS Gate's calls to it timed out after 25 s
// (studio_import). The window is kept awake like the background orOS
// (gateHostArgs): it answers Claude and applies waiting changes at full
// speed while the owner works in another program. Flags of the browser
// process, so a window the same browser opens later gets them too.
var awakeArgs = []string{
	"--disable-background-timer-throttling",
	"--disable-renderer-backgrounding",
	"--disable-backgrounding-occluded-windows",
}

// restored: the size the main window takes when it is un-maximised and
// no larger one was saved (Chromium fits it to the screen).
var restored = map[string]any{"left": 40, "top": 30, "right": 1240, "bottom": 830}

// seedMaximized sets maximized=true in the main window's saved placement
// in <profile>/Default/Preferences, keeping every other setting. Chromium
// uses the placement only with all four bounds, so a missing or small one
// (the small window's, saved by orOS Portable 0.3.0 under the same name)
// gets the restored size.
func seedMaximized(profile string) error {
	return editPrefs(profile, func(prefs map[string]any) bool {
		browser := child(prefs, "browser")
		places := child(browser, "app_window_placement")
		place := child(places, mainPlacement)
		if place["maximized"] == true && wideEnough(place) {
			return false
		}
		if !wideEnough(place) {
			for k, v := range restored {
				place[k] = v
			}
		}
		place["maximized"] = true
		return true
	})
}

// noSaving: the browser never offers to save passwords, addresses or
// cards (orOS Bible "Passwords"; the "Save password?" bubble appeared over
// the vault passphrase). orOS Passwords keeps logins, in the orOS window
// and, through the orOS add-on, in the Internet window. Chromium's names:
// credentials_enable_service ("Offer to save passwords"),
// credentials_enable_autosignin, profile.password_manager_enabled (the
// older name) and autofill.profile_enabled / autofill.credit_card_enabled.
// orOS USB sets the same through its managed policy (PasswordManagerEnabled,
// AutofillAddressEnabled, AutofillCreditCardEnabled).
var noSaving = [][2]string{
	{"", "credentials_enable_service"},
	{"", "credentials_enable_autosignin"},
	{"profile", "password_manager_enabled"},
	{"autofill", "profile_enabled"},
	{"autofill", "credit_card_enabled"},
}

// seedNoSaving turns the saving off in the profile before a browser starts
// on it, every time, so a profile from an older orOS Portable gets it too.
// A running browser keeps its own copy and is left alone.
func seedNoSaving(profile string) {
	if profileInUse(profile) {
		return
	}
	err := editPrefs(profile, func(prefs map[string]any) bool {
		changed := false
		for _, k := range noSaving {
			m := prefs
			if k[0] != "" {
				m = child(prefs, k[0])
			}
			if m[k[1]] != false {
				m[k[1]] = false
				changed = true
			}
		}
		return changed
	})
	if err != nil {
		log.Printf("password saving: %v", err)
	}
}

// editPrefs reads <profile>/Default/Preferences (or starts an empty one),
// lets edit change it and writes it back when edit reports a change,
// keeping every other setting. A file it cannot read is never overwritten.
func editPrefs(profile string, edit func(map[string]any) bool) error {
	file := filepath.Join(profile, "Default", "Preferences")
	prefs := map[string]any{}
	b, err := os.ReadFile(file)
	switch {
	case err == nil:
		d := json.NewDecoder(bytes.NewReader(b))
		d.UseNumber()
		if err := d.Decode(&prefs); err != nil {
			return fmt.Errorf("%s: %v", file, err) // never overwrite what we cannot read
		}
	case !os.IsNotExist(err):
		return err
	}
	if !edit(prefs) {
		return nil
	}
	out, err := json.Marshal(prefs)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	tmp := file + ".oros-tmp"
	if err := os.WriteFile(tmp, out, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}

// child returns m[key] as a map, making it (or replacing a non-map).
func child(m map[string]any, key string) map[string]any {
	if c, ok := m[key].(map[string]any); ok {
		return c
	}
	c := map[string]any{}
	m[key] = c
	return c
}

// wideEnough: the saved bounds exist and are larger than the small window.
func wideEnough(place map[string]any) bool {
	n := map[string]int64{}
	for _, k := range []string{"left", "top", "right", "bottom"} {
		v, ok := place[k].(json.Number)
		if !ok {
			if i, isInt := place[k].(int); isInt {
				n[k] = int64(i)
				continue
			}
			return false
		}
		i, err := v.Int64()
		if err != nil {
			return false
		}
		n[k] = i
	}
	return n["right"]-n["left"] > quickW+100 && n["bottom"]-n["top"] > quickH+100
}
