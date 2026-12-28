//go:build windows

package actions

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/probewire/probewire/internal/models"
)

var (
	modGdi32              = syscall.NewLazyDLL("gdi32.dll")
	modKernel32           = syscall.NewLazyDLL("kernel32.dll")
	procGetModuleHandleW  = modKernel32.NewProc("GetModuleHandleW")
	procRegisterClassExW  = modUser32.NewProc("RegisterClassExW")
	procCreateWindowExW   = modUser32.NewProc("CreateWindowExW")
	procDefWindowProcW    = modUser32.NewProc("DefWindowProcW")
	procShowWindow        = modUser32.NewProc("ShowWindow")
	procUpdateWindow      = modUser32.NewProc("UpdateWindow")
	procDestroyWindow     = modUser32.NewProc("DestroyWindow")
	procGetMessageW       = modUser32.NewProc("GetMessageW")
	procTranslateMessage  = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW  = modUser32.NewProc("DispatchMessageW")
	procPostQuitMessage   = modUser32.NewProc("PostQuitMessage")
	procBeginPaint        = modUser32.NewProc("BeginPaint")
	procEndPaint          = modUser32.NewProc("EndPaint")
	procFillRect          = modUser32.NewProc("FillRect")
	procDrawTextW         = modUser32.NewProc("DrawTextW")
	procSetTimer          = modUser32.NewProc("SetTimer")
	procKillTimer         = modUser32.NewProc("KillTimer")
	procSysParamInfoW     = modUser32.NewProc("SystemParametersInfoW")
	procLoadCursorW       = modUser32.NewProc("LoadCursorW")
	procCreateSolidBrush  = modGdi32.NewProc("CreateSolidBrush")
	procDeleteObject      = modGdi32.NewProc("DeleteObject")
	procSetBkMode         = modGdi32.NewProc("SetBkMode")
	procSetTextColor      = modGdi32.NewProc("SetTextColor")
	procCreateFontW       = modGdi32.NewProc("CreateFontW")
	procSelectObject      = modGdi32.NewProc("SelectObject")
)

const (
	wsPopup          = 0x80000000
	csDblClks        = 0x0008
	wsExTopmost      = 0x00000008
	wsExToolWindow   = 0x00000080
	wsExNoActivate   = 0x08000000
	swShowNoActivate = 4
	wmDestroy        = 0x0002
	wmPaint          = 0x000F
	wmLButtonUp      = 0x0202
	wmLButtonDblClk  = 0x0203
	wmRButtonUp      = 0x0205
	wmTimer          = 0x0113
	spiGetWorkArea   = 0x0030
	transparentBk    = 1
	idcArrow         = 32512
	dtLeft           = 0x00000000
	dtRight          = 0x00000002
	dtSingleLine     = 0x00000020
	dtWordBreak      = 0x00000010
	dtEndEllipsis    = 0x00008000
	dtNoPrefix       = 0x00000800
	fwNormal         = 400
	fwSemiBold       = 600
	fwBold           = 700
	timerDismissID   = 1
	timerClickID     = 2
	popupWidth       = 352
	popupHeight      = 104
	popupMargin      = 14
	popupGap         = 8
	maxPopupSlots    = 5
)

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

type rect struct {
	Left, Top, Right, Bottom int32
}

