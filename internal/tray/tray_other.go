//go:build !windows

package tray

// Snapshot describes live ProbeWire state rendered in the tray tooltip & context menu.
type Snapshot struct {
	StatusLine         string
	Tooltip            string
	Badge              string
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

// Tray is a no-op stub on non-Windows platforms.
type Tray struct{}

func Start(_ Callbacks) (*Tray, error) { return &Tray{}, nil }
func (t *Tray) UpdateTooltip(_ string) {}
func (t *Tray) Stop()                  {}
