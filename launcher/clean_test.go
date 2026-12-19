package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// cleanFakes: categories in a temporary folder, a fixed clock, no
// browser running, a Recycle Bin with 3 files of 300 bytes.
func cleanFakes(t *testing.T) (string, *time.Time, map[string]bool, *int) {
	t.Helper()
	dir := t.TempDir()
	now := time.Now().Truncate(time.Second)
	running := map[string]bool{}
	emptied := 0
	old := []any{cleanNow, cleanCats, cleanRunning, cleanBinQuery, cleanBinEmpty}
	cleanNow = func() time.Time { return now }
	cleanCats = func() map[string]cleanCat {
		return map[string]cleanCat{
			"temp":   {Roots: []cleanRoot{{Dir: filepath.Join(dir, "tmp"), Age: day}}},
			"thumbs": {Roots: []cleanRoot{{Dir: filepath.Join(dir, "thumbs"), Match: func(n string) bool { return strings.HasPrefix(n, "thumbcache_") }}}},
			"trash":  {Bin: true},
			"browser": {Roots: []cleanRoot{
				{Dir: filepath.Join(dir, "ff", "cache2"), Browser: "firefox"},
				{Dir: filepath.Join(dir, "edge", "Cache"), Browser: "edge"},
			}},
			"shader": {Roots: []cleanRoot{{Dir: filepath.Join(dir, "Trash", "files"), Prune: true}}},
		}
	}
	cleanRunning = func() map[string]bool { return running }
	bin := int64(3)
	cleanBinQuery = func() (int64, int64, error) { return bin, bin * 100, nil }
	cleanBinEmpty = func() error { emptied++; bin = 0; return nil }
	t.Cleanup(func() {
		cleanNow = old[0].(func() time.Time)
		cleanCats = old[1].(func() map[string]cleanCat)
		cleanRunning = old[2].(func() map[string]bool)
		cleanBinQuery = old[3].(func() (int64, int64, error))
		cleanBinEmpty = old[4].(func() error)
	})
	return dir, &now, running, &emptied
}

func put(t *testing.T, p string, n int, age time.Duration, now time.Time) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(p), 0o755))
	must(t, os.WriteFile(p, make([]byte, n), 0o644))
	at := now.Add(-age)
	must(t, os.Chtimes(p, at, at))
}

func catRow(t *testing.T, r sysReply, id string) map[string]any {
	t.Helper()
	if r["ok"] != true {
		t.Fatalf("reply: %v", r)
	}
	for _, c := range r["cats"].([]map[string]any) {
		if c["id"] == id {
			return c
		}
	}
	return nil
}

func TestFreeUpSpaceScansThenRemovesOnlyWhatItListed(t *testing.T) {
	lay := portableLayout(t)
	dir, now, _, _ := cleanFakes(t)
	put(t, filepath.Join(dir, "tmp", "old.tmp"), 100, 2*day, *now)
	put(t, filepath.Join(dir, "tmp", "sub", "old2.tmp"), 50, 3*day, *now)
	put(t, filepath.Join(dir, "tmp", "new.tmp"), 70, time.Hour, *now) // younger than 24 h
	put(t, filepath.Join(dir, "thumbs", "thumbcache_256.db"), 30, 0, *now)
	put(t, filepath.Join(dir, "thumbs", "keep.db"), 30, 0, *now)
	put(t, filepath.Join(dir, "thumbs", "deeper", "thumbcache_1.db"), 30, 0, *now)

	// The page sends only ids; unknown ones are dropped.
	r := handleSys(lay, sysRequest{Cmd: "clean.scan", Cats: []string{"thumbs", "temp", "../etc", "temp"}})
	if c := catRow(t, r, "temp"); c["files"] != 2 || c["bytes"] != int64(150) {
		t.Fatalf("temp: %v", c)
	}
	if c := catRow(t, r, "thumbs"); c["files"] != 1 || c["bytes"] != int64(30) {
		t.Fatalf("thumbs: only the matching files right in the folder: %v", c)
	}
	if len(r["cats"].([]map[string]any)) != 2 {
		t.Fatalf("two categories: %v", r)
	}
	// A file that changed after the scan stays; one made after it too.
	put(t, filepath.Join(dir, "tmp", "sub", "old2.tmp"), 55, 3*day, *now)
	put(t, filepath.Join(dir, "tmp", "later.tmp"), 10, 5*day, *now)
	r = handleSys(lay, sysRequest{Cmd: "clean.run", Cats: []string{"temp"}})
	if c := catRow(t, r, "temp"); c["files"] != 1 || c["bytes"] != int64(100) || c["skipped"] != 1 {
		t.Fatalf("run: %v", c)
	}
	for _, f := range []string{"tmp/new.tmp", "tmp/sub/old2.tmp", "tmp/later.tmp", "thumbs/thumbcache_256.db"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Fatalf("%s must stay (thumbs were not asked)", f)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "tmp", "old.tmp")); err == nil {
		t.Fatal("old.tmp should be gone")
	}
	// A scan is used once.
	if r := handleSys(lay, sysRequest{Cmd: "clean.run", Cats: []string{"temp"}}); r["ok"] != false {
		t.Fatalf("run without a new scan: %v", r)
	}
}

