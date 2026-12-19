package main

// Files over Bluetooth (BT-FILES, Chris 2026-12-19): orOS Files ›
// This computer › "Send to a phone". Only on orOS USB, whose oros-system
// does the sending through obexd ("oros-system bt devices | send | sends",
// oros-usb system/obex.go); everywhere else GET bluetooth answers 404 and
// Files shows nothing. Only paired devices, only regular files of the
// computer's own places.

import (
	"encoding/json"
	"net/http"
	"os"
	"regexp"
	"strings"
)

var btMac = regexp.MustCompile(`^[0-9A-Fa-f]{2}(:[0-9A-Fa-f]{2}){5}$`)

// btJSON runs the helper and checks that it printed JSON.
func (c *computerFS) btJSON(args ...string) (json.RawMessage, error) {
	out, err := c.run(append([]string{"bt"}, args...)...)
	if err != nil {
		return nil, btErr(out)
	}
	raw := json.RawMessage(strings.TrimSpace(out))
	if !json.Valid(raw) {
		return nil, fsErr(http.StatusInternalServerError, "io", "the Bluetooth answer cannot be read")
	}
	return raw, nil
}

func btErr(out string) error {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	msg := strings.TrimPrefix(lines[len(lines)-1], "Error: ")
	if msg == "" {
		msg = "Bluetooth is not available"
	}
	return fsErr(http.StatusConflict, "bt", msg)
}

// btStatus is GET bluetooth: the paired devices and the recent sends.
func (c *computerFS) btStatus() (map[string]any, error) {
	if !c.bt || c.helper == "" {
		return nil, errNotFound
	}
	devices, err := c.btJSON("devices")
	if err != nil {
		return nil, err
	}
	sends, err := c.btJSON("sends")
	if err != nil {
		return nil, err
	}
	return map[string]any{"devices": devices, "sends": sends}, nil
}

// btSend is op btsend {path, dev}: dev is the device's address.
func (c *computerFS) btSend(req opRequest) (map[string]any, error) {
	if !c.bt || c.helper == "" {
		return nil, fsErr(http.StatusBadRequest, "badop", "unknown operation")
	}
	if !btMac.MatchString(req.Dev) {
		return nil, errBadPath
	}
	p, err := c.resolve(req.Path)
	if err == nil && p.real == "" {
		err = errNotFound
	}
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(p.real); err != nil {
		return nil, err
	} else if !st.Mode().IsRegular() {
		return nil, fsErr(http.StatusBadRequest, "notfile", "only files can be sent")
	}
	raw, err := c.btJSON("send", "--mac", req.Dev, "--path", p.real)
	if err != nil {
		return nil, err
	}
	var r struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(raw, &r)
	return map[string]any{"ok": true, "id": r.ID}, nil
}
