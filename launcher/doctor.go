package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"fyne.io/systray"
)

// The tray's "Check orOS" (doctor, Wave C of the orOS 2026-12 study):
// one look at what the orOS on this computer depends on, with one
// button that repairs what can be repaired safely. 2026-12-25 cause 2
// (the orOS window opened in another browser's empty profile, so orOS
// showed no Dropbox) would have shown here at once.
//
// Checks: the orOS files and their version, the local server, the
// browser profile in use (a nearly empty "profile" beside a bigger
// "profile-system" means a window opened in the other one), whether
// Chromium can keep a profile in the folder, the background orOS for
// the Gate, orOS Drive and orOS Bridge. Repair only starts what is not
// running (the server, Drive, Bridge) and never touches a profile, the
// vault or a file of the person. Everything is written to doctor.txt
// in the data folder too (no names, addresses or keys).

type doctorCheck struct {
	ID    string
	Level string // "ok", "warn", "bad", "off"
	Text  string
	Fix   string // what Repair does for it; "" = nothing
}

// doctorInput is what doctorRun found; doctorChecks is pure (tests).
type doctorInput struct {
	Version       string
	Serving       bool
	ProfileBytes  int64
	SystemBytes   int64 // the "profile-system" folder (a system browser's)
	ProfileInUse  bool
	ProfileErr    error
	GateWanted    bool
	GateRunning   bool
	DriveHere     bool // installed with this orOS
	DriveSettings bool
	Drive         driveSummary
	DriveErr      error
	BridgeHere    bool
	BridgeUp      bool
}

// A profile under this is a profile that never held orOS's data (a
// fresh Chromium profile is a few hundred KB; orOS's is megabytes).
const doctorThinProfile = 1 << 20

func doctorChecks(in doctorInput) []doctorCheck {
	var out []doctorCheck
	add := func(id, level, text, fix string) { out = append(out, doctorCheck{id, level, text, fix}) }

	if in.Version == "" {
		add("files", "bad", word("The orOS files are missing or damaged: install orOS again (your data stays).",
			"Τα αρχεία του orOS λείπουν ή έχουν πρόβλημα: εγκατάστησε ξανά το orOS (τα δεδομένα σου μένουν)."), "")
	} else {
		add("files", "ok", fmt.Sprintf(word("orOS %s is installed", "Είναι εγκατεστημένο το orOS %s"), in.Version), "")
	}
	if in.Serving {
		add("server", "ok", word("orOS's local server answers", "Ο τοπικός διακομιστής του orOS απαντά"), "")
	} else {
		add("server", "warn", word("orOS's local server is not running here (another orOS window may serve it)",
			"Ο τοπικός διακομιστής του orOS δεν τρέχει εδώ (μπορεί να τον εξυπηρετεί άλλο παράθυρο του orOS)"),
			word("start the server", "εκκίνηση του διακομιστή"))
	}
	switch {
	case in.ProfileErr != nil:
		add("profile", "bad", fmt.Sprintf(word("The browser cannot keep orOS's profile in its folder (%v): put orOS on a disk with a Linux file system",
			"Ο browser δεν μπορεί να κρατήσει το προφίλ του orOS στον φάκελό του (%v): βάλε το orOS σε δίσκο με σύστημα αρχείων Linux"), in.ProfileErr), "")
	case in.ProfileBytes < doctorThinProfile && in.SystemBytes > 4*doctorThinProfile:
		add("profile", "warn", fmt.Sprintf(word("orOS's profile is almost empty (%s) while another browser's profile holds %s: a window may have opened in the other one. Close every orOS window and open orOS again from this icon.",
			"Το προφίλ του orOS είναι σχεδόν άδειο (%s) ενώ το προφίλ άλλου browser έχει %s: ένα παράθυρο μπορεί να άνοιξε στο άλλο. Κλείσε όλα τα παράθυρα του orOS και άνοιξέ το ξανά από αυτό το εικονίδιο."),
			driveSize(in.ProfileBytes), driveSize(in.SystemBytes)), "")
	default:
		t := fmt.Sprintf(word("orOS's browser profile: %s", "Το προφίλ του browser του orOS: %s"), driveSize(in.ProfileBytes))
		if in.ProfileInUse {
			t += word(" (open now)", " (ανοιχτό τώρα)")
		}
		add("profile", "ok", t, "")
	}
	switch {
	case !in.GateWanted:
		add("gate", "off", word("Background orOS for Claude (Gate): off", "orOS στο παρασκήνιο για το Claude (Gate): κλειστό"), "")
	case in.GateRunning || in.ProfileInUse:
		add("gate", "ok", word("Background orOS for Claude (Gate): running", "orOS στο παρασκήνιο για το Claude (Gate): τρέχει"), "")
	default:
		add("gate", "warn", word("Background orOS for Claude (Gate): not running now (it starts again within a minute)",
			"orOS στο παρασκήνιο για το Claude (Gate): δεν τρέχει τώρα (ξεκινά ξανά μέσα σε ένα λεπτό)"), "")
	}
	if in.DriveHere {
		switch {
		case in.DriveErr != nil && in.DriveSettings:
			add("drive", "warn", word("orOS Drive is set up but not running", "Το orOS Drive είναι ρυθμισμένο αλλά δεν τρέχει"),
				word("start orOS Drive", "εκκίνηση του orOS Drive"))
		case in.DriveErr != nil:
			add("drive", "off", word("orOS Drive: not set up", "orOS Drive: δεν έχει ρυθμιστεί"), "")
		case in.Drive.State == "bad" || in.Drive.Held > 0 || !in.Drive.SignedIn || !in.Drive.Unlocked:
			add("drive", "warn", "orOS Drive: "+driveText(in.Drive, nil), "")
		default:
			add("drive", "ok", "orOS Drive: "+driveText(in.Drive, nil), "")
		}
	}
	if in.BridgeHere {
		if in.BridgeUp {
			add("bridge", "ok", word("orOS Bridge answers", "Το orOS Bridge απαντά"), "")
		} else {
			add("bridge", "warn", word("orOS Bridge is not running", "Το orOS Bridge δεν τρέχει"), word("start orOS Bridge", "εκκίνηση του orOS Bridge"))
		}
	}
	return out
}

