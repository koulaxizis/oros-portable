//go:build !windows

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestComputerGamesFoundInFlatpaksAndStartThroughThem(t *testing.T) {
	home := t.TempDir()
	writeT(t, filepath.Join(home, ".var", "app", flatpakSteam, ".local", "share", "Steam", "steamapps", "appmanifest_620.acf"), acf("620", "Portal 2", "4"))
	writeT(t, filepath.Join(home, ".config", "heroic", "gog_store", "installed.json"), `{"installed":[]}`)
	writeT(t, filepath.Join(home, ".var", "app", flatpakLutris, "data", "lutris", "games", "celeste-1700000000.yml"), "x")
	r := gameRootsIn(home)
	if len(r.steam) != 1 || r.steam[0].flatpak != flatpakSteam || len(r.heroic) != 1 || r.heroic[0].flatpak != "" || len(r.lutris) != 1 {
		t.Fatalf("%+v", r)
	}
	g := listGames(r)
	if len(g) != 2 {
		t.Fatalf("%+v", g)
	}
	for _, x := range g {
		argv, err := gameCommand(x)
		if err != nil {
			t.Fatal(err)
		}
		got := strings.Join(argv, " ")
		if got != "flatpak run "+flatpakLutris+" lutris:rungame/celeste" && got != "flatpak run "+flatpakSteam+" steam://rungameid/620" {
			t.Fatal(got)
		}
	}
	if argv, _ := gameCommand(pcGame{url: "heroic://launch?appName=a&runner=gog", flatpak: flatpakHeroic}); strings.Join(argv, " ") != "flatpak run "+flatpakHeroic+" --no-gui heroic://launch?appName=a&runner=gog" {
		t.Fatal(argv)
	}
	if argv, _ := gameCommand(pcGame{url: "steam://rungameid/1"}); strings.Join(argv, " ") != "xdg-open steam://rungameid/1" {
		t.Fatal(argv)
	}
	if _, err := gameCommand(pcGame{url: "file:///etc/passwd"}); err == nil {
		t.Fatal("any address")
	}
}
