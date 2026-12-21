package main

// Tools for orOS's apps (SC-4c, Chris 2026-12-21 «Ναι, με κλειστή λίστα»):
// the Software Center's Tools shelf in orOS Portable and installed orOS on
// Windows. The list is orOS USB's catalog (catalog/catalog.json, copied
// next to the launcher by scripts/build.sh): its "tool" items whose
// Windows way in is winget. winget brings each one from its publisher's
// address in the winget manifest and checks it against the manifest's
// SHA-256, like Claude desktop (claude_windows.go); the tool goes onto
// this computer for this Windows user, and orOS Bridge finds it there
// (oros-bridge src/tools.cpp). The page names a catalog id only; the
// launcher looks up the winget id itself and runs nothing else.
// The extension's commands are the same as orOS USB's (oros-system
// soft.go): soft.list, soft.install, soft.update, soft.remove. The work
// runs in "orOS tools --run ACTION --id ID" of its own, because Chromium
// ends the host as soon as it has answered.

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"
)

const (
	toolsCatalogFile  = "catalog.json"
	toolsProgressName = "tools.json"
	toolsLockName     = "tools.lock"
)

// toolsPkgs is the package manager (winget on Windows, tools_windows.go);
// nil where there is none. Tests replace it.
type toolsManager interface {
	installed() (map[string]string, error) // winget id → version
	run(action, ref string) error          // install, update or remove
}

var toolsPkgs toolsManager

type toolItem struct {
	ID      string          `json:"id"`
	Kind    string          `json:"kind"`
	Cat     string          `json:"category"`
	Name    json.RawMessage `json:"name"`
	Summary json.RawMessage `json:"summary"`
	Licence string          `json:"licence,omitempty"`
	Home    string          `json:"home,omitempty"`
	Guide   string          `json:"guide,omitempty"`
	MB      int             `json:"mb,omitempty"`
	Oros    json.RawMessage `json:"oros,omitempty"`
	UsedBy  json.RawMessage `json:"usedBy,omitempty"`
	Install struct {
		Windows *struct {
			Via string `json:"via"`
			Ref string `json:"ref"`
		} `json:"windows"`
	} `json:"install"`
}

