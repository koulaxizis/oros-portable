//go:build darwin

package main

import (
	"errors"
	"os"
	"path/filepath"
)

// autostartFile is the LaunchAgent that starts the menu bar icon at login.
func autostartFile() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", macAgentLabel+".plist"), nil
}

// setAutostart starts the menu bar icon at login, or stops doing so. The
// agent is read at the next login; nothing is loaded now (orOS runs).
func setAutostart(on bool, exe string) error {
	p, err := autostartFile()
	if err != nil {
		return err
	}
	if !on {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if exe == "" {
		return errors.New("no program path")
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(macAgentPlist(exe)), 0o644)
}

// autostartOn reports whether the agent exists.
func autostartOn() bool {
	p, err := autostartFile()
	if err != nil {
		return false
	}
	_, err = os.Stat(p)
	return err == nil
}
