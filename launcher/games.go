package main

// Computer games in orOS's Game Center (orOS PCGAMES-1, profiles study
// wave 7D, Chris 2026-12-21). The Game Center's "Computer games" shelf
// lists the games installed on this computer by Steam, Heroic (GOG, Epic,
// Amazon and its own added games) and Lutris, and starts one through its
// own program. orOS USB runs this launcher too, so the stick and orOS
// Portable / the desktop apps share it.
//
//   - GET  /__oros/games           {"ok": true, "games": [{id, name, from}]}
//     The list is read from the programs' own files, read only, at most
//     gamesMax games and gamesFileMax bytes a file. Nothing is written.
//   - GET  /__oros/games?cover=<id> Steam's own cover picture (its library
//     cache on this computer), image/jpeg or image/png, at most 4 MB.
//   - POST /__oros/games  {"id": "steam:620"} with X-Oros-Games: 1 starts
//     the game: the address is built here from the list just read (never
//     from the request), steam://rungameid/<n>,
//     heroic://launch?appName=<a>&runner=<r> or lutris:rungame/<slug>, and
//     handed to the program (flatpak run for a Flatpak, else the system's
//     handler: xdg-open, ShellExecute on Windows).
//
// Only orOS's own pages: a cookie set on orOS's pages (HttpOnly,
// SameSite=Strict, Path=/__oros/games), same origin, and for POST our
// header too (a CORS preflight this server never allows).
//
// Tools Steam lists as apps (Proton, the Steam Linux Runtime, the
// redistributables) are left out. itch is not read yet: its list is a
// SQLite database and this launcher has no SQLite.

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	gamesPath     = "/__oros/games"
	gamesCookie   = "oros_games"
	gamesMax      = 2000
	gamesFileMax  = 4 << 20
	gamesCoverMax = 4 << 20
	gamesNameMax  = 120
)

// pcGame is one installed game.
type pcGame struct {
	ID   string `json:"id"`   // "steam:620", "heroic:gog:1207659723", "lutris:celeste"
	Name string `json:"name"` // as the program shows it
	From string `json:"from"` // steam | heroic | lutris
	Has  bool   `json:"cover,omitempty"`

	url     string // the address that starts it
	flatpak string // the program's Flatpak id, "" when it is not one
	cover   string // the cover picture on this computer
}

// gameRoots: where the programs keep their files on this computer.
type gameRoots struct {
	steam  []gameRoot // Steam folders (each with steamapps/)
	heroic []gameRoot // Heroic's config folder
	lutris []gameRoot // Lutris's games/ folder (its .yml game files)
}

type gameRoot struct {
	dir     string
	flatpak string
}

var (
	gamesAppID  = regexp.MustCompile(`^[0-9]{1,10}$`)
	gamesAppTok = regexp.MustCompile(`^[A-Za-z0-9._-]{1,80}$`)
	gamesSlug   = regexp.MustCompile(`^([a-z0-9][a-z0-9-]{0,79}?)-[0-9]{6,}$`)
	gamesIDRE   = regexp.MustCompile(`^(steam|heroic|lutris):[A-Za-z0-9:._-]{1,100}$`)
)

// Steam's tools, which are apps in its library but no games.
var steamTools = map[string]bool{
	"228980":  true, // Steamworks Common Redistributables
	"1070560": true, // Steam Linux Runtime 1.0 (scout)
	"1391110": true, // Steam Linux Runtime 2.0 (soldier)
	"1628350": true, // Steam Linux Runtime 3.0 (sniper)
	"1493710": true, // Proton Experimental
	"2180100": true, // Proton Hotfix
	"1826330": true, // Proton EasyAntiCheat Runtime
	"1161040": true, // Proton BattlEye Runtime
	"250820":  true, // SteamVR
}

func steamTool(id, name string) bool {
	if steamTools[id] {
		return true
	}
	return strings.HasPrefix(name, "Proton ") || strings.HasPrefix(name, "Steam Linux Runtime") ||
		strings.HasPrefix(name, "Steamworks ")
}

// ---------- reading ----------

func gameFile(p string) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return nil, errors.New("not a file")
	}
	if st.Size() > gamesFileMax {
		return nil, errors.New("too big")
	}
	return io.ReadAll(io.LimitReader(f, gamesFileMax))
}