type paintStruct struct {
	HDC         uintptr
	Erase       int32
	PaintRect   rect
	Restore     int32
	IncUpdate   int32
	RGBReserved [32]byte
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

type popupData struct {
	title    string
	headline string
	details  string
	footer   string
	accent   uint32
	bg       uint32
	headerBg uint32
	border   uint32
	textMain uint32
	textSub  uint32
	slot     int
}

var (
	popupRegOnce sync.Once
	popupRegErr  error
	popupClass   *uint16
	popupMu      sync.Mutex
	popupStates   = map[uintptr]*popupData{}
	popupSlots    [maxPopupSlots]bool
	popupFocusCB  func()
	procGetDblClk = modUser32.NewProc("GetDoubleClickTime")
)

// SetPopupFocusHook registers a callback invoked when the user double-clicks a corner popup.
func SetPopupFocusHook(fn func()) {
	popupMu.Lock()
	popupFocusCB = fn
	popupMu.Unlock()
}

// BGR COLORREF helper (Windows GDI uses 0x00BBGGRR).
func rgb(r, g, b uint32) uint32 {
	return r | (g << 8) | (b << 16)
}

// NormalizePopupCorner validates corner selection, defaulting to "bottom-right".
func NormalizePopupCorner(corner string) string {
	switch strings.ToLower(strings.TrimSpace(corner)) {
	case "top-left", "top-right", "bottom-left", "bottom-right":
		return strings.ToLower(strings.TrimSpace(corner))
	default:
		return "bottom-right"
	}
}

func acquireSlot() int {
	popupMu.Lock()
	defer popupMu.Unlock()
	for i := 0; i < maxPopupSlots; i++ {
		if !popupSlots[i] {
			popupSlots[i] = true
			return i
		}
	}
	return -1 // capped: skip spawning unbounded OS threads during alert bursts
}

func releaseSlot(slot int) {
	popupMu.Lock()
	defer popupMu.Unlock()
	if slot >= 0 && slot < maxPopupSlots {
		popupSlots[slot] = false
	}
}

func ensurePopupClass() error {
	popupRegOnce.Do(func() {
		name, err := syscall.UTF16PtrFromString("ProbeWireEventPopup")
		if err != nil {
			popupRegErr = err
			return
		}
		popupClass = name
		inst, _, _ := procGetModuleHandleW.Call(0)
		cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
		cb := syscall.NewCallback(popupWndProc)
		wc := wndClassExW{
			Size:      uint32(unsafe.Sizeof(wndClassExW{})),
			Style:     csDblClks,
			WndProc:   cb,
			Instance:  inst,
			Cursor:    cursor,
			ClassName: popupClass,
		}
		atom, _, callErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		if atom == 0 {
			popupRegErr = callErr
		}
	})
	return popupRegErr
}

func popupWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmPaint:
		popupMu.Lock()
		pd := popupStates[hwnd]
		popupMu.Unlock()
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if pd != nil && hdc != 0 {
			paintPopup(hdc, pd)
		}
		procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	case wmLButtonDblClk:
		procKillTimer.Call(hwnd, timerDismissID)
		procKillTimer.Call(hwnd, timerClickID)
		popupMu.Lock()
		fn := popupFocusCB
		popupMu.Unlock()
		procDestroyWindow.Call(hwnd)
		if fn != nil {
			go fn()
		}
		return 0
	case wmLButtonUp:
		// Delay single-click dismiss by the OS double-click window so double-click can focus main app.
		dblMs, _, _ := procGetDblClk.Call()
		if dblMs < 150 || dblMs > 800 {
			dblMs = 350
		}
		procSetTimer.Call(hwnd, timerClickID, dblMs, 0)
		return 0
	case wmRButtonUp:
		procKillTimer.Call(hwnd, timerDismissID)
		procKillTimer.Call(hwnd, timerClickID)
		procDestroyWindow.Call(hwnd)
		return 0
	case wmTimer:
		if wParam == timerDismissID || wParam == timerClickID {
			procKillTimer.Call(hwnd, timerDismissID)
			procKillTimer.Call(hwnd, timerClickID)
			procDestroyWindow.Call(hwnd)
		}
		return 0
	case wmDestroy:
		popupMu.Lock()
		delete(popupStates, hwnd)
		popupMu.Unlock()
		procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func paintPopup(hdc uintptr, pd *popupData) {
	fill := func(r rect, col uint32) {
		br, _, _ := procCreateSolidBrush.Call(uintptr(col))
		procFillRect.Call(hdc, uintptr(unsafe.Pointer(&r)), br)
		procDeleteObject.Call(br)
	}
	drawText := func(txt string, r rect, col uint32, fontSize int, weight int, flags uintptr) {
		if txt == "" {
			return
		}
		face, _ := syscall.UTF16PtrFromString("Segoe UI")
		hf, _, _ := procCreateFontW.Call(
			uintptr(-fontSize), 0, 0, 0, uintptr(weight),
			0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(face)),
		)
		old, _, _ := procSelectObject.Call(hdc, hf)
		procSetTextColor.Call(hdc, uintptr(col))
		p, _ := syscall.UTF16PtrFromString(txt)
		procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(p)), uintptr(^uint(0)), uintptr(unsafe.Pointer(&r)), flags|dtNoPrefix)
		procSelectObject.Call(hdc, old)
		procDeleteObject.Call(hf)
	}

	// Outer border + background
	fill(rect{0, 0, popupWidth, popupHeight}, pd.border)
	fill(rect{1, 1, popupWidth - 1, popupHeight - 1}, pd.bg)
	// Header strip
	fill(rect{1, 1, popupWidth - 1, 27}, pd.headerBg)
	// Left severity accent bar
	fill(rect{1, 1, 5, popupHeight - 1}, pd.accent)

	procSetBkMode.Call(hdc, transparentBk)
	drawText(pd.title, rect{14, 5, popupWidth - 134, 25}, pd.accent, 13, fwBold, dtLeft|dtSingleLine|dtEndEllipsis)
	drawText("click: dismiss • 2×: open", rect{popupWidth - 138, 7, popupWidth - 10, 25}, pd.textSub, 10, fwNormal, dtRight|dtSingleLine)
	drawText(pd.headline, rect{14, 34, popupWidth - 12, 54}, pd.textMain, 14, fwSemiBold, dtLeft|dtSingleLine|dtEndEllipsis)
	drawText(pd.details, rect{14, 56, popupWidth - 12, 82}, pd.textSub, 12, fwNormal, dtLeft|dtWordBreak|dtEndEllipsis)
	drawText(pd.footer, rect{14, 83, popupWidth - 12, 99}, pd.textSub, 11, fwNormal, dtLeft|dtSingleLine|dtEndEllipsis)
}