func TestFreeUpSpaceOldScanAndNoIDs(t *testing.T) {
	lay := portableLayout(t)
	_, now, _, _ := cleanFakes(t)
	if r := handleSys(lay, sysRequest{Cmd: "clean.scan"}); r["ok"] != false {
		t.Fatalf("no categories: %v", r)
	}
	handleSys(lay, sysRequest{Cmd: "clean.scan", Cats: []string{"temp"}})
	*now = now.Add(cleanStale + time.Minute)
	if r := handleSys(lay, sysRequest{Cmd: "clean.run", Cats: []string{"temp"}}); r["ok"] != false {
		t.Fatalf("an old scan must be made again: %v", r)
	}
	if r := handleSys(lay, sysRequest{Cmd: "clean.cats"}); len(r["cats"].([]string)) != 5 {
		t.Fatalf("cats: %v", r)
	}
}

func TestFreeUpSpaceWaitsForTheBrowserAndEmptiesTheBinOnlyWhenAsked(t *testing.T) {
	lay := portableLayout(t)
	dir, now, running, emptied := cleanFakes(t)
	put(t, filepath.Join(dir, "ff", "cache2", "entries", "A1"), 400, 0, *now)
	put(t, filepath.Join(dir, "edge", "Cache", "f_0001"), 600, 0, *now)
	running["firefox"] = true
	r := handleSys(lay, sysRequest{Cmd: "clean.scan", Cats: []string{"browser", "trash"}})
	c := catRow(t, r, "browser")
	if c["bytes"] != int64(600) || len(c["busy"].([]string)) != 1 || c["busy"].([]string)[0] != "firefox" {
		t.Fatalf("Firefox is open: only Edge's cache: %v", c)
	}
	if c := catRow(t, r, "trash"); c["files"] != int64(3) || c["bytes"] != int64(300) {
		t.Fatalf("bin: %v", c)
	}
	// Edge opened after the scan: its files stay.
	running["edge"] = true
	r = handleSys(lay, sysRequest{Cmd: "clean.run", Cats: []string{"browser"}})
	if c := catRow(t, r, "browser"); c["files"] != 0 || c["skipped"] != 1 {
		t.Fatalf("Edge now open: %v", c)
	}
	if *emptied != 0 {
		t.Fatal("the bin is emptied only when ticked")
	}
	handleSys(lay, sysRequest{Cmd: "clean.scan", Cats: []string{"trash"}})
	r = handleSys(lay, sysRequest{Cmd: "clean.run", Cats: []string{"trash"}})
	if c := catRow(t, r, "trash"); *emptied != 1 || c["bytes"] != int64(300) {
		t.Fatalf("bin emptied: %v (%d)", c, *emptied)
	}
}

func TestFreeUpSpaceNeverFollowsLinksAndPrunesTheTrash(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need a privilege on Windows")
	}
	lay := portableLayout(t)
	dir, now, _, _ := cleanFakes(t)
	outside := filepath.Join(dir, "outside")
	put(t, filepath.Join(outside, "precious.txt"), 10, 9*day, *now)
	put(t, filepath.Join(dir, "tmp", "x.tmp"), 10, 2*day, *now)
	must(t, os.Symlink(outside, filepath.Join(dir, "tmp", "link")))
	must(t, os.Symlink(filepath.Join(outside, "precious.txt"), filepath.Join(dir, "tmp", "file-link")))
	put(t, filepath.Join(dir, "Trash", "files", "folder", "a.txt"), 5, 0, *now)
	r := handleSys(lay, sysRequest{Cmd: "clean.scan", Cats: []string{"temp", "shader"}})
	if c := catRow(t, r, "temp"); c["files"] != 1 {
		t.Fatalf("links are not followed: %v", c)
	}
	// A folder replaced by a link after the scan: nothing goes through it.
	must(t, os.Rename(filepath.Join(dir, "tmp"), filepath.Join(dir, "tmp-real")))
	must(t, os.Symlink(outside, filepath.Join(dir, "tmp")))
	put(t, filepath.Join(outside, "x.tmp"), 10, 2*day, *now)
	must(t, os.Chtimes(filepath.Join(outside, "x.tmp"), now.Add(-2*day), now.Add(-2*day)))
	r = handleSys(lay, sysRequest{Cmd: "clean.run", Cats: []string{"temp", "shader"}})
	if c := catRow(t, r, "temp"); c["files"] != 0 || c["skipped"] != 1 {
		t.Fatalf("root became a link: %v", c)
	}
	if _, err := os.Stat(filepath.Join(outside, "precious.txt")); err != nil {
		t.Fatal("a file outside the category must stay")
	}
	if c := catRow(t, r, "shader"); c["files"] != 1 {
		t.Fatalf("trash file: %v", c)
	}
	if _, err := os.Stat(filepath.Join(dir, "Trash", "files", "folder")); err == nil {
		t.Fatal("the emptied folder in the Trash goes")
	}
	if _, err := os.Stat(filepath.Join(dir, "Trash", "files")); err != nil {
		t.Fatal("the Trash's own folder stays")
	}
}
