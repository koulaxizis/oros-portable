//go:build windows

package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// platformCleanCats: the user's own folders under %LOCALAPPDATA% and
// %TEMP%, nothing that needs admin rights.
func platformCleanCats() map[string]cleanCat {
	local := os.Getenv("LOCALAPPDATA")
	if !filepath.IsAbs(local) {
		return map[string]cleanCat{}
	}
	cats := map[string]cleanCat{
		"thumbs": {Roots: []cleanRoot{{Dir: filepath.Join(local, "Microsoft", "Windows", "Explorer"), Match: func(n string) bool {
			n = strings.ToLower(n)
			return strings.HasSuffix(n, ".db") && (strings.HasPrefix(n, "thumbcache_") || strings.HasPrefix(n, "iconcache_"))
		}}}},
		"trash": {Bin: true},
		"crash": {Roots: []cleanRoot{
			{Dir: filepath.Join(local, "CrashDumps"), Age: 7 * day},
			{Dir: filepath.Join(local, "Microsoft", "Windows", "WER", "ReportArchive"), Age: 7 * day},
		}},
		"shader": {Roots: []cleanRoot{
			{Dir: filepath.Join(local, "D3DSCache"), Age: 7 * day},
			{Dir: filepath.Join(local, "NVIDIA", "DXCache"), Age: 7 * day},
			{Dir: filepath.Join(local, "AMD", "DxCache"), Age: 7 * day},
		}},
	}
	// %TEMP% (GetTempPath), only when it is a folder of this user's own.
	if tmp := filepath.Clean(os.TempDir()); filepath.IsAbs(tmp) && len(tmp) > 3 && !strings.EqualFold(tmp, filepath.Clean(os.Getenv("USERPROFILE"))) && !strings.EqualFold(tmp, filepath.Clean(local)) {
		cats["temp"] = cleanCat{Roots: []cleanRoot{{Dir: tmp, Age: day}}}
	}
	var br []cleanRoot
	for _, g := range []struct{ pat, name string }{
		{filepath.Join(local, "Microsoft", "Edge", "User Data", "*", "Cache", "Cache_Data"), "edge"},
		{filepath.Join(local, "Microsoft", "Edge", "User Data", "*", "Code Cache"), "edge"},
		{filepath.Join(local, "Google", "Chrome", "User Data", "*", "Cache", "Cache_Data"), "chrome"},
		{filepath.Join(local, "Google", "Chrome", "User Data", "*", "Code Cache"), "chrome"},
		{filepath.Join(local, "Mozilla", "Firefox", "Profiles", "*", "cache2"), "firefox"},
	} {
		m, _ := filepath.Glob(g.pat)
		for _, d := range m {
			br = append(br, cleanRoot{Dir: d, Browser: g.name})
		}
	}
	cats["browser"] = cleanCat{Roots: br}
	return cats
}

// runningBrowsers: the process list (Toolhelp).
func runningBrowsers() map[string]bool {
	out := map[string]bool{}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return out
	}
	defer windows.CloseHandle(snap)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		switch strings.ToLower(windows.UTF16ToString(e.ExeFile[:])) {
		case "msedge.exe":
			out["edge"] = true
		case "chrome.exe":
			out["chrome"] = true
		case "firefox.exe":
			out["firefox"] = true
		}
	}
	return out
}

func devOf(fs.FileInfo) uint64   { return 0 }
func ownedByMe(fs.FileInfo) bool { return true }

var (
	shell32Clean        = windows.NewLazySystemDLL("shell32.dll")
	procSHQueryRecycleB = shell32Clean.NewProc("SHQueryRecycleBinW")
	procSHEmptyRecycleB = shell32Clean.NewProc("SHEmptyRecycleBinW")
)

// shQueryRBInfo is SHQUERYRBINFO (pack 1 on 32-bit, natural on 64-bit:
// Go's own alignment gives the same layout on each).
type shQueryRBInfo struct {
	Size  uint32
	Bytes int64
	Items int64
}

func binQuery() (int64, int64, error) {
	var q shQueryRBInfo
	q.Size = uint32(unsafe.Sizeof(q))
	if r, _, _ := procSHQueryRecycleB.Call(0, uintptr(unsafe.Pointer(&q))); r != 0 {
		return 0, 0, windows.Errno(r)
	}
	return q.Items, q.Bytes, nil
}

func binEmpty() error {
	const noConfirm, noProgress, noSound = 1, 2, 4
	r, _, _ := procSHEmptyRecycleB.Call(0, 0, noConfirm|noProgress|noSound)
	// S_OK, or E_UNEXPECTED (0x8000FFFF) when the bin is already empty
	if r != 0 && uint32(r) != 0x8000FFFF {
		return windows.Errno(r)
	}
	return nil
}
