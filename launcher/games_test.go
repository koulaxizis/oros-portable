package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeT(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func acf(id, name, flags string) string {
	return "\"AppState\"\n{\n\t\"appid\"\t\t\"" + id + "\"\n\t\"name\"\t\t\"" + name + "\"\n\t\"StateFlags\"\t\t\"" + flags + "\"\n\t\"UserConfig\"\n\t{\n\t\t\"language\"\t\t\"english\"\n\t}\n}\n"
}

// A computer with Steam (two libraries, a tool, a download in progress),
// Heroic's four kinds and Lutris.
func fakeGamesHome(t *testing.T) (gameRoots, string) {
	steam := t.TempDir()
	lib2 := t.TempDir()
	writeT(t, filepath.Join(steam, "steamapps", "libraryfolders.vdf"), "\"libraryfolders\"\n{\n\t\"0\"\n\t{\n\t\t\"path\"\t\t\""+
		strings.ReplaceAll(steam, `\`, `\\`)+"\"\n\t}\n\t\"1\"\n\t{\n\t\t\"path\"\t\t\""+strings.ReplaceAll(lib2, `\`, `\\`)+"\"\n\t\t\"apps\"\n\t\t{\n\t\t\t\"620\"\t\t\"1\"\n\t\t}\n\t}\n}\n")
	writeT(t, filepath.Join(steam, "steamapps", "appmanifest_620.acf"), acf("620", "Portal 2", "4"))
	writeT(t, filepath.Join(steam, "steamapps", "appmanifest_1493710.acf"), acf("1493710", "Proton Experimental", "4"))
	writeT(t, filepath.Join(steam, "steamapps", "appmanifest_70.acf"), acf("70", "Half-Life", "1026"))
	writeT(t, filepath.Join(lib2, "steamapps", "appmanifest_504230.acf"), acf("504230", "Celeste", "4"))
	writeT(t, filepath.Join(steam, "appcache", "librarycache", "620", "library_600x900.jpg"), "\xFF\xD8\xFFjpeg")
	writeT(t, filepath.Join(steam, "appcache", "librarycache", "504230_library_600x900.jpg"), "not a picture")

	heroic := t.TempDir()
	writeT(t, filepath.Join(heroic, "legendaryConfig", "legendary", "installed.json"), `{"Fortnite":{"title":"Fortnite"},"bad app/../x":{"title":"Nope"}}`)
	writeT(t, filepath.Join(heroic, "gog_store", "installed.json"), `{"installed":[{"appName":"1207659723","install_path":"/games/Beneath a Steel Sky"},{"appName":"1","install_path":"/games/Untitled"}]}`)
	writeT(t, filepath.Join(heroic, "store_cache", "gog_library.json"), `{"games":[{"app_name":"1207659723","title":"Beneath a Steel Sky"}]}`)
	writeT(t, filepath.Join(heroic, "nile_config", "nile", "installed.json"), `[{"id":"amzn1.adg.product.x","path":"/games/Amazon Game"}]`)
	writeT(t, filepath.Join(heroic, "sideload_apps", "library.json"), `{"games":[{"app_name":"abc","title":"My Own","is_installed":true},{"app_name":"def","title":"Gone","is_installed":false}]}`)

	lutris := t.TempDir()
	writeT(t, filepath.Join(lutris, "super-tux-kart-1700000000.yml"), "game:\n  exe: x\n")
	writeT(t, filepath.Join(lutris, "notes.yml"), "x")
	return gameRoots{
		steam:  []gameRoot{{dir: steam, flatpak: "com.valvesoftware.Steam"}},
		heroic: []gameRoot{{dir: heroic}},
		lutris: []gameRoot{{dir: lutris}},
	}, steam
}

func TestComputerGamesAreListedFromTheirPrograms(t *testing.T) {
	roots, _ := fakeGamesHome(t)
	got := listGames(roots)
	var names []string
	byID := map[string]pcGame{}
	for _, g := range got {
		names = append(names, g.ID+"="+g.Name)
		byID[g.ID] = g
	}
	want := []string{
		"heroic:nile:amzn1.adg.product.x=Amazon Game",
		"heroic:gog:1207659723=Beneath a Steel Sky",
		"steam:504230=Celeste",
		"heroic:legendary:Fortnite=Fortnite",
		"heroic:sideload:abc=My Own",
		"steam:620=Portal 2",
		"lutris:super-tux-kart=Super Tux Kart",
		"heroic:gog:1=Untitled",
	}
	if strings.Join(names, "\n") != strings.Join(want, "\n") {
		t.Fatalf("list:\n%s\nwant:\n%s", strings.Join(names, "\n"), strings.Join(want, "\n"))
	}
	if u := byID["steam:620"].url; u != "steam://rungameid/620" || !byID["steam:620"].Has {
		t.Fatalf("steam: %+v", byID["steam:620"])
	}
	if u := byID["heroic:gog:1207659723"].url; u != "heroic://launch?appName=1207659723&runner=gog" {
		t.Fatal(u)
	}
	if u := byID["lutris:super-tux-kart"].url; u != "lutris:rungame/super-tux-kart" {
		t.Fatal(u)
	}
}

func gamesReq(method, target, body string, ck *http.Cookie, hdr bool) *http.Request {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	if ck != nil {
		r.AddCookie(ck)
	}
	if hdr {
		r.Header.Set("X-Oros-Games", "1")
	}
	return r
}

func TestComputerGamesStartOnlyFromOrOSAndFromTheList(t *testing.T) {
	roots, _ := fakeGamesHome(t)
	var started []string
	a := newGamesAPI()
	a.roots = func() gameRoots { return roots }
	a.start = func(g pcGame) error { started = append(started, g.url); return nil }
	clock := time.Unix(1000, 0)
	a.now = func() time.Time { return clock }
	ck := &http.Cookie{Name: gamesCookie, Value: a.token}

	do := func(r *http.Request) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		return w
	}
	// no cookie, another site, wrong cookie
	if w := do(gamesReq("GET", gamesPath, "", nil, false)); w.Code != 403 {
		t.Fatal("no cookie", w.Code)
	}
	r := gamesReq("GET", gamesPath, "", ck, false)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	if w := do(r); w.Code != 403 {
		t.Fatal("cross-site", w.Code)
	}
	if w := do(gamesReq("GET", gamesPath, "", &http.Cookie{Name: gamesCookie, Value: "x"}, false)); w.Code != 403 {
		t.Fatal("wrong cookie", w.Code)
	}
	w := do(gamesReq("GET", gamesPath, "", ck, false))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"name":"Portal 2"`) || strings.Contains(w.Body.String(), "rungameid") {
		t.Fatal("list", w.Code, w.Body.String())
	}
	// POST needs the header; an id not in the list starts nothing
	if w := do(gamesReq("POST", gamesPath, `{"id":"steam:620"}`, ck, false)); w.Code != 403 {
		t.Fatal("no header", w.Code)
	}
	if w := do(gamesReq("POST", gamesPath, `{"id":"steam:999"}`, ck, true)); w.Code != 404 {
		t.Fatal("not listed", w.Code)
	}
	if w := do(gamesReq("POST", gamesPath, `{"id":"steam:620;rm"}`, ck, true)); w.Code != 404 {
		t.Fatal("bad id", w.Code)
	}
	if w := do(gamesReq("POST", gamesPath, `{"id":"steam:620"}`, ck, true)); w.Code != 200 {
		t.Fatal("start", w.Code, w.Body.String())
	}
	// a second click at once does not start it twice
	if w := do(gamesReq("POST", gamesPath, `{"id":"steam:620"}`, ck, true)); w.Code != 429 {
		t.Fatal("twice", w.Code)
	}
	clock = clock.Add(3 * time.Second)
	if w := do(gamesReq("POST", gamesPath, `{"id":"heroic:gog:1207659723"}`, ck, true)); w.Code != 200 {
		t.Fatal("heroic", w.Code)
	}
	if strings.Join(started, " ") != "steam://rungameid/620 heroic://launch?appName=1207659723&runner=gog" {
		t.Fatal(started)
	}
	// covers: only a real picture
	w = do(gamesReq("GET", gamesPath+"?cover=steam:620", "", ck, false))
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/jpeg" || !bytes.HasPrefix(w.Body.Bytes(), []byte{0xFF, 0xD8}) {
		t.Fatal("cover", w.Code)
	}
	if w := do(gamesReq("GET", gamesPath+"?cover=steam:504230", "", ck, false)); w.Code != 404 {
		t.Fatal("not a picture", w.Code)
	}
}
