//go:build windows

package tray

import (
	"fmt"
	"os"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

var (
	modShell32            = syscall.NewLazyDLL("shell32.dll")
	modUser32             = syscall.NewLazyDLL("user32.dll")
	modGdi32              = syscall.NewLazyDLL("gdi32.dll")
	modKernel32           = syscall.NewLazyDLL("kernel32.dll")
	procShellNotifyIconW  = modShell32.NewProc("Shell_NotifyIconW")
	procExtractIconExW    = modShell32.NewProc("ExtractIconExW")
	procGetModuleHandleW  = modKernel32.NewProc("GetModuleHandleW")
	procRegisterClassExW  = modUser32.NewProc("RegisterClassExW")
	procCreateWindowExW   = modUser32.NewProc("CreateWindowExW")
	procDefWindowProcW    = modUser32.NewProc("DefWindowProcW")
	procDestroyWindow     = modUser32.NewProc("DestroyWindow")
	procDestroyIcon       = modUser32.NewProc("DestroyIcon")
	procDrawIconEx        = modUser32.NewProc("DrawIconEx")
	procCreateIconIndir   = modUser32.NewProc("CreateIconIndirect")
	procLoadIconW         = modUser32.NewProc("LoadIconW")
	procGetDC             = modUser32.NewProc("GetDC")
	procReleaseDC         = modUser32.NewProc("ReleaseDC")
	procCreateCompatDC    = modGdi32.NewProc("CreateCompatibleDC")
	procDeleteDC          = modGdi32.NewProc("DeleteDC")
	procCreateDIBSection  = modGdi32.NewProc("CreateDIBSection")
	procCreateBitmap      = modGdi32.NewProc("CreateBitmap")
	procSelectObject      = modGdi32.NewProc("SelectObject")
	procDeleteObject      = modGdi32.NewProc("DeleteObject")
	procGetMessageW       = modUser32.NewProc("GetMessageW")
	procTranslateMessage  = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW  = modUser32.NewProc("DispatchMessageW")
	procPostMessageW      = modUser32.NewProc("PostMessageW")
	procPostQuitMessage   = modUser32.NewProc("PostQuitMessage")
	procCreatePopupMenu   = modUser32.NewProc("CreatePopupMenu")
	procDestroyMenu       = modUser32.NewProc("DestroyMenu")
	procAppendMenuW       = modUser32.NewProc("AppendMenuW")
	procSetMenuDefault    = modUser32.NewProc("SetMenuDefaultItem")
	procTrackPopupMenuEx  = modUser32.NewProc("TrackPopupMenuEx")
	procSetForegroundWnd  = modUser32.NewProc("SetForegroundWindow")
	procGetCursorPos      = modUser32.NewProc("GetCursorPos")
)

const (
	nimAdd            = 0x00000000
	nimModify         = 0x00000001
	nimDelete         = 0x00000002
	nifMessage        = 0x00000001
	nifIcon           = 0x00000002
	nifTip            = 0x00000004
	wmApp             = 0x8000
	wmTrayCallback    = wmApp + 42
	wmTrayUpdateTip   = wmApp + 43
	wmNull            = 0x0000
	wmClose           = 0x0010
	wmDestroy         = 0x0002
	wmLButtonUp       = 0x0202
	wmLButtonDblClk   = 0x0203
	wmRButtonUp       = 0x0205
	mfString          = 0x00000000
	mfGrayed          = 0x00000001
	mfDisabled        = 0x00000002
	mfChecked         = 0x00000008
	mfSeparator       = 0x00000800
	tpmRightButton    = 0x0002
	tpmReturnCmd      = 0x0100
	tpmNonotify       = 0x0080
	tpmBottomAlign    = 0x0020
	idiApplication    = 32512
	trayIconID        = 1
)

// Menu command IDs.
const (
	cmdOpen          = 1001
	cmdToggleWatch   = 1002
	cmdScanNow       = 1003
	cmdOpenDiag      = 1004
	cmdOpenWiFi      = 1005
	cmdToggleActions = 1006
	cmdTogglePopup   = 1007
	cmdToggleSound   = 1008
	cmdToggleSnooze  = 1009
	cmdOpenEvents    = 1010
	cmdOpenOptions   = 1011
	cmdToggleAuto    = 1012
	cmdExit          = 1099
)

// Snapshot describes live ProbeWire state rendered in the tray tooltip, icon dot & context menu.
type Snapshot struct {
	StatusLine         string
	Tooltip            string
	Badge              string // "" | "active" | "alert" | "muted"
	Watching           bool
	ActionsEnabled     bool
	PopupEnabled       bool
	SoundEnabled       bool
	Snoozed            bool
	SnoozeRemainingMin int
	UnreadEvents       int
	AutoStart          bool
}

// Callbacks connects tray interactions to the ProbeWire application backend.
type Callbacks struct {
	GetSnapshot       func() Snapshot
	OnOpen            func()
	OnToggleWatch     func()
	OnScanNow         func()
	OnOpenDiag        func()
	OnOpenWiFi        func()
	OnToggleActions   func()
	OnTogglePopup     func()
	OnToggleSound     func()
	OnToggleSnooze    func()
	OnToggleAutoStart func()
	OnOpenEvents      func()
	OnOpenOptions     func()
	OnExit            func()
}

type wndClassExW struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type winMsg struct {
	HWND    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	PtX     int32
	PtY     int32
}

type point struct {
	X, Y int32
}

type notifyIconDataW struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         [16]byte
	HBalloonIcon     uintptr
}

