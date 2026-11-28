//go:build darwin

package main

import "testing"

// Mac: a notification of the system (Notification Center) through
// osascript, under Script Editor's name, because an app without an Apple
// Developer signature cannot post its own. A click opens nothing; orOS
// shows the same item when its window opens.
type macNotifier struct{}

func newSysNotifier() osNotifier { return macNotifier{} }

func (macNotifier) ready() bool { return true }

func (macNotifier) show(title, body string, click func()) error {
	if testing.Testing() {
		return nil
	}
	_, err := osascript(`on run argv
display notification (item 2 of argv) with title (item 1 of argv)
end run`, title, body)
	return err
}