func doctorText(checks []doctorCheck) string {
	var b strings.Builder
	sign := map[string]string{"ok": "✓", "warn": "!", "bad": "✗", "off": "–"}
	for _, c := range checks {
		b.WriteString(sign[c.Level] + " " + c.Text + "\n")
	}
	return b.String()
}

func doctorFixes(checks []doctorCheck) []string {
	var f []string
	for _, c := range checks {
		if c.Fix != "" {
			f = append(f, c.Fix)
		}
	}
	return f
}

func (t *trayApp) doctorInput() doctorInput {
	dir := t.lay.userFolder()
	profile := filepath.Join(dir, "profile")
	in := doctorInput{
		Version:      appVersion(t.lay.appDir()),
		Serving:      t.serving(),
		ProfileBytes: dirSize(profile),
		SystemBytes:  dirSize(filepath.Join(dir, "profile-system")),
		ProfileInUse: profileInUse(profile),
		GateWanted:   gateHostCan(t.lay) && gateHostBg(t.lay) && readGateHostPref(dir).wanted(),
		GateRunning:  t.gate != nil && t.gate.running(),
		BridgeHere:   bridgeExe(t.lay) != "",
	}
	if runtime.GOOS != "windows" {
		in.ProfileErr = profileDirUsable(dir)
	}
	if driveExe(t.lay) != "" {
		in.DriveHere = true
		in.DriveSettings = readDriveSettings().exists
		in.Drive, in.DriveErr = driveStatus()
	}
	if in.BridgeHere {
		in.BridgeUp = bridgeAnswers()
	}
	return in
}

// doctorRepair starts what is not running; it never stops anything.
func (t *trayApp) doctorRepair(in doctorInput) {
	if !in.Serving {
		t.takeServer()
	}
	if in.DriveHere && in.DriveErr != nil && in.DriveSettings {
		if err := driveStart(driveExe(t.lay), true); err != nil {
			log.Printf("doctor: orOS Drive: %v", err)
		}
	}
	if in.BridgeHere && !in.BridgeUp {
		startBridge(t.lay)
	}
}

func (t *trayApp) doctorRun() {
	in := t.doctorInput()
	checks := doctorChecks(in)
	text := doctorText(checks)
	stamp := time.Now().Format("2006-01-02 15:04:05")
	_ = os.WriteFile(filepath.Join(t.lay.data, "doctor.txt"), []byte("orOS check "+stamp+"\n\n"+text), 0o600)
	log.Printf("doctor:\n%s", text)
	fixes := doctorFixes(checks)
	if len(fixes) == 0 {
		notify(text + "\n" + word("Nothing to repair.", "Δεν χρειάζεται επισκευή."))
		return
	}
	q := text + "\n" + word("Repair now? It will ", "Επισκευή τώρα; Θα γίνει ") + strings.Join(fixes, ", ") + "."
	if !ask(q) {
		return
	}
	t.doctorRepair(in)
	time.Sleep(4 * time.Second)
	notify(doctorText(doctorChecks(t.doctorInput())))
}

// doctorMenu adds "Check orOS" to the tray menu.
func (t *trayApp) doctorMenu() {
	m := systray.AddMenuItem(word("Check orOS…", "Έλεγχος του orOS…"), "")
	go func() {
		for range m.ClickedCh {
			t.doctorRun()
		}
	}()
}
