//go:build linux

package main

import (
	"bufio"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

// fakeNotifyServer is a desktop notification server on a private
// session bus: it records Notify and can send ActionInvoked.
type fakeNotifyServer struct {
	conn *dbus.Conn
	got  chan []any
}

func (s *fakeNotifyServer) Notify(app string, replaces uint32, icon, summary, body string, actions []string, hints map[string]dbus.Variant, timeout int32) (uint32, *dbus.Error) {
	s.got <- []any{app, summary, body, actions}
	return 7, nil
}

func startSessionBus(t *testing.T) string {
	exe, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("no dbus-daemon")
	}
	cmd := exec.Command(exe, "--session", "--nofork", "--print-address=1")
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Skipf("dbus-daemon: %v", err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Skipf("dbus-daemon address: %v", err)
	}
	return strings.TrimSpace(line)
}

func TestNotifyDBus(t *testing.T) {
	addr := startSessionBus(t)
	old := os.Getenv("DBUS_SESSION_BUS_ADDRESS")
	os.Setenv("DBUS_SESSION_BUS_ADDRESS", addr)
	defer os.Setenv("DBUS_SESSION_BUS_ADDRESS", old)

	d := &dbusNotifier{}
	if d.ready() {
		t.Fatal("ready without a notification server")
	}

	srvConn, err := dbus.Connect(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer srvConn.Close()
	srv := &fakeNotifyServer{conn: srvConn, got: make(chan []any, 4)}
	if err := srvConn.Export(srv, fdoNotifyPath, fdoNotifyIface); err != nil {
		t.Fatal(err)
	}
	if r, err := srvConn.RequestName(fdoNotifyName, dbus.NameFlagDoNotQueue); err != nil || r != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("name: %v %v", r, err)
	}

	if !d.ready() {
		t.Fatal("not ready with a notification server")
	}
	clicked := make(chan struct{}, 1)
	if err := d.show("Calendar", "Dentist <10:00> & more", func() { clicked <- struct{}{} }); err != nil {
		t.Fatal(err)
	}
	var got []any
	select {
	case got = <-srv.got:
	case <-time.After(3 * time.Second):
		t.Fatal("no Notify call")
	}
	if got[1] != "Calendar" || got[2] != "Dentist &lt;10:00&gt; &amp; more" {
		t.Fatalf("Notify got %v", got)
	}
	if acts, _ := got[3].([]string); len(acts) != 2 || acts[0] != "default" {
		t.Fatalf("actions %v", got[3])
	}
	// Another notification's click, then another action: nothing opens.
	_ = srvConn.Emit(fdoNotifyPath, fdoNotifyIface+".ActionInvoked", uint32(99), "default")
	_ = srvConn.Emit(fdoNotifyPath, fdoNotifyIface+".ActionInvoked", uint32(7), "other")
	_ = srvConn.Emit(fdoNotifyPath, fdoNotifyIface+".ActionInvoked", uint32(7), "default")
	select {
	case <-clicked:
	case <-time.After(3 * time.Second):
		t.Fatal("the click did not open orOS")
	}
	select {
	case <-clicked:
		t.Fatal("clicked twice")
	case <-time.After(200 * time.Millisecond):
	}
}