// Tray owns a native Windows system-tray notification icon with dynamic context menu & status dot.
type Tray struct {
	cb         Callbacks
	mu         sync.Mutex
	hwnd       uintptr
	baseIcon   uintptr
	ownBase    bool
	badgeIcon  uintptr
	lastBadge  string
	tip        string
	stopped    bool
}

var (
	trayRegOnce sync.Once
	trayClass   *uint16
	trayRegErr  error
	trayMu      sync.Mutex
	activeTray  *Tray
)

func copyUTF16(dst []uint16, s string) {
	for i := range dst {
		dst[i] = 0
	}
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return
	}
	if len(u) > len(dst) {
		u = u[:len(dst)-1]
		u = append(u, 0)
	}
	copy(dst, u)
}

func ensureTrayClass() error {
	trayRegOnce.Do(func() {
		name, err := syscall.UTF16PtrFromString("ProbeWireTrayHost")
		if err != nil {
			trayRegErr = err
			return
		}
		trayClass = name
		inst, _, _ := procGetModuleHandleW.Call(0)
		wc := wndClassExW{
			Size:      uint32(unsafe.Sizeof(wndClassExW{})),
			WndProc:   syscall.NewCallback(trayWndProc),
			Instance:  inst,
			ClassName: trayClass,
		}
		atom, _, callErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		if atom == 0 {
			trayRegErr = callErr
		}
	})
	return trayRegErr
}

