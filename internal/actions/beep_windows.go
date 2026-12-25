//go:build windows

package actions

import "syscall"

var (
	modUser32       = syscall.NewLazyDLL("user32.dll")
	procMessageBeep = modUser32.NewProc("MessageBeep")
)

const (
	mbIconError   = 0x00000010
	mbIconWarning = 0x00000030
	mbIconInfo    = 0x00000040
)

// PlaySound triggers a subtle native Windows system chime without spawning any process or window.
func PlaySound(severity string) error {
	var kind uintptr = mbIconInfo
	switch severity {
	case "alert":
		kind = mbIconError
	case "warn":
		kind = mbIconWarning
	}
	ret, _, err := procMessageBeep.Call(kind)
	if ret == 0 && err != nil && err != syscall.Errno(0) {
		return err
	}
	return nil
}
