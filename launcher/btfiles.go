//go:build linux || windows

package main

// Files over Bluetooth (BT-FILES, Chris 2026-12-19): orOS Files ›
// This computer › "Send to a phone". Only on orOS USB, whose oros-system
// does the sending through obexd ("oros-system bt devices | send | sends",
// oros-usb system/obex.go); everywhere else GET bluetooth answers 404 and
// Files shows nothing. Only paired devices, only regular files of the
// computer's own places, or (PUT btsend) one file of the orOS disk that
// orOS hands over.

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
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

// btOutMax is the biggest file orOS can hand over from its own disk.
const btOutMax = 1 << 30

// btOutDir holds files of the orOS disk on their way to a phone; the
// helper removes each one when its send ends (bt send --remove).
func btOutDir() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "oros-bt-out"), nil
}

// btPut is PUT btsend?dev=&name=: a file of the orOS disk (the request
// body) goes to the paired device. It is kept under btOutDir only until
// the send ends; leftovers older than a day are cleared first.
func (c *computerFS) btPut(w http.ResponseWriter, r *http.Request) {
	if !c.bt || c.helper == "" {
		writeErr(w, errNotFound)
		return
	}
	q := r.URL.Query()
	dev, name := q.Get("dev"), q.Get("name")
	if !btMac.MatchString(dev) || name == "" || name == "." || name == ".." ||
		strings.ContainsAny(name, "/\\\x00") || len(name) > 255 {
		writeErr(w, errBadPath)
		return
	}
	if r.ContentLength > btOutMax {
		writeErr(w, fsErr(http.StatusRequestEntityTooLarge, "toobig", "files over 1 GB are not sent over Bluetooth"))
		return
	}
	base, err := btOutDir()
	if err != nil {
		writeErr(w, err)
		return
	}
	if old, _ := os.ReadDir(base); len(old) > 0 {
		for _, e := range old {
			if fi, err := e.Info(); err == nil && time.Since(fi.ModTime()) > 24*time.Hour {
				_ = os.RemoveAll(filepath.Join(base, e.Name()))
			}
		}
	}
	if err := os.MkdirAll(base, 0o700); err != nil {
		writeErr(w, err)
		return
	}
	dir, err := os.MkdirTemp(base, "s")
	if err != nil {
		writeErr(w, err)
		return
	}
	dst := filepath.Join(dir, name)
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err == nil {
		var n int64
		n, err = io.Copy(f, io.LimitReader(r.Body, btOutMax+1))
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err == nil && n > btOutMax {
			err = fsErr(http.StatusRequestEntityTooLarge, "toobig", "files over 1 GB are not sent over Bluetooth")
		}
	}
	if err != nil {
		_ = os.RemoveAll(dir)
		writeErr(w, err)
		return
	}
	raw, err := c.btJSON("send", "--mac", dev, "--path", dst, "--remove")
	if err != nil {
		_ = os.RemoveAll(dir)
		writeErr(w, err)
		return
	}
	var res struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(raw, &res)
	writeJSON(w, 200, map[string]any{"ok": true, "id": res.ID})
}
