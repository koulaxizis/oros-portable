package main

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// orOS for Mac (MAC-1, Chris 2026-11-28: «Ναι, χωρίς υπογραφή»). The
// launcher ships as orOS.app in a .dmg, ad-hoc signed only (no Apple
// Developer account, no notarization):
//
//	orOS.app/Contents/MacOS/orOS        this launcher (universal arm64 + x86_64)
//	orOS.app/Contents/Resources/app/    orOS
//	orOS.app/Contents/Resources/drive/darwin/orosdrive   orOS Drive (mirrored folders)
//	orOS.app/Contents/Resources/installed                the installed marker
//
// The app is a menu bar app (LSUIElement): its process is the tray
// (tray.go), which serves orOS and shows the orOS menu. Opening orOS.app
// starts the tray and opens a window; opening it again while it runs
// opens another window (the reopen event, macos_darwin.go). The window is
// an installed Chromium, Brave, Edge or Chrome in app mode with orOS's own
// profile; without one orOS opens in the default browser (Safari).
// Data lives in ~/Library/Application Support/orOS. Mail reaches Proton
// Mail Bridge through /__oros/mail/sock (mailsock.go) as on Windows and
// Linux. Program updates replace orOS.app in place (macUpdate below).

// macBundleRoot is the folder that holds app/ for a launcher in exeDir:
// Contents/Resources when the launcher runs inside a .app, else exeDir.
func macBundleRoot(exeDir string) string {
	if filepath.Base(exeDir) != "MacOS" {
		return exeDir
	}
	contents := filepath.Dir(exeDir)
	if filepath.Base(contents) != "Contents" || !strings.HasSuffix(filepath.Dir(contents), ".app") {
		return exeDir
	}
	return filepath.Join(contents, "Resources")
}

// macBundle is the .app folder around a root that macBundleRoot gave, or "".
func macBundle(root string) string {
	if filepath.Base(root) != "Resources" {
		return ""
	}
	app := filepath.Dir(filepath.Dir(root))
	if filepath.Base(filepath.Dir(root)) != "Contents" || !strings.HasSuffix(app, ".app") {
		return ""
	}
	return app
}

// macBrowserApps: the Chromium-family browsers orOS opens in app mode, in
// order of preference (the ones without Google first, as on Windows).
var macBrowserApps = []struct{ app, exe string }{
	{"Chromium.app", "Chromium"},
	{"Brave Browser.app", "Brave Browser"},
	{"Microsoft Edge.app", "Microsoft Edge"},
	{"Google Chrome.app", "Google Chrome"},
}

// macBrowsers lists the installed browsers of macBrowserApps under dirs
// (/Applications, ~/Applications).
func macBrowsers(dirs ...string) []string {
	var paths []string
	for _, b := range macBrowserApps {
		for _, d := range dirs {
			paths = append(paths, filepath.Join(d, b.app, "Contents", "MacOS", b.exe))
		}
	}
	return existing(paths...)
}

// macUserDataDir is ~/Library/Application Support/orOS.
func macUserDataDir(home string) string {
	return filepath.Join(home, "Library", "Application Support", "orOS")
}

// macAgentLabel names the LaunchAgent of "Start with the computer".
const macAgentLabel = "online.useoros.tray"

// macAgentPlist starts "<exe> tray" at login.
func macAgentPlist(exe string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + macAgentLabel + `</string>
	<key>ProgramArguments</key>
	<array>
		<string>` + xmlText(exe) + `</string>
		<string>tray</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>ProcessType</key>
	<string>Interactive</string>
</dict>
</plist>
`
}

// parseAppleLanguages takes the first language of
// `defaults read -g AppleLanguages` ("(\n    \"el-GR\",\n    en\n)").
func parseAppleLanguages(out string) string {
	for _, f := range strings.FieldsFunc(out, func(r rune) bool {
		return r == '(' || r == ')' || r == ',' || r == '"' || r == '\n' || r == ' ' || r == '\t'
	}) {
		return strings.ToLower(f)
	}
	return ""
}