func buildPopupData(ev models.ChangeEvent, theme string, slot int) *popupData {
	isLight := strings.EqualFold(theme, "light")
	pd := &popupData{
		title: fmt.Sprintf("ProbeWire  •  %s", ev.Type),
		slot:  slot,
	}
	namePart := strings.TrimSpace(ev.Name)
	if namePart != "" {
		pd.headline = fmt.Sprintf("%s  —  %s", ev.IP, namePart)
	} else {
		pd.headline = ev.IP
	}
	if ev.Details != "" {
		pd.details = ev.Details
	} else if ev.Vendor != "" {
		pd.details = ev.Vendor
	}
	foot := []string{}
	if ev.MAC != "" {
		foot = append(foot, ev.MAC)
	}
	if ev.Vendor != "" && ev.Details != "" {
		foot = append(foot, ev.Vendor)
	}
	if !ev.Timestamp.IsZero() {
		foot = append(foot, ev.Timestamp.Format("15:04:05"))
	}
	pd.footer = strings.Join(foot, "  •  ")

	if isLight {
		pd.bg = rgb(245, 245, 245)
		pd.headerBg = rgb(230, 230, 230)
		pd.border = rgb(192, 192, 192)
		pd.textMain = rgb(18, 18, 18)
		pd.textSub = rgb(95, 99, 104)
		switch ev.Severity {
		case "alert":
			pd.accent = rgb(197, 15, 31)
		case "warn":
			pd.accent = rgb(157, 93, 0)
		default:
			pd.accent = rgb(0, 103, 192)
		}
	} else {
		pd.bg = rgb(37, 37, 38)
		pd.headerBg = rgb(45, 45, 48)
		pd.border = rgb(72, 72, 76)
		pd.textMain = rgb(240, 240, 240)
		pd.textSub = rgb(154, 157, 163)
		switch ev.Severity {
		case "alert":
			pd.accent = rgb(226, 70, 74)
		case "warn":
			pd.accent = rgb(210, 153, 34)
		default:
			pd.accent = rgb(79, 163, 227)
		}
	}
	return pd
}

// ShowPopup displays a native topmost, non-activating themed popup at the chosen screen corner.
// Works even when the main ProbeWire window is minimized or hidden in the system tray.
func ShowPopup(ev models.ChangeEvent, corner string, durationSec int, theme string) error {
	if err := ensurePopupClass(); err != nil {
		return err
	}
	if durationSec < 2 {
		durationSec = 6
	}
	if durationSec > 60 {
		durationSec = 60
	}
	corner = NormalizePopupCorner(corner)

	ready := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		slot := acquireSlot()
		if slot < 0 {
			ready <- nil
			return
		}
		defer releaseSlot(slot)

		var wa rect
		procSysParamInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
		if wa.Right == 0 || wa.Bottom == 0 {
			wa = rect{0, 0, 1920, 1040}
		}

		offsetY := int32(slot * (popupHeight + popupGap))
		var x, y int32
		switch corner {
		case "top-left":
			x = wa.Left + popupMargin
			y = wa.Top + popupMargin + offsetY
		case "top-right":
			x = wa.Right - popupWidth - popupMargin
			y = wa.Top + popupMargin + offsetY
		case "bottom-left":
			x = wa.Left + popupMargin
			y = wa.Bottom - popupHeight - popupMargin - offsetY
		default: // bottom-right
			x = wa.Right - popupWidth - popupMargin
			y = wa.Bottom - popupHeight - popupMargin - offsetY
		}

		inst, _, _ := procGetModuleHandleW.Call(0)
		hwnd, _, callErr := procCreateWindowExW.Call(
			wsExTopmost|wsExToolWindow|wsExNoActivate,
			uintptr(unsafe.Pointer(popupClass)),
			0,
			wsPopup,
			uintptr(x), uintptr(y),
			popupWidth, popupHeight,
			0, 0, inst, 0,
		)
		if hwnd == 0 {
			ready <- callErr
			return
		}

		pd := buildPopupData(ev, theme, slot)
		popupMu.Lock()
		popupStates[hwnd] = pd
		popupMu.Unlock()

		procShowWindow.Call(hwnd, swShowNoActivate)
		procUpdateWindow.Call(hwnd)
		procSetTimer.Call(hwnd, timerDismissID, uintptr(durationSec*1000), 0)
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

	return <-ready
}
