//go:build darwin

package main

import (
	"os"
	"os/exec"
	"sync"
)

var (
	macLangOnce sync.Once
	macLang     string
)

// platformLang is the first language of System Settings › General ›
// Language & Region: an app opened from Finder gets no LANG. A locale
// that is set (a Terminal, a test) wins, as on Linux.
func platformLang() (string, bool) {
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
		if os.Getenv(v) != "" {
			return "", false
		}
	}
	macLangOnce.Do(func() {
		out, err := exec.Command("/usr/bin/defaults", "read", "-g", "AppleLanguages").Output()
		if err == nil {
			macLang = parseAppleLanguages(string(out))
		}
	})
	return macLang, macLang != ""
}
