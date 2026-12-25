//go:build windows

package main

// The Windows side of games.go: Steam's folder from the registry (else
// Program Files (x86)\Steam), Heroic's in %APPDATA%\heroic; Lutris is not
// on Windows. A game starts through ShellExecute with the program's own
// address (steam://, heroic://), which Windows hands to that program.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func localGameRoots() gameRoots {
	var r gameRoots
	var steam []string
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam`, registry.QUERY_VALUE); err == nil {
		if p, _, err := k.GetStringValue("SteamPath"); err == nil && p != "" {
			steam = append(steam, filepath.Clean(filepath.FromSlash(p)))
		}
		k.Close()
	}
	if pf := os.Getenv("ProgramFiles(x86)"); pf != "" {
		steam = append(steam, filepath.Join(pf, "Steam"))
	}
	seen := map[string]bool{}
	for _, p := range steam {
		if seen[strings.ToLower(p)] {
			continue
		}
		seen[strings.ToLower(p)] = true
		if st, err := os.Stat(filepath.Join(p, "steamapps")); err == nil && st.IsDir() {
			r.steam = append(r.steam, gameRoot{dir: p})
		}
	}
	if ad := os.Getenv("APPDATA"); ad != "" {
		if st, err := os.Stat(filepath.Join(ad, "heroic")); err == nil && st.IsDir() {
			r.heroic = append(r.heroic, gameRoot{dir: filepath.Join(ad, "heroic")})
		}
	}
	return r
}

var procShellExecuteGames = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteW")

func startGame(g pcGame) error {
	if !strings.HasPrefix(g.url, "steam://rungameid/") && !strings.HasPrefix(g.url, "heroic://launch?") {
		return errors.New("not a game address")
	}
	verb, _ := windows.UTF16PtrFromString("open")
	target, err := windows.UTF16PtrFromString(g.url)
	if err != nil {
		return err
	}
	ret, _, _ := procShellExecuteGames.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, 1)
	if ret <= 32 {
		return errors.New("the program for this game did not start")
	}
	return nil
}
