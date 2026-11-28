package main

import (
	"runtime"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// A window of the tray's class in this process: found, subclassed once;
// a balloon click reaches the click function, and every message still
// reaches the window's own procedure.
func TestWindowsNotifyTrayClick(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var own []uintptr
	proc := windows.NewCallback(func(h, msg, wp, lp uintptr) uintptr {
		if msg == trayCallbackMsg {
			own = append(own, lp)
			return 0
		}
		r, _, _ := modNotifyUser32.NewProc("DefWindowProcW").Call(h, msg, wp, lp)
		return r
	})
	cls, _ := windows.UTF16PtrFromString(trayClass)
	wc := struct {
		Size, Style                        uint32
		WndProc                            uintptr
		ClsExtra, WndExtra                 int32
		Instance, Icon, Cursor, Background windows.Handle
		MenuName, ClassName                *uint16
		IconSm                             windows.Handle
	}{WndProc: proc, ClassName: cls}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if r, _, err := modNotifyUser32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		t.Skipf("no window class: %v", err)
	}
	h, _, err := modNotifyUser32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(cls)), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	if h == 0 {
		t.Skipf("no window station here: %v", err)
	}
	defer modNotifyUser32.NewProc("DestroyWindow").Call(h)

	n := &winNotifier{}
	winNotify = n
	if !n.ready() || n.hwnd != h {
		t.Fatalf("tray window not found (%#x, want %#x)", n.hwnd, h)
	}
	if !n.attach() { // a second attach keeps the first subclass
		t.Fatal("attach again")
	}
	clicked := make(chan struct{}, 1)
	n.mu.Lock()
	n.click = func() { clicked <- struct{}{} }
	n.mu.Unlock()
	send := modNotifyUser32.NewProc("SendMessageW")
	send.Call(h, trayCallbackMsg, trayIconID, 0x0202) // WM_LBUTTONUP: no click
	send.Call(h, trayCallbackMsg, trayIconID, ninBalloonUserClk)
	select {
	case <-clicked:
	case <-time.After(2 * time.Second):
		t.Fatal("balloon click did not open orOS")
	}
	if len(own) != 2 || own[0] != 0x0202 || own[1] != ninBalloonUserClk {
		t.Fatalf("the tray's own procedure got %#x", own)
	}
	select {
	case <-clicked:
		t.Fatal("a left click counted as a balloon click")
	default:
	}
}

func TestWindowsNotifyText(t *testing.T) {
	var d [8]uint16
	putUTF16(d[:], "abcdefghij")
	if string(utf16Str(d[:])) != "abcdefg" {
		t.Fatalf("cut: %q", utf16Str(d[:]))
	}
	putUTF16(d[:], "abcdef😀") // the pair does not fit: left out whole
	if string(utf16Str(d[:])) != "abcdef" {
		t.Fatalf("surrogate: %q", utf16Str(d[:]))
	}
}

func utf16Str(u []uint16) string { return windows.UTF16ToString(u) }