// Start registers the native Windows notification icon on a dedicated OS thread.
func Start(cb Callbacks) (*Tray, error) {
	if err := ensureTrayClass(); err != nil {
		return nil, err
	}
	t := &Tray{
		cb:  cb,
		tip: "ProbeWire — LAN & WLAN Discovery",
	}
	trayMu.Lock()
	activeTray = t
	trayMu.Unlock()

	ready := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		inst, _, _ := procGetModuleHandleW.Call(0)
		hwnd, _, callErr := procCreateWindowExW.Call(
			0, uintptr(unsafe.Pointer(trayClass)), 0,
			0, 0, 0, 0, 0, 0, 0, inst, 0,
		)
		if hwnd == 0 {
			ready <- callErr
			return
		}

		hIcon, ownIcon := loadAppSmallIcon()
		t.mu.Lock()
		t.hwnd = hwnd
		t.baseIcon = hIcon
		t.ownBase = ownIcon
		t.mu.Unlock()

		snap := t.currentSnapshot()
		showIcon := t.iconForBadge(snap.Badge)

		var nid notifyIconDataW
		nid.CbSize = uint32(unsafe.Sizeof(nid))
		nid.HWnd = hwnd
		nid.UID = trayIconID
		nid.UFlags = nifMessage | nifIcon | nifTip
		nid.UCallbackMessage = wmTrayCallback
		nid.HIcon = showIcon
		copyUTF16(nid.SzTip[:], t.currentTooltip())
		procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
		ready <- nil

		var m winMsg
		for {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()

	if err := <-ready; err != nil {
		return nil, err
	}
	return t, nil
}

func loadAppSmallIcon() (uintptr, bool) {
	if exe, err := os.Executable(); err == nil {
		if p, err := syscall.UTF16PtrFromString(exe); err == nil {
			var small uintptr
			n, _, _ := procExtractIconExW.Call(uintptr(unsafe.Pointer(p)), 0, 0, uintptr(unsafe.Pointer(&small)), 1)
			if n > 0 && small != 0 {
				return small, true
			}
		}
	}
	h, _, _ := procLoadIconW.Call(0, idiApplication)
	return h, false
}

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type iconInfo struct {
	FIcon    int32
	XHotspot uint32
	YHotspot uint32
	HbmMask  uintptr
	HbmColor uintptr
}

func badgeBGRA(badge string) (b, g, r byte, ok bool) {
	switch badge {
	case "active":
		return 0x50, 0xB9, 0x3F, true // green #3fb950
	case "alert":
		return 0x38, 0x34, 0xD1, true // red #d13438
	case "muted":
		return 0x81, 0x76, 0x6E, true // muted grey #6e7681
	default:
		return 0, 0, 0, false
	}
}

func createBadgedIcon(base uintptr, badge string) uintptr {
	bb, bg, br, ok := badgeBGRA(badge)
	if !ok || base == 0 {
		return 0
	}
	const sz = 16
	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return 0
	}
	defer procReleaseDC.Call(0, screenDC)
	memDC, _, _ := procCreateCompatDC.Call(screenDC)
	if memDC == 0 {
		return 0
	}
	defer procDeleteDC.Call(memDC)

	bi := bitmapInfoHeader{
		Size:     uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		Width:    sz,
		Height:   -sz, // top-down DIB
		Planes:   1,
		BitCount: 32,
	}
	var bitsPtr uintptr
	hColor, _, _ := procCreateDIBSection.Call(memDC, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bitsPtr)), 0, 0)
	if hColor == 0 || bitsPtr == 0 {
		return 0
	}
	defer procDeleteObject.Call(hColor)

	oldBmp, _, _ := procSelectObject.Call(memDC, hColor)
	procDrawIconEx.Call(memDC, 0, 0, base, sz, sz, 0, 0, 3 /* DI_NORMAL */)
	procSelectObject.Call(memDC, oldBmp)

	// Stamp a crisp 6x6 bordered status dot in the bottom-right corner directly in BGRA pixels.
	pixels := unsafe.Slice((*byte)(unsafe.Pointer(bitsPtr)), sz*sz*4)
	cx, cy := 12, 12
	for y := 8; y < sz; y++ {
		for x := 8; x < sz; x++ {
			dx, dy := x-cx, y-cy
			d2 := dx*dx + dy*dy
			off := (y*sz + x) * 4
			if d2 <= 9 { // inner filled dot
				pixels[off] = bb
				pixels[off+1] = bg
				pixels[off+2] = br
				pixels[off+3] = 255
			} else if d2 <= 16 { // crisp dark halo ring for contrast
				pixels[off] = 0x1E
				pixels[off+1] = 0x1E
				pixels[off+2] = 0x1E
				pixels[off+3] = 255
			}
		}
	}

	hMask, _, _ := procCreateBitmap.Call(sz, sz, 1, 1, 0)
	if hMask == 0 {
		return 0
	}
	defer procDeleteObject.Call(hMask)

	ii := iconInfo{FIcon: 1, HbmMask: hMask, HbmColor: hColor}
	hIcon, _, _ := procCreateIconIndir.Call(uintptr(unsafe.Pointer(&ii)))
	return hIcon
}

func (t *Tray) currentSnapshot() Snapshot {
	if t.cb.GetSnapshot != nil {
		return t.cb.GetSnapshot()
	}
	return Snapshot{StatusLine: "ProbeWire", Tooltip: t.tip, ActionsEnabled: true}
}

