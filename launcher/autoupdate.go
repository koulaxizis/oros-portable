package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Automatic updates. Two parts:
//
//   - the orOS web app follows koulaxizis/oros main, in every form: the
//     installed apps, the portable stick and orOS USB (with a persistence
//     partition; its session sets OROS_APP_AUTO_UPDATE=1). A new commit
//     is downloaded in the background into app.next and swapped in at the
//     next start, never under a running window (Chris 2026-11-28: orOS USB
//     ran the orOS of its 11-18 image for ten days and missed the newer
//     settings the other devices synced);
//   - the program itself (launcher + browser) of an installed copy follows
//     the releases of this repo: the Windows setup and the AppImage are
//     downloaded in the background and checked against their .sha256
//     files; the setup runs silently at the next start, the AppImage
//     replaces itself. Other installs (.deb) get a message with the
//     download page. A stick's program changes only with a new stick
//     release (and on orOS USB with a system update).
//
// Checks run at most every checkEvery. A file named "no-auto-update" in the
// data folder, or OROS_NO_AUTO_UPDATE, turns all of it off.

var (
	commitAPI  = "https://api.github.com/repos/koulaxizis/oros/commits/main"
	releaseAPI = "https://api.github.com/repos/koulaxizis/oros-portable/releases/latest"
)

const checkEvery = 6 * time.Hour

var httpClient = &http.Client{Timeout: 10 * time.Minute}

// autoUpdatesOn: the program of an installed release build updates itself.
func autoUpdatesOn(lay layout) bool {
	if !lay.installed || os.Getenv("OROS_NO_AUTO_UPDATE") != "" || strings.Contains(version, "-") {
		return false // test builds ("0.0.0-<sha>") never update themselves
	}
	_, err := os.Stat(filepath.Join(lay.data, "no-auto-update"))
	return err != nil
}

// appAutoUpdatesOn: the orOS web app updates itself. Installed copies as
// above; a portable release build too; orOS USB (launcher version
// "usb-<image>") only when its session asks with OROS_APP_AUTO_UPDATE=1,
// which it does with a persistence partition only (without one the home
// folder is in memory and every start would download orOS again).
func appAutoUpdatesOn(lay layout) bool {
	if lay.installed {
		return autoUpdatesOn(lay)
	}
	if os.Getenv("OROS_NO_AUTO_UPDATE") != "" {
		return false
	}
	if _, err := os.Stat(filepath.Join(lay.data, "no-auto-update")); err == nil {
		return false
	}
	return os.Getenv("OROS_APP_AUTO_UPDATE") == "1" || !strings.Contains(version, "-")
}

// beforeStart applies what a previous run downloaded. It returns true when
// it handed over to the Windows setup and the launcher should exit. tray:
// the tray is starting, so a new version starts the tray again, not a window.
func beforeStart(lay layout, tray bool) bool {
	// Another orOS window is open and serving: change nothing under it.
	if alreadyRunning() {
		return false
	}
	// A tray on Windows (traystart.go) runs orOS.exe from the folder the
	// setup replaces, and serves the app folder: it applies both by
	// itself while no window is open (maintain).
	if !tray && trayHoldsProgram(lay) {
		return false
	}
	if autoUpdatesOn(lay) && (runPendingSetup(lay, tray) || (isDebInstall(lay) && runPendingDeb(lay, tray))) {
		return true
	}
	// An installed copy stages orOS by itself; a portable one when "Update
	// orOS" in the System panel asked for it (sysupdate.go).
	applyStagedApp(lay)
	return false
}

// checkUpdatesLater runs the background checks while orOS is open.
func checkUpdatesLater(lay layout) {
	if !appAutoUpdatesOn(lay) || !dueForCheck(lay) {
		return
	}
	go func() {
		appErr := withRetries("app update", func() error { return checkAppUpdate(lay) })
		var progErr error
		if autoUpdatesOn(lay) {
			progErr = withRetries("program update", func() error { return checkProgramUpdate(lay) })
		}
		noteCheck(lay, appErr, progErr)
	}()
}

// quickRetries: a check that breaks is tried again after these waits
// before it counts as failed (retryAfter). On Chris's PC the first check
// after a start broke on four days out of five (2026-11-09..12: "an
// established connection was aborted" in the middle of the download),
// and with the 30-minute retry the new orOS came only after he had
// closed the window that evening, so the PC stayed a day behind.
var quickRetries = []time.Duration{time.Minute, 3 * time.Minute}

// withRetries runs fn, and again after each of quickRetries while it fails.
func withRetries(what string, fn func() error) error {
	err := fn()
	for _, wait := range quickRetries {
		if err == nil {
			return nil
		}
		log.Printf("%s: %v (trying again in %v)", what, err, wait)
		time.Sleep(wait)
		err = fn()
	}
	if err != nil {
		log.Printf("%s: %v", what, err)
	}
	return err
}

