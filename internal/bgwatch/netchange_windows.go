//go:build windows

package bgwatch

import (
	"sync"
	"syscall"
	"unsafe"
)

var (
	modIphlpapi                  = syscall.NewLazyDLL("iphlpapi.dll")
	procNotifyIpInterfaceChange  = modIphlpapi.NewProc("NotifyIpInterfaceChange")
	procCancelMibChangeNotify2   = modIphlpapi.NewProc("CancelMibChangeNotify2")
)

const afInet = 2

var (
	ncCBOnce sync.Once
	ncCBPtr  uintptr
	ncMu     sync.Mutex
	ncNotify func()
)

func getNetChangeCB() uintptr {
	ncCBOnce.Do(func() {
		ncCBPtr = syscall.NewCallback(func(_, _ uintptr, _ uint32) uintptr {
			ncMu.Lock()
			fn := ncNotify
			ncMu.Unlock()
			if fn != nil {
				go fn()
			}
			return 0
		})
	})
	return ncCBPtr
}

// watchOSNetChange registers Windows' native NotifyIpInterfaceChange callback (zero polling).
// Returns a stop function that cancels the OS notification handle cleanly.
func watchOSNetChange(onChange func()) func() {
	ncMu.Lock()
	ncNotify = onChange
	ncMu.Unlock()

	var handle uintptr
	ret, _, _ := procNotifyIpInterfaceChange.Call(
		afInet,
		getNetChangeCB(),
		0,
		0, // do not invoke immediately on registration
		uintptr(unsafe.Pointer(&handle)),
	)
	if ret != 0 || handle == 0 {
		return func() {}
	}
	return func() {
		ncMu.Lock()
		ncNotify = nil
		ncMu.Unlock()
		procCancelMibChangeNotify2.Call(handle)
	}
}
