package main

// Free up space (orOS P2, Soffitta tool 2, Chris 2026-12-19 «Ναι, Χώρος
// + καθαρισμός»): orOS Files › Space shows a card that asks this host,
// through the System extension, which categories this computer has
// (clean.cats), how much each holds (clean.scan) and to clean the
// ticked ones (clean.run). Shared rules with Soffitta (Gate
// Claude/Κοινό/shared/soffitta-oros/native-clean.md):
//   1. a fixed allowlist: the page sends only category ids; every path
//      is built here from the OS's known folders, never from the page;
//   2. scan first: run removes only files the last scan listed (kept in
//      data/clean-scan.json, never sent to the page) that still match
//      the rules (same size and time, old enough, inside the category's
//      folder, no link on the way);
//   3. links, junctions and mount points are never followed; a locked
//      file is skipped and counted;
//   4. age rules protect running apps; a browser's cache only while
//      that browser is closed;
//   5. never personal folders, the registry, admin-only folders,
//      browser profiles, other drives;
//   6. caches and temporary files are deleted for good; the Recycle Bin
//      / Trash is emptied only as its own ticked category;
//   7. the answer says the size freed and the files skipped per
//      category, no names.

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	cleanScanFile = "clean-scan.json"
	cleanPerCat   = 50000            // files listed per category at most
	cleanStale    = 30 * time.Minute // a scan older than this must be made again
	day           = 24 * time.Hour
)

// cleanOrder is the order the categories are offered in.
var cleanOrder = []string{"temp", "thumbs", "trash", "crash", "shader", "browser"}

type cleanRoot struct {
	Dir     string
	Match   func(name string) bool // set: only files right in Dir whose name matches
	Age     time.Duration          // only files older than this
	OwnOnly bool                   // only files of this user (Linux /tmp)
	Browser string                 // this browser must be closed
	Prune   bool                   // emptied folders inside go too (the Trash)
}

type cleanCat struct {
	Roots []cleanRoot
	Bin   bool // the Windows Recycle Bin, through the shell
}

type cleanFile struct {
	P string `json:"p"`
	S int64  `json:"s"`
	M int64  `json:"m"` // UnixNano
}

type cleanScanned struct {
	At   int64                  `json:"at"`
	Cats map[string][]cleanFile `json:"cats"`
	Bin  bool                   `json:"bin,omitempty"`
}

// Tests replace these; the per-OS parts are clean_windows.go,
// clean_linux.go and clean_other.go.
var (
	cleanNow      = time.Now
	cleanCats     = platformCleanCats
	cleanRunning  = runningBrowsers
	cleanBinQuery = binQuery
	cleanBinEmpty = binEmpty
)

// cleanIDs keeps the known ids of a request, once each, in menu order.
func cleanIDs(cats map[string]cleanCat, ask []string) []string {
	want := map[string]bool{}
	for _, id := range ask {
		want[id] = true
	}
	var out []string
	for _, id := range cleanOrder {
		if _, ok := cats[id]; ok && want[id] {
			out = append(out, id)
		}
	}
	return out
}

func cleanAvailable() []string {
	cats := cleanCats()
	var out []string
	for _, id := range cleanOrder {
		if _, ok := cats[id]; ok {
			out = append(out, id)
		}
	}
	return out
}

// cleanWalk lists the files of one root that the rules allow.
func cleanWalk(r cleanRoot, now time.Time, limit int) []cleanFile {
	st, err := os.Lstat(r.Dir)
	if err != nil || !st.IsDir() || st.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
		return nil
	}
	dev := devOf(st)
	var out []cleanFile
	_ = filepath.WalkDir(r.Dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() && p != r.Dir {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if p == r.Dir {
				return nil
			}
			if r.Match != nil {
				return fs.SkipDir
			}
			if info, err := d.Info(); err != nil || devOf(info) != dev {
				return fs.SkipDir // another disk mounted inside
			}
			return nil
		}
		if !d.Type().IsRegular() || (r.Match != nil && !r.Match(d.Name())) {
			return nil
		}
		info, err := d.Info()
		if err != nil || !cleanAllowed(r, info, now) {
			return nil
		}
		out = append(out, cleanFile{P: p, S: info.Size(), M: info.ModTime().UnixNano()})
		if len(out) >= limit {
			return fs.SkipAll
		}
		return nil
	})
	return out
}

func cleanAllowed(r cleanRoot, info fs.FileInfo, now time.Time) bool {
	if !info.Mode().IsRegular() {
		return false
	}
	if r.Age > 0 && now.Sub(info.ModTime()) < r.Age {
		return false
	}
	return !r.OwnOnly || ownedByMe(info)
}