const (
	checkStamp = "last-update-check"
	// retryAfter: a check that failed (no network, GitHub refused, the
	// download broke) is tried again this soon, not after checkEvery.
	retryAfter = 30 * time.Minute
	// updateLogFile keeps every check's outcome across starts:
	// launcher.log starts empty with each window, so the reason an
	// update did not arrive was lost (Chris 2026-11-07: an installed
	// copy stayed on orOS 5.44.01 for two days with no trace).
	updateLogFile = "update.log"
	maxUpdateLog  = 64 << 10
)

func dueForCheck(lay layout) bool {
	stamp := filepath.Join(lay.data, checkStamp)
	if st, err := os.Stat(stamp); err == nil && time.Since(st.ModTime()) < checkEvery {
		return false
	}
	_ = os.WriteFile(stamp, []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o644)
	return true
}

// noteCheck writes the outcome to update.log and, when a part failed,
// moves the stamp back so the next check comes after retryAfter.
func noteCheck(lay layout, appErr, progErr error) {
	line := "ok"
	if appErr != nil || progErr != nil {
		line = fmt.Sprintf("app: %v; program: %v", errText(appErr), errText(progErr))
		back := time.Now().Add(retryAfter - checkEvery)
		_ = os.Chtimes(filepath.Join(lay.data, checkStamp), back, back)
	}
	updateLog(lay, fmt.Sprintf("check (orOS %s, %s): %s", appVersion(lay.appDir()), shortSHA(appCommit(lay.appDir())), line))
}

func errText(err error) string {
	if err == nil {
		return "ok"
	}
	return err.Error()
}

// updateLog appends one line to update.log, keeping the newest half
// once the file passes maxUpdateLog.
func updateLog(lay layout, msg string) {
	name := filepath.Join(lay.data, updateLogFile)
	if b, err := os.ReadFile(name); err == nil && len(b) > maxUpdateLog {
		b = b[len(b)-maxUpdateLog/2:]
		if i := strings.IndexByte(string(b), '\n'); i >= 0 {
			b = b[i+1:]
		}
		_ = os.WriteFile(name, b, 0o644)
	}
	f, err := os.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("2006-01-02 15:04:05"), msg)
}

// --- the orOS web app ---

func stagedAppDir(lay layout) string { return filepath.Join(lay.updates, "app.next") }

func applyStagedApp(lay layout) {
	next := stagedAppDir(lay)
	if _, err := os.Stat(filepath.Join(next, "index.html")); err != nil {
		_ = os.RemoveAll(next)
		return
	}
	ver := appVersion(next)
	if cur := appVersion(lay.appDir()); compareVersions(ver, cur) < 0 {
		// Never back to an older orOS (a stick copied back from an
		// old backup, a staged copy left over from before an update).
		_ = os.RemoveAll(next)
		updateLog(lay, "orOS "+ver+" was not applied: "+cur+" is newer")
		return
	}
	if err := swapApp(lay.updates, next); err != nil {
		log.Printf("applying the downloaded orOS: %v", err)
		updateLog(lay, "applying orOS "+ver+" failed: "+err.Error())
		return
	}
	updateLog(lay, "orOS "+ver+" is now in use")
}

// refusedFile remembers a commit whose orOS was older than the one in use,
// so the next checks do not download it again.
const refusedFile = "app.refused"

func checkAppUpdate(lay layout) error {
	latest, err := latestCommit()
	if err != nil {
		return err
	}
	if latest == appCommit(lay.appDir()) || latest == appCommit(stagedAppDir(lay)) {
		return nil
	}
	refused := filepath.Join(lay.updates, refusedFile)
	if b, _ := os.ReadFile(refused); strings.TrimSpace(string(b)) == latest {
		return nil
	}
	if err := os.MkdirAll(lay.updates, 0o755); err != nil {
		return err
	}
	tmp := stagedAppDir(lay) + ".tmp"
	if err := fetchApp(lay.updates, tmp, latest); err != nil {
		return err
	}
	if ver, cur := appVersion(tmp), appVersion(lay.appDir()); compareVersions(ver, cur) < 0 {
		_ = os.RemoveAll(tmp)
		_ = os.WriteFile(refused, []byte(latest+"\n"), 0o644)
		updateLog(lay, "orOS "+ver+" ("+shortSHA(latest)+") is older than "+cur+" in use; kept "+cur)
		return nil
	}
	_ = os.Remove(refused)
	_ = os.RemoveAll(stagedAppDir(lay))
	if err := os.Rename(tmp, stagedAppDir(lay)); err != nil {
		return err
	}
	log.Printf("downloaded orOS %s; it opens at the next start", appCommit(stagedAppDir(lay)))
	updateLog(lay, "downloaded orOS "+appVersion(stagedAppDir(lay))+" ("+shortSHA(latest)+"); it opens at the next start")
	return nil
}