func (t *Tray) iconForBadge(badge string) uintptr {
	t.mu.Lock()
	defer t.mu.Unlock()
	if badge == "" {
		if t.badgeIcon != 0 {
			procDestroyIcon.Call(t.badgeIcon)
			t.badgeIcon = 0
		}
		t.lastBadge = ""
		return t.baseIcon
	}
	if badge == t.lastBadge && t.badgeIcon != 0 {
		return t.badgeIcon
	}
	newIcon := createBadgedIcon(t.baseIcon, badge)
	if newIcon == 0 {
		return t.baseIcon
	}
	if t.badgeIcon != 0 {
		procDestroyIcon.Call(t.badgeIcon)
	}
	t.badgeIcon = newIcon
	t.lastBadge = badge
	return newIcon
}

func (t *Tray) currentTooltip() string {
	if t.cb.GetSnapshot != nil {
		if tip := t.cb.GetSnapshot().Tooltip; tip != "" {
			return tip
		}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.tip
}

// UpdateTooltip refreshes the hover tooltip text on the notification icon.
func (t *Tray) UpdateTooltip(tip string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.tip = tip
	hwnd := t.hwnd
	stopped := t.stopped
	t.mu.Unlock()
	if hwnd != 0 && !stopped {
		procPostMessageW.Call(hwnd, wmTrayUpdateTip, 0, 0)
	}
}

// Stop removes the notification icon and tears down its hidden message window.
func (t *Tray) Stop() {
	if t == nil {
		return
	}
	t.mu.Lock()
	if t.stopped {
		t.mu.Unlock()
		return
	}
	t.stopped = true
	hwnd := t.hwnd
	t.mu.Unlock()
	if hwnd != 0 {
		procPostMessageW.Call(hwnd, wmClose, 0, 0)
	}
}

func trayWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	trayMu.Lock()
	t := activeTray
	trayMu.Unlock()

	switch msg {
	case wmTrayUpdateTip:
		if t != nil {
			snap := t.currentSnapshot()
			var nid notifyIconDataW
			nid.CbSize = uint32(unsafe.Sizeof(nid))
			nid.HWnd = hwnd
			nid.UID = trayIconID
			nid.UFlags = nifTip | nifIcon
			nid.HIcon = t.iconForBadge(snap.Badge)
			tip := snap.Tooltip
			if tip == "" {
				tip = t.tip
			}
			copyUTF16(nid.SzTip[:], tip)
			procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
		}
		return 0
	case wmTrayCallback:
		if t == nil {
			return 0
		}
		switch lParam {
		case wmLButtonDblClk, wmLButtonUp:
			if t.cb.OnOpen != nil {
				go t.cb.OnOpen()
			}
		case wmRButtonUp:
			t.showContextMenu(hwnd)
		}
		return 0
	case wmClose:
		procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		var nid notifyIconDataW
		nid.CbSize = uint32(unsafe.Sizeof(nid))
		nid.HWnd = hwnd
		nid.UID = trayIconID
		procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
		if t != nil {
			t.mu.Lock()
			if t.badgeIcon != 0 {
				procDestroyIcon.Call(t.badgeIcon)
				t.badgeIcon = 0
			}
			if t.ownBase && t.baseIcon != 0 {
				procDestroyIcon.Call(t.baseIcon)
				t.baseIcon = 0
			}
			t.hwnd = 0
			t.mu.Unlock()
		}
		procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func appendItem(hMenu uintptr, flags uintptr, id uintptr, label string) {
	if flags&mfSeparator != 0 {
		procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)
		return
	}
	p, _ := syscall.UTF16PtrFromString(label)
	procAppendMenuW.Call(hMenu, flags, id, uintptr(unsafe.Pointer(p)))
}

func (t *Tray) showContextMenu(hwnd uintptr) {
	snap := Snapshot{StatusLine: "ProbeWire", ActionsEnabled: true}
	if t.cb.GetSnapshot != nil {
		snap = t.cb.GetSnapshot()
	}

	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer procDestroyMenu.Call(hMenu)

	check := func(b bool) uintptr {
		if b {
			return mfString | mfChecked
		}
		return mfString
	}

	appendItem(hMenu, mfString|mfGrayed|mfDisabled, 0, snap.StatusLine)
	appendItem(hMenu, mfString, cmdOpen, "Open ProbeWire")
	procSetMenuDefault.Call(hMenu, cmdOpen, 0)
	appendItem(hMenu, mfSeparator, 0, "")

	if snap.Watching {
		appendItem(hMenu, mfString, cmdToggleWatch, "Stop Watch")
	} else {
		appendItem(hMenu, mfString, cmdToggleWatch, "Start Watch")
	}
	appendItem(hMenu, mfString, cmdScanNow, "Run Scan Now")
	appendItem(hMenu, mfString, cmdOpenDiag, "Host Diagnostic…")
	appendItem(hMenu, mfString, cmdOpenWiFi, "Wi-Fi Analyzer")
	appendItem(hMenu, mfSeparator, 0, "")

	appendItem(hMenu, check(snap.ActionsEnabled), cmdToggleActions, "Actions Enabled")
	appendItem(hMenu, check(snap.PopupEnabled), cmdTogglePopup, "Corner Popups")
	appendItem(hMenu, check(snap.SoundEnabled), cmdToggleSound, "Alert Sound")
	if snap.Snoozed {
		label := "Snoozed — Resume Alerts"
		if snap.SnoozeRemainingMin > 0 {
			label = fmt.Sprintf("Snoozed (%dm left) — Resume", snap.SnoozeRemainingMin)
		}
		appendItem(hMenu, mfString|mfChecked, cmdToggleSnooze, label)
	} else {
		appendItem(hMenu, mfString, cmdToggleSnooze, "Snooze Alerts (1 hour)")
	}
	appendItem(hMenu, mfSeparator, 0, "")

	evLabel := "Events"
	if snap.UnreadEvents > 0 {
		evLabel = fmt.Sprintf("Events (%d unread)", snap.UnreadEvents)
	}
	appendItem(hMenu, mfString, cmdOpenEvents, evLabel)
	appendItem(hMenu, mfString, cmdOpenOptions, "Options…")
	appendItem(hMenu, check(snap.AutoStart), cmdToggleAuto, "Start with Windows")
	appendItem(hMenu, mfSeparator, 0, "")
	appendItem(hMenu, mfString, cmdExit, "Exit ProbeWire")

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWnd.Call(hwnd)
	cmd, _, _ := procTrackPopupMenuEx.Call(
		hMenu,
		tpmRightButton|tpmBottomAlign|tpmReturnCmd|tpmNonotify,
		uintptr(pt.X), uintptr(pt.Y),
		hwnd, 0,
	)
	procPostMessageW.Call(hwnd, wmNull, 0, 0)

	go t.dispatchCmd(uint32(cmd))
}

func (t *Tray) dispatchCmd(cmd uint32) {
	switch cmd {
	case cmdOpen:
		if t.cb.OnOpen != nil {
			t.cb.OnOpen()
		}
	case cmdToggleWatch:
		if t.cb.OnToggleWatch != nil {
			t.cb.OnToggleWatch()
		}
	case cmdScanNow:
		if t.cb.OnScanNow != nil {
			t.cb.OnScanNow()
		}
	case cmdOpenDiag:
		if t.cb.OnOpenDiag != nil {
			t.cb.OnOpenDiag()
		}
	case cmdOpenWiFi:
		if t.cb.OnOpenWiFi != nil {
			t.cb.OnOpenWiFi()
		}
	case cmdToggleActions:
		if t.cb.OnToggleActions != nil {
			t.cb.OnToggleActions()
		}
	case cmdTogglePopup:
		if t.cb.OnTogglePopup != nil {
			t.cb.OnTogglePopup()
		}
	case cmdToggleSound:
		if t.cb.OnToggleSound != nil {
			t.cb.OnToggleSound()
		}
	case cmdToggleSnooze:
		if t.cb.OnToggleSnooze != nil {
			t.cb.OnToggleSnooze()
		}
	case cmdOpenEvents:
		if t.cb.OnOpenEvents != nil {
			t.cb.OnOpenEvents()
		}
	case cmdOpenOptions:
		if t.cb.OnOpenOptions != nil {
			t.cb.OnOpenOptions()
		}
	case cmdToggleAuto:
		if t.cb.OnToggleAutoStart != nil {
			t.cb.OnToggleAutoStart()
		}
	case cmdExit:
		if t.cb.OnExit != nil {
			t.cb.OnExit()
		}
	}
}