// macZipName is the release asset that a Mac update replaces orOS.app with.
func macZipName(ver string) string { return "orOS-" + ver + "-mac.zip" }

// trayOpenAtStart: the tray opens this window once it is ready (runMac).
var trayOpenAtStart string

// onReopen is set on the Mac (macos_darwin.go): fn runs when orOS.app is
// opened again while it runs.
var onReopen func(fn func())

// openDefaultBrowser is set on the Mac: the default browser (Safari) when
// no Chromium-family browser is installed.
var openDefaultBrowser func(url string) error

// runMac is "orOS" on the Mac: the menu bar app serves orOS and opens a
// window; when it runs already, only the window opens.
func runMac(lay layout, url string) {
	unlock, free := lockTray(lay.data)
	if free {
		unlock()
	}
	if !free || alreadyRunning() {
		launch := func(ul layout, url string, extra ...string) error { return startBrowser(ul, url, extra...) }
		if err := runSession(lay, url, nil, launch); err != nil {
			fail(err.Error())
		}
		return
	}
	trayOpenAtStart = url
	runTray(lay)
}

// macUpdate replaces orOS.app with the release's -mac.zip. The running
// copy keeps its open files; the tray starts the new one when no window
// is open (newProgram), a window launcher uses it from the next start.
// The zip is checked against its .sha256 and unpacked with ditto, which
// keeps the bundle's signature, links and modes. A bundle the user cannot
// write (a standard account and /Applications) gets a notice instead.
func macUpdate(lay layout, rel release, unzip func(zip, dir string) error) error {
	bundle := macBundle(lay.root)
	if bundle == "" {
		notifyOnce(lay, rel)
		return nil
	}
	parent := filepath.Dir(bundle)
	if !writableDir(parent) || !writableDir(bundle) {
		notifyOnce(lay, rel)
		return nil
	}
	zip := filepath.Join(updatesDir(lay), macZipName(rel.version()))
	if _, err := download(rel, macZipName(rel.version()), zip); err != nil {
		return err
	}
	// Unpacked next to the bundle: the swap is a rename on one volume.
	stage := filepath.Join(parent, ".orOS-update")
	_ = os.RemoveAll(stage)
	if err := unzip(zip, stage); err != nil {
		_ = os.RemoveAll(stage)
		return err
	}
	next := filepath.Join(stage, "orOS.app")
	if st, err := os.Stat(filepath.Join(next, "Contents", "MacOS", "orOS")); err != nil || st.Mode()&0o111 == 0 {
		_ = os.RemoveAll(stage)
		return errBadMacZip
	}
	if err := swapBundle(bundle, next); err != nil {
		_ = os.RemoveAll(stage)
		return err
	}
	_ = os.RemoveAll(stage)
	_ = os.Remove(zip)
	log.Printf("orOS %s is in place; it starts next time", rel.version())
	return nil
}

// dittoUnzip unpacks a Mac update the way Finder does.
func dittoUnzip(zip, dir string) error {
	return exec.Command("/usr/bin/ditto", "-x", "-k", zip, dir).Run()
}

type macErr string

func (e macErr) Error() string { return string(e) }

const errBadMacZip = macErr("the Mac update has no orOS.app")

// swapBundle puts next where bundle is. The old bundle goes aside first
// and comes back when the second rename fails.
func swapBundle(bundle, next string) error {
	old := filepath.Join(filepath.Dir(bundle), ".orOS-old.app")
	_ = os.RemoveAll(old)
	if err := os.Rename(bundle, old); err != nil {
		return err
	}
	if err := os.Rename(next, bundle); err != nil {
		_ = os.Rename(old, bundle)
		return err
	}
	_ = os.RemoveAll(old)
	return nil
}

func writableDir(dir string) bool {
	f, err := os.CreateTemp(dir, ".oros-write-")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	return os.Remove(name) == nil
}
