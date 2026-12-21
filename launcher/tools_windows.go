package main

// winget for the Software Center's tools (tools.go). "winget export"
// writes what is installed as JSON with exact ids, where "winget list"
// cuts long ids to fit its table.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type wingetTools struct{}

func init() {
	if _, err := exec.LookPath("winget"); err == nil {
		toolsPkgs = wingetTools{}
	}
}

func (wingetTools) installed() (map[string]string, error) {
	dir, err := os.MkdirTemp("", "oros-tools-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	f := filepath.Join(dir, "export.json")
	out, err := hidden("winget", "export", "-o", f, "--source", "winget", "--include-versions",
		"--accept-source-agreements", "--disable-interactivity").CombinedOutput()
	b, rerr := os.ReadFile(f)
	if rerr != nil {
		return nil, fmt.Errorf("winget export: %v %s", err, lastLine(string(out)))
	}
	return parseWingetExport(b)
}

func (wingetTools) run(action, ref string) error {
	args := map[string][]string{
		"install": {"install", "--id", ref, "-e", "--silent", "--accept-package-agreements"},
		"update":  {"upgrade", "--id", ref, "-e", "--silent", "--accept-package-agreements"},
		"remove":  {"uninstall", "--id", ref, "-e", "--silent"},
	}[action]
	args = append(args, "--accept-source-agreements", "--disable-interactivity")
	out, err := hidden("winget", args...).CombinedOutput()
	if err == nil {
		return nil
	}
	// winget answers install with "already installed" and upgrade with "no
	// newer version" as non-zero codes: not failures when the package is
	// there afterwards.
	if action != "remove" {
		if have, e := (wingetTools{}).installed(); e == nil {
			if _, ok := have[ref]; ok {
				return nil
			}
		}
	}
	return fmt.Errorf("winget could not %s %s: %v %s", action, ref, err, strings.TrimSpace(lastLine(string(out))))
}
