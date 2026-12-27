package main

import (
	"os"
	"strings"
)

// systemLang is "el" or "en": the user's language (LANG/LC_* on
// Linux; on Windows the user's display language, lang_windows.go).
func systemLang() string {
	l, ok := platformLang()
	if !ok {
		for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
			if s := os.Getenv(v); s != "" {
				l = strings.ToLower(s)
				break
			}
		}
	}
	if strings.HasPrefix(l, "el") {
		return "el"
	}
	return "en"
}

// word picks the tray's text in the user's language: Greek or English
// (orOS speaks only these two, LANG-0).
func word(en, el string) string {
	if systemLang() == "el" {
		return el
	}
	return en
}
