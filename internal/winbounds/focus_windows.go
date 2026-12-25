//go:build windows

package winbounds

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	procEnumWindows              = modUser32.NewProc("EnumWindows")
	procGetWindowThreadProcessId = modUser32.NewProc("GetWindowThreadProcessId")
	procGetWindowTextW           = modUser32.NewProc("GetWindowTextW")
	procGetWindowTextLengthW     = modUser32.NewProc("GetWindowTextLengthW")
	procIsIconic                 = modUser32.NewProc("IsIconic")
	procShowWindow               = modUser32.NewProc("ShowWindow")
	procSetWindowPos             = modUser32.NewProc("SetWindowPos")
	procBringWindowToTop         = modUser32.NewProc("BringWindowToTop")
	procSetForegroundWindow      = modUser32.NewProc("SetForegroundWindow")
	procSetActiveWindow          = modUser32.NewProc("SetActiveWindow")
	procGetForegroundWindow      = modUser32.NewProc("GetForegroundWindow")
	procAttachThreadInput        = modUser32.NewProc("AttachThreadInput")
	modKernel32                  = syscall.NewLazyDLL("kernel32.dll")
	procGetCurrentThreadId       = modKernel32.NewProc("GetCurrentThreadId")
)

const (
	swShow        = 5
	swRestore     = 9
	swpNoSize     = 0x0001
	swpNoMove     = 0x0002
	swpShowWindow = 0x0040
)

var (
	hwndTopmost   = ^uintptr(0) // -1
	hwndNoTopmost = ^uintptr(1) // -2
)

// FocusProcessWindow finds the top-level window belonging to the current process with the given title,
// restores it if minimized or hidden, brings it to the front of the z-order, and focuses it.
func FocusProcessWindow(title string) bool {
	targetPID := uint32(os.Getpid())
	var found uintptr

	cb := syscall.NewCallback(func(hwnd uintptr, lparam uintptr) uintptr {
		var pid uint32
		procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if pid != targetPID {
			return 1
		}
		length, _, _ := procGetWindowTextLengthW.Call(hwnd)
		if length == 0 {
			return 1
		}
		buf := make([]uint16, length+1)
		procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if syscall.UTF16ToString(buf) == title {
			found = hwnd
			return 0
		}
		return 1
	})
	procEnumWindows.Call(cb, 0)
	if found == 0 {
		return false
	}

	iconic, _, _ := procIsIconic.Call(found)
	if iconic != 0 {
		procShowWindow.Call(found, swRestore)
	} else {
		procShowWindow.Call(found, swShow)
	}

	// Pulse TOPMOST -> NOTOPMOST to reliably lift the window above other apps on Windows.
	flags := uintptr(swpNoMove | swpNoSize | swpShowWindow)
	procSetWindowPos.Call(found, hwndTopmost, 0, 0, 0, 0, flags)
	procSetWindowPos.Call(found, hwndNoTopmost, 0, 0, 0, 0, flags)
	procBringWindowToTop.Call(found)

	// Attach briefly to the foreground thread so Windows honors SetForegroundWindow reliably.
	fgWnd, _, _ := procGetForegroundWindow.Call()
	curThread, _, _ := procGetCurrentThreadId.Call()
	var fgThread uintptr
	if fgWnd != 0 {
		fgThread, _, _ = procGetWindowThreadProcessId.Call(fgWnd, 0)
	}
	if fgThread != 0 && fgThread != curThread {
		procAttachThreadInput.Call(curThread, fgThread, 1)
		procSetForegroundWindow.Call(found)
		procSetActiveWindow.Call(found)
		procAttachThreadInput.Call(curThread, fgThread, 0)
	} else {
		procSetForegroundWindow.Call(found)
		procSetActiveWindow.Call(found)
	}
	return true
}
