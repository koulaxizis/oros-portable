//go:build linux || windows

package main

// orOS Drive set up from orOS, without signing in again (PAIR-D, orOS
// USB Drive study ΔΓ, Chris 2026-12-14). orOS's page asks, through the
// "This computer" API and its protections (the oros_fs cookie,
// same-origin, X-Oros-FS), to hand its own sign-in to orOS Drive on this
// computer:
//
//	GET  /__oros/fs/drive-app   {"installed", "running", "signedIn",
//	                             "unlocked", "folders", "owner"}
//	POST /__oros/fs/drive-setup {"bundle": <sync.js pairBundle>,
//	                             "standard": true}
//
// The bundle (the Dropbox refresh token or WebDAV app password, and the
// passphrase) is passed on unread: to the running Drive app (POST
// /api/pair with the cookie of its instance.json) or, when it does not
// run, to `orosdrive pair` on standard input, after which Drive starts.
// It is never logged, written to a file or put on a command line. On a
// stick with several users only the stick's first user may do it: Drive
// mirrors the folders of the stick's own home.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os/exec"
	"strings"
	"time"
)

// driveApp is GET /__oros/fs/drive-app.
type driveApp struct {
	Installed bool `json:"installed"`
	Running   bool `json:"running"`
	SignedIn  bool `json:"signedIn"`
	Unlocked  bool `json:"unlocked"`
	Folders   int  `json:"folders"`
	Owner     bool `json:"owner"` // this orOS user may set Drive up
}

// owner: no users on the stick, or its first user (whose home Drive
// mirrors).
func (c *computerFS) owner() bool {
	return c.homes == nil || c.homeDir() == c.home
}

func (c *computerFS) driveApp() driveApp {
	a := driveApp{Owner: c.owner()}
	if c.driveCLI == nil || c.driveCLI() == "" {
		return a
	}
	a.Installed = true
	if s, err := driveStatus(); err == nil {
		a.Running, a.SignedIn, a.Unlocked, a.Folders = true, s.SignedIn, s.Unlocked, s.Folders
	}
	return a
}

// drivePairRun runs `orosdrive pair` with the request on standard input;
// a variable for tests.
var drivePairRun = func(cli string, stdin []byte, standard bool) ([]byte, error) {
	args := []string{"pair"}
	if standard {
		args = append(args, "--standard")
	}
	cmd := exec.Command(cli, args...)
	driveProcAttr(cmd)
	cmd.Stdin = bytes.NewReader(stdin)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(errb.String()), "orosdrive:"))
		if msg == "" {
			msg = err.Error()
		}
		return nil, errors.New(msg)
	}
	return out.Bytes(), nil
}

// driveStartBg starts Drive after a set-up; a variable for tests.
var driveStartBg = func(cli string) error { return driveStart(cli, true) }

func (c *computerFS) driveSetup(w http.ResponseWriter, r *http.Request) {
	if !c.owner() {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "owner", "message": "only the stick's first user can set up orOS Drive"})
		return
	}
	cli := ""
	if c.driveCLI != nil {
		cli = c.driveCLI()
	}
	if cli == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "nodrive", "message": "orOS Drive is not on this computer"})
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<16+1))
	if err != nil || len(body) > 1<<16 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "pair-bad"})
		return
	}
	var in struct {
		Bundle   json.RawMessage `json:"bundle"`
		Standard bool            `json:"standard"`
	}
	if json.Unmarshal(body, &in) != nil || len(in.Bundle) == 0 || in.Bundle[0] != '{' {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "pair-bad"})
		return
	}
	var out json.RawMessage
	err = driveCallWait("POST", "/api/pair", map[string]any{"bundle": in.Bundle, "standard": in.Standard}, &out, 3*time.Minute)
	if errors.Is(err, errDriveOff) {
		// Not running: the command line does the same, then Drive starts.
		stdin, _ := json.Marshal(map[string]any{"bundle": in.Bundle})
		var b []byte
		b, err = drivePairRun(cli, stdin, in.Standard)
		if err == nil {
			out = json.RawMessage(bytes.TrimSpace(b))
			if !json.Valid(out) {
				out = json.RawMessage(`{"ok":true}`)
			}
			if e := driveStartBg(cli); e != nil {
				log.Printf("orOS Drive: start after set-up: %v", e)
			}
		}
	}
	if err != nil {
		// Drive's own word ("pair-bad", "pair-other", …); never the bundle.
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": firstLine(err.Error())})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(out)
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}