func latestCommit() (string, error) {
	req, _ := http.NewRequest("GET", commitAPI, nil)
	req.Header.Set("Accept", "application/vnd.github.sha")
	r, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 128))
	sha := strings.TrimSpace(string(b))
	if r.StatusCode != 200 || !isCommit(sha) {
		return "", fmt.Errorf("latest commit: %s", r.Status)
	}
	return sha, nil
}

// --- the program (launcher + browser) ---

type release struct {
	Tag    string  `json:"tag_name"`
	Page   string  `json:"html_url"`
	Draft  bool    `json:"draft"`
	Pre    bool    `json:"prerelease"`
	Assets []asset `json:"assets"`
}

type asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
}

func (r release) version() string { return strings.TrimPrefix(r.Tag, "v") }

func (r release) asset(name string) (asset, bool) {
	for _, a := range r.Assets {
		if a.Name == name {
			return a, true
		}
	}
	return asset{}, false
}

func latestRelease() (release, error) {
	var rel release
	r, err := httpClient.Get(releaseAPI)
	if err != nil {
		return rel, err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return rel, fmt.Errorf("latest release: %s", r.Status)
	}
	err = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&rel)
	return rel, err
}

func updatesDir(lay layout) string { return filepath.Join(lay.data, "updates") }

func checkProgramUpdate(lay layout) error {
	rel, err := latestRelease()
	if err != nil {
		return err
	}
	if rel.Draft || rel.Pre || compareVersions(rel.version(), version) <= 0 {
		return nil
	}
	switch {
	case managedByScoop(lay):
		return nil // "scoop update" brings new releases
	case runtime.GOOS == "windows":
		_, err = download(rel, setupName(rel.version()), filepath.Join(updatesDir(lay), setupName(rel.version())))
		if err == nil {
			log.Printf("orOS %s downloaded; it installs at the next start", rel.version())
		}
		return err
	case os.Getenv("APPIMAGE") != "":
		return replaceAppImage(rel, os.Getenv("APPIMAGE"))
	case runtime.GOOS == "darwin":
		return macUpdate(lay, rel, dittoUnzip)
	case isDebInstall(lay):
		return fetchDeb(lay, rel)
	default:
		notifyOnce(lay, rel)
		return nil
	}
}

// managedByScoop: Scoop unpacks the setup into ...\scoop\apps\oros\<ver>
// and updates it itself, so running our setup would install a second copy.
func managedByScoop(lay layout) bool {
	return strings.Contains(strings.ToLower(filepath.ToSlash(lay.root)), "/scoop/apps/")
}

func isDebInstall(lay layout) bool {
	return runtime.GOOS == "linux" && filepath.ToSlash(lay.root) == "/opt/oros"
}

func debName(ver string) string { return "oros_" + ver + "_amd64.deb" }

// fetchDeb downloads the new .deb; the next start offers to install it
// (installing replaces the browser files, which must not happen under an
// open window).
func fetchDeb(lay layout, rel release) error {
	if _, err := exec.LookPath("pkexec"); err != nil {
		notifyOnce(lay, rel)
		return nil
	}
	_, err := download(rel, debName(rel.version()), filepath.Join(updatesDir(lay), debName(rel.version())))
	if err == nil {
		log.Printf("orOS %s downloaded; it is offered at the next start", rel.version())
	}
	return err
}

// runPendingDeb asks, once per version, to install a downloaded .deb.
// pkexec shows the desktop's own password prompt and apt keeps the
// dependencies right. After the install the new orOS starts in our place.
func runPendingDeb(lay layout, tray bool) bool {
	deb, ver := pendingFile(lay, "oros_", "_amd64.deb")
	if deb == "" || triedBefore(lay, ver) {
		return false
	}
	if !ask(fmt.Sprintf("orOS %s is ready. Install it now? Your computer will ask for your password.", ver)) {
		return false
	}
	pkexec, err := exec.LookPath("pkexec")
	if err != nil {
		return false
	}
	out, err := exec.Command(pkexec, "apt-get", "install", "-y", deb).CombinedOutput()
	if err != nil {
		log.Printf("installing %s: %v\n%s", deb, err, out)
		notify("orOS " + ver + " could not be installed. You can download it from https://github.com/koulaxizis/oros-portable/releases")
		return false
	}
	_ = os.Remove(deb)
	if err := exec.Command(filepath.Join(lay.root, "orOS"), relaunchArgs(tray)...).Start(); err != nil {
		return false
	}
	return true
}