var (
	toolIDRe    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
	toolGuideRe = regexp.MustCompile(`^tool-[a-z0-9-]{1,40}$`)
	wingetIDRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.+_-]{1,99}$`)
)

func toolsCatalogPath(lay layout) string { return filepath.Join(lay.root, toolsCatalogFile) }
func toolsProgressFile(lay layout) string {
	return filepath.Join(lay.userFolder(), toolsProgressName)
}
func toolsLock(lay layout) string { return filepath.Join(lay.userFolder(), toolsLockName) }

// toolsCatalog reads the winget tools of the catalog; entries that do not
// pass the checks are left out.
func toolsCatalog(lay layout) []toolItem {
	b, err := os.ReadFile(toolsCatalogPath(lay))
	if err != nil {
		return nil
	}
	var c struct {
		Items []toolItem `json:"items"`
	}
	if json.Unmarshal(b, &c) != nil {
		return nil
	}
	var out []toolItem
	for _, it := range c.Items {
		w := it.Install.Windows
		if it.Kind != "tool" || w == nil || w.Via != "winget" || !toolIDRe.MatchString(it.ID) || !wingetIDRe.MatchString(w.Ref) {
			continue
		}
		if it.Guide != "" && !toolGuideRe.MatchString(it.Guide) {
			it.Guide = ""
		}
		it.Cat = "tools"
		out = append(out, it)
	}
	return out
}

func toolByID(lay layout, id string) (toolItem, bool) {
	for _, it := range toolsCatalog(lay) {
		if it.ID == id {
			return it, true
		}
	}
	return toolItem{}, false
}

// toolsAvailable: every user but the guest, where winget is and the
// catalog came with this copy.
func toolsAvailable(lay layout) bool {
	if os.Getenv("OROS_NO_TOOLS") != "" || toolsPkgs == nil {
		return false
	}
	return lay.userFolder() != guestDir(lay.data) && len(toolsCatalog(lay)) > 0
}

// winget is slow: what is installed is kept for half a minute.
var toolsCache struct {
	sync.Mutex
	at   time.Time
	have map[string]string
}

func toolsForget() {
	toolsCache.Lock()
	toolsCache.at = time.Time{}
	toolsCache.Unlock()
}

func toolsInstalled() map[string]string {
	toolsCache.Lock()
	defer toolsCache.Unlock()
	if toolsCache.have != nil && time.Since(toolsCache.at) < 30*time.Second {
		return toolsCache.have
	}
	have, err := toolsPkgs.installed()
	if err != nil {
		log.Printf("tools: %v", err)
		have = map[string]string{}
	}
	toolsCache.have, toolsCache.at = have, time.Now()
	return have
}

// toolsSelf runs the launcher detached; tests replace it.
var toolsSelf = func(args ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return detach(exe, args...)
}

// toolsState is the progress file: the same fields orOS USB's center reads.
type toolsState struct {
	ID      string `json:"id"`
	Action  string `json:"action"`
	Step    string `json:"step"`
	Percent int    `json:"percent"`
	Done    bool   `json:"done"`
	Error   string `json:"error,omitempty"`
}

func writeToolsState(file string, s toolsState) {
	b, _ := json.Marshal(s)
	tmp := file + ".tmp"
	_ = os.MkdirAll(filepath.Dir(file), 0o755)
	if os.WriteFile(tmp, b, 0o644) == nil {
		_ = os.Rename(tmp, file)
	}
}

func toolsHost(lay layout, req sysRequest) sysReply {
	if !toolsAvailable(lay) {
		return sysFail(errUnsupported)
	}
	running := held(toolsLock(lay))
	switch req.Cmd {
	case "soft.list":
		have := toolsInstalled()
		items := []map[string]any{}
		for _, it := range toolsCatalog(lay) {
			v, ok := have[it.Install.Windows.Ref]
			m := map[string]any{"id": it.ID, "kind": "tool", "category": it.Cat, "name": it.Name, "summary": it.Summary,
				"via": "winget", "installed": ok}
			if ok && v != "" && v != "Unknown" {
				m["version"] = v
			}
			for k, raw := range map[string]json.RawMessage{"oros": it.Oros, "usedBy": it.UsedBy} {
				if len(raw) > 0 {
					m[k] = raw
				}
			}
			for k, s := range map[string]string{"licence": it.Licence, "home": it.Home, "guide": it.Guide} {
				if s != "" {
					m[k] = s
				}
			}
			if it.MB > 0 {
				m["mb"] = it.MB
			}
			items = append(items, m)
		}
		r := sysReply{"items": items, "running": running, "persistent": true, "owner": true}
		if b, err := os.ReadFile(toolsProgressFile(lay)); err == nil {
			var p toolsState
			if json.Unmarshal(b, &p) == nil {
				r["progress"] = p
			}
		}
		return ok(r)
	case "soft.install", "soft.update", "soft.remove":
		it, found := toolByID(lay, req.ID)
		if !found {
			return sysFail(errors.New("unknown item"))
		}
		if running {
			return sysFail(errors.New("busy"))
		}
		action := map[string]string{"soft.install": "install", "soft.update": "update", "soft.remove": "remove"}[req.Cmd]
		_ = os.Remove(toolsProgressFile(lay))
		writeToolsState(toolsProgressFile(lay), toolsState{ID: it.ID, Action: action, Step: "start"})
		if err := toolsSelf("tools", "--run", action, "--id", it.ID); err != nil {
			return sysFail(err)
		}
		for i := 0; i < 20 && !held(toolsLock(lay)); i++ {
			time.Sleep(100 * time.Millisecond)
		}
		return ok(sysReply{"running": true})
	}
	return sysFail(errUnsupported)
}

// toolsMain is "orOS tools --run install|update|remove --id ID".
func toolsMain(lay layout, args []string) int {
	fl := flag.NewFlagSet("tools", flag.ContinueOnError)
	var action, id string
	fl.StringVar(&action, "run", "", "install, update or remove")
	fl.StringVar(&id, "id", "", "the catalog id of the tool")
	if err := fl.Parse(args); err != nil || (action != "install" && action != "update" && action != "remove") {
		fmt.Fprintln(os.Stderr, "usage: orOS tools --run install|update|remove --id ID")
		return 2
	}
	report := func(s toolsState) { s.ID, s.Action = id, action; writeToolsState(toolsProgressFile(lay), s) }
	fail := func(err error) int {
		report(toolsState{Step: "error", Done: true, Error: err.Error()})
		log.Printf("tools: %s %s: %v", action, id, err)
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if !toolsAvailable(lay) {
		return fail(errUnsupported)
	}
	it, found := toolByID(lay, id)
	if !found {
		return fail(errors.New("unknown item"))
	}
	unlock, okLock := lockFile(toolsLock(lay))
	if !okLock {
		fmt.Fprintln(os.Stderr, "another tool is being installed")
		return 1
	}
	defer unlock()
	defer toolsForget()
	report(toolsState{Step: "download", Percent: 10})
	if err := toolsPkgs.run(action, it.Install.Windows.Ref); err != nil {
		return fail(err)
	}
	report(toolsState{Step: "done", Percent: 100, Done: true})
	return 0
}
