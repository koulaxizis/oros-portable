package main

import (
	"errors"
	"log"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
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

// EXE-BUSY (2026-12-27): right after the Setup 0.16.0 update the bundled
// chrome.exe could not be started at all ("The process cannot access the
// file because it is being used by another process": the installer, an
// antivirus scan of the new file, or the Gate host starting the same file
// at that moment held it). The window then moved to Edge on
// profile-system, the nearly empty orOS of EMPTY-PROFILE again. A browser
// file that is busy is waited for like a held profile, never swapped for
// another browser.

// exeBusyErrnos: the start failed because the program file itself is held
// (Windows ERROR_SHARING_VIOLATION 32 and ERROR_LOCK_VIOLATION 33; on
// Linux and macOS ETXTBSY, a file still open for writing).
func exeBusy(err error) bool {
	if err == nil {
		return false
	}
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return false
	}
	if runtime.GOOS == "windows" {
		return errno == 32 || errno == 33
	}
	return errno == syscall.ETXTBSY
}

// errExeBusy: the browser file stayed busy; no other browser is tried.
func errExeBusy() error {
	return errors.New(word(
		"orOS is still finishing its update. Wait a moment and open it again.",
		"Το orOS ολοκληρώνει ακόμα την ενημέρωσή του. Περίμενε λίγο και άνοιξέ το ξανά."))
}

// exeBusyStep: how often a busy browser file is tried again (within
// profileWaitFor).
var exeBusyStep = 500 * time.Millisecond

// waitExeBusy: the start of c failed because its file is busy. true: try
// the same browser again after a short wait; false: it has been busy for
// longer than profileWaitFor since `since`: give up (errExeBusy).
func waitExeBusy(c candidate, since time.Time) bool {
	if time.Since(since) >= profileWaitFor {
		log.Printf("browser file %s stayed busy for %v", c.path, profileWaitFor)
		return false
	}
	log.Printf("browser file %s is busy: waiting for it, not for another browser", c.path)
	time.Sleep(exeBusyStep)
	return true
}
