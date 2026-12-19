//go:build windows

package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// awakeHold on Windows: a power request with a reason that
// "powercfg /requests" shows; SystemRequired always, DisplayRequired
// with the screen. It belongs to this process, so it ends with it.
var (
	procPowerCreateRequest = kernel32Sys.NewProc("PowerCreateRequest")
	procPowerSetRequest    = kernel32Sys.NewProc("PowerSetRequest")
	procPowerClearRequest  = kernel32Sys.NewProc("PowerClearRequest")
)

// reasonContext is REASON_CONTEXT with POWER_REQUEST_CONTEXT_SIMPLE_STRING.
type reasonContext struct {
	Version uint32
	Flags   uint32
	Reason  *uint16
}

const (
	powerRequestDisplayRequired = 0
	powerRequestSystemRequired  = 1
)

func awakeHold(mode string) (func(), error) {
	reason, err := windows.UTF16PtrFromString(awakeReason)
	if err != nil {
		return nil, err
	}
	ctx := reasonContext{Version: 0, Flags: 1, Reason: reason}
	h, _, e := procPowerCreateRequest.Call(uintptr(unsafe.Pointer(&ctx)))
	if windows.Handle(h) == windows.InvalidHandle || h == 0 {
		return nil, e
	}
	kinds := []uintptr{powerRequestSystemRequired}
	if mode == "screen" {
		kinds = append(kinds, powerRequestDisplayRequired)
	}
	var set []uintptr
	for _, k := range kinds {
		if r, _, e := procPowerSetRequest.Call(h, k); r == 0 {
			for _, s := range set {
				procPowerClearRequest.Call(h, s)
			}
			windows.CloseHandle(windows.Handle(h))
			return nil, e
		}
		set = append(set, k)
	}
	return func() {
		for _, s := range set {
			procPowerClearRequest.Call(h, s)
		}
		windows.CloseHandle(windows.Handle(h))
	}, nil
}
