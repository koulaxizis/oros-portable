package main

// The orOS System extension (koulaxizis/oros-usb system/extension) in
// orOS Portable and the desktop apps.
//
// On orOS USB the extension puts sound, brightness, battery, Wi-Fi, power
// and the rest into orOS's Quick settings and talks to the computer
// through the oros-system native messaging host. Here the same extension
// is loaded into the bundled browser (system/ next to the launcher, built
// in by scripts/build.sh), and the launcher itself is its native host:
// Chromium starts "orOS chrome-extension://<id>/" for each message, the
// launcher answers one message and exits.
//
// The answers say platform "portable" and which parts this computer has
// (caps); the extension shows only those. What the launcher does to the
// computer is the user's own wish from orOS: the sound and brightness of
// this computer, sleep, restart and shut down (the extension asks first),
// leaving orOS, full screen or a window. Nothing else is reachable: the
// host answers only the extension's fixed ID (allowed_origins), which
// Chromium enforces, and only the commands below.

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	// hostName is the native messaging name the extension calls.
	hostName = "online.useoros.system"
	// extID follows from the "key" in the extension's manifest.json.
	extID = "hibkbfiidcfohidigfegiadgedhmdecc"
	// sysExtFolder holds the extension next to the launcher.
	sysExtFolder = "system"
	// pingFile: the extension pings every 10 s once orOS has painted;
	// the launcher's watchdog reads its time (watchdog.go).
	pingFile = "ping"
	// sessionFile keeps "full screen or window" (data folder).
	sessionFile = "session.json"
)

// sysExtDir is the extension folder when it is there (full edition and
// the desktop apps); the lite edition has none.
func sysExtDir(lay layout) string {
	d := filepath.Join(lay.root, sysExtFolder)
	if _, err := os.Stat(filepath.Join(d, "manifest.json")); err != nil {
		return ""
	}
	return d
}

// bundledExtensions are the extension folders next to the launcher that
// the bundled browser loads, in this order: the System extension, the
// orOS add-on (Passwords fill and save on web pages, its orOS address
// preset to this launcher's by oros-usb scripts/addon.sh) and uBlock
// Origin Lite, and chromium-web-store (extpolicy.go). The Internet window opens in the same profile (sysweb.go),
// so the add-on there reaches orOS. The lite edition has none.
func bundledExtensions(lay layout) []string {
	var out []string
	for _, name := range []string{sysExtFolder, addonDir, ubolDir, webstoreDir} {
		d := filepath.Join(lay.root, name)
		if _, err := os.Stat(filepath.Join(d, "manifest.json")); err != nil {
			continue
		}
		if name == ubolDir {
			if d = writableExt(lay, d); d == "" {
				continue
			}
		}
		out = append(out, d)
	}
	return out
}

// writableExt: Chromium writes an unpacked extension's indexed filter
// rules (uBlock Origin Lite's) into the extension's own folder and refuses
// to load it from a read-only one, with a dialog over orOS. The stick and
// the Windows setup keep it writable; the AppImage and the .deb do not,
// so there it runs from a copy in the data folder, made again when the
// program brings another manifest. "" when no copy can be made.
func writableExt(lay layout, dir string) string {
	probe := filepath.Join(dir, ".oros-write-test")
	if f, err := os.OpenFile(probe, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644); err == nil {
		f.Close()
		os.Remove(probe)
		return dir
	}
	copyDir := filepath.Join(lay.data, filepath.Base(dir))
	want, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return ""
	}
	if have, err := os.ReadFile(filepath.Join(copyDir, "manifest.json")); err == nil && bytes.Equal(have, want) {
		return copyDir
	}
	tmp := copyDir + ".new"
	os.RemoveAll(tmp)
	if err := os.MkdirAll(lay.data, 0o755); err != nil {
		log.Printf("extension copy %s: %v", dir, err)
		return ""
	}
	if err := copyTree(dir, tmp, false); err != nil {
		log.Printf("extension copy %s: %v", dir, err)
		os.RemoveAll(tmp)
		return ""
	}
	os.RemoveAll(copyDir)
	if err := os.Rename(tmp, copyDir); err != nil {
		log.Printf("extension copy %s: %v", dir, err)
		return ""
	}
	return copyDir
}