// vdf reads Valve's KeyValues text (appmanifest_*.acf, libraryfolders.vdf)
// into nested maps. Keys are lower-cased; values stay as written.
func vdf(b []byte) map[string]any {
	toks := vdfTokens(b)
	i := 0
	var block func() map[string]any
	block = func() map[string]any {
		m := map[string]any{}
		for i < len(toks) {
			t := toks[i]
			if t == "}" {
				i++
				return m
			}
			i++
			if i >= len(toks) {
				return m
			}
			k := strings.ToLower(t)
			if toks[i] == "{" {
				i++
				m[k] = block()
			} else if toks[i] == "}" {
				continue
			} else {
				m[k] = toks[i]
				i++
			}
		}
		return m
	}
	return block()
}

func vdfTokens(b []byte) []string {
	var out []string
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 64<<10), gamesFileMax)
	for sc.Scan() {
		line := sc.Text()
		for j := 0; j < len(line); {
			c := line[j]
			switch {
			case c == '"':
				var sb strings.Builder
				j++
				for j < len(line) && line[j] != '"' {
					if line[j] == '\\' && j+1 < len(line) {
						j++
					}
					sb.WriteByte(line[j])
					j++
				}
				j++
				out = append(out, sb.String())
			case c == '{' || c == '}':
				out = append(out, string(c))
				j++
			case c == '/' && j+1 < len(line) && line[j+1] == '/':
				j = len(line)
			default:
				j++
			}
		}
		if len(out) > 200000 {
			break
		}
	}
	return out
}

func vstr(m map[string]any, k string) string { s, _ := m[k].(string); return s }
func vmap(m map[string]any, k string) map[string]any {
	v, _ := m[k].(map[string]any)
	return v
}

func gameName(s string) string {
	s = oneLine(strings.TrimSpace(s))
	if len([]rune(s)) > gamesNameMax {
		s = string([]rune(s)[:gamesNameMax])
	}
	return s
}

// steamGames lists the games of every Steam library of a Steam folder.
func steamGames(root gameRoot) []pcGame {
	libs := []string{root.dir}
	if b, err := gameFile(filepath.Join(root.dir, "steamapps", "libraryfolders.vdf")); err == nil {
		top := vmap(vdf(b), "libraryfolders")
		for _, v := range top {
			if lm, ok := v.(map[string]any); ok {
				if p := vstr(lm, "path"); p != "" && filepath.IsAbs(p) {
					libs = append(libs, p)
				}
			}
		}
	}
	seenLib := map[string]bool{}
	var out []pcGame
	for _, lib := range libs {
		real, err := filepath.EvalSymlinks(lib)
		if err != nil || seenLib[real] {
			continue
		}
		seenLib[real] = true
		files, _ := filepath.Glob(filepath.Join(lib, "steamapps", "appmanifest_*.acf"))
		for _, f := range files {
			b, err := gameFile(f)
			if err != nil {
				continue
			}
			st := vmap(vdf(b), "appstate")
			id, name := vstr(st, "appid"), gameName(vstr(st, "name"))
			if !gamesAppID.MatchString(id) || name == "" || steamTool(id, name) {
				continue
			}
			// StateFlags 4: fully installed (not only being downloaded)
			if fl := vstr(st, "stateflags"); fl != "" && atoiSafe(fl)&4 == 0 {
				continue
			}
			g := pcGame{ID: "steam:" + id, Name: name, From: "steam",
				url: "steam://rungameid/" + id, flatpak: root.flatpak}
			g.cover = steamCover(root.dir, id)
			g.Has = g.cover != ""
			out = append(out, g)
		}
	}
	return out
}

