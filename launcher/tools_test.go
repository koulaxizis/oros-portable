package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

type fakeTools struct {
	have map[string]string
	runs []string
	fail error
}

func (f *fakeTools) installed() (map[string]string, error) { return f.have, nil }
func (f *fakeTools) run(action, ref string) error {
	f.runs = append(f.runs, action+" "+ref)
	if f.fail != nil {
		return f.fail
	}
	if action == "remove" {
		delete(f.have, ref)
	} else {
		f.have[ref] = "1.0"
	}
	return nil
}

const toolsTestCatalog = `{"version": 1, "items": [
 {"id": "tor", "kind": "flatpak", "category": "privacy", "name": {"en": "Tor"}},
 {"id": "ghostscript", "kind": "tool", "category": "tools", "name": {"en": "Ghostscript"}, "summary": {"en": "PDF"},
  "licence": "AGPL-3.0-or-later", "guide": "tool-ghostscript",
  "install": {"linux": {"via": "image", "bin": "gs"}, "windows": {"via": "winget", "ref": "ArtifexSoftware.GhostScript"}},
  "usedBy": [{"app": "files", "action": "pdf-compress", "name": {"en": "Files"}}]},
 {"id": "realesrgan", "kind": "tool", "name": {"en": "Real-ESRGAN"},
  "install": {"windows": {"via": "archive", "ref": "xinntao/Real-ESRGAN"}}},
 {"id": "evil", "kind": "tool", "name": {"en": "x"}, "install": {"windows": {"via": "winget", "ref": "a & calc"}}},
 {"id": "Bad Id", "kind": "tool", "name": {"en": "x"}, "install": {"windows": {"via": "winget", "ref": "Good.Id"}}},
 {"id": "pandoc", "kind": "tool", "name": {"en": "Pandoc"}, "guide": "../x",
  "install": {"windows": {"via": "winget", "ref": "JohnMacFarlane.Pandoc"}}}
]}`

