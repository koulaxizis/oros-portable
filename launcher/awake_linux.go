//go:build linux

package main

import (
	"syscall"

	"github.com/godbus/dbus/v5"
)

// awakeHold on Linux: logind's block inhibitor ("idle:sleep" with the
// screen, "sleep" without) on the system bus, held by its file
// descriptor, and with the screen also the desktop's
// org.freedesktop.ScreenSaver.Inhibit (GNOME, KDE, Xfce) on the session
// bus, held by the connection. A desktop without that service may still
// darken the screen; the computer stays awake.
func awakeHold(mode string) (func(), error) {
	sys, err := dbus.ConnectSystemBus()
	if err != nil {
		return nil, err
	}
	what := "sleep"
	if mode == "screen" {
		what = "idle:sleep"
	}
	var fd dbus.UnixFD
	err = sys.Object("org.freedesktop.login1", "/org/freedesktop/login1").
		Call("org.freedesktop.login1.Manager.Inhibit", 0, what, "orOS", awakeReason, "block").Store(&fd)
	if err != nil {
		sys.Close()
		return nil, err
	}
	release := func() { _ = syscall.Close(int(fd)); sys.Close() }
	if mode != "screen" {
		return release, nil
	}
	ses, err := dbus.ConnectSessionBus()
	if err != nil {
		return release, nil
	}
	var cookie uint32
	ss := ses.Object("org.freedesktop.ScreenSaver", "/org/freedesktop/ScreenSaver")
	if ss.Call("org.freedesktop.ScreenSaver.Inhibit", 0, "orOS", awakeReason).Store(&cookie) != nil {
		ses.Close()
		return release, nil
	}
	return func() {
		ss.Call("org.freedesktop.ScreenSaver.UnInhibit", 0, cookie)
		ses.Close()
		release()
	}, nil
}
