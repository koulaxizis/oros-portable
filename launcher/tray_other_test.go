//go:build !windows

package main

import "testing"

func TestOneTrayPerUser(t *testing.T) {
	d := t.TempDir()
	unlock, ok := lockTray(d)
	if !ok {
		t.Fatal("first lock")
	}
	// flock is per open file description: a second open in this process conflicts too.
	if _, ok := lockTray(d); ok {
		t.Fatal("second tray got the lock")
	}
	unlock()
	u2, ok := lockTray(d)
	if !ok {
		t.Fatal("lock after unlock")
	}
	u2()
}
