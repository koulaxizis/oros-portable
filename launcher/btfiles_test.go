//go:build linux

package main

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

// Send to a phone: only where the helper sends over Bluetooth, only a
// file of the computer's own places, to a device address; the helper gets
// the real path (BT-FILES).
func TestFilesGoToAPhoneThroughTheHelper(t *testing.T) {
	w := newFSWorld(t)
	if rec := w.req("GET", fsPrefix+"bluetooth", nil); rec.Code != 404 {
		t.Fatalf("without Bluetooth: %d", rec.Code)
	}
	if _, code := w.op(opRequest{Op: "btsend", Path: "/home/Documents/a.txt", Dev: "44:CB:AD:83:7E:2F"}); code != 400 {
		t.Fatalf("send without Bluetooth: %d", code)
	}

	var calls [][]string
	w.c.helper, w.c.bt = "/usr/local/bin/oros-system", true
	w.c.run = func(args ...string) (string, error) {
		calls = append(calls, args)
		switch strings.Join(args[:2], " ") {
		case "bt devices":
			return `[{"mac":"44:CB:AD:83:7E:2F","name":"ckMobile","paired":true,"connected":true}]`, nil
		case "bt sends":
			return `[]`, nil
		case "bt send":
			return `{"id":"k1"}`, nil
		}
		return "", nil
	}
	rec := w.req("GET", fsPrefix+"bluetooth", nil)
	var st struct {
		Devices []map[string]any `json:"devices"`
		Sends   []any            `json:"sends"`
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &st) != nil || len(st.Devices) != 1 || st.Devices[0]["name"] != "ckMobile" {
		t.Fatalf("status %d %s", rec.Code, rec.Body)
	}

	calls = nil
	r, code := w.op(opRequest{Op: "btsend", Path: "/home/Documents/a.txt", Dev: "44:CB:AD:83:7E:2F"})
	if code != 200 || r["id"] != "k1" {
		t.Fatalf("send %d %v", code, r)
	}
	want := []string{"bt", "send", "--mac", "44:CB:AD:83:7E:2F", "--path", filepath.Join(w.home, "Documents", "a.txt")}
	if len(calls) != 1 || strings.Join(calls[0], " ") != strings.Join(want, " ") {
		t.Fatalf("helper got %v", calls)
	}

	calls = nil
	for _, o := range []opRequest{
		{Op: "btsend", Path: "/home/Documents", Dev: "44:CB:AD:83:7E:2F"},         // a folder
		{Op: "btsend", Path: "/home/../etc/passwd", Dev: "44:CB:AD:83:7E:2F"},     // out of the places
		{Op: "btsend", Path: "/home/.ssh/id", Dev: "44:CB:AD:83:7E:2F"},           // hidden keys stay
		{Op: "btsend", Path: "/home/Documents/a.txt", Dev: "44:CB:AD:83:7E:2F;x"}, // not an address
	} {
		if r, code := w.op(o); code == 200 {
			t.Fatalf("%+v passed: %v", o, r)
		}
	}
	if len(calls) != 0 {
		t.Fatalf("the helper was asked: %v", calls)
	}

	w.c.run = func(args ...string) (string, error) {
		return "Error: the device is not paired\n", errors.New("exit status 1")
	}
	if r, code := w.op(opRequest{Op: "btsend", Path: "/home/Documents/a.txt", Dev: "44:CB:AD:83:7E:2F"}); code != 409 || r["message"] != "the device is not paired" {
		t.Fatalf("helper error %d %v", code, r)
	}
}
