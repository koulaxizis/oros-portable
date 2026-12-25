package main

import (
	"errors"
	"log"
	"os/exec"
	"path/filepath"
	"time"
)

// A window must open on the profile that holds the user's orOS. When the
// bundled browser fails at once because that profile is held by another
// process (the background orOS of the Gate, started by the tray at the
// same moment, or a browser that is still closing), trying the next
// browser opened orOS on profile-system: a different profile with its
// own, nearly empty orOS, without the Dropbox sign-in, the vault or the
// files. That is what an update showed on 2026-12-25 (EMPTY-PROFILE).
// So a held profile is waited for, never swapped for another one.

// chromiumProfileInUse is Chromium's exit code when another process holds
// the --user-data-dir (RESULT_CODE_PROFILE_IN_USE).
const chromiumProfileInUse = 21

// profileWaitFor: how long a window waits for its profile to be free.
var profileWaitFor = 20 * time.Second

// errProfileBusy: the profile stayed in use; no other browser is tried.
func errProfileBusy() error {
	return errors.New(word(
		"orOS is still running in the background. Wait a moment and open it again.",
		"Το orOS τρέχει ακόμα στο παρασκήνιο. Περίμενε λίγο και άνοιξέ το ξανά."))
}

// profileHeld: the browser of c failed early because its profile was in use.
func profileHeld(c candidate, err error) bool {
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == chromiumProfileInUse {
		return true
	}
	return profileInUse(c.profile)
}

// waitProfileFree asks the background orOS to hand the profile over and
// waits until no browser holds it. false: it is still in use.
func waitProfileFree(c candidate) bool {
	log.Printf("profile %s is in use: waiting for it, not for another browser", c.profile)
	gateHostYield(filepath.Dir(c.profile))
	step := 200 * time.Millisecond
	for waited := time.Duration(0); waited < profileWaitFor && profileInUse(c.profile); waited += step {
		time.Sleep(step)
	}
	return !profileInUse(c.profile)
}
