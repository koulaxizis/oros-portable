//go:build darwin

package main

import (
	"log"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func notify(msg string) {
	log.Print(msg)
	desktopMessage("info", msg)
}

// warn shows an error without ending the program (the menu bar icon goes on).
func warn(msg string) {
	log.Print(msg)
	desktopMessage("error", msg)
}

func fail(msg string) {
	log.Print(msg)
	desktopMessage("error", msg)
	os.Exit(1)
}

// osascript gets the texts as arguments (argv), never inside the script,
// so a message cannot change the script.
func osascript(script string, args ...string) (string, error) {
	out, err := exec.Command("/usr/bin/osascript", append([]string{"-e", script}, args...)...).Output()
	return strings.TrimSpace(string(out)), err
}

// desktopMessage shows msg in a dialog: an app opened from Finder has no
// terminal to print to.
func desktopMessage(kind, msg string) {
	if testing.Testing() {
		return // a dialog would wait for a click forever
	}
	icon := "note"
	if kind == "error" {
		icon = "stop"
	}
	_, _ = osascript(`on run argv
display dialog (item 1 of argv) with title (item 2 of argv) buttons {"OK"} default button 1 with icon `+icon+`
end run`, msg, appTitle)
}

// ask shows a yes/no question and reports whether the answer was yes.
func ask(msg string) bool {
	if testing.Testing() {
		return false
	}
	out, err := osascript(`on run argv
display dialog (item 1 of argv) with title (item 2 of argv) buttons {(item 4 of argv), (item 3 of argv)} default button 2
return button returned of result
end run`, msg, appTitle, word("Yes", "Ναι", "Ja"), word("No", "Όχι", "Nein"))
	return err == nil && out == word("Yes", "Ναι", "Ja")
}
