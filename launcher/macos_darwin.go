//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa

void orosInstallReopen(void);
*/
import "C"

import (
	"os/exec"
	"sync"
)

var (
	reopenMu sync.Mutex
	reopenFn func()
)

//export orosReopen
func orosReopen() {
	reopenMu.Lock()
	fn := reopenFn
	reopenMu.Unlock()
	if fn != nil {
		go fn()
	}
}

func init() {
	onReopen = func(fn func()) {
		reopenMu.Lock()
		reopenFn = fn
		reopenMu.Unlock()
		C.orosInstallReopen()
	}
	openDefaultBrowser = func(url string) error {
		return exec.Command("/usr/bin/open", url).Run()
	}
}
