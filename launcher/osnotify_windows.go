//go:build windows

package main

import (
	"os"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows: the notification comes from the tray icon itself
// (Shell_NotifyIcon with NIF_INFO), which Windows 10 and 11 show as a
// toast and keep in the notification centre, under orOS's name and icon,
// and which follows Windows' own Do Not Disturb. No COM, no WinRT, no
// AppUserModelID to register, nothing left behind.
//
// The icon is fyne.io/systray's (pinned in go.mod): a hidden window of
// class "SystrayClass" in this process with icon ID 100, whose callback
// message is WM_USER+1. Its window procedure does not know balloon
// clicks, so the window is subclassed once: NIN_BALLOONUSERCLICK opens
// orOS, every message then goes on to fyne's procedure unchanged.
// Without the tray (a plain window launcher) there is no icon and GET
// /__oros/notify says {"ok":false}; orOS then keeps the browser's own.

const (
	trayClass          = "SystrayClass"
	trayIconID         = 100
	trayCallbackMsg    = 0x0400 + 1 // WM_USER+1 (fyne.io/systray)
	ninBalloonUserClk  = 0x0400 + 5 // NIN_BALLOONUSERCLICK
	nimModify          = 0x00000001
	nifInfo            = 0x00000010
	niifNone           = 0x00000000
	niifRespectQuiet   = 0x00000080
	gwlpWndProc        = -4
	notifyIconDataSize = unsafe.Sizeof(notifyIconDataW{})
)

// notifyIconDataW is NOTIFYICONDATAW (Vista and later) with C's layout:
// uTimeout/uVersion is one union (4 bytes). 976 bytes on 64-bit
// (osnotify_windows_size.go checks it when building).
type notifyIconDataW struct {
	Size            uint32
	Wnd             windows.Handle
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            windows.Handle
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	TimeoutVersion  uint32
	InfoTitle       [64]uint16
	InfoFlags       uint32
	GuidItem        windows.GUID
	BalloonIcon     windows.Handle
}

var (
	modNotifyUser32      = windows.NewLazySystemDLL("user32.dll")
	modNotifyShell32     = windows.NewLazySystemDLL("shell32.dll")
	procFindWindowExW    = modNotifyUser32.NewProc("FindWindowExW")
	procGetWindowTPID    = modNotifyUser32.NewProc("GetWindowThreadProcessId")
	procNotifyIsWindow   = modNotifyUser32.NewProc("IsWindow")
	procSetWindowLongPtr = modNotifyUser32.NewProc("SetWindowLongPtrW")
	procCallWindowProcW  = modNotifyUser32.NewProc("CallWindowProcW")
	procShellNotifyIconW = modNotifyShell32.NewProc("Shell_NotifyIconW")
)

type winNotifier struct {
	mu    sync.Mutex
	hwnd  uintptr
	old   uintptr // fyne's window procedure
	click func()
}

var winNotify = &winNotifier{}

func newSysNotifier() osNotifier { return winNotify }

// trayWndProc is created once (Windows callbacks are a limited resource).
var trayWndProc = windows.NewCallback(func(hwnd, msg, wp, lp uintptr) uintptr {
	return winNotify.wndProc(hwnd, msg, wp, lp)
})

func (n *winNotifier) wndProc(hwnd, msg, wp, lp uintptr) uintptr {
	n.mu.Lock()
	old := n.old
	var f func()
	if msg == trayCallbackMsg && lp&0xFFFF == ninBalloonUserClk {
		f = n.click
	}
	n.mu.Unlock()
	if f != nil {
		go f()
	}
	r, _, _ := procCallWindowProcW.Call(old, hwnd, msg, wp, lp)
	return r
}

// findTrayWindow: fyne's hidden tray window in this process, or 0.
func findTrayWindow() uintptr {
	cls, _ := syscall.UTF16PtrFromString(trayClass)
	me := uint32(os.Getpid())
	var after uintptr
	for i := 0; i < 64; i++ {
		h, _, _ := procFindWindowExW.Call(0, after, uintptr(unsafe.Pointer(cls)), 0)
		if h == 0 {
			return 0
		}
		var pid uint32
		procGetWindowTPID.Call(h, uintptr(unsafe.Pointer(&pid)))
		if pid == me {
			return h
		}
		after = h
	}
	return 0
}

// attach finds the tray window and subclasses it, once per window.
func (n *winNotifier) attach() bool {
	n.mu.Lock()
	h := n.hwnd
	n.mu.Unlock()
	if h != 0 {
		if ok, _, _ := procNotifyIsWindow.Call(h); ok != 0 {
			return true
		}
	}
	h = findTrayWindow()
	if h == 0 {
		return false
	}
	old, _, _ := procSetWindowLongPtr.Call(h, gwlpIndex(gwlpWndProc), trayWndProc)
	if old == 0 {
		return false
	}
	n.mu.Lock()
	n.hwnd, n.old = h, old
	n.mu.Unlock()
	return true
}

func (n *winNotifier) ready() bool { return n.attach() }

func (n *winNotifier) show(title, body string, click func()) error {
	if !n.attach() {
		return notifyErr("no tray icon")
	}
	n.mu.Lock()
	hwnd := n.hwnd
	n.click = click
	n.mu.Unlock()
	nid := notifyIconDataW{
		Wnd:       windows.Handle(hwnd),
		ID:        trayIconID,
		Flags:     nifInfo,
		InfoFlags: niifNone | niifRespectQuiet,
	}
	nid.Size = uint32(notifyIconDataSize)
	putUTF16(nid.InfoTitle[:], title)
	if body == "" {
		body = " " // an empty text would hide the notification
	}
	putUTF16(nid.Info[:], body)
	if r, _, err := procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid))); r == 0 {
		return err
	}
	return nil
}

// gwlpIndex passes a negative index as the uintptr Windows expects.
func gwlpIndex(i int) uintptr { return uintptr(i) }

// putUTF16 writes s NUL-terminated into dst, cut so that it fits and a
// surrogate pair is never split.
func putUTF16(dst []uint16, s string) {
	u := utf16.Encode([]rune(s))
	max := len(dst) - 1
	if len(u) > max {
		u = u[:max]
		if len(u) > 0 && u[len(u)-1] >= 0xD800 && u[len(u)-1] < 0xDC00 {
			u = u[:len(u)-1]
		}
	}
	copy(dst, u)
	dst[len(u)] = 0
}
