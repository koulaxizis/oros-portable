package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestMacBundleRoot(t *testing.T) {
	cases := map[string]string{
		"/Applications/orOS.app/Contents/MacOS":         "/Applications/orOS.app/Contents/Resources",
		"/Users/a/Applications/orOS.app/Contents/MacOS": "/Users/a/Applications/orOS.app/Contents/Resources",
		"/media/stick":        "/media/stick",
		"/opt/oros":           "/opt/oros",
		"/tmp/MacOS":          "/tmp/MacOS",          // not in a bundle
		"/tmp/Contents/MacOS": "/tmp/Contents/MacOS", // no .app around it
	}
	for in, want := range cases {
		if got := macBundleRoot(in); got != want {
			t.Errorf("macBundleRoot(%q) = %q, want %q", in, got, want)
		}
	}
	if got := macBundle("/Applications/orOS.app/Contents/Resources"); got != "/Applications/orOS.app" {
		t.Errorf("macBundle = %q", got)
	}
	for _, r := range []string{"/opt/oros", "/tmp/Resources", "/tmp/Contents/Resources"} {
		if got := macBundle(r); got != "" {
			t.Errorf("macBundle(%q) = %q, want none", r, got)
		}
	}
}

func TestMacBrowsersOrder(t *testing.T) {
	sys, home := t.TempDir(), t.TempDir()
	mk := func(dir, app, exe string) string {
		p := filepath.Join(dir, app, "Contents", "MacOS", exe)
		must(t, os.MkdirAll(filepath.Dir(p), 0o755))
		must(t, os.WriteFile(p, nil, 0o755))
		return p
	}
	chrome := mk(sys, "Google Chrome.app", "Google Chrome")
	brave := mk(home, "Brave Browser.app", "Brave Browser")
	edge := mk(sys, "Microsoft Edge.app", "Microsoft Edge")
	got := macBrowsers(sys, home)
	want := []string{brave, edge, chrome} // Brave, Edge, then Chrome
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %v\nwant %v", got, want)
	}
	if len(macBrowsers(t.TempDir())) != 0 {
		t.Fatal("browsers in an empty folder")
	}
}

func TestMacAgentPlist(t *testing.T) {
	p := macAgentPlist(`/Users/a & b/<orOS>.app/Contents/MacOS/orOS`)
	for _, s := range []string{
		"<string>online.useoros.tray</string>",
		"<string>/Users/a &amp; b/&lt;orOS&gt;.app/Contents/MacOS/orOS</string>",
		"<string>tray</string>",
		"<key>RunAtLoad</key>\n\t<true/>",
	} {
		if !strings.Contains(p, s) {
			t.Errorf("plist lacks %q:\n%s", s, p)
		}
	}
}

