//go:build darwin

package main

import (
	"os/exec"
	"sync"
)

var (
	macLangOnce sync.Once
	macLang     string
)

// platformLang is the first language of System Settings › General ›
// Language & Region: an app opened from Finder gets no LANG.
func platformLang() (string, bool) {
	macLangOnce.Do(func() {
		out, err := exec.Command("/usr/bin/defaults", "read", "-g", "AppleLanguages").Output()
		if err == nil {
			macLang = parseAppleLanguages(string(out))
		}
	})
	return macLang, macLang != ""
}
