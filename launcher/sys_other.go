//go:build !linux && !windows

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

// Other systems (the Mac): orOS.app has no bundled browser, so nothing
// loads the System extension that this host serves (syshost.go). These
// answers keep the host whole without touching the computer.
type otherOps struct{}

func hostPlatform() platformOps { return otherOps{} }

func (otherOps) volume() (int, bool, bool)  { return 0, false, false }
func (otherOps) setVolume(int) error        { return errUnsupported }
func (otherOps) setMute(bool) error         { return errUnsupported }
func (otherOps) battery() (int, bool, bool) { return 0, false, false }
func (otherOps) brightness() (int, bool)    { return 0, false }
func (otherOps) setBrightness(int) error    { return errUnsupported }
func (otherOps) power(string) error         { return errUnsupported }
func (otherOps) downloads() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Downloads")
}

type otherNet struct{}

func hostNet() netOps { return otherNet{} }

func (otherNet) wifi() wifiState                  { return wifiState{} }
func (otherNet) wifiScan() ([]network, error)     { return nil, errNoWifi }
func (otherNet) wifiConnect(string, string) error { return errNoWifi }
func (otherNet) wifiRadio(bool) error             { return errNoWifi }
func (otherNet) hasBtSettings() bool              { return false }
func (otherNet) btSettings() error                { return errUnsupported }

// registerHost: as on Linux, the host's manifest in the profile.
func registerHost(lay layout, profile, exe string) (func(), error) {
	dir := filepath.Join(profile, "NativeMessagingHosts")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return func() {}, err
	}
	return func() {}, os.WriteFile(filepath.Join(dir, hostName+".json"), hostManifest(exe), 0o644)
}

// detach starts a program that keeps running after this one ends.
func detach(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// killTree ends a browser the watchdog gave up on.
func killTree(p *os.Process) {
	_ = p.Signal(syscall.SIGTERM)
	time.Sleep(3 * time.Second)
	_ = p.Kill()
}

func diskSpace(dir string) (free, total int64, ro bool) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, 0, false
	}
	return int64(st.Bavail) * int64(st.Bsize), int64(st.Blocks) * int64(st.Bsize), st.Flags&1 != 0 // MNT_RDONLY
}

// copyTree copies src to dst (which must not exist), as computerfs.go
// does on Linux and Windows: regular files and folders only, never links.
// verify reads every copy back and compares it with the original.
func copyTree(src, dst string, verify bool) error {
	fi, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if fi.IsDir() {
		if err := os.Mkdir(dst, 0o755); err != nil {
			return err
		}
		ents, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, e := range ents {
			if !e.IsDir() && !e.Type().IsRegular() {
				continue // links and devices are not copied
			}
			if err := copyTree(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name()), verify); err != nil {
				return err
			}
		}
		return nil
	}
	if !fi.Mode().IsRegular() {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(out, h), in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	_ = os.Chtimes(dst, fi.ModTime(), fi.ModTime())
	if verify {
		back, err := os.Open(dst)
		if err != nil {
			return err
		}
		h2 := sha256.New()
		_, err = io.Copy(h2, back)
		back.Close()
		if err != nil {
			return err
		}
		if !bytes.Equal(h.Sum(nil), h2.Sum(nil)) {
			return errors.New("the copy does not match the original")
		}
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func bootMark() string   { return "" }
func canHibernate() bool { return false }
func hibernate() error   { return errUnsupported }
