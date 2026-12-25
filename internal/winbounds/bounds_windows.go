//go:build windows

package winbounds

import (
	"syscall"
	"unsafe"
)

var (
	modUser32           = syscall.NewLazyDLL("user32.dll")
	procMonitorFromRect = modUser32.NewProc("MonitorFromRect")
)

const monitorDefaultToNull = 0

type rect struct {
	Left, Top, Right, Bottom int32
}

// IsVisibleOnAnyMonitor returns true if the window rectangle intersects any currently attached display.
// Supports negative X/Y coordinates (monitors positioned left of or above the primary monitor).
func IsVisibleOnAnyMonitor(x, y, w, h int) bool {
	if w < 200 || h < 150 {
		return false
	}
	// Reject Windows minimized sentinel coordinates (-32000, -32000).
	if x <= -30000 || y <= -30000 {
		return false
	}
	// Probe the titlebar/top slice so the user can always grab the window to drag it.
	titleH := h
	if titleH > 60 {
		titleH = 60
	}
	r := rect{
		Left:   int32(x),
		Top:    int32(y),
		Right:  int32(x + w),
		Bottom: int32(y + titleH),
	}
	hMon, _, _ := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&r)), monitorDefaultToNull)
	return hMon != 0
}