// joinExtensions merges every --load-extension flag into the first one:
// Chromium reads only one, and OROS_PORTABLE_BROWSER_ARGS (orOS USB, the
// tests) may bring its own.
func joinExtensions(args []string) []string {
	const flag = "--load-extension="
	var dirs []string
	at := -1
	out := make([]string, 0, len(args))
	for _, a := range args {
		if !strings.HasPrefix(a, flag) {
			out = append(out, a)
			continue
		}
		for _, d := range strings.Split(strings.TrimPrefix(a, flag), ",") {
			if d != "" && !containsString(dirs, d) {
				dirs = append(dirs, d)
			}
		}
		if at < 0 {
			at = len(out)
			out = append(out, "")
		}
	}
	if at < 0 {
		return out
	}
	if len(dirs) == 0 {
		return append(out[:at], out[at+1:]...)
	}
	out[at] = flag + strings.Join(dirs, ",")
	return out
}

func containsString(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// session is the window preference.
type session struct {
	Fullscreen bool `json:"fullscreen"`
}

// loadSession: the stick opens in full screen, like a started computer;
// the desktop apps open in a window, like other programs. A saved choice
// wins.
func loadSession(lay layout) session {
	s := session{Fullscreen: !lay.installed}
	if b, err := os.ReadFile(filepath.Join(lay.userFolder(), sessionFile)); err == nil {
		_ = json.Unmarshal(b, &s)
	}
	return s
}

func saveSession(lay layout, s session) error {
	b, _ := json.Marshal(s)
	if err := os.MkdirAll(lay.userFolder(), 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(lay.userFolder(), sessionFile), b, 0o644)
}

// sysBrowserArgs are the extra browser flags when extensions are there
// and the browser is the bundled one (Edge and Chrome refuse
// --load-extension). The extensions load with every window, because the
// first window started on the profile decides what the browser loads;
// full screen applies to the main orOS window only. With the System
// extension it also registers the launcher as its native host.
func sysBrowserArgs(lay layout, c candidate, url string) []string {
	if !c.bundled {
		return nil
	}
	ext := bundledExtensions(lay)
	if len(ext) == 0 {
		return nil
	}
	if sysExtDir(lay) != "" {
		registerHostOnce(lay, c.profile)
	}
	applyExtPolicyOnce(lay)
	args := []string{"--load-extension=" + strings.Join(ext, ",")}
	if webstoreHere(lay) {
		args = append(args, mimeFlag)
	}
	if url == appURL && loadSession(lay).Fullscreen {
		args = append(args, "--start-fullscreen")
	}
	return args
}

var (
	hostMu      sync.Mutex
	hostDone    = map[string]bool{}
	hostCleanup []func()
)

// registerHostOnce registers the host for a profile once per run.
func registerHostOnce(lay layout, profile string) {
	hostMu.Lock()
	defer hostMu.Unlock()
	if hostDone[profile] {
		return
	}
	hostDone[profile] = true
	exe, err := os.Executable()
	if err != nil {
		log.Printf("system host: %v", err)
		return
	}
	if p := os.Getenv("APPIMAGE"); p != "" {
		exe = p // the mount point changes with every start
	}
	undo, err := registerHost(lay, profile, exe)
	if err != nil {
		log.Printf("system host: %v", err)
	}
	hostCleanup = append(hostCleanup, undo)
}

// unregisterHost takes back what registerHost changed outside the stick
// (the Windows registry key of a portable copy).
func unregisterHost() {
	hostMu.Lock()
	defer hostMu.Unlock()
	for _, f := range hostCleanup {
		f()
	}
	hostCleanup = nil
	hostDone = map[string]bool{}
	policyDone = false
}

// hostManifest is the native messaging manifest that points Chromium at
// this launcher.
func hostManifest(exe string) []byte {
	b, _ := json.MarshalIndent(map[string]any{
		"name":            hostName,
		"description":     "orOS system (sound, power, updates) for orOS Portable",
		"path":            exe,
		"type":            "stdio",
		"allowed_origins": []string{"chrome-extension://" + extID + "/"},
	}, "", "  ")
	return b
}

// ---------- the host ----------

type sysRequest struct {
	Cmd   string `json:"cmd"`
	On    bool   `json:"on,omitempty"`
	Value int    `json:"value,omitempty"`
	Mode  string `json:"mode,omitempty"`
	// Model is a local AI model (ai.go): ai.install and ai.forget.
	Model string `json:"model,omitempty"`
	// Wi-Fi (sysnet.go). The password is used once and never logged.
	SSID     string `json:"ssid,omitempty"`
	Password string `json:"password,omitempty"`
	// Web is orOS's own part of a problem report (Settings › System ›
	// Report a problem, already shown to the person); it goes into the
	// zip as oros.txt.
	Web string `json:"web,omitempty"`
	// Screen lock with Windows Hello or a fingerprint (lockbio.go): the
	// page's id for its record and the line the prompt shows.
	Kid  string `json:"kid,omitempty"`
	Text string `json:"text,omitempty"`
	// Theme is orOS's light or dark (theme.set; theme.go).
	Theme string `json:"theme,omitempty"`
	// Kind is the action of power.at: off, reboot, sleep or hibernate
	// (powerat.go); Value its delay in seconds.
	Kind string `json:"kind,omitempty"`
	// Awake and Job come with the ping: orOS's Keep awake is on, or a
	// long orOS job runs (awake.go).
	Awake bool `json:"awake,omitempty"`
	Job   bool `json:"job,omitempty"`
	// Cats are Free up space category ids (clean.go); the host builds
	// every path itself.
	Cats []string `json:"cats,omitempty"`
	// ID is a Software Center catalog id (soft.*, tools.go); the host
	// looks up everything else itself.
	ID string `json:"id,omitempty"`
}

type sysReply map[string]any

// isHostCall: Chromium starts a native host with the caller's origin as
// the first argument (and on Windows a --parent-window after it).
func isHostCall(args []string) bool {
	return len(args) > 1 && strings.HasPrefix(args[1], "chrome-extension://")
}

// runSysHost answers native messages until Chromium closes stdin: each
// message is a 32-bit length in native (little-endian) byte order and
// that much JSON.
func runSysHost(lay layout, in io.Reader, out io.Writer) error {
	r := bufio.NewReader(in)
	for {
		var n uint32
		if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if n > 1<<20 {
			return fmt.Errorf("message too large: %d", n)
		}
		buf := make([]byte, n)
		if _, err := io.ReadFull(r, buf); err != nil {
			return err
		}
		var req sysRequest
		var res sysReply
		if err := json.Unmarshal(buf, &req); err != nil {
			res = sysReply{"ok": false, "error": "bad request"}
		} else {
			res = handleSys(lay, req)
		}
		b, _ := json.Marshal(res)
		if err := binary.Write(out, binary.LittleEndian, uint32(len(b))); err != nil {
			return err
		}
		if _, err := out.Write(b); err != nil {
			return err
		}
	}
}

// sysPlatform is what this build can do; tests replace it.
var sysPlatform platformOps = hostPlatform()

// platformOps is the part that differs between Windows and Linux
// (sys_windows.go, sys_linux.go).
type platformOps interface {
	volume() (level int, muted bool, ok bool)
	setVolume(level int) error
	setMute(on bool) error
	battery() (percent int, charging bool, ok bool)
	brightness() (level int, ok bool)
	setBrightness(level int) error
	power(action string) error // "off", "reboot", "sleep"
	downloads() string
}

func ok(r sysReply) sysReply {
	if r == nil {
		r = sysReply{}
	}
	r["ok"] = true
	return r
}

func sysFail(err error) sysReply {
	return sysReply{"ok": false, "error": err.Error()}
}

var errUnsupported = errors.New("not available in orOS Portable")

func handleSys(lay layout, req sysRequest) sysReply {
	if req.Cmd != "ping" && req.Cmd != "status" {
		log.Printf("system: %s", req.Cmd)
	}
	p := sysPlatform
	if r, done := handleNet(req); done {
		return r
	}
	switch req.Cmd {
	case "ping":
		touch(filepath.Join(lay.data, pingFile))
		awakeWish(lay, awakeMode(req.Awake, req.Job))
		// orOS Bridge's open pairing code, shown over orOS (bridge.go)
		if c := bridgeCode(lay); c != "" {
			return ok(sysReply{"bridgeCode": c})
		}
		return ok(nil)
	case "bridge.code":
		return ok(sysReply{"code": bridgeCode(lay)})
	case "status":
		return ok(sysStatus(lay, p))
	case "volume.set":
		if err := p.setVolume(clamp(req.Value, 0, 100)); err != nil {
			return sysFail(err)
		}
		return ok(nil)
	case "volume.mute":
		if err := p.setMute(req.On); err != nil {
			return sysFail(err)
		}
		return ok(nil)
	case "brightness.set":
		if err := p.setBrightness(clamp(req.Value, 5, 100)); err != nil {
			return sysFail(err)
		}
		return ok(nil)
	case "power.off", "power.reboot", "power.sleep":
		if err := p.power(strings.TrimPrefix(req.Cmd, "power.")); err != nil {
			return sysFail(err)
		}
		return ok(nil)
	case "power.at":
		// Shut down later (powerat.go): an action from a fixed set and
		// seconds; the waiter runs it.
		p, err := powerAtSchedule(lay, req.Kind, req.Value)
		if err != nil {
			return sysFail(err)
		}
		return powerAtReply(p, true)
	case "power.cancel":
		if err := powerAtCancel(lay); err != nil {
			return sysFail(err)
		}
		return powerAtReply(powerAt{}, false)
	case "clean.cats":
		// Free up space (clean.go): what this computer offers.
		return ok(sysReply{"cats": cleanAvailable()})
	case "clean.scan", "clean.run":
		if len(req.Cats) == 0 || len(req.Cats) > len(cleanOrder) {
			return sysFail(errors.New("no categories"))
		}
		if req.Cmd == "clean.scan" {
			return cleanScan(lay, req.Cats)
		}
		return cleanRun(lay, req.Cats)
	case "power.timer":
		p, on := powerAtStatus(lay)
		return powerAtReply(p, on)
	case "window.mode":
		// bg.js has already changed the window; this keeps the choice.
		if req.Mode != "fullscreen" && req.Mode != "window" {
			return sysFail(errors.New("unknown mode"))
		}
		if err := saveSession(lay, session{Fullscreen: req.Mode == "fullscreen"}); err != nil {
			return sysFail(err)
		}
		return ok(nil)
	case "sysinfo":
		// The Computer card in orOS Settings › Device (sysinfo.go).
		return sysInfoReply()
	case "report":
		f, err := writeSysReport(lay, p.downloads(), req.Web)
		if err != nil {
			return sysFail(err)
		}
		return ok(sysReply{"file": filepath.Base(f)})
	case "update.check":
		return updateCheck(lay)
	case "update.start":
		return updateStart(lay)
	case "update.status":
		return updateStatus(lay)
	case "theme.set":
		if err := saveTheme(lay, req.Theme); err != nil {
			return sysFail(err)
		}
		return ok(nil)
	case "web.open":
		return openWeb(lay)
	case "tor.open":
		return openTor(lay)
	case "tor.status":
		return torStatus(lay)
	case "tor.remove":
		return removeTor(lay)
	case "claude.status", "claude.install", "claude.open", "claude.remove":
		return claudeHost(lay, req.Cmd)
	case "ai.status", "ai.start", "ai.install", "ai.forget", "ai.gpu", "ai.remove":
		return aiHost(lay, req)
	case "bio.state", "bio.seal", "bio.open", "bio.clear":
		return bioHost(lay, req)
	case "soft.list", "soft.install", "soft.update", "soft.remove":
		return toolsHost(lay, req)
	}
	return sysFail(errUnsupported)
}

// sysStatus is the extension's "status": the same fields as on orOS USB
// where this computer has them, plus what this edition offers.
func sysStatus(lay layout, p platformOps) sysReply {
	r := sysReply{
		"platform": "portable",
		"os":       runtime.GOOS,
		"version":  version,
		"window":   map[bool]string{true: "fullscreen", false: "window"}[loadSession(lay).Fullscreen],
		"caps": map[string]bool{
			// Parts the extension shows; the rest stays hidden.
			"sound": true, "screen": true, "power": true, "sleep": true,
			"exit": true, "window": true, "report": true,
			"update":  true,                                                 // installed copies too (sysupdate.go)
			"web":     webBrowser(lay) != "",                                // the Internet window (sysweb.go)
			"tor":     webBrowser(lay) != "" && torAvailable(lay),           // tor.go
			"ai":      aiAvailable(lay),                                     // ai.go
			"claude":  claudeAvailable(lay),                                 // claude.go
			"bio":     bioPlatform.kind() != "",                             // lockbio.go
			"powerAt": runtime.GOOS == "windows" || runtime.GOOS == "linux", // Shut down later (powerat.go)
			"sysinfo": true,                                                 // the Computer card (sysinfo.go)
			"tools":   toolsAvailable(lay),                                  // the Software Center's Tools (tools.go)
		},
	}
	if v, m, ok := p.volume(); ok {
		r["volume"] = v
		r["muted"] = m
	}
	if b, ok := p.brightness(); ok {
		r["brightness"] = b
	}
	if pc, ch, ok := p.battery(); ok {
		r["battery"] = map[string]any{"percent": pc, "charging": ch}
	}
	netStatus(r, r["caps"].(map[string]bool))
	return r
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func touch(path string) {
	now := time.Now()
	if err := os.Chtimes(path, now, now); err != nil {
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		_ = os.WriteFile(path, nil, 0o644)
	}
}
