package main

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

// With add-ons forced by the managed policy (orOS USB), background
// networking stays on, or Chromium never installs them; otherwise it is off.
func TestForcedAddOnsKeepBackgroundNetworking(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("managed policy files are a Linux thing")
	}
	old := policyDir
	defer func() { policyDir = old }()
	policyDir = t.TempDir()
	if !slices.Contains(browserArgs("/p", appURL), "--disable-background-networking") {
		t.Fatal("no policy: background networking should stay off")
	}
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(filepath.Join(policyDir, "oros.json"), []byte(`{"ExtensionInstallForcelist":[]}`), 0o644))
	if !slices.Contains(browserArgs("/p", appURL), "--disable-background-networking") {
		t.Fatal("an empty list forces nothing")
	}
	must(os.WriteFile(filepath.Join(policyDir, "oros-addons.json"), []byte(`{"ExtensionInstallForcelist":["jplgfhpmjnbigmhklmmbgecoobifkmpa;https://clients2.google.com/service/update2/crx"]}`), 0o644))
	if slices.Contains(browserArgs("/p", appURL), "--disable-background-networking") {
		t.Fatal("forced add-ons need background networking")
	}
}