func atoiSafe(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' || n > 1<<24 {
			return 0
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// steamCover: Steam's portrait cover in its library cache (old layout
// "<id>_library_600x900.jpg", newer "<id>/library_600x900.jpg").
func steamCover(dir, id string) string {
	base := filepath.Join(dir, "appcache", "librarycache")
	for _, p := range []string{
		filepath.Join(base, id+"_library_600x900.jpg"),
		filepath.Join(base, id, "library_600x900.jpg"),
		filepath.Join(base, id, "library_capsule.jpg"),
	} {
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() && st.Size() > 0 && st.Size() <= gamesCoverMax {
			return p
		}
	}
	return ""
}

// heroicGames lists what Heroic installed: Epic (legendary), GOG, Amazon
// (nile) and the games added to it by hand (sideload).
func heroicGames(root gameRoot) []pcGame {
	var out []pcGame
	add := func(runner, app, name string) {
		if !gamesAppTok.MatchString(app) || name == "" {
			return
		}
		q := url.Values{"appName": {app}, "runner": {runner}}
		out = append(out, pcGame{ID: "heroic:" + runner + ":" + app, Name: name, From: "heroic",
			url: "heroic://launch?" + q.Encode(), flatpak: root.flatpak})
	}
	// Epic: legendary's installed.json, {"<app>": {"title": …}}
	if b, err := gameFile(filepath.Join(root.dir, "legendaryConfig", "legendary", "installed.json")); err == nil {
		var m map[string]struct {
			Title string `json:"title"`
		}
		if json.Unmarshal(b, &m) == nil {
			for app, v := range m {
				add("legendary", app, gameName(v.Title))
			}
		}
	}
	// GOG: gog_store/installed.json {"installed": [{appName, install_path}]},
	// titles from the library cache when it is there.
	gogTitles := heroicTitles(filepath.Join(root.dir, "store_cache", "gog_library.json"))
	if b, err := gameFile(filepath.Join(root.dir, "gog_store", "installed.json")); err == nil {
		var v struct {
			Installed []struct {
				AppName string `json:"appName"`
				Path    string `json:"install_path"`
			} `json:"installed"`
		}
		if json.Unmarshal(b, &v) == nil {
			for _, g := range v.Installed {
				name := gogTitles[g.AppName]
				if name == "" {
					name = filepath.Base(filepath.Clean(g.Path))
				}
				add("gog", g.AppName, gameName(name))
			}
		}
	}
	// Amazon: nile_config/nile/installed.json [{id, path}]
	if b, err := gameFile(filepath.Join(root.dir, "nile_config", "nile", "installed.json")); err == nil {
		var v []struct {
			ID   string `json:"id"`
			Path string `json:"path"`
		}
		if json.Unmarshal(b, &v) == nil {
			titles := heroicTitles(filepath.Join(root.dir, "store_cache", "nile_library.json"))
			for _, g := range v {
				name := titles[g.ID]
				if name == "" {
					name = filepath.Base(filepath.Clean(g.Path))
				}
				add("nile", g.ID, gameName(name))
			}
		}
	}
	// Added by hand: sideload_apps/library.json {"games": [{app_name, title, is_installed}]}
	if b, err := gameFile(filepath.Join(root.dir, "sideload_apps", "library.json")); err == nil {
		var v struct {
			Games []struct {
				App       string `json:"app_name"`
				Title     string `json:"title"`
				Installed bool   `json:"is_installed"`
			} `json:"games"`
		}
		if json.Unmarshal(b, &v) == nil {
			for _, g := range v.Games {
				if g.Installed {
					add("sideload", g.App, gameName(g.Title))
				}
			}
		}
	}
	return out
}

// heroicTitles reads a Heroic library cache ({"games": [{app_name, title}]}).
func heroicTitles(p string) map[string]string {
	t := map[string]string{}
	b, err := gameFile(p)
	if err != nil {
		return t
	}
	var v struct {
		Games []struct {
			App   string `json:"app_name"`
			Title string `json:"title"`
		} `json:"games"`
	}
	if json.Unmarshal(b, &v) == nil {
		for _, g := range v.Games {
			t[g.App] = g.Title
		}
	}
	return t
}

// lutrisGames: Lutris keeps one "<slug>-<time>.yml" per game in its games
// folder; the slug is what lutris:rungame/<slug> takes.
func lutrisGames(root gameRoot) []pcGame {
	var out []pcGame
	files, _ := filepath.Glob(filepath.Join(root.dir, "*.yml"))
	for _, f := range files {
		m := gamesSlug.FindStringSubmatch(strings.TrimSuffix(filepath.Base(f), ".yml"))
		if m == nil {
			continue
		}
		slug := m[1]
		words := strings.Split(slug, "-")
		for i, w := range words {
			if w != "" {
				words[i] = strings.ToUpper(w[:1]) + w[1:]
			}
		}
		out = append(out, pcGame{ID: "lutris:" + slug, Name: gameName(strings.Join(words, " ")), From: "lutris",
			url: "lutris:rungame/" + slug, flatpak: root.flatpak})
	}
	return out
}

// listGames reads every program's list, without doubles, sorted by name.
func listGames(r gameRoots) []pcGame {
	var all []pcGame
	for _, x := range r.steam {
		all = append(all, steamGames(x)...)
	}
	for _, x := range r.heroic {
		all = append(all, heroicGames(x)...)
	}
	for _, x := range r.lutris {
		all = append(all, lutrisGames(x)...)
	}
	seen := map[string]bool{}
	out := make([]pcGame, 0, len(all))
	for _, g := range all {
		if seen[g.ID] || !gamesIDRE.MatchString(g.ID) {
			continue
		}
		seen[g.ID] = true
		out = append(out, g)
		if len(out) >= gamesMax {
			break
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if a != b {
			return a < b
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// ---------- the API ----------

type gamesAPI struct {
	token string
	roots func() gameRoots
	start func(g pcGame) error
	mu    sync.Mutex
	last  time.Time // the last start, at most one every 2 s
	now   func() time.Time
}

var gamesHub = newGamesAPI()

func newGamesAPI() *gamesAPI {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return &gamesAPI{token: base64.RawURLEncoding.EncodeToString(b), roots: localGameRoots, start: startGame, now: time.Now}
}

func (a *gamesAPI) setCookie(w http.ResponseWriter) {
	w.Header().Add("Set-Cookie", gamesCookie+"="+a.token+"; Path="+gamesPath+"; HttpOnly; SameSite=Strict")
}

func (a *gamesAPI) allowed(r *http.Request) bool {
	ck, err := r.Cookie(gamesCookie)
	if err != nil || subtle.ConstantTimeCompare([]byte(ck.Value), []byte(a.token)) != 1 {
		return false
	}
	return r.Header.Get("Sec-Fetch-Site") == "same-origin" &&
		(r.Header.Get("Origin") == "" || allowedOrigin(r.Header.Get("Origin")))
}

func gamesJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (a *gamesAPI) find(id string) (pcGame, bool) {
	if !gamesIDRE.MatchString(id) {
		return pcGame{}, false
	}
	for _, g := range listGames(a.roots()) {
		if g.ID == id {
			return g, true
		}
	}
	return pcGame{}, false
}

func (a *gamesAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if !a.allowed(r) {
		gamesJSON(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		if id := r.URL.Query().Get("cover"); id != "" {
			a.serveCover(w, r, id)
			return
		}
		games := listGames(a.roots())
		gamesJSON(w, 200, map[string]any{"ok": true, "games": games})
	case http.MethodPost:
		if r.Header.Get("X-Oros-Games") != "1" {
			gamesJSON(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
			return
		}
		var req struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&req); err != nil {
			gamesJSON(w, http.StatusBadRequest, map[string]any{"error": "bad"})
			return
		}
		g, ok := a.find(req.ID)
		if !ok {
			gamesJSON(w, http.StatusNotFound, map[string]any{"error": "gone"})
			return
		}
		a.mu.Lock()
		if t := a.now(); t.Sub(a.last) < 2*time.Second {
			a.mu.Unlock()
			gamesJSON(w, http.StatusTooManyRequests, map[string]any{"error": "busy"})
			return
		} else {
			a.last = t
		}
		a.mu.Unlock()
		if err := a.start(g); err != nil {
			gamesJSON(w, http.StatusBadGateway, map[string]any{"error": "start", "message": err.Error()})
			return
		}
		gamesJSON(w, 200, map[string]any{"ok": true})
	default:
		gamesJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method"})
	}
}

func (a *gamesAPI) serveCover(w http.ResponseWriter, r *http.Request, id string) {
	g, ok := a.find(id)
	if !ok || g.cover == "" {
		http.NotFound(w, r)
		return
	}
	b, err := gameFile(g.cover)
	if err != nil || len(b) > gamesCoverMax {
		http.NotFound(w, r)
		return
	}
	switch {
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		w.Header().Set("Content-Type", "image/jpeg")
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		w.Header().Set("Content-Type", "image/png")
	default:
		http.NotFound(w, r)
		return
	}
	_, _ = w.Write(b)
}
