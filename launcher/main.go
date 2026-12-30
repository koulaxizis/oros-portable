// orOS Portable launcher.
//
// Serves the orOS files that sit next to it on the USB stick from a tiny
// loopback-only web server, then opens a Chromium-family browser in app mode
// with its profile stored on the stick. Closing the window stops the server.
//
// Usage:
//
//	oros-portable           start orOS (default)
//	oros-portable update    replace app/ with the latest orOS from GitHub
//	oros-portable serve     only run the server (debugging)
//	oros-portable remove-menu  remove the menu entry an AppImage added
//	oros-portable tray      installed copies: the tray icon (tray.go)
//	oros-portable quick     the small "Add or search" window (tray.go)
//	oros-portable statusline  Claude Code's status line; keeps its limits for orOS (aiusage.go)
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// The port is part of the origin, and the origin owns the data. It must
// never change, or every user would "lose" their data after an upgrade.
const (
	port       = 47800
	appURL     = "http://localhost:47800/"
	markerPath = "/__oros-portable"
	markerBody = "oros-portable"
	// The computer files API (computerfs.go), off unless orOS USB asks.
	fsPrefix = "/__oros/fs/"
)

var version = "0.1.0"

// appTitle names the launcher in messages and dialogs.
var appTitle = "orOS Portable"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "statusline" {
		// Claude Code's status line (aiusage.go): no window, no log, at once.
		os.Exit(statuslineMain(os.Stdin, os.Stdout, time.Now()))
	}
	root, err := rootDir()
	if err != nil {
		fail("Cannot find the orOS Portable folder: " + err.Error())
	}
	lay := newLayout(root)
	if lay.installed {
		appTitle = "orOS"
	}
	if isHostCall(os.Args) {
		// Chromium started the launcher as the System extension's host.
		appendLog(lay.data)
		hostParentWindow = parentWindowArg(os.Args)
		if err := runSysHost(lay, os.Stdin, os.Stdout); err != nil {
			log.Printf("system host: %v", err)
		}
		return
	}
	if len(os.Args) > 1 && (os.Args[1] == "disks" || os.Args[1] == "mount") {
		// The disk helper of "This computer" (hostdisks_linux.go).
		appendLog(lay.data)
		os.Exit(diskHelper(os.Args[1], os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "tor" {
		// The Tor button's download or window (tor.go).
		appendLog(lay.data)
		os.Exit(torMain(lay, os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "claude" {
		// Claude desktop's download (claude.go).
		appendLog(lay.data)
		os.Exit(claudeMain(lay, os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "tools" {
		// A Software Center tool's install, update or removal (tools.go).
		appendLog(lay.data)
		os.Exit(toolsMain(lay, os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "ai" {
		// The local AI's download, start or stop (ai.go).
		appendLog(lay.data)
		os.Exit(aiMain(lay, os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "power-wait" {
		// Shut down later: the waiter the System host started (powerat.go).
		appendLog(lay.data)
		os.Exit(powerWaitMain(lay, os.Args[2:], time.Sleep))
	}
	if len(os.Args) > 1 && os.Args[1] == "awake-hold" {
		// Keep awake in the background: the holder the System host
		// started (awake.go).
		appendLog(lay.data)
		os.Exit(awakeHoldMain(lay, time.Sleep))
	}
	if len(os.Args) > 1 && os.Args[1] == "update-stage" {
		appendLog(lay.data)
		stageUpdate(lay)
		return
	}
	cmd := ""
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-psn_") { // an old macOS's Finder adds -psn_<n>
		cmd = os.Args[1]
	}
	setupLog(lay.data, logName(cmd))
	packsAPI.setDir(filepath.Join(lay.data, "packs")) // offline packs, one copy for every profile (packs.go)
	defer unregisterHost()
	switch cmd {
	case "", "run":
		if lay.installed {
			integrateAppImage(lay)
		}
		if beforeStart(lay, false) {
			return // the setup of a new version takes over
		}
		run(lay)
	case "tray":
		runTray(lay)
	case "quick":
		runQuick(lay)
	case "drive":
		runDrive(lay)
	case "serve":
		serveOnly(lay)
	case "update":
		msg, err := updateNow(lay)
		if err != nil {
			fail(updateFailedText(err))
		}
		notify(msg)
	case "remove-menu":
		removeAppImageMenu()
	case "version", "--version":
		fmt.Println("oros-portable", version)
	default:
		fail("Unknown command: " + cmd)
	}
}

// rootDir is the folder that holds app/, browser/ and data/. It is the
// launcher's own folder unless OROS_PORTABLE_ROOT points elsewhere.
func rootDir() (string, error) {
	if r := os.Getenv("OROS_PORTABLE_ROOT"); r != "" {
		return filepath.Abs(r)
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return "", err
	}
	return macBundleRoot(filepath.Dir(exe)), nil
}

// logName: the tray keeps a log of its own. It starts next to a window
// (traystart.go), and a shared launcher.log would lose the window's lines.
func logName(cmd string) string {
	if cmd == "tray" {
		return trayLogFile
	}
	return "launcher.log"
}

func setupLog(dir, name string) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return
	}
	// The file first: a Windows GUI build (-H=windowsgui) has no stderr,
	// and MultiWriter stops at the first writer that fails, which left
	// launcher.log empty on Windows.
	log.SetOutput(io.MultiWriter(f, os.Stderr))
}

// appendLog is the log of the short runs (the native host, the update
// download): they must not wipe launcher.log of the window that is open.
// It starts again when it passes a megabyte.
func appendLog(dir string) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	name := filepath.Join(dir, "system.log")
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if st, err := os.Stat(name); err == nil && st.Size() > 1<<20 {
		flags |= os.O_TRUNC
	}
	f, err := os.OpenFile(name, flags, 0o644)
	if err != nil {
		log.SetOutput(io.Discard)
		return
	}
	log.SetOutput(f) // never stdout: that is the host's channel to Chromium
}

func run(lay layout) {
	if runtime.GOOS == "darwin" && lay.installed {
		runMac(lay, appURL) // the menu bar app (macos.go)
		return
	}
	appDir := lay.appDir()
	if _, err := os.Stat(filepath.Join(appDir, "index.html")); err != nil {
		fail("The app folder is missing next to the launcher: " + appDir)
	}
	if err := profileDirUsable(lay.data); err != nil {
		log.Printf("profile folder: %v", err)
		fail("This stick's format (exFAT or FAT32) cannot hold the browser's data on Linux. Format the stick as NTFS and copy orOS Portable to it again; on Windows it works as it is.")
	}

	runWindow(lay, appDir, appURL)
}

// runWindow serves orOS, opens one browser window at url and keeps the
// server up until the browser is done with the profile. When another
// launcher (a window, the tray) serves already, it only opens the window.
func runWindow(lay layout, appDir, url string, extra ...string) {
	srv, err := claimPort(appDir)
	if err != nil {
		return // claimPort told the user
	}
	startTrayAlongside(lay) // installed on Windows: the tray icon too (traystart.go)
	if srv == nil {
		log.Printf("server already running, opening a window only")
		_ = runSession(lay, url, extra, launchBrowser)
		return
	}
	defer shutdown(srv)
	startBridge(lay) // plugins and the sound card for Studio (bridge.go)
	defer stopBridge(lay)
	startAI(lay) // the local AI for the Assistant, when installed (ai.go)
	defer stopAI(lay)

	checkUpdatesLater(lay)
	// runSession picks whose profile opens (session.go): without users,
	// the data folder's, as always.
	if err := runSession(lay, url, extra, launchBrowser); err != nil {
		fail(err.Error())
	}
	log.Printf("browser closed; data is saved")
}

func serveOnly(lay layout) {
	srv, err := startServer(lay.appDir())
	if err != nil {
		fail(err.Error())
	}
	defer shutdown(srv)
	log.Printf("serving %s at %s (Ctrl+C to stop)", lay.appDir(), appURL)
	select {}
}

type servers []*http.Server

func shutdown(s servers) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for _, h := range s {
		_ = h.Shutdown(ctx)
	}
}

// startServer listens on IPv4 and, when available, IPv6 loopback, because
// "localhost" may resolve to either. Nothing is reachable from the network.
func startServer(appDir string) (servers, error) {
	return startServerWith(newHandler(appDir), appDir)
}

func startServerWith(handler http.Handler, appDir string) (servers, error) {
	ln4, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return nil, err
	}
	out := servers{serve(ln4, handler)}
	if ln6, err := net.Listen("tcp", fmt.Sprintf("[::1]:%d", port)); err == nil {
		out = append(out, serve(ln6, handler))
	}
	log.Printf("%s %s serving %s", appTitle, version, appDir)
	return out, nil
}

func serve(ln net.Listener, h http.Handler) *http.Server {
	s := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := s.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("server: %v", err)
		}
	}()
	return s
}

func alreadyRunning() bool {
	c := http.Client{Timeout: 2 * time.Second}
	r, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d%s", port, markerPath))
	if err != nil {
		return false
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 64))
	return r.StatusCode == 200 && string(b) == markerBody
}

// Go reads MIME types from the Windows registry, which some programs
// corrupt (".js" as text/plain breaks module scripts), so the types that
// orOS needs are pinned here.
var mimeTypes = map[string]string{
	".html": "text/html; charset=utf-8", ".htm": "text/html; charset=utf-8",
	".js": "text/javascript; charset=utf-8", ".mjs": "text/javascript; charset=utf-8",
	".css": "text/css; charset=utf-8", ".json": "application/json",
	".webmanifest": "application/manifest+json", ".txt": "text/plain; charset=utf-8",
	".md": "text/markdown; charset=utf-8", ".svg": "image/svg+xml",
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
	".gif": "image/gif", ".webp": "image/webp", ".ico": "image/x-icon",
	".woff": "font/woff", ".woff2": "font/woff2", ".ttf": "font/ttf", ".otf": "font/otf",
	".mp3": "audio/mpeg", ".ogg": "audio/ogg", ".wav": "audio/wav", ".mp4": "video/mp4",
	".webm": "video/webm", ".wasm": "application/wasm", ".xml": "application/xml",
	".pdf": "application/pdf", ".csv": "text/csv; charset=utf-8", ".zip": "application/zip",
}

func newHandler(appDir string) http.Handler {
	return newDirHandler(func() string { return appDir })
}

// newDirHandler serves the folder that dir names at each request, so the
// tray, which runs for days, can switch to a downloaded orOS.
func newDirHandler(dir func() string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Reject other Host names so a web page cannot reach this server
		// through DNS rebinding.
		if !allowedHost(r.Host) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if r.URL.Path == driveSignInPath {
			// orOS Drive asks whether its Dropbox sign-in can come through
			// here (drive.go).
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = io.WriteString(w, `{"ok":true}`)
			return
		}
		if to, ok := driveRedirect(r); ok {
			http.Redirect(w, r, to, http.StatusFound) // Dropbox's answer for orOS Drive
			return
		}
		if r.URL.Path == markerPath {
			w.Header().Set("Content-Type", "text/plain")
			_, _ = io.WriteString(w, markerBody)
			return
		}
		if r.URL.Path == loginPath || strings.HasPrefix(r.URL.Path, loginAssets) {
			serveLogin(w, r) // the sign-in window (usersapi.go)
			return
		}
		if strings.HasPrefix(r.URL.Path, usersPrefix) {
			if usersAPI == nil {
				http.NotFound(w, r)
				return
			}
			usersAPI.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == updatePath {
			if updAPI == nil {
				http.NotFound(w, r)
				return
			}
			updAPI.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == gateHostPath {
			if gateAPI == nil {
				http.NotFound(w, r)
				return
			}
			gateAPI.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, mailPrefix) {
			mailAPI.ServeHTTP(w, r) // orOS Mail's local servers (mailsock.go)
			return
		}
		if strings.HasPrefix(r.URL.Path, fsPrefix) {
			if fsAPI == nil {
				http.NotFound(w, r)
				return
			}
			fsAPI.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, packsPrefix) {
			packsAPI.ServeHTTP(w, r) // offline packs on the stick (packs.go)
			return
		}
		if r.URL.Path == mediaPath {
			mediaHub.ServeHTTP(w, r) // what plays, for the tray menu (media.go)
			return
		}
		if r.URL.Path == streamPath {
			streamHub.ServeHTTP(w, r) // station streams, readable for orOS (stream.go)
			return
		}
		if r.URL.Path == linksPCPath {
			serveLinksPC(w, r) // the Claude API's cost with an Admin key (aiusage.go)
			return
		}
		if r.URL.Path == aiClaudePath || r.URL.Path == aiClaudeSetup {
			serveAIClaude(w, r) // the Claude plan's limits from Claude Code (aiusage.go)
			return
		}
		if r.URL.Path == mapTilesPath {
			mapTilesHub.ServeHTTP(w, r) // offline map packs, readable for orOS (maptiles.go)
			return
		}
		if r.URL.Path == gamesPath {
			gamesHub.ServeHTTP(w, r) // the computer's games, for the Game Center (games.go)
			return
		}
		if r.URL.Path == gateBeatPath {
			gateBeats.ServeHTTP(w, r) // the Gate's link, for the tray (gatebeat.go)
			return
		}
		if r.URL.Path == notifyPath {
			notifAPI.ServeHTTP(w, r) // orOS notifications on the computer (osnotify.go)
			return
		}
		if r.URL.Path == openPath {
			serveOpen(w, r) // the desktop bar asks for the main window (deskbar.go)
			return
		}
		if r.URL.Path == barPath {
			// The desktop bar's own address (deskbar.go), like quickPath.
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		if r.URL.Path == quickPath {
			// The small window's own address (window.go); the browser keeps
			// the "#quick-win" fragment across the redirect.
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if t, ok := mimeTypes[strings.ToLower(filepath.Ext(r.URL.Path))]; ok {
			w.Header().Set("Content-Type", t)
		}
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if strings.HasSuffix(r.URL.Path, "/") || strings.HasSuffix(r.URL.Path, ".html") {
			if fsAPI != nil {
				fsAPI.setCookie(w)
			}
			mailAPI.setCookie(w)
			streamHub.setCookie(w)
			packsAPI.setCookie(w)
			mapTilesHub.setCookie(w)
			gamesHub.setCookie(w)
		}
		http.FileServer(http.Dir(dir())).ServeHTTP(w, r)
	})
}

func allowedHost(h string) bool {
	switch h {
	case fmt.Sprintf("localhost:%d", port), fmt.Sprintf("127.0.0.1:%d", port), fmt.Sprintf("[::1]:%d", port):
		return true
	}
	return false
}

// browserArgs keeps the browser quiet: no first-run pages, no sync, no
// background calls home, and the passwords stay in the profile on the stick.
func browserArgs(profile, url string, extra ...string) []string {
	args := []string{
		"--user-data-dir=" + profile,
		"--app=" + url,
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-sync",
		"--disable-features=Translate,MediaRouter,OptimizationHints",
	}
	// Add-ons the system's managed policy installs (orOS USB's
	// ExtensionInstallForcelist: Proton VPN and the others the person
	// ticked) are fetched by background networking; with it off they never
	// installed (failure_reason 24, beta.14 live test).
	if !forcedAddons() {
		args = append(args, "--disable-background-networking")
	}
	if runtime.GOOS == "linux" {
		args = append(args, "--password-store=basic")
	}
	args = append(args, extra...)
	return joinExtensions(append(args, extraArgs()...))
}

// policyDir is where Chromium reads managed policies on Linux.
var policyDir = "/etc/chromium/policies/managed"

// forcedAddons: a managed policy asks Chromium to install add-ons.
var forcedAddons = func() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	files, _ := filepath.Glob(filepath.Join(policyDir, "*.json"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var p struct {
			Forced []string `json:"ExtensionInstallForcelist"`
		}
		if json.Unmarshal(b, &p) == nil && len(p.Forced) > 0 {
			return true
		}
	}
	return false
}

// extraArgs lets tests add flags such as --headless=new.
func extraArgs() []string {
	return strings.Fields(os.Getenv("OROS_PORTABLE_BROWSER_ARGS"))
}

type candidate struct {
	path    string
	profile string
	bundled bool // the browser on the stick (or the test's): it loads the System extension
}

// browserCandidates lists the bundled browser first, then installed
// Chromium-family browsers. A system browser gets its own profile folder,
// because a profile written by a newer Chromium may not open in an older one.
func browserCandidates(lay layout) []candidate {
	data := lay.userFolder()
	var out []candidate
	if p := os.Getenv("OROS_PORTABLE_BROWSER"); p != "" {
		out = append(out, candidate{p, filepath.Join(data, "profile"), true})
	}
	for _, p := range bundledBrowsers(lay.root) {
		out = append(out, candidate{p, filepath.Join(data, "profile"), true})
	}
	for _, p := range systemBrowsers() {
		out = append(out, candidate{p, filepath.Join(data, "profile-system"), false})
	}
	return out
}

func bundledBrowsers(root string) []string {
	b := filepath.Join(root, "browser")
	switch runtime.GOOS {
	case "windows":
		return existing(filepath.Join(b, "windows", "chrome.exe"))
	case "darwin":
		return nil // orOS.app carries no browser (macos.go)
	}
	return existing(filepath.Join(b, "linux", "chrome"))
}

func systemBrowsers() []string {
	if runtime.GOOS == "windows" {
		var paths []string
		for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
			base := os.Getenv(env)
			if base == "" {
				continue
			}
			paths = append(paths,
				filepath.Join(base, "Chromium", "Application", "chrome.exe"),
				filepath.Join(base, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
				filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"),
				filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"))
		}
		return existing(paths...)
	}
	if runtime.GOOS == "darwin" {
		home, _ := os.UserHomeDir()
		return macBrowsers("/Applications", filepath.Join(home, "Applications"))
	}
	var out []string
	for _, name := range []string{"chromium", "chromium-browser", "brave-browser", "microsoft-edge", "google-chrome", "google-chrome-stable"} {
		if p, err := exec.LookPath(name); err == nil {
			out = append(out, p)
		}
	}
	return out
}

func existing(paths ...string) []string {
	var out []string
	for _, p := range paths {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			out = append(out, p)
		}
	}
	return out
}

// launchBrowser runs the first browser that starts and waits until its
// window closes. A browser that dies within a few seconds with an error
// (for example a sandbox that the host system blocks) is skipped.
func launchBrowser(lay layout, url string, extra ...string) error {
	list := browserCandidates(lay)
	if len(list) == 0 {
		return errors.New("No browser was found. Put the browser folder next to the launcher, or install Chromium, Edge, Brave or Chrome.")
	}
	for _, c := range list {
		args := append(append([]string{}, extra...), sysBrowserArgs(lay, c, url)...)
		gpuRetried, lockWaited := false, false
		var busySince time.Time
		for try := 0; try < 3; try++ {
			log.Printf("starting %s (profile %s)", c.path, c.profile)
			cmd := exec.Command(c.path, windowArgs(c.profile, url, args)...)
			start := time.Now()
			gaveUp, err := runWatched(lay, c, url, cmd, !gpuRetried)
			if gaveUp {
				if gpuRetried {
					return nil
				}
				// No sign of life from orOS: start again once, without the
				// GPU (the usual cause of a white window).
				gpuRetried = true
				waitProfileClosed(c.profile)
				args = append(args, "--disable-gpu")
				continue
			}
			if err != nil && time.Since(start) < 5*time.Second {
				if exeBusy(err) {
					// Its file is held (an update, a scan): wait for it
					// and start it again, never another browser (EXE-BUSY).
					if busySince.IsZero() {
						busySince = time.Now()
					}
					if !waitExeBusy(c, busySince) {
						return errExeBusy()
					}
					try--
					continue
				}
				if profileHeld(c, err) {
					// Its profile is held: wait for it and start this
					// browser again, never another one (profilewait.go).
					if lockWaited || !waitProfileFree(c) {
						return errProfileBusy()
					}
					lockWaited = true
					continue
				}
				log.Printf("browser failed early: %v, trying the next one", err)
				break
			}
			waitProfileClosed(c.profile)
			return nil
		}
	}
	return errors.New("None of the browsers could start. See " + filepath.Join(lay.data, "launcher.log") + ".")
}

// waitProfileClosed keeps the server up while the browser still uses the
// profile. The process we started can exit while the window stays open:
// a browser may restart itself on its first run or after an update, and
// a second start hands the window to the process that runs already.
// Stopping the server then showed "Connection refused". On the first run
// a browser can take long to set up a new profile on a slow stick before
// it locks it, so we give it a minute to appear.
func waitProfileClosed(profile string) {
	for i := 0; i < 60 && !profileInUse(profile); i++ {
		time.Sleep(time.Second)
	}
	for profileInUse(profile) {
		time.Sleep(time.Second)
	}
}
