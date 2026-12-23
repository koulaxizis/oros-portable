//go:build !windows

package main

// The Linux side of games.go (macOS best effort: only what is in the same
// places). Native programs keep their files in the home folder, the
// Flatpaks (orOS USB installs Steam, Heroic and Lutris from Flathub) under
// ~/.var/app/<id>. A game starts through the program's Flatpak when it
// came from one, else through xdg-open, which hands the address to the
// program that registered it.

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	flatpakSteam  = "com.valvesoftware.Steam"
	flatpakHeroic = "com.heroicgameslauncher.hgl"
	flatpakLutris = "net.lutris.Lutris"
)

func localGameRoots() gameRoots { h, _ := os.UserHomeDir(); return gameRootsIn(h) }

func gameRootsIn(home string) gameRoots {
	var r gameRoots
	if home == "" {
		return r
	}
	isDir := func(p string) bool { st, err := os.Stat(p); return err == nil && st.IsDir() }
	seen := map[string]bool{}
	for _, c := range []gameRoot{
		{dir: filepath.Join(home, ".local", "share", "Steam")},
		{dir: filepath.Join(home, ".steam", "steam")},
		{dir: filepath.Join(home, ".var", "app", flatpakSteam, ".local", "share", "Steam"), flatpak: flatpakSteam},
		{dir: filepath.Join(home, ".var", "app", flatpakSteam, "data", "Steam"), flatpak: flatpakSteam},
	} {
		if !isDir(filepath.Join(c.dir, "steamapps")) {
			continue
		}
		real, err := filepath.EvalSymlinks(c.dir)
		if err != nil || seen[real] {
			continue
		}
		seen[real] = true
		r.steam = append(r.steam, c)
	}
	for _, c := range []gameRoot{
		{dir: filepath.Join(home, ".config", "heroic")},
		{dir: filepath.Join(home, ".var", "app", flatpakHeroic, "config", "heroic"), flatpak: flatpakHeroic},
	} {
		if isDir(c.dir) {
			r.heroic = append(r.heroic, c)
		}
	}
	for _, c := range []gameRoot{
		{dir: filepath.Join(home, ".config", "lutris", "games")},
		{dir: filepath.Join(home, ".local", "share", "lutris", "games")},
		{dir: filepath.Join(home, ".var", "app", flatpakLutris, "config", "lutris", "games"), flatpak: flatpakLutris},
		{dir: filepath.Join(home, ".var", "app", flatpakLutris, "data", "lutris", "games"), flatpak: flatpakLutris},
	} {
		if isDir(c.dir) {
			r.lutris = append(r.lutris, c)
		}
	}
	return r
}

// gameCommand: the program and its arguments that start g.
func gameCommand(g pcGame) ([]string, error) {
	ok := strings.HasPrefix(g.url, "steam://rungameid/") || strings.HasPrefix(g.url, "heroic://launch?") ||
		strings.HasPrefix(g.url, "lutris:rungame/")
	if !ok {
		return nil, errors.New("not a game address")
	}
	switch g.flatpak {
	case flatpakSteam, flatpakLutris:
		return []string{"flatpak", "run", g.flatpak, g.url}, nil
	case flatpakHeroic:
		return []string{"flatpak", "run", g.flatpak, "--no-gui", g.url}, nil
	case "":
		return []string{"xdg-open", g.url}, nil
	}
	return nil, errors.New("unknown program")
}

func startGame(g pcGame) error {
	argv, err := gameCommand(g)
	if err != nil {
		return err
	}
	bin, err := exec.LookPath(argv[0])
	if err != nil {
		return err
	}
	cmd := exec.Command(bin, argv[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
	if err := cmd.Start(); err != nil {
		return err
	}
	// The program goes on alone; reap it so it leaves no zombie.
	go func() { _ = cmd.Wait() }()
	return nil
}
