//go:build linux

package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// platformCleanCats: Linux has no crash reports a user may remove
// (systemd-coredump needs root) and no Recycle Bin call; the Trash is
// folders.
func platformCleanCats() map[string]cleanCat {
	home, err := os.UserHomeDir()
	if err != nil || home == "" || home == "/" {
		return map[string]cleanCat{}
	}
	cache := os.Getenv("XDG_CACHE_HOME")
	if !filepath.IsAbs(cache) {
		cache = filepath.Join(home, ".cache")
	}
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		data = filepath.Join(home, ".local", "share")
	}
	tmp := os.Getenv("TMPDIR")
	if !filepath.IsAbs(tmp) {
		tmp = "/tmp"
	}
	cats := map[string]cleanCat{
		"temp":   {Roots: []cleanRoot{{Dir: filepath.Clean(tmp), Age: day, OwnOnly: true}}},
		"thumbs": {Roots: []cleanRoot{{Dir: filepath.Join(cache, "thumbnails")}}},
		"trash": {Roots: []cleanRoot{
			{Dir: filepath.Join(data, "Trash", "files"), Prune: true},
			{Dir: filepath.Join(data, "Trash", "info"), Prune: true},
		}},
		"shader": {Roots: []cleanRoot{
			{Dir: filepath.Join(cache, "mesa_shader_cache"), Age: 7 * day},
			{Dir: filepath.Join(cache, "mesa_shader_cache_db"), Age: 7 * day},
			{Dir: filepath.Join(cache, "nvidia", "GLCache"), Age: 7 * day},
		}},
	}
	var br []cleanRoot
	for _, g := range []struct{ pat, name string }{
		{filepath.Join(cache, "mozilla", "firefox", "*", "cache2"), "firefox"},
		{filepath.Join(cache, "google-chrome", "*", "Cache"), "chrome"},
		{filepath.Join(cache, "chromium", "*", "Cache"), "chromium"},
		{filepath.Join(cache, "microsoft-edge", "*", "Cache"), "edge"},
	} {
		m, _ := filepath.Glob(g.pat)
		for _, d := range m {
			br = append(br, cleanRoot{Dir: d, Browser: g.name})
		}
	}
	cats["browser"] = cleanCat{Roots: br}
	return cats
}

// runningBrowsers reads the names of this user's processes.
func runningBrowsers() map[string]bool {
	out := map[string]bool{}
	ents, _ := os.ReadDir("/proc")
	for _, e := range ents {
		if e.Name()[0] < '0' || e.Name()[0] > '9' {
			continue
		}
		b, err := os.ReadFile(filepath.Join("/proc", e.Name(), "comm"))
		if err != nil {
			continue
		}
		if n := browserOf(strings.TrimSpace(string(b))); n != "" {
			out[n] = true
		}
	}
	return out
}

// browserOf maps a process name to the browser whose cache it uses.
func browserOf(comm string) string {
	switch {
	case comm == "firefox" || comm == "firefox-bin" || strings.HasPrefix(comm, "firefox"):
		return "firefox"
	case comm == "chrome" || comm == "google-chrome":
		return "chrome"
	case strings.HasPrefix(comm, "chromium"):
		return "chromium"
	case comm == "msedge" || strings.HasPrefix(comm, "microsoft-edge"):
		return "edge"
	}
	return ""
}

func devOf(info fs.FileInfo) uint64 {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return uint64(st.Dev)
	}
	return 0
}

func ownedByMe(info fs.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Getuid()
}

func binQuery() (int64, int64, error) { return 0, 0, errUnsupported }
func binEmpty() error                 { return errUnsupported }