// cleanScan sizes the asked categories and keeps the list for clean.run.
func cleanScan(lay layout, ask []string) sysReply {
	cats, now := cleanCats(), cleanNow()
	running := cleanRunning()
	saved := cleanScanned{At: now.UnixMilli(), Cats: map[string][]cleanFile{}}
	var res []map[string]any
	for _, id := range cleanIDs(cats, ask) {
		c := cats[id]
		row := map[string]any{"id": id}
		if c.Bin {
			n, b, err := cleanBinQuery()
			if err != nil {
				row["error"] = "unavailable"
			} else {
				row["files"], row["bytes"], saved.Bin = n, b, true
			}
			res = append(res, row)
			continue
		}
		var files []cleanFile
		busy := map[string]bool{}
		for _, r := range c.Roots {
			if r.Browser != "" && running[r.Browser] {
				busy[r.Browser] = true
				continue
			}
			files = append(files, cleanWalk(r, now, cleanPerCat-len(files))...)
			if len(files) >= cleanPerCat {
				break
			}
		}
		var bytes int64
		for _, f := range files {
			bytes += f.S
		}
		saved.Cats[id] = files
		row["files"], row["bytes"] = len(files), bytes
		if len(busy) > 0 {
			names := make([]string, 0, len(busy))
			for b := range busy {
				names = append(names, b)
			}
			sort.Strings(names)
			row["busy"] = names
		}
		res = append(res, row)
	}
	b, err := json.Marshal(saved)
	if err == nil {
		err = os.MkdirAll(lay.data, 0o755)
	}
	if err == nil {
		err = writeFileAtomic(filepath.Join(lay.data, cleanScanFile), b)
	}
	if err != nil {
		return sysFail(err)
	}
	return ok(sysReply{"cats": res})
}

// cleanRun removes what the last scan listed for the asked categories.
func cleanRun(lay layout, ask []string) sysReply {
	path := filepath.Join(lay.data, cleanScanFile)
	b, err := os.ReadFile(path)
	var saved cleanScanned
	if err != nil || json.Unmarshal(b, &saved) != nil || cleanNow().Sub(time.UnixMilli(saved.At)) > cleanStale || cleanNow().UnixMilli() < saved.At {
		return sysFail(errors.New("scan first"))
	}
	_ = os.Remove(path) // a scan is used once
	cats, now := cleanCats(), cleanNow()
	running := cleanRunning()
	var res []map[string]any
	for _, id := range cleanIDs(cats, ask) {
		c := cats[id]
		row := map[string]any{"id": id}
		if c.Bin {
			if !saved.Bin {
				continue
			}
			n0, b0, err := cleanBinQuery()
			if err == nil {
				err = cleanBinEmpty()
			}
			if err != nil {
				row["error"] = "unavailable"
				res = append(res, row)
				continue
			}
			n1, b1, _ := cleanBinQuery()
			row["files"], row["bytes"], row["skipped"] = n0-n1, b0-b1, n1
			res = append(res, row)
			continue
		}
		list, scanned := saved.Cats[id]
		if !scanned {
			continue
		}
		var n, skipped int
		var freed int64
		for _, f := range list {
			r := cleanRootOf(c, f.P)
			if r == nil || (r.Browser != "" && running[r.Browser]) || !cleanStill(*r, f, now) {
				skipped++
				continue
			}
			if os.Remove(f.P) != nil {
				skipped++ // in use (Windows) or not ours
				continue
			}
			n++
			freed += f.S
		}
		for _, r := range c.Roots {
			if r.Prune {
				cleanPrune(r.Dir)
			}
		}
		row["files"], row["bytes"], row["skipped"] = n, freed, skipped
		res = append(res, row)
	}
	return ok(sysReply{"cats": res})
}

// cleanRootOf is the root of the category that holds p, if any.
func cleanRootOf(c cleanCat, p string) *cleanRoot {
	for i := range c.Roots {
		r := &c.Roots[i]
		rel, err := filepath.Rel(r.Dir, p)
		if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			continue
		}
		if r.Match != nil && (strings.ContainsRune(rel, filepath.Separator) || !r.Match(rel)) {
			continue
		}
		return r
	}
	return nil
}

// cleanStill: the file is the one the scan listed, still allowed, and no
// folder on its way from the root became a link.
func cleanStill(r cleanRoot, f cleanFile, now time.Time) bool {
	info, err := os.Lstat(f.P)
	if err != nil || info.Size() != f.S || info.ModTime().UnixNano() != f.M || !cleanAllowed(r, info, now) {
		return false
	}
	st, err := os.Lstat(r.Dir)
	if err != nil || !st.IsDir() || st.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
		return false
	}
	for d := filepath.Dir(f.P); d != r.Dir; d = filepath.Dir(d) {
		di, err := os.Lstat(d)
		if err != nil || !di.IsDir() || di.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 || devOf(di) != devOf(st) {
			return false
		}
		if filepath.Dir(d) == d {
			return false
		}
	}
	return true
}

// cleanPrune removes the empty folders inside dir (deepest first), never
// dir itself, never through a link.
func cleanPrune(dir string) {
	var dirs []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			if d != nil && d.IsDir() && p != dir {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() && p != dir {
			dirs = append(dirs, p)
		}
		return nil
	})
	for i := len(dirs) - 1; i >= 0; i-- {
		_ = os.Remove(dirs[i]) // only an empty folder goes
	}
}