func TestParseAppleLanguages(t *testing.T) {
	cases := map[string]string{
		"(\n    \"el-GR\",\n    \"en-GR\"\n)\n": "el-gr",
		"(\n    en,\n    el\n)\n":               "en",
		"(\n    \"de-DE\"\n)":                   "de-de",
		"":                                      "",
	}
	for in, want := range cases {
		if got := parseAppleLanguages(in); got != want {
			t.Errorf("parseAppleLanguages(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMacUserDataDir(t *testing.T) {
	if got := macUserDataDir("/Users/a"); got != "/Users/a/Library/Application Support/orOS" {
		t.Fatal(got)
	}
}

// macRelease serves a release with orOS-<ver>-mac.zip holding body as
// orOS.app/Contents/MacOS/orOS (no zip at all when body is nil).
func macRelease(t *testing.T, ver string, body []byte) release {
	t.Helper()
	var zipBytes []byte
	if body != nil {
		f := filepath.Join(t.TempDir(), "u.zip")
		out, err := os.Create(f)
		must(t, err)
		zw := zip.NewWriter(out)
		h := &zip.FileHeader{Name: "orOS.app/Contents/MacOS/orOS", Method: zip.Deflate}
		h.SetMode(0o755)
		w, err := zw.CreateHeader(h)
		must(t, err)
		_, _ = w.Write(body)
		w, err = zw.Create("orOS.app/Contents/Resources/installed")
		must(t, err)
		_, _ = w.Write(nil)
		must(t, zw.Close())
		must(t, out.Close())
		zipBytes, err = os.ReadFile(f)
		must(t, err)
	}
	sum := sha256.Sum256(zipBytes)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/zip":
			_, _ = w.Write(zipBytes)
		case "/sum":
			_, _ = w.Write([]byte(hex.EncodeToString(sum[:]) + "  " + macZipName(ver) + "\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return release{Tag: "v" + ver, Page: srv.URL, Assets: []asset{
		{Name: macZipName(ver), URL: srv.URL + "/zip"},
		{Name: macZipName(ver) + ".sha256", URL: srv.URL + "/sum"},
	}}
}

// goUnzip stands in for ditto on Linux.
func goUnzip(zipPath, dir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()
	for _, f := range r.File {
		p := filepath.Join(dir, f.Name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := writeFile(f, p); err != nil {
			return err
		}
		if err := os.Chmod(p, f.Mode().Perm()); err != nil {
			return err
		}
	}
	return nil
}

func macBundleFixture(t *testing.T) (layout, string) {
	t.Helper()
	apps := t.TempDir()
	bundle := filepath.Join(apps, "orOS.app")
	exe := filepath.Join(bundle, "Contents", "MacOS", "orOS")
	must(t, os.MkdirAll(filepath.Dir(exe), 0o755))
	must(t, os.WriteFile(exe, []byte("old"), 0o755))
	res := filepath.Join(bundle, "Contents", "Resources")
	must(t, os.MkdirAll(res, 0o755))
	must(t, os.WriteFile(filepath.Join(res, installedMarker), nil, 0o644))
	t.Setenv("OROS_DATA_DIR", t.TempDir())
	return newLayout(res), exe
}

func TestMacUpdateReplacesBundle(t *testing.T) {
	lay, exe := macBundleFixture(t)
	rel := macRelease(t, "9.9.9", []byte("new"))
	must(t, macUpdate(lay, rel, goUnzip))
	b, err := os.ReadFile(exe)
	must(t, err)
	if string(b) != "new" {
		t.Fatalf("launcher is %q after the update", b)
	}
	apps := filepath.Dir(macBundle(lay.root))
	for _, left := range []string{".orOS-update", ".orOS-old.app"} {
		if _, err := os.Stat(filepath.Join(apps, left)); err == nil {
			t.Errorf("%s left behind", left)
		}
	}
	if _, err := os.Stat(filepath.Join(updatesDir(lay), macZipName("9.9.9"))); err == nil {
		t.Error("the zip was kept")
	}
}

func TestMacUpdateKeepsBundleOnBadZip(t *testing.T) {
	lay, exe := macBundleFixture(t)
	rel := macRelease(t, "9.9.9", []byte("new"))
	// A zip without orOS.app inside: the old bundle stays.
	empty := func(zip, dir string) error { return os.MkdirAll(dir, 0o755) }
	if err := macUpdate(lay, rel, empty); err == nil {
		t.Fatal("no error for a zip without orOS.app")
	}
	b, _ := os.ReadFile(exe)
	if string(b) != "old" {
		t.Fatalf("launcher is %q", b)
	}
	// A download that does not match its checksum changes nothing either.
	bad := macRelease(t, "9.9.9", []byte("new"))
	bad.Assets[1].URL = macRelease(t, "9.9.9", []byte("other")).Assets[1].URL
	if err := macUpdate(lay, bad, goUnzip); err == nil {
		t.Fatal("no error for a checksum mismatch")
	}
	b, _ = os.ReadFile(exe)
	if string(b) != "old" {
		t.Fatalf("launcher is %q", b)
	}
}

func TestSwapBundleRestoresOnFailure(t *testing.T) {
	dir := t.TempDir()
	bundle := filepath.Join(dir, "orOS.app")
	must(t, os.MkdirAll(bundle, 0o755))
	must(t, os.WriteFile(filepath.Join(bundle, "x"), []byte("old"), 0o644))
	if err := swapBundle(bundle, filepath.Join(dir, "missing.app")); err == nil {
		t.Fatal("no error for a missing new bundle")
	}
	if b, _ := os.ReadFile(filepath.Join(bundle, "x")); string(b) != "old" {
		t.Fatal("the old bundle did not come back")
	}
}

func TestMacUpdateOutsideBundleOnlyNotifies(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("the notice is a dialog on the Mac")
	}
	t.Setenv("OROS_DATA_DIR", t.TempDir())
	root := t.TempDir()
	must(t, os.WriteFile(filepath.Join(root, installedMarker), nil, 0o644))
	lay := newLayout(root)
	rel := macRelease(t, "9.9.9", nil)
	must(t, macUpdate(lay, rel, goUnzip))
	if b, _ := os.ReadFile(filepath.Join(lay.data, "notified-release")); strings.TrimSpace(string(b)) != "v9.9.9" {
		t.Fatalf("not noted: %q", b)
	}
}