func toolsSetup(t *testing.T) (layout, *fakeTools, *[][]string) {
	withFake(t)
	lay := portableLayout(t)
	t.Setenv("OROS_NO_TOOLS", "")
	if err := os.WriteFile(filepath.Join(lay.root, toolsCatalogFile), []byte(toolsTestCatalog), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &fakeTools{have: map[string]string{"JohnMacFarlane.Pandoc": "3.6"}}
	old, oldSelf := toolsPkgs, toolsSelf
	toolsPkgs = f
	var started [][]string
	toolsSelf = func(args ...string) error { started = append(started, args); return nil }
	t.Cleanup(func() { toolsPkgs, toolsSelf = old, oldSelf; toolsForget() })
	toolsForget()
	return lay, f, &started
}

func TestToolsOnlyWingetEntriesThatPass(t *testing.T) {
	lay, _, _ := toolsSetup(t)
	var ids []string
	for _, it := range toolsCatalog(lay) {
		ids = append(ids, it.ID)
		if it.ID == "pandoc" && it.Guide != "" {
			t.Fatalf("a guide outside tool-<id> kept: %q", it.Guide)
		}
	}
	if !reflect.DeepEqual(ids, []string{"ghostscript", "pandoc"}) {
		t.Fatalf("tools %v", ids)
	}
}

func TestToolsList(t *testing.T) {
	lay, _, _ := toolsSetup(t)
	if !handleSys(lay, sysRequest{Cmd: "status"})["caps"].(map[string]bool)["tools"] {
		t.Fatal("no tools cap")
	}
	r := handleSys(lay, sysRequest{Cmd: "soft.list"})
	b, _ := json.Marshal(r)
	var got struct {
		OK    bool `json:"ok"`
		Items []struct {
			ID, Kind, Category, Via, Version, Guide, Licence string
			Installed                                        bool
			UsedBy                                           []map[string]any
		} `json:"items"`
	}
	if err := json.Unmarshal(b, &got); err != nil || !got.OK || len(got.Items) != 2 {
		t.Fatalf("soft.list %s", b)
	}
	gs, pd := got.Items[0], got.Items[1]
	if gs.ID != "ghostscript" || gs.Kind != "tool" || gs.Category != "tools" || gs.Via != "winget" || gs.Installed ||
		gs.Guide != "tool-ghostscript" || gs.Licence != "AGPL-3.0-or-later" || len(gs.UsedBy) != 1 {
		t.Fatalf("ghostscript %+v", gs)
	}
	if !pd.Installed || pd.Version != "3.6" {
		t.Fatalf("pandoc %+v", pd)
	}
}

func TestToolsInstallRunsTheCatalogsWingetID(t *testing.T) {
	lay, f, started := toolsSetup(t)
	for _, id := range []string{"tor", "realesrgan", "evil", "", "ArtifexSoftware.GhostScript"} {
		if r := handleSys(lay, sysRequest{Cmd: "soft.install", ID: id}); r["ok"] != false {
			t.Fatalf("install %q: %v", id, r)
		}
	}
	if len(*started) != 0 {
		t.Fatalf("started %v", *started)
	}
	if r := handleSys(lay, sysRequest{Cmd: "soft.install", ID: "ghostscript"}); r["ok"] != true {
		t.Fatalf("install: %v", r)
	}
	if want := [][]string{{"tools", "--run", "install", "--id", "ghostscript"}}; !reflect.DeepEqual(*started, want) {
		t.Fatalf("started %v", *started)
	}
	// what the detached launcher does
	if code := toolsMain(lay, []string{"--run", "install", "--id", "ghostscript"}); code != 0 {
		t.Fatalf("toolsMain %d", code)
	}
	if !reflect.DeepEqual(f.runs, []string{"install ArtifexSoftware.GhostScript"}) {
		t.Fatalf("runs %v", f.runs)
	}
	var p toolsState
	b, _ := os.ReadFile(toolsProgressFile(lay))
	if json.Unmarshal(b, &p) != nil || !p.Done || p.Error != "" || p.ID != "ghostscript" || p.Action != "install" {
		t.Fatalf("progress %s", b)
	}
	if r := handleSys(lay, sysRequest{Cmd: "soft.list"}); !r["items"].([]map[string]any)[0]["installed"].(bool) {
		t.Fatal("the list did not see the install")
	}
	f.fail = errors.New("winget could not remove")
	if code := toolsMain(lay, []string{"--run", "remove", "--id", "pandoc"}); code != 1 {
		t.Fatalf("toolsMain %d", code)
	}
	b, _ = os.ReadFile(toolsProgressFile(lay))
	if json.Unmarshal(b, &p) != nil || !p.Done || p.Error == "" {
		t.Fatalf("progress %s", b)
	}
	if code := toolsMain(lay, []string{"--run", "exec", "--id", "pandoc"}); code != 2 {
		t.Fatalf("an unknown action ran: %d", code)
	}
}

func TestToolsNotForTheGuestOrWithoutWinget(t *testing.T) {
	lay, _, _ := toolsSetup(t)
	guest := lay.forUser(guestDir(lay.data))
	if handleSys(guest, sysRequest{Cmd: "status"})["caps"].(map[string]bool)["tools"] {
		t.Fatal("the guest is offered tools")
	}
	for _, c := range []string{"soft.list", "soft.install", "soft.update", "soft.remove"} {
		if r := handleSys(guest, sysRequest{Cmd: c, ID: "ghostscript"}); r["ok"] != false {
			t.Fatalf("guest %s: %v", c, r)
		}
	}
	toolsPkgs = nil
	if handleSys(lay, sysRequest{Cmd: "status"})["caps"].(map[string]bool)["tools"] {
		t.Fatal("tools without winget")
	}
}

func TestWingetExport(t *testing.T) {
	have, err := parseWingetExport([]byte(`{"Sources":[{"Packages":[{"PackageIdentifier":"QPDF.QPDF","Version":"11.9.1"},{"PackageIdentifier":"Gyan.FFmpeg"}]}]}`))
	if err != nil || have["QPDF.QPDF"] != "11.9.1" || len(have) != 2 {
		t.Fatalf("%v %v", have, err)
	}
}
