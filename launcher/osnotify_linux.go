//go:build linux

package main

import (
	"os"
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"
)

// Linux (also orOS USB): the desktop's notification server over the
// session bus (org.freedesktop.Notifications, the same one notify-send
// uses). Its "default" action is the click; the server reports it with
// the ActionInvoked signal, which one goroutine listens for.

const (
	fdoNotifyName  = "org.freedesktop.Notifications"
	fdoNotifyPath  = "/org/freedesktop/Notifications"
	fdoNotifyIface = "org.freedesktop.Notifications"
)

type dbusNotifier struct {
	mu     sync.Mutex
	conn   *dbus.Conn
	clicks map[uint32]func()
	order  []uint32
}

func newSysNotifier() osNotifier { return &dbusNotifier{} }

func (d *dbusNotifier) ready() bool {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" && os.Getenv("XDG_RUNTIME_DIR") == "" {
		return false
	}
	_, err := d.connect()
	return err == nil
}

// connect opens the session bus once and starts listening for clicks.
func (d *dbusNotifier) connect() (*dbus.Conn, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.conn != nil && d.conn.Connected() {
		return d.conn, nil
	}
	conn, err := dbus.SessionBusPrivate()
	if err != nil {
		return nil, err
	}
	if err = conn.Auth(nil); err == nil {
		err = conn.Hello()
	}
	if err == nil {
		var has bool
		err = conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, fdoNotifyName).Store(&has)
		if err == nil && !has {
			// No notification server runs now; it may start on demand.
			var can []string
			if conn.BusObject().Call("org.freedesktop.DBus.ListActivatableNames", 0).Store(&can) == nil {
				has = containsStr(can, fdoNotifyName)
			}
		}
		if err == nil && !has {
			err = errNoNotifyServer
		}
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	_ = conn.AddMatchSignal(dbus.WithMatchInterface(fdoNotifyIface), dbus.WithMatchMember("ActionInvoked"))
	_ = conn.AddMatchSignal(dbus.WithMatchInterface(fdoNotifyIface), dbus.WithMatchMember("NotificationClosed"))
	ch := make(chan *dbus.Signal, 16)
	conn.Signal(ch)
	go d.listen(ch)
	d.conn = conn
	return conn, nil
}

const errNoNotifyServer = notifyErr("no desktop notification server")

func containsStr(l []string, s string) bool {
	for _, v := range l {
		if v == s {
			return true
		}
	}
	return false
}

func (d *dbusNotifier) listen(ch chan *dbus.Signal) {
	for s := range ch {
		if len(s.Body) < 1 {
			continue
		}
		id, ok := s.Body[0].(uint32)
		if !ok {
			continue
		}
		switch s.Name {
		case fdoNotifyIface + ".ActionInvoked":
			if len(s.Body) < 2 {
				continue
			}
			if key, _ := s.Body[1].(string); key != "default" {
				continue
			}
			d.mu.Lock()
			f := d.clicks[id]
			delete(d.clicks, id)
			d.mu.Unlock()
			if f != nil {
				go f()
			}
		case fdoNotifyIface + ".NotificationClosed":
			d.mu.Lock()
			delete(d.clicks, id)
			d.mu.Unlock()
		}
	}
}

// fdoEscape: the body may be shown with simple markup, so <, > and & are
// written as entities.
var fdoEscape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func (d *dbusNotifier) show(title, body string, click func()) error {
	conn, err := d.connect()
	if err != nil {
		return err
	}
	open := word("Open", "Άνοιγμα", "Öffnen")
	hints := map[string]dbus.Variant{
		"desktop-entry": dbus.MakeVariant("oros"),
		"urgency":       dbus.MakeVariant(byte(1)),
	}
	var id uint32
	err = conn.Object(fdoNotifyName, fdoNotifyPath).Call(fdoNotifyIface+".Notify", 0,
		appTitle, uint32(0), notifyIconPath(), title, fdoEscape.Replace(body),
		[]string{"default", open}, hints, int32(-1)).Store(&id)
	if err != nil {
		d.mu.Lock()
		if d.conn == conn {
			d.conn = nil
		}
		d.mu.Unlock()
		conn.Close()
		return err
	}
	d.mu.Lock()
	if d.clicks == nil {
		d.clicks = map[uint32]func(){}
	}
	d.clicks[id] = click
	d.order = append(d.order, id)
	// Keep the last 50: servers that never send NotificationClosed.
	for len(d.order) > 50 {
		delete(d.clicks, d.order[0])
		d.order = d.order[1:]
	}
	d.mu.Unlock()
	return nil
}

// notifyIconPath: orOS's icon for the notification, written once next to
// the launcher's data; "" (the server's default) when it cannot be.
var notifyIconOnce sync.Once
var notifyIcon string

func notifyIconPath() string {
	notifyIconOnce.Do(func() {
		dir, err := os.UserCacheDir()
		if err != nil {
			return
		}
		dir = dir + "/oros"
		if os.MkdirAll(dir, 0o700) != nil {
			return
		}
		p := dir + "/oros-notify.png"
		if os.WriteFile(p, iconPNG, 0o600) == nil {
			notifyIcon = p
		}
	})
	return notifyIcon
}