// relaunchArgs: what a freshly installed launcher starts with.
func relaunchArgs(tray bool) []string {
	if tray {
		return []string{"tray"}
	}
	return nil
}

func setupName(ver string) string    { return "orOS-Setup-" + ver + ".exe" }
func appImageName(ver string) string { return "orOS-" + ver + "-x86_64.AppImage" }

// download fetches a release asset to dest and checks it against the
// asset's .sha256 file. A file that does not match is deleted.
func download(rel release, name, dest string) (string, error) {
	file, ok := rel.asset(name)
	sum, ok2 := rel.asset(name + ".sha256")
	if !ok || !ok2 {
		return "", fmt.Errorf("release %s has no %s with a checksum", rel.Tag, name)
	}
	want, err := fetchChecksum(sum.URL)
	if err != nil {
		return "", err
	}
	if got, err := fileSHA256(dest); err == nil && got == want {
		return dest, nil // downloaded already
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	tmp := dest + ".part"
	if err := fetchTo(file.URL, tmp); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if got, err := fileSHA256(tmp); err != nil || got != want {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("%s does not match its checksum", name)
	}
	return dest, os.Rename(tmp, dest)
}

func fetchChecksum(url string) (string, error) {
	r, err := httpClient.Get(url)
	if err != nil {
		return "", err
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 1024))
	f := strings.Fields(string(b))
	if r.StatusCode != 200 || len(f) == 0 || len(f[0]) != 64 {
		return "", errors.New("bad checksum file " + url)
	}
	return strings.ToLower(f[0]), nil
}

func fetchTo(url, dest string) error {
	r, err := httpClient.Get(url)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("download %s: %s", url, r.Status)
	}
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r.Body); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// pendingFile is the newest downloaded update named <prefix><version>
// <suffix> that is newer than this launcher, with its version, or "".
// Older ones are deleted.
func pendingFile(lay layout, prefix, suffix string) (string, string) {
	entries, _ := os.ReadDir(updatesDir(lay))
	best, bestVer := "", version
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, suffix) {
			continue
		}
		ver := strings.TrimSuffix(strings.TrimPrefix(name, prefix), suffix)
		path := filepath.Join(updatesDir(lay), name)
		if compareVersions(ver, bestVer) > 0 {
			if best != "" {
				_ = os.Remove(best)
			}
			best, bestVer = path, ver
		} else {
			_ = os.Remove(path)
		}
	}
	return best, bestVer
}

func pendingSetup(lay layout) (string, string) { return pendingFile(lay, "orOS-Setup-", ".exe") }

// triedBefore records an attempt for ver and reports whether one was made
// already: an update that failed once is not forced on every start; the
// next release gets a new chance.
func triedBefore(lay layout, ver string) bool {
	tried := filepath.Join(updatesDir(lay), "tried")
	if b, _ := os.ReadFile(tried); strings.TrimSpace(string(b)) == ver {
		return true
	}
	_ = os.WriteFile(tried, []byte(ver+"\n"), 0o644)
	return false
}

// runPendingSetup starts a downloaded setup silently. The setup closes
// nothing (orOS has not opened yet), replaces the program and starts orOS
// again (/RELAUNCH=1), or the tray (/RELAUNCH=tray).
func runPendingSetup(lay layout, tray bool) bool {
	setup, ver := pendingSetup(lay)
	if setup == "" || triedBefore(lay, ver) {
		return false
	}
	log.Printf("installing orOS %s", ver)
	relaunch := "/RELAUNCH=1"
	if tray {
		relaunch = "/RELAUNCH=tray"
	}
	cmd := exec.Command(setup, "/SILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/CURRENTUSER", relaunch)
	if err := cmd.Start(); err != nil {
		log.Printf("setup: %v", err)
		return false
	}
	return true
}

// replaceAppImage swaps the running AppImage file for the new release. The
// running copy stays mounted until it closes, so the new one is used from
// the next start. The user's own file name is kept.
func replaceAppImage(rel release, img string) error {
	tmp := filepath.Join(filepath.Dir(img), ".orOS-update.AppImage")
	if _, err := download(rel, appImageName(rel.version()), tmp); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		return err
	}
	if err := os.Rename(tmp, img); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	log.Printf("orOS %s downloaded; it starts next time", rel.version())
	return nil
}

// notifyOnce tells about a new release that this install cannot apply by
// itself, once per release.
func notifyOnce(lay layout, rel release) {
	seen := filepath.Join(lay.data, "notified-release")
	if b, _ := os.ReadFile(seen); strings.TrimSpace(string(b)) == rel.Tag {
		return
	}
	_ = os.WriteFile(seen, []byte(rel.Tag+"\n"), 0o644)
	notify(fmt.Sprintf("orOS %s is available. Download it from %s", rel.version(), rel.Page))
}
