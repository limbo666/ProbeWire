package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/probewire/probewire/internal/actions"
	"github.com/probewire/probewire/internal/autostart"
	"github.com/probewire/probewire/internal/bgwatch"
	"github.com/probewire/probewire/internal/conflict"
	"github.com/probewire/probewire/internal/core"
	"github.com/probewire/probewire/internal/diag"
	"github.com/probewire/probewire/internal/diff"
	"github.com/probewire/probewire/internal/discovery/lan"
	"github.com/probewire/probewire/internal/discovery/wlan"
	"github.com/probewire/probewire/internal/executil"
	"github.com/probewire/probewire/internal/export"
	"github.com/probewire/probewire/internal/fingerprint"
	"github.com/probewire/probewire/internal/models"
	"github.com/probewire/probewire/internal/monitor"
	"github.com/probewire/probewire/internal/netfp"
	"github.com/probewire/probewire/internal/netdiag"
	"github.com/probewire/probewire/internal/netinfo"
	"github.com/probewire/probewire/internal/report"
	"github.com/probewire/probewire/internal/security"
	"github.com/probewire/probewire/internal/snmp"
	"github.com/probewire/probewire/internal/topology"
	"github.com/probewire/probewire/internal/tray"
	"github.com/probewire/probewire/internal/version"
	"github.com/probewire/probewire/internal/winbounds"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// App exposes probewire's backend capabilities to the Wails frontend.
type App struct {
	ctx           context.Context
	engine        *core.Engine
	tracker       *monitor.Tracker
	dispatcher    *actions.Dispatcher
	guard         *bgwatch.Guard
	trayIcon      *tray.Tray
	quitting      bool
	mu            sync.Mutex
	scanning      bool
	monitoring    bool
	nextSweepSec  int
	activeFP      netfp.Detected
	cancelScan    context.CancelFunc
	cancelMonitor context.CancelFunc
	cancelDiag    context.CancelFunc
	lastScan      models.ScanSummary
	lastWiFi      wlan.ScanReport
	snmpCache     map[string]snmp.Info
	verifiedLinks []topology.VerifiedLink
	lastWiFiBSSID string
	lastWiFiCh    int
	roamingLog    []wlan.RoamingEvent
}

// NewApp creates a new App instance.
func NewApp() *App {
	eng := core.NewEngine()
	tr := monitor.NewTracker(eng.GetSettings().Monitor)
	return &App{
		engine:     eng,
		tracker:    tr,
		dispatcher: actions.NewDispatcher(),
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.dispatcher.SetTheme(a.engine.GetSettings().Theme)
	a.guard = bgwatch.NewGuard(bgwatch.Callbacks{
		OnEvent:       a.handleGuardEvent,
		GetTargets:    a.heartbeatTargets,
		IsKnownOnline: a.isHostKnownOnline,
		GetNetSig:     a.currentNetSig,
		OnNetChanged: func(_, _ string) {
			if det, err := a.engine.NetFP.Detect(""); err == nil {
				a.reconcileActiveNetwork(det, "os-net-change")
			}
		},
	})
	a.guard.Apply(a.engine.GetSettings().Monitor.Actions.Background)
	actions.SetPopupFocusHook(a.showMainWindow)
	if tr, err := tray.Start(tray.Callbacks{
		GetSnapshot:     a.traySnapshot,
		OnOpen:          a.showMainWindow,
		OnToggleWatch:   func() { a.emitUI("ui:toggle-watch", nil) },
		OnScanNow:       func() { a.showMainWindow(); a.emitUI("ui:run-scan", nil) },
		OnOpenDiag:      func() { a.showMainWindow(); a.emitUI("ui:open-diag", nil) },
		OnOpenWiFi:      func() { a.showMainWindow(); a.emitUI("ui:navigate", "wifi") },
		OnToggleActions: a.trayToggleActions,
		OnTogglePopup:   a.trayTogglePopup,
		OnToggleSound:   a.trayToggleSound,
		OnToggleSnooze:  a.trayToggleSnooze,
		OnOpenEvents:    func() { a.showMainWindow(); a.emitUI("ui:navigate", "events") },
		OnOpenOptions:     func() { a.showMainWindow(); a.emitUI("ui:open-options", "actions") },
		OnToggleAutoStart: a.trayToggleAutoStart,
		OnExit:            a.QuitApp,
	}); err == nil {
		a.trayIcon = tr
	}
	a.dispatcher.SetLogHook(func(entry actions.LogEntry) {
		if a.ctx != nil {
			wailsRuntime.EventsEmit(a.ctx, "action:log", entry)
		}
	})
	a.tracker.SetActionHook(func(ev models.ChangeEvent) {
		wailsRuntime.EventsEmit(a.ctx, "monitor:event", ev)
		// Fire configured automated event actions (sound / webhook / script) asynchronously.
		actCfg := a.engine.GetSettings().Monitor.Actions
		if a.engine.GetSettings().Monitor.NotifySound {
			actCfg.SoundEnabled = true
		}
		a.dispatcher.Dispatch(actCfg, ev)
		// Persist event history if user opted in.
		if a.engine.GetSettings().PersistEvents {
			_ = a.engine.Store.SaveEvents(a.engine.GetSettings().ActiveProfileID, a.tracker.Events())
		}
	})
	// Restore remembered main window position/size safely across multi-monitor setups.
	a.restoreMainWindowBounds(ctx)
	// Restore saved snapshot/events on startup only if user opted in to cross-run persistence.
	a.restoreActiveProfileSession()
}

func (a *App) restoreMainWindowBounds(ctx context.Context) {
	b := a.engine.GetSettings().MainWindow
	if b == nil {
		return
	}
	if b.Width >= 620 && b.Height >= 480 && winbounds.IsVisibleOnAnyMonitor(b.X, b.Y, b.Width, b.Height) {
		wailsRuntime.WindowSetSize(ctx, b.Width, b.Height)
		wailsRuntime.WindowSetPosition(ctx, b.X, b.Y)
	} else {
		wailsRuntime.WindowCenter(ctx)
	}
	if b.Maximized {
		wailsRuntime.WindowMaximise(ctx)
	}
}

func (a *App) saveMainWindowBounds(ctx context.Context) {
	if ctx == nil || wailsRuntime.WindowIsMinimised(ctx) {
		return
	}
	s := a.engine.GetSettings()
	maxed := wailsRuntime.WindowIsMaximised(ctx)
	if maxed {
		prev := s.MainWindow
		if prev == nil {
			prev = &models.WindowBounds{X: 80, Y: 60, Width: 1360, Height: 840}
		}
		prev.Maximized = true
		s.MainWindow = prev
		_ = a.engine.SaveSettings(s)
		return
	}
	x, y := wailsRuntime.WindowGetPosition(ctx)
	w, h := wailsRuntime.WindowGetSize(ctx)
	if w < 620 || h < 480 || !winbounds.IsVisibleOnAnyMonitor(x, y, w, h) {
		return
	}
	s.MainWindow = &models.WindowBounds{
		X:         x,
		Y:         y,
		Width:     w,
		Height:    h,
		Maximized: false,
	}
	_ = a.engine.SaveSettings(s)
}

func (a *App) applyBaselineFlags(pid string, hosts []models.Host) {
	keys := a.engine.Store.BaselineKeySet(pid)
	for i := range hosts {
		hosts[i].InBaseline = keys[storeKey(hosts[i].MAC, hosts[i].IP)]
	}
}

func (a *App) restoreActiveProfileSession() {
	settings := a.engine.GetSettings()
	pid := settings.ActiveProfileID
	a.tracker.ClearAll()
	a.mu.Lock()
	a.verifiedLinks = nil
	a.snmpCache = nil
	det := a.activeFP
	a.mu.Unlock()
	prof, _ := a.engine.Store.GetProfile(pid)
	applyFP := det.ID != "" && det.Known && a.activeProfileMatches(det)
	// Restore the authoritative BASELINE automatically on startup/switch (unless overwritten by user).
	// Falls back to last saved snapshot only when no explicit baseline exists yet.
	if settings.PersistResults || prof.LoadLastOnStartup {
		snap, ok := a.engine.Store.LoadBaseline(pid)
		if !ok {
			snap, ok = a.engine.Store.LoadSnapshot(pid)
		}
		if ok {
			// Apply latest profile annotations (Store first, then matching NetFP) & re-classify types.
			for i := range snap.Hosts {
				h := &snap.Hosts[i]
				a.engine.Store.ApplyAnnotation(h)
				if applyFP {
					a.engine.NetFP.ApplyAnnotations(det.ID, h)
				}
				dt, conf, reason := fingerprint.ClassifyHost(h)
				h.DeviceType = dt
				h.TypeConfidence = conf
				h.TypeReason = reason
			}
			a.applyBaselineFlags(pid, snap.Hosts)
			evs := a.engine.Store.LoadEvents(pid)
			a.tracker.Restore(snap.Hosts, evs)
			a.mu.Lock()
			a.lastScan = snap
			a.mu.Unlock()
			return
		}
	}
	a.mu.Lock()
	a.lastScan = models.ScanSummary{}
	a.mu.Unlock()
}

// GetInitialSession returns any restored scan summary (empty if PersistResults is off).
func (a *App) GetInitialSession() models.ScanSummary {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lastScan
}

// GetDataPath returns the active state.json location (for Options -> Persistence).
func (a *App) GetDataPath() string {
	return a.engine.Store.Path()
}

// OpenDataFolder opens the folder holding state.json / oui.tsv in Windows Explorer.
func (a *App) OpenDataFolder() error {
	dir := a.engine.Store.Dir()
	_ = os.MkdirAll(dir, 0o755)
	return exec.Command("explorer", dir).Start()
}

// ListProfiles returns all configured Network Profiles.
func (a *App) ListProfiles() []models.NetworkProfile {
	return a.engine.Store.ListProfiles()
}

// SaveProfile creates or updates a Network Profile.
func (a *App) SaveProfile(p models.NetworkProfile) (models.NetworkProfile, error) {
	saved, err := a.engine.Store.SaveProfile(p)
	if err != nil {
		return saved, err
	}
	// If user just enabled LoadLastOnStartup on the active profile and we already have scan results
	// loaded in memory, persist them immediately so the next launch shows them right away.
	if saved.LoadLastOnStartup && saved.ID == a.engine.GetSettings().ActiveProfileID {
		a.mu.Lock()
		hasHosts := len(a.lastScan.Hosts) > 0
		snap := a.lastScan
		a.mu.Unlock()
		if hasHosts {
			_ = a.engine.Store.SaveSnapshot(saved.ID, snap)
		}
	}
	return saved, nil
}

// ConvertCurrentToNewProfile creates a new named site profile from the current workspace
// (optionally copying device annotations/IP history and locking current hosts as Baseline),
// then switches to it immediately.
func (a *App) ConvertCurrentToNewProfile(p models.NetworkProfile, copyAnnotations bool, setBaseline bool) (models.NetworkProfile, error) {
	srcPID := a.engine.GetSettings().ActiveProfileID
	if srcPID == "" {
		srcPID = "default"
	}
	p.ID = "" // force brand-new unique site ID
	saved, err := a.engine.Store.SaveProfile(p)
	if err != nil {
		return saved, err
	}
	if copyAnnotations {
		_ = a.engine.Store.CloneProfileData(srcPID, saved.ID)
	}
	a.mu.Lock()
	cur := a.lastScan
	cur.Hosts = append([]models.Host(nil), a.lastScan.Hosts...)
	a.mu.Unlock()
	if len(cur.Hosts) > 0 {
		if setBaseline {
			var online []models.Host
			for _, h := range cur.Hosts {
				if !h.Parked && !h.Hopping && h.MonitorState != "offline" {
					h.MonitorState = "baseline"
					h.InBaseline = true
					h.MissedCount = 0
					h.LastChange = ""
					online = append(online, h)
				}
			}
			if len(online) > 0 {
				base := cur
				base.Hosts = online
				base.FoundHosts = len(online)
				base.FinishedAt = time.Now()
				_ = a.engine.Store.SaveBaseline(saved.ID, base)
			}
		}
		if saved.LoadLastOnStartup || a.engine.GetSettings().PersistResults {
			_ = a.engine.Store.SaveSnapshot(saved.ID, cur)
		}
	}
	if err := a.engine.Store.SetActiveProfile(saved.ID); err != nil {
		return saved, err
	}
	a.tracker.SetConfig(saved.Monitor)
	a.restoreActiveProfileSession()
	a.emitMonitorStatus()
	return saved, nil
}

// DeleteProfile removes a custom Network Profile and its isolated data.
func (a *App) DeleteProfile(id string) error {
	if err := a.engine.Store.DeleteProfile(id); err != nil {
		return err
	}
	a.restoreActiveProfileSession()
	a.emitMonitorStatus()
	return nil
}

// SwitchProfile switches the active Network Profile cleanly (stops watch, loads isolated state/annotations).
func (a *App) SwitchProfile(id string) (models.NetworkProfile, error) {
	a.StopMonitor()
	if err := a.engine.Store.SetActiveProfile(id); err != nil {
		return models.NetworkProfile{}, err
	}
	p, _ := a.engine.Store.GetProfile(id)
	a.tracker.SetConfig(p.Monitor)
	a.restoreActiveProfileSession()
	a.emitMonitorStatus()
	return p, nil
}

// ClearSavedResults wipes saved scan snapshots & events (keeps profiles, aliases & colors).
func (a *App) ClearSavedResults() error {
	a.tracker.ClearAll()
	a.mu.Lock()
	a.lastScan = models.ScanSummary{}
	a.mu.Unlock()
	a.emitMonitorStatus()
	return a.engine.Store.ClearSavedResults()
}

// ResetAllSettings restores factory default settings & profiles (clears saved snapshots).
func (a *App) ResetAllSettings() error {
	a.StopMonitor()
	a.tracker.ClearAll()
	a.mu.Lock()
	a.lastScan = models.ScanSummary{}
	a.mu.Unlock()
	if err := a.engine.Store.ResetAllSettings(); err != nil {
		return err
	}
	a.emitMonitorStatus()
	return nil
}

// ExportBackup prompts the user and saves a full JSON backup (settings, profiles, annotations, colors).
func (a *App) ExportBackup() (string, error) {
	path, err := wailsRuntime.SaveFileDialog(a.ctx, wailsRuntime.SaveDialogOptions{
		Title:           "Export ProbeWire Backup",
		DefaultFilename: fmt.Sprintf("probewire-backup-%s.json", time.Now().Format("20060102-150405")),
		Filters:         []wailsRuntime.FileFilter{{DisplayName: "JSON Files (*.json)", Pattern: "*.json"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	data, err := a.engine.Store.ExportBackupJSON()
	if err != nil {
		return "", err
	}
	if err := export.WriteFile(path, data); err != nil {
		return "", err
	}
	return path, nil
}

// ImportBackup prompts the user for a backup JSON and restores settings, profiles, and annotations.
func (a *App) ImportBackup() (bool, error) {
	path, err := wailsRuntime.OpenFileDialog(a.ctx, wailsRuntime.OpenDialogOptions{
		Title:   "Import ProbeWire Backup",
		Filters: []wailsRuntime.FileFilter{{DisplayName: "JSON Files (*.json)", Pattern: "*.json"}},
	})
	if err != nil || path == "" {
		return false, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	if err := a.engine.Store.ImportBackupJSON(data); err != nil {
		return false, err
	}
	a.restoreActiveProfileSession()
	a.emitMonitorStatus()
	return true, nil
}

// ShowAndFocus restores the main window (from tray, minimized, or background) and brings it to front.
func (a *App) ShowAndFocus() {
	a.showMainWindow()
}

func (a *App) showMainWindow() {
	if a.ctx == nil {
		return
	}
	wailsRuntime.WindowUnminimise(a.ctx)
	wailsRuntime.WindowShow(a.ctx)
	wailsRuntime.Show(a.ctx)
	winbounds.FocusProcessWindow("ProbeWire")
}

func (a *App) emitUI(name string, payload interface{}) {
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, name, payload)
	}
}

func (a *App) beforeClose(ctx context.Context) bool {
	a.saveMainWindowBounds(ctx)
	a.mu.Lock()
	quit := a.quitting
	a.mu.Unlock()
	if quit {
		return false
	}
	s := a.engine.GetSettings()
	action := strings.ToLower(strings.TrimSpace(s.CloseAction))
	if action == "" && s.MinimizeToTray {
		action = "tray"
	}
	switch action {
	case "tray":
		wailsRuntime.WindowHide(ctx)
		return true
	case "exit":
		if a.trayIcon != nil {
			a.trayIcon.Stop()
		}
		return false
	default: // ask user via themed in-app modal
		a.emitUI("ui:confirm-close", nil)
		return true
	}
}

// HideToTray hides the main window to the Windows System Tray while Watch & actions keep running.
func (a *App) HideToTray() {
	if a.ctx != nil {
		a.saveMainWindowBounds(a.ctx)
		wailsRuntime.WindowHide(a.ctx)
	}
}

// QuitApp exits ProbeWire cleanly even when MinimizeToTray is enabled.
func (a *App) QuitApp() {
	a.mu.Lock()
	a.quitting = true
	a.mu.Unlock()
	if a.trayIcon != nil {
		a.trayIcon.Stop()
	}
	if a.ctx != nil {
		wailsRuntime.Quit(a.ctx)
	}
}

func (a *App) traySnapshot() tray.Snapshot {
	a.mu.Lock()
	watching := a.monitoring
	sweeping := a.scanning
	next := a.nextSweepSec
	a.mu.Unlock()
	st := a.tracker.Status(watching, sweeping, next)
	s := a.engine.GetSettings()
	ac := s.Monitor.Actions
	rem := a.dispatcher.SnoozeRemaining()
	snoozed := rem > 0
	remMin := int((rem + time.Minute - 1) / time.Minute)
	status := fmt.Sprintf("ProbeWire • Idle (%d online)", st.OnlineCount)
	if watching {
		status = fmt.Sprintf("ProbeWire • Watching (%d online)", st.OnlineCount)
	} else if sweeping {
		status = "ProbeWire • Scanning…"
	}
	if snoozed {
		status += " [Snoozed]"
	} else if ac.ActionsMuted {
		status += " [Muted]"
	}
	tip := status
	if watching {
		tip = fmt.Sprintf("ProbeWire — Watch: %d online, %d new, %d offline", st.OnlineCount, st.NewCount, st.OfflineCount)
	}
	badge := ""
	guardOn := a.guard != nil && a.guard.Running()
	switch {
	case snoozed || ac.ActionsMuted:
		badge = "muted"
	case st.UnreadEvents > 0:
		badge = "alert"
	case watching || guardOn:
		badge = "active"
	}
	return tray.Snapshot{
		StatusLine:         status,
		Tooltip:            tip,
		Badge:              badge,
		Watching:           watching,
		ActionsEnabled:     !ac.ActionsMuted,
		PopupEnabled:       ac.PopupEnabled,
		SoundEnabled:       ac.SoundEnabled || s.Monitor.NotifySound,
		Snoozed:            snoozed,
		SnoozeRemainingMin: remMin,
		UnreadEvents:       st.UnreadEvents,
		AutoStart:          autostart.IsEnabled(),
	}
}

// GetAutoStart reports whether ProbeWire starts silently in the tray on Windows sign-in.
func (a *App) GetAutoStart() bool {
	return autostart.IsEnabled()
}

// SetAutoStart enables or disables per-user Windows sign-in autostart (no admin required).
func (a *App) SetAutoStart(enabled bool) error {
	if err := autostart.Set(enabled); err != nil {
		return err
	}
	a.emitUI("autostart:updated", enabled)
	a.emitMonitorStatus()
	return nil
}

func (a *App) trayToggleAutoStart() {
	_ = a.SetAutoStart(!autostart.IsEnabled())
}

func (a *App) trayToggleActions() {
	s := a.engine.GetSettings()
	s.Monitor.Actions.ActionsMuted = !s.Monitor.Actions.ActionsMuted
	_ = a.SaveSettings(s)
	a.emitUI("settings:updated", s)
	a.emitMonitorStatus()
}

func (a *App) trayTogglePopup() {
	s := a.engine.GetSettings()
	s.Monitor.Actions.PopupEnabled = !s.Monitor.Actions.PopupEnabled
	_ = a.SaveSettings(s)
	a.emitUI("settings:updated", s)
}

func (a *App) trayToggleSound() {
	s := a.engine.GetSettings()
	next := !(s.Monitor.Actions.SoundEnabled || s.Monitor.NotifySound)
	s.Monitor.Actions.SoundEnabled = next
	s.Monitor.NotifySound = next
	_ = a.SaveSettings(s)
	a.emitUI("settings:updated", s)
}

func (a *App) trayToggleSnooze() {
	if a.dispatcher.SnoozeRemaining() > 0 {
		a.dispatcher.SetSnooze(0)
	} else {
		a.dispatcher.SetSnooze(1 * time.Hour)
	}
	a.emitMonitorStatus()
}

func (a *App) handleGuardEvent(ev models.ChangeEvent) {
	if a.ctx == nil {
		return
	}
	ev = a.tracker.RecordExternalEvent(ev)
	wailsRuntime.EventsEmit(a.ctx, "monitor:event", ev)
	a.emitMonitorStatus()
	actCfg := a.engine.GetSettings().Monitor.Actions
	if a.engine.GetSettings().Monitor.NotifySound {
		actCfg.SoundEnabled = true
	}
	a.dispatcher.Dispatch(actCfg, ev)
	if a.trayIcon != nil {
		a.trayIcon.UpdateTooltip(a.traySnapshot().Tooltip)
	}
}

func (a *App) heartbeatTargets() []bgwatch.Target {
	a.mu.Lock()
	hosts := append([]models.Host(nil), a.lastScan.Hosts...)
	a.mu.Unlock()
	if len(hosts) == 0 {
		return nil
	}
	rules := a.engine.GetSettings().Monitor.Actions.HostRules
	ruleByKey := make(map[string]models.HostActionRule, len(rules))
	for _, r := range rules {
		ruleByKey[strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(r.Key), "-", ":"))] = r
	}
	// Prioritize important/known hosts (custom rule, alias, color tag, gateway, server/router/camera/nas).
	var out []bgwatch.Target
	for _, h := range hosts {
		mac := strings.ToUpper(strings.TrimSpace(h.MAC))
		if r, ok := ruleByKey[mac]; ok && r.Mode == "mute" {
			continue
		}
		if r, ok := ruleByKey[h.IP]; ok && r.Mode == "mute" {
			continue
		}
		important := h.IsGateway || h.Alias != "" || h.Color != "" || h.DeviceType == "router" || h.DeviceType == "server" || h.DeviceType == "camera" || h.DeviceType == "nas"
		if _, hasRule := ruleByKey[mac]; hasRule {
			important = true
		}
		if _, hasRule := ruleByKey[h.IP]; hasRule {
			important = true
		}
		if !important {
			continue
		}
		name := h.Alias
		if name == "" {
			name = h.Hostname
		}
		if name == "" {
			name = h.HTTPTitle
		}
		out = append(out, bgwatch.Target{
			IP: h.IP, MAC: h.MAC, Name: name, Vendor: h.Vendor, DeviceType: h.DeviceType, Group: h.Group,
		})
	}
	return out
}

func (a *App) isHostKnownOnline(ip string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, h := range a.lastScan.Hosts {
		if h.IP == ip && h.Online {
			return true
		}
	}
	return false
}

func (a *App) currentNetSig() string {
	det, err := a.engine.NetFP.Detect("")
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%s (%s, gw %s)", det.Adapter, det.CIDR, det.GatewayIP)
}

func (a *App) shutdown(ctx context.Context) {
	a.saveMainWindowBounds(ctx)
	if a.guard != nil {
		a.guard.Stop()
	}
	a.StopDiag()
	a.StopMonitor()
	a.StopScan()
	if a.trayIcon != nil {
		a.trayIcon.Stop()
	}
}

// GetVersion returns the app semantic version.
func (a *App) GetVersion() string {
	return a.engine.Version()
}

// GetAppInfo returns branding, version, build, and license metadata for the About screen.
func (a *App) GetAppInfo() map[string]interface{} {
	return map[string]interface{}{
		"name":      "ProbeWire",
		"version":   version.Version,
		"commit":    version.Commit,
		"buildDate": version.BuildDate,
		"creator":   "Nikos Georgousis",
		"studio":    "Hand Water Pump",
		"githubUrl": "https://github.com/limbo666/ProbeWire",
		"license":   "Apache License 2.0",
		"ouiCount":  a.engine.OUICount(),
	}
}

// GetOUICount returns loaded IEEE OUI vendor prefix count.
func (a *App) GetOUICount() int {
	return a.engine.OUICount()
}

// ListAdapters returns active IPv4 network adapters on this machine.
func (a *App) ListAdapters() ([]models.AdapterInfo, error) {
	return a.engine.ListAdapters()
}

// DefaultConfig returns default LAN scan settings.
func (a *App) DefaultConfig() models.ScanConfig {
	return a.engine.DefaultConfig()
}

// GetProfileConfig returns a tuned profile ("quick", "standard", "deep").
func (a *App) GetProfileConfig(profile string) models.ScanConfig {
	return a.engine.ProfileConfig(profile)
}

// GetPortPresets returns named TCP port preset maps.
func (a *App) GetPortPresets() map[string][]int {
	return models.PortPresets
}

// GetSettings returns persisted UI/default settings.
func (a *App) GetSettings() models.AppSettings {
	return a.engine.GetSettings()
}

// SaveSettings persists UI/default settings.
func (a *App) SaveSettings(settings models.AppSettings) error {
	if settings.Monitor.IntervalSec <= 0 {
		settings.Monitor = models.DefaultMonitorConfig()
	}
	if settings.CloseAction == "tray" {
		settings.MinimizeToTray = true
	} else if settings.CloseAction == "exit" || settings.CloseAction == "" {
		settings.MinimizeToTray = false
	}
	a.dispatcher.SetTheme(settings.Theme)
	a.tracker.SetConfig(settings.Monitor)
	if a.guard != nil {
		a.guard.Apply(settings.Monitor.Actions.Background)
	}
	return a.engine.SaveSettings(settings)
}

func (a *App) emitMonitorStatus() {
	a.mu.Lock()
	active := a.monitoring
	sweeping := a.scanning
	next := a.nextSweepSec
	a.mu.Unlock()
	st := a.tracker.Status(active, sweeping, next)
	if a.trayIcon != nil {
		a.trayIcon.UpdateTooltip(a.traySnapshot().Tooltip)
	}
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "monitor:status", st)
	}
}

func (a *App) runSingleSweep(ctx context.Context, cfg models.ScanConfig, streamPreliminary bool) (models.ScanSummary, []models.Host, []models.ChangeEvent, error) {
	a.mu.Lock()
	a.scanning = true
	scanCtx, cancel := context.WithCancel(ctx)
	a.cancelScan = cancel
	a.mu.Unlock()
	a.emitMonitorStatus()

	defer func() {
		cancel()
		a.mu.Lock()
		a.scanning = false
		a.cancelScan = nil
		a.mu.Unlock()
		a.emitMonitorStatus()
	}()

	// Detect live network fingerprint and isolate from any previously loaded different network
	// BEFORE scanning or enriching annotations (prevents poisoning saved Starlink/Home/Office data).
	if det, err := a.engine.NetFP.Detect(cfg.AdapterName); err == nil {
		a.reconcileActiveNetwork(det, "scan")
		if det.Known {
			a.engine.NetFP.TouchScan(det.ID)
		}
	}

	summary, err := a.engine.Scan(scanCtx, cfg, lan.Callbacks{
		OnProgress: func(p models.ScanProgress) {
			wailsRuntime.EventsEmit(a.ctx, "scan:progress", p)
		},
		OnHost: func(h models.Host) {
			if streamPreliminary {
				wailsRuntime.EventsEmit(a.ctx, "scan:host", h)
			}
		},
		EnrichMeta: func(h *models.Host) {
			a.mu.Lock()
			det := a.activeFP
			a.mu.Unlock()
			if det.ID != "" && det.Known {
				// Apply Store first (base annotations, ObservedName, Uplinks), then NetFP second
				// so a Store ObservedName/Uplink stub never wipes user Alias/Color/Type from NetFP.
				if a.activeProfileMatches(det) {
					a.engine.Store.ApplyAnnotation(h)
				}
				a.engine.NetFP.ApplyAnnotations(det.ID, h)
				return
			}
			// Unknown/new network: only apply store annotations if active profile is safe ("default" or matches CIDR).
			if det.ID == "" || a.activeProfileMatches(det) {
				a.engine.Store.ApplyAnnotation(h)
			}
		},
	})
	if err != nil {
		return summary, nil, nil, err
	}

	// Never commit a cancelled / partial scan into Monitor state, baseline, reliability, or saved snapshots.
	if summary.Cancelled || scanCtx.Err() != nil {
		summary.Cancelled = true
		return summary, nil, nil, nil
	}

	merged, events := a.tracker.Apply(summary)
	// Clear persisted Parked flag when a temporarily removed device returns online.
	for _, ev := range events {
		if ev.Type == "HOST_RETURNED" {
			_ = a.engine.Store.SetHostParked(ev.MAC, ev.IP, false, "", false)
		}
	}
	monCfg := a.engine.GetSettings().Monitor
	if monCfg.TrackIPHistory {
		a.engine.Store.RecordIPDevices(merged, monCfg.IPHistoryMax)
	}
	for i := range merged {
		if rec, ok := a.engine.Store.GetIPRecord(merged[i].IP); ok {
			merged[i].SharedIP = rec.Shared
			merged[i].IPHistoryCount = len(rec.History)
		}
	}
	a.applyBaselineFlags(a.engine.GetSettings().ActiveProfileID, merged)
	summary.Hosts = merged
	summary.FoundHosts = len(merged)

	a.mu.Lock()
	a.lastScan = summary
	a.mu.Unlock()
	a.engine.Store.RememberObservedNames(summary.Hosts)
	_ = a.engine.Store.SaveSnapshot(a.engine.GetSettings().ActiveProfileID, summary)
	return summary, merged, events, nil
}

// StartScan launches a single LAN scan (and feeds results into the change tracker).
func (a *App) StartScan(cfg models.ScanConfig) error {
	a.mu.Lock()
	if a.scanning {
		a.mu.Unlock()
		return fmt.Errorf("a scan is already running")
	}
	if a.monitoring {
		a.mu.Unlock()
		return fmt.Errorf("continuous monitor is active — stop Watch first")
	}
	a.mu.Unlock()

	settings := a.engine.GetSettings()
	if strings.TrimSpace(cfg.Targets) != "" {
		settings.LastTargets = cfg.Targets
	} else if strings.TrimSpace(cfg.CIDR) != "" {
		settings.LastTargets = cfg.CIDR
	}
	settings.LastExclude = cfg.Exclude
	_ = a.engine.SaveSettings(settings)

	go func() {
		defer func() {
			if r := recover(); r != nil {
				diag.LogPanic(a.engine.Store.Dir(), "StartScan", r)
				if a.ctx != nil {
					wailsRuntime.EventsEmit(a.ctx, "scan:error", fmt.Sprintf("Internal error: %v (logged to probewire-crash.log)", r))
				}
			}
		}()
		// Always stream hosts gradually in Phase 1 & Phase 2; frontend merges live fields
		// over existing rows without wiping annotations or monitor states until scan:done.
		summary, _, _, err := a.runSingleSweep(a.ctx, cfg, true)
		if err != nil {
			wailsRuntime.EventsEmit(a.ctx, "scan:error", err.Error())
			return
		}
		if summary.Cancelled {
			wailsRuntime.EventsEmit(a.ctx, "scan:cancelled", summary)
			a.emitMonitorStatus()
			return
		}
		wailsRuntime.EventsEmit(a.ctx, "scan:done", summary)
		a.emitMonitorStatus()
	}()

	return nil
}

// StartMonitor starts continuous non-overlapping timed sweeps with change detection.
func (a *App) StartMonitor(cfg models.ScanConfig, monCfg models.MonitorConfig) error {
	a.mu.Lock()
	if a.monitoring {
		a.mu.Unlock()
		return fmt.Errorf("monitor is already running")
	}
	if a.scanning {
		a.mu.Unlock()
		return fmt.Errorf("wait for the active scan to finish")
	}
	if monCfg.IntervalSec < 5 {
		monCfg.IntervalSec = 30
	}
	if monCfg.GraceCycles < 1 {
		monCfg.GraceCycles = 2
	}
	a.tracker.SetConfig(monCfg)

	settings := a.engine.GetSettings()
	settings.Monitor = monCfg
	if strings.TrimSpace(cfg.Targets) != "" {
		settings.LastTargets = cfg.Targets
	}
	settings.LastExclude = cfg.Exclude
	_ = a.engine.SaveSettings(settings)

	monCtx, cancel := context.WithCancel(a.ctx)
	a.monitoring = true
	a.cancelMonitor = cancel
	a.nextSweepSec = 0
	a.mu.Unlock()

	a.emitMonitorStatus()

	go func() {
		defer func() {
			if r := recover(); r != nil {
				diag.LogPanic(a.engine.Store.Dir(), "StartMonitor", r)
				if a.ctx != nil {
					wailsRuntime.EventsEmit(a.ctx, "scan:error", fmt.Sprintf("Watch internal error: %v (logged to probewire-crash.log)", r))
				}
			}
			a.mu.Lock()
			a.monitoring = false
			a.cancelMonitor = nil
			a.nextSweepSec = 0
			a.mu.Unlock()
			a.emitMonitorStatus()
		}()

		for {
			if monCtx.Err() != nil {
				return
			}
			summary, _, events, err := a.runSingleSweep(monCtx, cfg, true)
			if err != nil {
				if monCtx.Err() != nil {
					return
				}
				wailsRuntime.EventsEmit(a.ctx, "scan:error", err.Error())
			} else if summary.Cancelled || monCtx.Err() != nil {
				wailsRuntime.EventsEmit(a.ctx, "scan:cancelled", summary)
				return
			} else {
				wailsRuntime.EventsEmit(a.ctx, "scan:done", summary)
				wailsRuntime.EventsEmit(a.ctx, "monitor:update", map[string]interface{}{
					"summary": summary,
					"events":  events,
				})
			}

			// Non-overlapping countdown timer before next cycle.
			interval := monCfg.IntervalSec
			if interval < 5 {
				interval = 5
			}
			for rem := interval; rem > 0; rem-- {
				a.mu.Lock()
				a.nextSweepSec = rem
				a.mu.Unlock()
				a.emitMonitorStatus()
				select {
				case <-monCtx.Done():
					return
				case <-time.After(1 * time.Second):
				}
			}
			a.mu.Lock()
			a.nextSweepSec = 0
			a.mu.Unlock()
		}
	}()

	return nil
}

// StopMonitor stops continuous monitoring and cancels any in-flight sweep.
func (a *App) StopMonitor() {
	a.mu.Lock()
	cancelMon := a.cancelMonitor
	cancelScan := a.cancelScan
	a.mu.Unlock()
	if cancelMon != nil {
		cancelMon()
	}
	if cancelScan != nil {
		cancelScan()
	}
}

// ResetBaseline locks the currently online hosts as the clean reference baseline
// and persists it as the active profile's authoritative Baseline for future runs.
func (a *App) ResetBaseline() {
	a.tracker.ResetBaseline()
	pid := a.engine.GetSettings().ActiveProfileID
	a.mu.Lock()
	base := a.lastScan
	var online []models.Host
	for i := range a.lastScan.Hosts {
		h := &a.lastScan.Hosts[i]
		if !h.Parked && !h.Hopping && h.MonitorState != "offline" {
			h.MonitorState = "baseline"
			h.InBaseline = true
			h.MissedCount = 0
			h.LastChange = ""
			online = append(online, *h)
		} else {
			h.InBaseline = false
			if h.Parked {
				h.MonitorState = "parked"
			} else if h.Hopping {
				h.MonitorState = "hopping"
			}
		}
	}
	base.Hosts = online
	base.FoundHosts = len(online)
	base.FinishedAt = time.Now()
	a.mu.Unlock()
	if len(online) > 0 {
		_ = a.engine.Store.SaveBaseline(pid, base)
	}
	a.emitMonitorStatus()
}

// SetHostHopping marks or unmarks a device as hopping/transient (HOP) in the active profile.
// Marking a host HOP clears its Baseline membership so transient devices never pollute the Baseline.
func (a *App) SetHostHopping(mac, ip string, hopping bool) error {
	if err := a.engine.Store.SetHostHopping(mac, ip, hopping); err != nil {
		return err
	}
	pid := a.engine.GetSettings().ActiveProfileID
	if hopping {
		_ = a.engine.Store.RemoveHostFromBaseline(pid, mac, ip)
	}
	a.tracker.SetHostHopping(mac, ip, hopping)
	var updated *models.Host
	a.mu.Lock()
	for i := range a.lastScan.Hosts {
		h := &a.lastScan.Hosts[i]
		if h.IP == ip && (mac == "" || strings.EqualFold(h.MAC, mac)) {
			h.Hopping = hopping
			if hopping {
				h.InBaseline = false
				h.MonitorState = "hopping"
				if h.Online {
					h.LastChange = "Hopping (online)"
				} else {
					h.LastChange = "Hopping (away)"
				}
			} else if h.MonitorState == "hopping" {
				if h.Online {
					h.MonitorState = "online"
				} else {
					h.MonitorState = "offline"
				}
				h.LastChange = ""
			}
			cp := *h
			updated = &cp
			break
		}
	}
	a.mu.Unlock()
	if a.engine.GetSettings().PersistResults && len(a.lastScan.Hosts) > 0 {
		_ = a.engine.Store.SaveSnapshot(pid, a.lastScan)
	}
	if updated != nil && a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "host:updated", *updated)
	}
	a.emitMonitorStatus()
	return nil
}

// CheckMACVendorOnline cross-references a single host's MAC address against online registries.
// Only invoked on explicit user right-click command (never automatically during scans).
func (a *App) CheckMACVendorOnline(mac, localVendor string) fingerprint.VendorCrossCheck {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return fingerprint.CheckVendorOnline(ctx, mac, localVendor)
}

// SetHostVendorOverride saves a user-confirmed hardware vendor name for one device
// (or passes empty string to revert to embedded IEEE OUI lookup) and re-classifies its device type.
func (a *App) SetHostVendorOverride(mac, ip, vendor string) (models.Host, error) {
	vendor = strings.TrimSpace(vendor)
	if err := a.engine.Store.SetHostVendorOverride(mac, ip, vendor); err != nil {
		return models.Host{}, err
	}
	targetKey := storeKey(mac, ip)
	pid := a.engine.GetSettings().ActiveProfileID
	var updated models.Host
	found := false

	a.mu.Lock()
	for i := range a.lastScan.Hosts {
		h := &a.lastScan.Hosts[i]
		if storeKey(h.MAC, h.IP) == targetKey || (ip != "" && h.IP == ip) {
			h.VendorOverride = vendor
			if vendor == "" {
				v, r := fingerprint.LookupVendor(h.MAC)
				h.Vendor = v
				h.RandomizedMAC = r
			} else {
				h.Vendor = vendor
			}
			dt, conf, reason := fingerprint.ClassifyHost(h)
			h.DeviceType = dt
			h.TypeConfidence = conf
			h.TypeReason = reason
			updated = *h
			found = true
			break
		}
	}
	a.mu.Unlock()

	if !found {
		updated = models.Host{IP: ip, MAC: mac, VendorOverride: vendor}
		if vendor == "" {
			updated.Vendor, updated.RandomizedMAC = fingerprint.LookupVendor(mac)
		} else {
			updated.Vendor = vendor
		}
	}
	a.tracker.UpsertHost(updated)
	if a.engine.GetSettings().PersistResults && len(a.lastScan.Hosts) > 0 {
		_ = a.engine.Store.SaveSnapshot(pid, a.lastScan)
	}
	if a.ctx != nil && found {
		wailsRuntime.EventsEmit(a.ctx, "host:updated", updated)
	}
	return updated, nil
}

// ResetHostReliability clears Watch reliability stats for a single device so it starts collecting fresh.
func (a *App) ResetHostReliability(mac, ip string) error {
	a.tracker.ResetHostReliability(mac, ip)
	var updated *models.Host
	pid := a.engine.GetSettings().ActiveProfileID
	a.mu.Lock()
	for i := range a.lastScan.Hosts {
		h := &a.lastScan.Hosts[i]
		if h.IP == ip && (mac == "" || strings.EqualFold(h.MAC, mac)) {
			h.WatchSeen = 0
			h.WatchTotal = 0
			h.ReliabilityPct = 0
			h.ReliabilityLabel = ""
			cp := *h
			updated = &cp
			break
		}
	}
	a.mu.Unlock()
	if a.engine.GetSettings().PersistResults && len(a.lastScan.Hosts) > 0 {
		_ = a.engine.Store.SaveSnapshot(pid, a.lastScan)
	}
	if updated != nil && a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "host:updated", *updated)
	}
	return nil
}

// SetHostIgnoreReliability disables or re-enables Watch reliability tracking & indicator for one device.
func (a *App) SetHostIgnoreReliability(mac, ip string, ignore bool) error {
	if err := a.engine.Store.SetHostIgnoreReliability(mac, ip, ignore); err != nil {
		return err
	}
	a.tracker.SetHostIgnoreReliability(mac, ip, ignore)
	var updated *models.Host
	pid := a.engine.GetSettings().ActiveProfileID
	a.mu.Lock()
	for i := range a.lastScan.Hosts {
		h := &a.lastScan.Hosts[i]
		if h.IP == ip && (mac == "" || strings.EqualFold(h.MAC, mac)) {
			h.IgnoreReliability = ignore
			if ignore {
				h.WatchSeen = 0
				h.WatchTotal = 0
				h.ReliabilityPct = 0
				h.ReliabilityLabel = ""
			}
			cp := *h
			updated = &cp
			break
		}
	}
	a.mu.Unlock()
	if a.engine.GetSettings().PersistResults && len(a.lastScan.Hosts) > 0 {
		_ = a.engine.Store.SaveSnapshot(pid, a.lastScan)
	}
	if updated != nil && a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "host:updated", *updated)
	}
	return nil
}

// SetHostInBaseline incrementally adds or removes a single host in the active profile's Baseline
// without replacing other baseline devices.
func (a *App) SetHostInBaseline(mac, ip string, inBase bool) error {
	pid := a.engine.GetSettings().ActiveProfileID
	targetKey := storeKey(mac, ip)
	var target models.Host
	var updated *models.Host
	found := false

	a.mu.Lock()
	for i := range a.lastScan.Hosts {
		h := &a.lastScan.Hosts[i]
		if storeKey(h.MAC, h.IP) == targetKey || (ip != "" && h.IP == ip) {
			target = *h
			found = true
			break
		}
	}
	a.mu.Unlock()

	if inBase {
		if !found {
			target = models.Host{IP: ip, MAC: mac, Online: true}
		}
		if err := a.engine.Store.AddHostToBaseline(pid, target); err != nil {
			return err
		}
		if target.Hopping {
			_ = a.engine.Store.SetHostHopping(mac, ip, false)
		}
	} else {
		if err := a.engine.Store.RemoveHostFromBaseline(pid, mac, ip); err != nil {
			return err
		}
	}
	a.tracker.SetHostInBaseline(mac, ip, inBase)

	a.mu.Lock()
	for i := range a.lastScan.Hosts {
		h := &a.lastScan.Hosts[i]
		if storeKey(h.MAC, h.IP) == targetKey || (ip != "" && h.IP == ip) {
			h.InBaseline = inBase
			if inBase {
				h.Hopping = false
				h.MonitorState = "baseline"
				h.MissedCount = 0
				h.LastChange = ""
			} else if h.MonitorState == "baseline" {
				if h.Online {
					h.MonitorState = "online"
				} else {
					h.MonitorState = "offline"
				}
			}
			cp := *h
			updated = &cp
			break
		}
	}
	a.mu.Unlock()
	if a.engine.GetSettings().PersistResults && len(a.lastScan.Hosts) > 0 {
		_ = a.engine.Store.SaveSnapshot(pid, a.lastScan)
	}
	if updated != nil && a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "host:updated", *updated)
	}
	a.emitMonitorStatus()
	return nil
}

// GetBaselineMeta returns lightweight metadata for the active profile's saved Baseline.
func (a *App) GetBaselineMeta() map[string]interface{} {
	pid := a.engine.GetSettings().ActiveProfileID
	b, ok := a.engine.Store.LoadBaseline(pid)
	if !ok {
		return map[string]interface{}{"exists": false, "hostCount": 0}
	}
	cidr := b.CIDR
	if cidr == "" {
		cidr = b.Targets
	}
	return map[string]interface{}{
		"exists":     true,
		"hostCount":  len(b.Hosts),
		"cidr":       cidr,
		"finishedAt": b.FinishedAt,
	}
}

// SaveNamedSnapshot saves the current loaded scan hosts as a named snapshot without overwriting Baseline.
func (a *App) SaveNamedSnapshot(name, note string) (models.SavedSnapshot, error) {
	pid := a.engine.GetSettings().ActiveProfileID
	a.mu.Lock()
	cur := a.lastScan
	cur.Hosts = append([]models.Host(nil), a.lastScan.Hosts...)
	a.mu.Unlock()
	if len(cur.Hosts) == 0 {
		return models.SavedSnapshot{}, fmt.Errorf("no hosts loaded — run a Scan first")
	}
	return a.engine.Store.SaveNamedSnapshot(pid, name, note, cur)
}

// ListNamedSnapshots returns saved on-demand snapshots for the active profile (newest first).
func (a *App) ListNamedSnapshots() []models.SavedSnapshot {
	return a.engine.Store.ListNamedSnapshots(a.engine.GetSettings().ActiveProfileID)
}

// RenameNamedSnapshot renames a saved snapshot for the active profile.
func (a *App) RenameNamedSnapshot(id, name, note string) error {
	return a.engine.Store.RenameNamedSnapshot(a.engine.GetSettings().ActiveProfileID, id, name, note)
}

// DeleteNamedSnapshot removes a saved snapshot for the active profile.
func (a *App) DeleteNamedSnapshot(id string) error {
	return a.engine.Store.DeleteNamedSnapshot(a.engine.GetSettings().ActiveProfileID, id)
}

// CompareNamedSnapshotWithBaseline compares a saved snapshot (or "@current") against the active profile's Baseline.
func (a *App) CompareNamedSnapshotWithBaseline(snapID string) (diff.Report, error) {
	pid := a.engine.GetSettings().ActiveProfileID
	base, ok := a.engine.Store.LoadBaseline(pid)
	if !ok {
		return diff.Report{}, fmt.Errorf("no saved Baseline for this profile yet — click Set Baseline first")
	}
	baseLabel := "Baseline"
	if !base.FinishedAt.IsZero() {
		baseLabel = fmt.Sprintf("Baseline (%s · %d hosts)", base.FinishedAt.Format("2006-01-02 15:04"), len(base.Hosts))
	}
	var targetHosts []models.Host
	targetLabel := ""
	if snapID == "@current" || strings.TrimSpace(snapID) == "" {
		a.mu.Lock()
		targetHosts = append([]models.Host(nil), a.lastScan.Hosts...)
		a.mu.Unlock()
		if len(targetHosts) == 0 {
			return diff.Report{}, fmt.Errorf("no current hosts loaded — run a Scan or pick a saved snapshot")
		}
		targetLabel = fmt.Sprintf("Current live scan (%d hosts)", len(targetHosts))
	} else {
		sn, found := a.engine.Store.GetNamedSnapshot(pid, snapID)
		if !found {
			return diff.Report{}, fmt.Errorf("snapshot not found")
		}
		targetHosts = sn.Summary.Hosts
		targetLabel = fmt.Sprintf("%s (%s · %d hosts)", sn.Name, sn.CreatedAt.Format("2006-01-02 15:04"), len(targetHosts))
	}
	return diff.Compare(base.Hosts, targetHosts, baseLabel, targetLabel), nil
}

// PromoteSnapshotToBaseline overwrites the active profile's Baseline with a saved snapshot.
func (a *App) PromoteSnapshotToBaseline(snapID string) error {
	pid := a.engine.GetSettings().ActiveProfileID
	promoted, err := a.engine.Store.PromoteSnapshotToBaseline(pid, snapID)
	if err != nil {
		return err
	}
	for i := range promoted.Hosts {
		a.engine.Store.ApplyAnnotation(&promoted.Hosts[i])
		promoted.Hosts[i].MonitorState = "baseline"
		promoted.Hosts[i].InBaseline = true
		promoted.Hosts[i].MissedCount = 0
		promoted.Hosts[i].LastChange = ""
	}
	a.tracker.Restore(promoted.Hosts, a.tracker.Events())
	a.mu.Lock()
	a.lastScan = promoted
	a.mu.Unlock()
	a.emitMonitorStatus()
	return nil
}

// GetMonitorStatus returns the latest live monitor counters.
func (a *App) GetMonitorStatus() models.MonitorStatus {
	a.mu.Lock()
	active := a.monitoring
	sweeping := a.scanning
	next := a.nextSweepSec
	a.mu.Unlock()
	return a.tracker.Status(active, sweeping, next)
}

// GetEvents returns newest-first change events.
func (a *App) GetEvents() []models.ChangeEvent {
	return a.tracker.Events()
}

// AcknowledgeEvents marks all change events as read.
func (a *App) AcknowledgeEvents() {
	a.tracker.AcknowledgeAll()
	a.emitMonitorStatus()
}

// SetEventAcknowledged marks a single change event as read or unread by ID.
func (a *App) SetEventAcknowledged(id int64, ack bool) bool {
	ok := a.tracker.SetEventAcknowledged(id, ack)
	if ok {
		a.emitMonitorStatus()
	}
	return ok
}

// ClearEvents clears recorded change events.
func (a *App) ClearEvents() {
	a.tracker.ClearEvents()
	a.emitMonitorStatus()
}

// TestAction runs a synthetic test for sound, webhook, or script actions.
func (a *App) TestAction(kind string, cfg models.ActionConfig) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	return a.dispatcher.Test(ctx, kind, cfg)
}

// GetActionLog returns recent automated action execution outcomes (newest first).
func (a *App) GetActionLog() []actions.LogEntry {
	return a.dispatcher.Log()
}

// ClearActionLog clears recorded action delivery logs.
func (a *App) ClearActionLog() {
	a.dispatcher.ClearLog()
}

// ExportEventsCSV prompts for a path and exports change events as CSV.
func (a *App) ExportEventsCSV() (string, error) {
	evs := a.tracker.Events()
	if len(evs) == 0 {
		return "", fmt.Errorf("no events to export")
	}
	path, err := wailsRuntime.SaveFileDialog(a.ctx, wailsRuntime.SaveDialogOptions{
		Title:           "Export Change Events (CSV)",
		DefaultFilename: fmt.Sprintf("probewire-events-%s.csv", time.Now().Format("20060102-150405")),
		Filters:         []wailsRuntime.FileFilter{{DisplayName: "CSV Files (*.csv)", Pattern: "*.csv"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	data, err := export.EventsToCSV(evs)
	if err != nil {
		return "", err
	}
	if err := export.WriteFile(path, data); err != nil {
		return "", err
	}
	return path, nil
}

// ExportEventsJSON prompts for a path and exports change events as JSON.
func (a *App) ExportEventsJSON() (string, error) {
	evs := a.tracker.Events()
	if len(evs) == 0 {
		return "", fmt.Errorf("no events to export")
	}
	path, err := wailsRuntime.SaveFileDialog(a.ctx, wailsRuntime.SaveDialogOptions{
		Title:           "Export Change Events (JSON)",
		DefaultFilename: fmt.Sprintf("probewire-events-%s.json", time.Now().Format("20060102-150405")),
		Filters:         []wailsRuntime.FileFilter{{DisplayName: "JSON Files (*.json)", Pattern: "*.json"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	data, err := export.EventsToJSON(evs)
	if err != nil {
		return "", err
	}
	if err := export.WriteFile(path, data); err != nil {
		return "", err
	}
	return path, nil
}

// StopScan cancels an active scan if running.
func (a *App) StopScan() {
	a.mu.Lock()
	cancel := a.cancelScan
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// SaveAnnotation persists alias, notes, group, color, or type override for a device.
// Returns the updated effective deviceType, confidence, and reason (so clearing an override restores auto-detect immediately).
func (a *App) SaveAnnotation(mac, ip, alias, notes, group, color, typeOverride string) (map[string]interface{}, error) {
	if err := a.engine.SaveAnnotation(mac, ip, alias, notes, group, color, typeOverride); err != nil {
		return nil, err
	}
	// Mirror device remarks/colors/types into the active saved Network Fingerprint only when
	// the active profile actually matches that fingerprint (prevents cross-profile poisoning).
	a.mu.Lock()
	det := a.activeFP
	a.mu.Unlock()
	if det.ID != "" && det.Known && a.activeProfileMatches(det) {
		_ = a.engine.NetFP.SaveDeviceAnnotation(det.ID, models.HostAnnotation{
			Key:          storeKey(mac, ip),
			Alias:        alias,
			Notes:        notes,
			Group:        group,
			Color:        color,
			TypeOverride: typeOverride,
		})
	}
	a.tracker.UpdateAnnotation(mac, ip, alias, notes, group, color, typeOverride)

	res := map[string]interface{}{
		"deviceType":     typeOverride,
		"typeConfidence": 0,
		"typeReason":     "",
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.lastScan.Hosts {
		h := &a.lastScan.Hosts[i]
		if h.IP == ip && (mac == "" || h.MAC == mac) {
			h.Alias = alias
			h.Notes = notes
			h.Group = group
			h.Color = color
			h.TypeOverride = typeOverride
			dt, conf, reason := fingerprint.ClassifyHost(h)
			h.DeviceType = dt
			h.TypeConfidence = conf
			h.TypeReason = reason
			res["deviceType"] = dt
			res["typeConfidence"] = conf
			res["typeReason"] = reason
			break
		}
	}
	if a.engine.GetSettings().PersistResults && len(a.lastScan.Hosts) > 0 {
		_ = a.engine.Store.SaveSnapshot(a.engine.GetSettings().ActiveProfileID, a.lastScan)
	}
	return res, nil
}

// WakeOnLAN sends a magic packet to wake a device.
func (a *App) WakeOnLAN(mac, broadcast string, port int) error {
	return a.engine.WakeOnLAN(mac, broadcast, port)
}

// PingHost runs a quick multi-probe ICMP test against one IP.
func (a *App) PingHost(ip string, count, timeoutMs int) (models.PingResult, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 25*time.Second)
	defer cancel()
	return a.engine.PingHost(ctx, ip, count, timeoutMs)
}

// StartDiag starts a continuous or counted host reliability diagnostic (ICMP + optional ARP/TCP).
// Works for any IPv4 or hostname — including non-existing/offline IPs waiting to connect.
func (a *App) StartDiag(cfg diag.Config) error {
	a.StopDiag()
	dCtx, cancel := context.WithCancel(a.ctx)
	a.mu.Lock()
	a.cancelDiag = cancel
	a.mu.Unlock()

	go func() {
		defer func() {
			cancel()
			a.mu.Lock()
			a.cancelDiag = nil
			a.mu.Unlock()
		}()
		st, err := diag.Run(dCtx, cfg, func(sample diag.Sample, stats diag.Stats) {
			wailsRuntime.EventsEmit(a.ctx, "diag:sample", map[string]interface{}{
				"sample": sample,
				"stats":  stats,
			})
			a.applyDiagStatusToHost(sample, stats)
		})
		if err != nil {
			wailsRuntime.EventsEmit(a.ctx, "diag:error", err.Error())
			return
		}
		wailsRuntime.EventsEmit(a.ctx, "diag:done", st)
	}()
	return nil
}

// StopDiag stops an active host diagnostic session.
func (a *App) StopDiag() {
	a.mu.Lock()
	cancel := a.cancelDiag
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// CheckIPConflict runs a safe multi-sample active SendARP + ICMP TTL conflict probe.
func (a *App) CheckIPConflict(ip string, samples int) (conflict.Report, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	rep, err := conflict.CheckIP(ctx, ip, samples)
	if err == nil {
		a.applyConflictStatusToHost(rep)
	}
	return rep, err
}

// CheckWindowsConflictEvents inspects Windows Event Log for Event ID 4199 (duplicate IPv4).
func (a *App) CheckWindowsConflictEvents() (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 5*time.Second)
	defer cancel()
	return conflict.CheckWindowsEvent4199(ctx)
}

// RenewDHCP requests a clean DHCP lease on the specified adapter (or all adapters if empty).
func (a *App) RenewDHCP(adapterName string) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 25*time.Second)
	defer cancel()
	args := []string{"/renew"}
	if strings.TrimSpace(adapterName) != "" {
		plainName, _ := netinfo.SplitAdapterRef(adapterName)
		if plainName != "" {
			args = append(args, plainName)
		}
	}
	cmd := executil.HideWindow(exec.CommandContext(ctx, "ipconfig", args...))
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		return text, fmt.Errorf("ipconfig /renew failed: %w", err)
	}
	return text, nil
}

// LookupMAC resolves vendor and randomized status for any MAC address.
func (a *App) LookupMAC(mac string) map[string]interface{} {
	vendor, randMAC := a.engine.LookupMAC(mac)
	return map[string]interface{}{
		"mac":        mac,
		"vendor":     vendor,
		"randomized": randMAC,
	}
}

// CalcSubnet computes IPv4 subnet parameters for the Tools view.
func (a *App) CalcSubnet(cidr string) (models.SubnetInfo, error) {
	return a.engine.CalcSubnet(cidr)
}

// UpdateOUIDB refreshes the local Wireshark IEEE OUI database.
func (a *App) UpdateOUIDB() (int, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 35*time.Second)
	defer cancel()
	return a.engine.UpdateOUIDB(ctx)
}

// ExportCSV prompts the user for a destination and writes the latest scan as CSV.
func (a *App) ExportCSV() (string, error) {
	a.mu.Lock()
	hosts := append([]models.Host(nil), a.lastScan.Hosts...)
	a.mu.Unlock()
	if len(hosts) == 0 {
		return "", fmt.Errorf("no scan results to export")
	}

	defaultName := fmt.Sprintf("probewire-scan-%s.csv", time.Now().Format("20060102-150405"))
	path, err := wailsRuntime.SaveFileDialog(a.ctx, wailsRuntime.SaveDialogOptions{
		Title:           "Export Scan Results (CSV)",
		DefaultFilename: defaultName,
		Filters: []wailsRuntime.FileFilter{
			{DisplayName: "CSV Files (*.csv)", Pattern: "*.csv"},
		},
	})
	if err != nil || path == "" {
		return "", err
	}

	data, err := a.engine.ExportCSV(hosts)
	if err != nil {
		return "", err
	}
	if err := export.WriteFile(path, data); err != nil {
		return "", err
	}
	return path, nil
}

// ExportJSON prompts the user for a destination and writes the latest scan as JSON.
func (a *App) ExportJSON() (string, error) {
	a.mu.Lock()
	summary := a.lastScan
	a.mu.Unlock()
	if len(summary.Hosts) == 0 {
		return "", fmt.Errorf("no scan results to export")
	}

	defaultName := fmt.Sprintf("probewire-scan-%s.json", time.Now().Format("20060102-150405"))
	path, err := wailsRuntime.SaveFileDialog(a.ctx, wailsRuntime.SaveDialogOptions{
		Title:           "Export Scan Results (JSON)",
		DefaultFilename: defaultName,
		Filters: []wailsRuntime.FileFilter{
			{DisplayName: "JSON Files (*.json)", Pattern: "*.json"},
		},
	})
	if err != nil || path == "" {
		return "", err
	}

	data, err := a.engine.ExportJSON(summary)
	if err != nil {
		return "", err
	}
	if err := export.WriteFile(path, data); err != nil {
		return "", err
	}
	return path, nil
}

// OpenURL opens a URL (e.g. device web admin page) in the default system browser.
func (a *App) OpenURL(url string) {
	if url == "" {
		return
	}
	wailsRuntime.BrowserOpenURL(a.ctx, url)
}

// OpenRDP launches Windows Remote Desktop connected to ip.
func (a *App) OpenRDP(ip string) error {
	if strings.TrimSpace(ip) == "" {
		return fmt.Errorf("empty IP")
	}
	return exec.Command("mstsc", "/v:"+strings.TrimSpace(ip)).Start()
}

// OpenSMB opens the host's Windows file share in Explorer.
func (a *App) OpenSMB(ip string) error {
	if strings.TrimSpace(ip) == "" {
		return fmt.Errorf("empty IP")
	}
	return exec.Command("explorer", `\\`+strings.TrimSpace(ip)).Start()
}

// OpenSSH opens a Windows console SSH session to ip.
func (a *App) OpenSSH(ip string) error {
	if strings.TrimSpace(ip) == "" {
		return fmt.Errorf("empty IP")
	}
	return executil.HideWindow(exec.Command("cmd", "/c", "start", "ssh", strings.TrimSpace(ip))).Start()
}

func storeKey(mac, ip string) string {
	m := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(mac), "-", ":"))
	if m != "" && m != "00:00:00:00:00:00" {
		return "mac:" + m
	}
	return "ip:" + strings.TrimSpace(ip)
}

// Network Fingerprint APIs (stored beside executable in probewire-fingerprints.json)
func (a *App) DetectCurrentFingerprint(adapterName string) (netfp.Detected, error) {
	det, err := a.engine.NetFP.Detect(adapterName)
	if err == nil {
		a.reconcileActiveNetwork(det, "detect")
	}
	return det, err
}

// profileMatchesFingerprint returns true when profile p safely matches the live detected network.
func profileMatchesFingerprint(p models.NetworkProfile, det netfp.Detected) bool {
	if p.ID == "" || p.ID == "default" {
		return true
	}
	if det.Known && det.Name != "" && strings.EqualFold(strings.TrimSpace(p.Name), strings.TrimSpace(det.Name)) {
		return true
	}
	if det.CIDR != "" && strings.TrimSpace(p.Targets) != "" {
		for _, tok := range strings.Split(p.Targets, ",") {
			if strings.EqualFold(strings.TrimSpace(tok), strings.TrimSpace(det.CIDR)) {
				// If fingerprint is known under a different name, don't cross-contaminate!
				if det.Known && det.Name != "" && !strings.EqualFold(strings.TrimSpace(p.Name), strings.TrimSpace(det.Name)) {
					return false
				}
				return true
			}
		}
	}
	return false
}

func (a *App) activeProfileMatches(det netfp.Detected) bool {
	pid := a.engine.GetSettings().ActiveProfileID
	if pid == "" || pid == "default" {
		return true
	}
	p, ok := a.engine.Store.GetProfile(pid)
	if !ok {
		return true
	}
	return profileMatchesFingerprint(p, det)
}

// reconcileActiveNetwork detects when the PC moves to a different network fingerprint (or when a
// restored snapshot/profile belongs to a different network), isolates in-memory state immediately,
// and switches the active profile safely so saved networks (e.g. Starlink/Home/Office) are never poisoned.
func (a *App) reconcileActiveNetwork(det netfp.Detected, reason string) {
	a.mu.Lock()
	prev := a.activeFP
	lastCIDR := strings.TrimSpace(a.lastScan.CIDR)
	if lastCIDR == "" {
		lastCIDR = strings.TrimSpace(a.lastScan.Targets)
	}
	hasHosts := len(a.lastScan.Hosts) > 0
	a.activeFP = det
	a.mu.Unlock()

	fpChanged := prev.ID != "" && det.ID != "" && prev.ID != det.ID
	snapMismatch := hasHosts && det.CIDR != "" && lastCIDR != "" && !strings.EqualFold(strings.Split(lastCIDR, ",")[0], det.CIDR)

	settings := a.engine.GetSettings()
	curPID := settings.ActiveProfileID
	if curPID == "" {
		curPID = "default"
	}
	curProfile, _ := a.engine.Store.GetProfile(curPID)
	profMismatch := curPID != "default" && !profileMatchesFingerprint(curProfile, det)

	newPID := curPID
	profileChanged := false
	if profMismatch || (fpChanged && det.Known) {
		// Look for a saved profile that matches the new network fingerprint.
		matched := ""
		for _, p := range a.engine.Store.ListProfiles() {
			if p.ID != "default" && profileMatchesFingerprint(p, det) {
				matched = p.ID
				break
			}
		}
		if matched != "" {
			newPID = matched
		} else if profMismatch {
			// New/unknown network: step off the saved profile onto clean Default (Ad-hoc)!
			newPID = "default"
		}
		if newPID != curPID {
			if err := a.engine.Store.SetActiveProfile(newPID); err == nil {
				profileChanged = true
			}
		}
	}

	if fpChanged || snapMismatch || profileChanged {
		a.mu.Lock()
		a.lastScan = models.ScanSummary{}
		a.verifiedLinks = nil
		a.snmpCache = nil
		a.mu.Unlock()
		a.tracker.ClearAll()
		a.emitMonitorStatus()

		prevLabel := prev.Name
		if prevLabel == "" {
			prevLabel = prev.ID
		}
		if prevLabel == "" && curProfile.Name != "" {
			prevLabel = curProfile.Name
		}
		newLabel := det.Name
		if newLabel == "" {
			newLabel = det.ID
		}
		newProfName := "Default (Ad-hoc)"
		if np, ok := a.engine.Store.GetProfile(newPID); ok && np.Name != "" {
			newProfName = np.Name
		}
		if a.ctx != nil {
			wailsRuntime.EventsEmit(a.ctx, "netfp:switched", map[string]interface{}{
				"prevId":         prev.ID,
				"prevName":       prevLabel,
				"newId":          det.ID,
				"newName":        newLabel,
				"newKnown":       det.Known,
				"newCidr":        det.CIDR,
				"profileChanged": profileChanged,
				"profileId":      newPID,
				"profileName":    newProfName,
				"reason":         reason,
			})
		}
	}

	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "netfp:active", det)
	}
}

func (a *App) GetFingerprintPath() string {
	return a.engine.NetFP.Path()
}

func (a *App) GetFingerprintAutoMatch() bool {
	return a.engine.NetFP.AutoMatch()
}

func (a *App) SetFingerprintAutoMatch(enabled bool) error {
	return a.engine.NetFP.SetAutoMatch(enabled)
}

func (a *App) ListFingerprints() []netfp.Record {
	return a.engine.NetFP.List()
}

func (a *App) SaveCurrentFingerprint(adapterName, name, notes string, keep bool, commands []netfp.CustomCommand) (netfp.Record, error) {
	det, err := a.engine.NetFP.Detect(adapterName)
	if err != nil {
		return netfp.Record{}, err
	}
	rec, err := a.engine.NetFP.SaveNetwork(det, name, notes, keep, commands)
	if err != nil {
		return netfp.Record{}, err
	}
	// Snapshot current host remarks/colors/types into this fingerprint when saving!
	a.mu.Lock()
	det.Known = true
	det.Name = rec.Name
	det.Keep = rec.Keep
	det.Notes = rec.Notes
	a.activeFP = det
	hosts := append([]models.Host(nil), a.lastScan.Hosts...)
	a.mu.Unlock()
	for _, h := range hosts {
		if h.Alias != "" || h.Notes != "" || h.Group != "" || h.Color != "" || h.TypeOverride != "" {
			_ = a.engine.NetFP.SaveDeviceAnnotation(rec.ID, models.HostAnnotation{
				Key:          storeKey(h.MAC, h.IP),
				Alias:        h.Alias,
				Notes:        h.Notes,
				Group:        h.Group,
				Color:        h.Color,
				TypeOverride: h.TypeOverride,
			})
		}
	}
	wailsRuntime.EventsEmit(a.ctx, "netfp:active", det)
	return rec, nil
}

func (a *App) SetFingerprintKeep(id string, keep bool) error {
	return a.engine.NetFP.SetKeep(id, keep)
}

func (a *App) RenameFingerprint(id, name, notes string) error {
	return a.engine.NetFP.Rename(id, name, notes)
}

func (a *App) DeleteFingerprint(id string) error {
	if err := a.engine.NetFP.Delete(id); err != nil {
		return err
	}
	a.mu.Lock()
	if a.activeFP.ID == id {
		a.activeFP.Known = false
		a.activeFP.Name = ""
		a.activeFP.Keep = false
	}
	a.mu.Unlock()
	return nil
}

func (a *App) ClearUnkeptFingerprints() (int, error) {
	return a.engine.NetFP.ClearUnkept()
}

func (a *App) ClearAllFingerprints() error {
	a.mu.Lock()
	a.activeFP.Known = false
	a.activeFP.Name = ""
	a.activeFP.Keep = false
	a.mu.Unlock()
	return a.engine.NetFP.ClearAll()
}

// RunCustomCommand executes a user-defined command template ({ip}, {mac}, {hostname}) in a shell window.
func (a *App) RunCustomCommand(cmdTemplate, ip, mac, hostname string) error {
	cmd := strings.TrimSpace(cmdTemplate)
	if cmd == "" {
		return fmt.Errorf("empty command")
	}
	cmd = strings.ReplaceAll(cmd, "{ip}", strings.TrimSpace(ip))
	cmd = strings.ReplaceAll(cmd, "{mac}", strings.TrimSpace(mac))
	cmd = strings.ReplaceAll(cmd, "{hostname}", strings.TrimSpace(hostname))
	if strings.HasPrefix(strings.ToLower(cmd), "http://") || strings.HasPrefix(strings.ToLower(cmd), "https://") {
		wailsRuntime.BrowserOpenURL(a.ctx, cmd)
		return nil
	}
	return executil.HideWindow(exec.Command("cmd", "/c", "start", "", "cmd", "/c", cmd)).Start()
}

// ── Native Windows WLAN Analyzer APIs ────────────────────────────────────────

// ScanWiFi scans nearby Wi-Fi APs using Windows wlanapi.dll and tracks BSSID roaming.
func (a *App) ScanWiFi(active bool) wlan.ScanReport {
	report := a.engine.ScanWiFi(active)
	a.mu.Lock()
	if report.Connection != nil && report.Connection.BSSID != "" {
		if a.lastWiFiBSSID != "" && a.lastWiFiBSSID != report.Connection.BSSID {
			a.roamingLog = append([]wlan.RoamingEvent{{
				Timestamp: report.Timestamp,
				SSID:      report.Connection.SSID,
				FromBSSID: a.lastWiFiBSSID,
				ToBSSID:   report.Connection.BSSID,
				FromCh:    a.lastWiFiCh,
				ToCh:      report.Connection.Channel,
				RSSIdBm:   report.Connection.RSSIdBm,
			}}, a.roamingLog...)
			if len(a.roamingLog) > 100 {
				a.roamingLog = a.roamingLog[:100]
			}
		}
		a.lastWiFiBSSID = report.Connection.BSSID
		a.lastWiFiCh = report.Connection.Channel
	}
	a.lastWiFi = report
	a.mu.Unlock()
	return report
}

// GetWiFiRoamingLog returns recorded BSSID roaming switches.
func (a *App) GetWiFiRoamingLog() []wlan.RoamingEvent {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]wlan.RoamingEvent, len(a.roamingLog))
	copy(out, a.roamingLog)
	return out
}

// OpenLocationSettings opens Windows Location Privacy settings (ms-settings:privacy-location).
func (a *App) OpenLocationSettings() error {
	return executil.HideWindow(exec.Command("cmd", "/c", "start", "", "ms-settings:privacy-location")).Start()
}

// ExportWiFiCSV prompts the user and saves the latest Wi-Fi survey to CSV.
func (a *App) ExportWiFiCSV() (string, error) {
	a.mu.Lock()
	aps := append([]wlan.AccessPoint(nil), a.lastWiFi.AccessPoints...)
	a.mu.Unlock()
	if len(aps) == 0 {
		return "", fmt.Errorf("no Wi-Fi scan results to export")
	}
	path, err := wailsRuntime.SaveFileDialog(a.ctx, wailsRuntime.SaveDialogOptions{
		Title:           "Export Wi-Fi Survey (CSV)",
		DefaultFilename: fmt.Sprintf("probewire-wifi-%s.csv", time.Now().Format("20060102-150405")),
		Filters:         []wailsRuntime.FileFilter{{DisplayName: "CSV Files (*.csv)", Pattern: "*.csv"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	var sb strings.Builder
	sb.WriteString("SSID,BSSID,Vendor,Band,Channel,WidthMHz,RSSI_dBm,SignalPct,WiFiGen,PHY,Security,Stations,UtilPct,Connected\n")
	for _, ap := range aps {
		fmt.Fprintf(&sb, "\"%s\",%s,\"%s\",%s,%d,%d,%d,%d,\"%s\",%s,\"%s\",%d,%d,%v\n",
			strings.ReplaceAll(ap.SSID, `"`, `""`), ap.BSSID, strings.ReplaceAll(ap.Vendor, `"`, `""`),
			ap.Band, ap.Channel, ap.WidthMHz, ap.RSSIdBm, ap.SignalPct, ap.WiFiGen, ap.PHYType, ap.Security,
			ap.StationCount, ap.ChannelUtilPct, ap.IsConnected)
	}
	if err := export.WriteFile(path, []byte(sb.String())); err != nil {
		return "", err
	}
	return path, nil
}

// ── Snapshot Diff Compare APIs ───────────────────────────────────────────────

// PickSnapshotFile opens a native file picker for a ProbeWire JSON scan snapshot.
func (a *App) PickSnapshotFile(title string) (string, error) {
	if title == "" {
		title = "Select ProbeWire Snapshot JSON"
	}
	return wailsRuntime.OpenFileDialog(a.ctx, wailsRuntime.OpenDialogOptions{
		Title:   title,
		Filters: []wailsRuntime.FileFilter{{DisplayName: "JSON Files (*.json)", Pattern: "*.json"}},
	})
}

// CompareSnapshotFiles loads two saved JSON snapshots and computes host/port differences.
func (a *App) CompareSnapshotFiles(basePath, targetPath string) (diff.Report, error) {
	oldHosts, oldLabel, err := diff.LoadHosts(strings.TrimSpace(basePath))
	if err != nil {
		return diff.Report{}, fmt.Errorf("baseline snapshot: %w", err)
	}
	newHosts, newLabel, err := diff.LoadHosts(strings.TrimSpace(targetPath))
	if err != nil {
		return diff.Report{}, fmt.Errorf("target snapshot: %w", err)
	}
	return diff.Compare(oldHosts, newHosts, oldLabel, newLabel), nil
}

// CompareCurrentWithFile compares the live in-memory scan results against a saved baseline JSON snapshot.
func (a *App) CompareCurrentWithFile(basePath string) (diff.Report, error) {
	oldHosts, oldLabel, err := diff.LoadHosts(strings.TrimSpace(basePath))
	if err != nil {
		return diff.Report{}, fmt.Errorf("baseline snapshot: %w", err)
	}
	a.mu.Lock()
	curHosts := append([]models.Host(nil), a.lastScan.Hosts...)
	a.mu.Unlock()
	if len(curHosts) == 0 {
		return diff.Report{}, fmt.Errorf("no current scan results loaded — run a Scan first or pick a Target JSON file")
	}
	return diff.Compare(oldHosts, curHosts, oldLabel, fmt.Sprintf("Current scan (%d hosts)", len(curHosts))), nil
}

// ExportDiffCSV prompts for a save path and writes a Snapshot Diff report as CSV.
func (a *App) ExportDiffCSV(rep diff.Report, includeUnchanged bool) (string, error) {
	path, err := wailsRuntime.SaveFileDialog(a.ctx, wailsRuntime.SaveDialogOptions{
		Title:           "Export Snapshot Diff (CSV)",
		DefaultFilename: fmt.Sprintf("probewire-diff-%s.csv", time.Now().Format("20060102-150405")),
		Filters:         []wailsRuntime.FileFilter{{DisplayName: "CSV Files (*.csv)", Pattern: "*.csv"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	data, err := diff.ToCSV(rep, includeUnchanged)
	if err != nil {
		return "", err
	}
	if err := export.WriteFile(path, data); err != nil {
		return "", err
	}
	return path, nil
}

// ExportDiffJSON prompts for a save path and writes a Snapshot Diff report as JSON.
func (a *App) ExportDiffJSON(rep diff.Report) (string, error) {
	path, err := wailsRuntime.SaveFileDialog(a.ctx, wailsRuntime.SaveDialogOptions{
		Title:           "Export Snapshot Diff (JSON)",
		DefaultFilename: fmt.Sprintf("probewire-diff-%s.json", time.Now().Format("20060102-150405")),
		Filters:         []wailsRuntime.FileFilter{{DisplayName: "JSON Files (*.json)", Pattern: "*.json"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	data, err := diff.ToJSON(rep)
	if err != nil {
		return "", err
	}
	if err := export.WriteFile(path, data); err != nil {
		return "", err
	}
	return path, nil
}


// BuildTopology constructs an honest topology combining user-pinned links, SNMP Bridge-MIB/LLDP
// verified links, live passive Wi-Fi AP BSSID association for SELF, and a logical LAN segment bus.
func (a *App) BuildTopology() topology.Graph {
	a.mu.Lock()
	hosts := append([]models.Host(nil), a.lastScan.Hosts...)
	cidr := a.lastScan.CIDR
	if cidr == "" {
		cidr = a.lastScan.Targets
	}
	vLinks := append([]topology.VerifiedLink(nil), a.verifiedLinks...)
	a.mu.Unlock()

	for i := range hosts {
		a.engine.Store.ApplyAnnotation(&hosts[i])
	}

	gw := ""
	label := ""
	if a.activeFP.ID != "" {
		gw = a.activeFP.GatewayIP
		label = a.activeFP.Name
		if cidr == "" {
			cidr = a.activeFP.CIDR
		}
	}
	if label == "" {
		if p, ok := a.engine.Store.GetProfile(a.engine.GetSettings().ActiveProfileID); ok {
			label = p.Name
		}
	}

	// Best-effort passive Wi-Fi link for SELF (zero active scan delay).
	var wifiLink *topology.WiFiLink
	if rep := a.engine.ScanWiFi(false); rep.Connection != nil && (rep.Connection.BSSID != "" || rep.Connection.SSID != "") {
		wifiLink = &topology.WiFiLink{
			SSID:    rep.Connection.SSID,
			BSSID:   rep.Connection.BSSID,
			Band:    rep.Connection.Band,
			Channel: rep.Connection.Channel,
			Vendor:  rep.Connection.Vendor,
		}
	}

	return topology.BuildWithOptions(hosts, topology.BuildOptions{
		GatewayIP:     gw,
		CIDR:          cidr,
		Label:         label,
		WiFi:          wifiLink,
		VerifiedLinks: vLinks,
	})
}

// SetHostUplink saves a manual "Connected To / Port" topology link per network profile.
func (a *App) SetHostUplink(mac, ip, parent, port string) error {
	if err := a.engine.Store.SetHostUplink(mac, ip, parent, port); err != nil {
		return err
	}
	a.mu.Lock()
	for i := range a.lastScan.Hosts {
		if a.lastScan.Hosts[i].IP == ip {
			a.lastScan.Hosts[i].UplinkParent = strings.TrimSpace(parent)
			a.lastScan.Hosts[i].UplinkPort = strings.TrimSpace(port)
		}
	}
	a.mu.Unlock()
	return nil
}

// DiscoverSwitchTopology walks SNMP Bridge-MIB (MAC->Port) and LLDP-MIB (neighbor uplinks)
// on the specified switch IP (or automatically across discovered routers/switches/APs when ip is empty).
// Returns the total number of verified link records collected.
func (a *App) DiscoverSwitchTopology(ip, community string) (int, error) {
	comm := strings.TrimSpace(community)
	if comm == "" {
		comm = "public"
	}
	var targets []string
	if strings.TrimSpace(ip) != "" {
		targets = []string{strings.TrimSpace(ip)}
	} else {
		a.mu.Lock()
		for _, h := range a.lastScan.Hosts {
			dt := strings.ToLower(strings.TrimSpace(h.TypeOverride))
			if dt == "" {
				dt = strings.ToLower(strings.TrimSpace(h.DeviceType))
			}
			if h.IsGateway || dt == "router" || dt == "switch" || dt == "ap" {
				targets = append(targets, h.IP)
			}
		}
		a.mu.Unlock()
	}
	if len(targets) == 0 {
		return 0, nil
	}

	var found []topology.VerifiedLink
	for _, tip := range targets {
		ctx, cancel := context.WithTimeout(a.ctx, 8*time.Second)
		links, ok, err := snmp.DiscoverSwitchLinks(ctx, tip, comm, 1200*time.Millisecond)
		cancel()
		if err != nil || !ok {
			continue
		}
		for _, l := range links.LLDP {
			lbl := l.LocalPort
			if l.PortID != "" && l.LocalPort != "" {
				lbl = fmt.Sprintf("%s → %s", l.LocalPort, l.PortID)
			} else if l.PortID != "" {
				lbl = l.PortID
			}
			found = append(found, topology.VerifiedLink{
				ParentIP:  tip,
				ChildMAC:  l.ChassisID,
				ChildName: l.SysName,
				PortLabel: lbl,
				Source:    "lldp",
			})
		}
		for _, f := range links.FDB {
			found = append(found, topology.VerifiedLink{
				ParentIP:  tip,
				ChildMAC:  f.MAC,
				PortLabel: f.PortName,
				Source:    "snmp-fdb",
			})
		}
	}

	if len(found) > 0 {
		a.mu.Lock()
		a.verifiedLinks = found
		a.mu.Unlock()
	}
	return len(found), nil
}

// ExportTopologyJSON prompts for a save path and writes the topology graph as JSON.
func (a *App) ExportTopologyJSON() (string, error) {
	g := a.BuildTopology()
	path, err := wailsRuntime.SaveFileDialog(a.ctx, wailsRuntime.SaveDialogOptions{
		Title:           "Export Network Topology (JSON)",
		DefaultFilename: fmt.Sprintf("probewire-topology-%s.json", time.Now().Format("20060102-150405")),
		Filters:         []wailsRuntime.FileFilter{{DisplayName: "JSON Files (*.json)", Pattern: "*.json"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	data, err := g.ToJSON()
	if err != nil {
		return "", err
	}
	if err := export.WriteFile(path, data); err != nil {
		return "", err
	}
	return path, nil
}

// ExportTopologyDOT prompts for a save path and writes the topology graph as Graphviz DOT.
func (a *App) ExportTopologyDOT() (string, error) {
	g := a.BuildTopology()
	path, err := wailsRuntime.SaveFileDialog(a.ctx, wailsRuntime.SaveDialogOptions{
		Title:           "Export Network Topology (Graphviz DOT)",
		DefaultFilename: fmt.Sprintf("probewire-topology-%s.dot", time.Now().Format("20060102-150405")),
		Filters:         []wailsRuntime.FileFilter{{DisplayName: "Graphviz DOT (*.dot)", Pattern: "*.dot"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	if err := export.WriteFile(path, []byte(g.ToDOT())); err != nil {
		return "", err
	}
	return path, nil
}

// ExportTopologySVG prompts for a save path and writes the rendered topology SVG diagram.
func (a *App) ExportTopologySVG(svg string) (string, error) {
	if strings.TrimSpace(svg) == "" {
		return "", fmt.Errorf("topology diagram is empty")
	}
	path, err := wailsRuntime.SaveFileDialog(a.ctx, wailsRuntime.SaveDialogOptions{
		Title:           "Export Network Topology (SVG)",
		DefaultFilename: fmt.Sprintf("probewire-topology-%s.svg", time.Now().Format("20060102-150405")),
		Filters:         []wailsRuntime.FileFilter{{DisplayName: "SVG Image (*.svg)", Pattern: "*.svg"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	if err := export.WriteFile(path, []byte(svg)); err != nil {
		return "", err
	}
	return path, nil
}

// RefreshHost re-probes a single IP on demand (ICMP + ARP + quick TCP/banners), updates the
// in-memory scan/watch row immediately, and emits "host:updated" to the UI.
func (a *App) RefreshHost(ip string) (models.Host, error) {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return models.Host{}, fmt.Errorf("IP address is empty")
	}
	a.mu.Lock()
	var prev models.Host
	prevIdx := -1
	for i, h := range a.lastScan.Hosts {
		if h.IP == ip {
			prev = h
			prevIdx = i
			break
		}
	}
	a.mu.Unlock()

	cfg := a.engine.ProfileConfig("standard")
	cfg.Targets = ip
	cfg.UseMDNS = false
	cfg.UseSSDP = false
	cfg.AliveOnlyARP = false
	cfg.TimeoutMs = 900
	cfg.Retries = 1
	cfg.Concurrency = 4

	ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
	defer cancel()
	sum, err := a.engine.Scan(ctx, cfg, lan.Callbacks{})
	if err != nil {
		return prev, err
	}

	now := time.Now()
	var updated models.Host
	if len(sum.Hosts) > 0 {
		updated = sum.Hosts[0]
		updated.Online = true
		updated.Probing = false
		updated.LastSeen = now
		if prevIdx >= 0 {
			updated.FirstSeen = prev.FirstSeen
			updated.WatchSeen = prev.WatchSeen
			updated.WatchTotal = prev.WatchTotal
			updated.ReliabilityPct = prev.ReliabilityPct
			updated.ReliabilityLabel = prev.ReliabilityLabel
			updated.IsGateway = updated.IsGateway || prev.IsGateway
			updated.IsSelf = updated.IsSelf || prev.IsSelf
			updated.DuplicateMAC = updated.DuplicateMAC || prev.DuplicateMAC
			if updated.MAC == "" {
				updated.MAC = prev.MAC
				updated.Vendor = prev.Vendor
			}
			if prev.MAC != "" && updated.MAC != "" && !strings.EqualFold(prev.MAC, updated.MAC) {
				updated.MonitorState = "changed"
				updated.LastChange = fmt.Sprintf("MAC changed (%s)", updated.MAC)
			} else if !prev.Online {
				updated.MonitorState = "online"
				updated.LastChange = fmt.Sprintf("Back online (%.1f ms)", updated.RTTMs)
			} else {
				updated.MonitorState = "online"
				if updated.RTTMs > 0 {
					updated.LastChange = fmt.Sprintf("Refreshed (%.1f ms)", updated.RTTMs)
				} else {
					updated.LastChange = "Refreshed (online)"
				}
			}
		} else {
			updated.MonitorState = "new"
			updated.LastChange = "Discovered via Refresh"
		}
	} else {
		updated = prev
		updated.IP = ip
		updated.Online = false
		updated.Probing = false
		updated.RTTMs = 0
		updated.MonitorState = "offline"
		updated.LastChange = "Refreshed (unreachable)"
	}

	a.engine.Store.ApplyAnnotation(&updated)
	a.engine.Store.RememberObservedNames([]models.Host{updated})
	a.storeUpdatedHost(updated)
	return updated, nil
}

func (a *App) applyDiagStatusToHost(sample diag.Sample, st diag.Stats) {
	ip := strings.TrimSpace(sample.IP)
	if ip == "" {
		return
	}
	a.mu.Lock()
	var prev models.Host
	found := false
	for _, h := range a.lastScan.Hosts {
		if h.IP == ip {
			prev = h
			found = true
			break
		}
	}
	a.mu.Unlock()
	if !found {
		return
	}

	updated := prev
	updated.Probing = false
	updated.Online = sample.Reachable
	if sample.ICMPOK && sample.RTTMs > 0 {
		updated.RTTMs = sample.RTTMs
	} else if !sample.Reachable {
		updated.RTTMs = 0
	}
	if sample.ARPOK && sample.MAC != "" {
		updated.MAC = sample.MAC
		if st.LastVendor != "" {
			updated.Vendor = st.LastVendor
		} else if sample.Vendor != "" {
			updated.Vendor = sample.Vendor
		}
	}
	if sample.Reachable {
		updated.LastSeen = time.Now()
	}
	switch {
	case st.ConflictDetected:
		updated.DuplicateMAC = true
		updated.MonitorState = "changed"
		updated.LastChange = "Diag: IP CONFLICT"
	case sample.Event == "came_online":
		updated.MonitorState = "online"
		updated.LastChange = "Diag: came online"
	case sample.Event == "went_offline":
		updated.MonitorState = "offline"
		updated.LastChange = "Diag: went offline"
	case sample.Reachable:
		updated.MonitorState = "online"
		if sample.ICMPOK {
			updated.LastChange = fmt.Sprintf("Diag: %.1f ms", sample.RTTMs)
		} else {
			updated.LastChange = "Diag: reachable"
		}
	default:
		updated.MonitorState = "offline"
		updated.LastChange = "Diag: unreachable"
	}

	a.storeUpdatedHost(updated)
}

func (a *App) applyConflictStatusToHost(rep conflict.Report) {
	ip := strings.TrimSpace(rep.IP)
	if ip == "" {
		return
	}
	a.mu.Lock()
	var prev models.Host
	found := false
	for _, h := range a.lastScan.Hosts {
		if h.IP == ip {
			prev = h
			found = true
			break
		}
	}
	a.mu.Unlock()
	if !found {
		return
	}
	updated := prev
	if rep.ConflictDetected {
		updated.DuplicateMAC = true
		updated.MonitorState = "changed"
		updated.LastChange = fmt.Sprintf("Conflict: %d MACs (%s)", len(rep.MACs), rep.Confidence)
	} else {
		updated.LastChange = "Conflict check: clean"
	}
	a.storeUpdatedHost(updated)
}

func (a *App) storeUpdatedHost(updated models.Host) {
	a.mu.Lock()
	replaced := false
	for i := range a.lastScan.Hosts {
		if a.lastScan.Hosts[i].IP == updated.IP {
			a.lastScan.Hosts[i] = updated
			replaced = true
			break
		}
	}
	if !replaced {
		a.lastScan.Hosts = append(a.lastScan.Hosts, updated)
	}
	a.mu.Unlock()

	a.tracker.UpsertHost(updated)
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "host:updated", updated)
	}
	a.emitMonitorStatus()
}

// QuerySNMP runs a read-only SNMP v2c (with v1 fallback) query against ip:161.
// Returns (info, true, nil) only when the device actually responds to SNMP.
func (a *App) QuerySNMP(ip, community string, includeInterfaces bool) (snmp.Info, bool, error) {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return snmp.Info{}, false, fmt.Errorf("IP address is empty")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 8*time.Second)
	defer cancel()
	info, ok, err := snmp.Query(ctx, ip, community, 1200*time.Millisecond, includeInterfaces)
	if err != nil || !ok {
		return snmp.Info{}, false, err
	}
	a.mu.Lock()
	if a.snmpCache == nil {
		a.snmpCache = make(map[string]snmp.Info)
	}
	a.snmpCache[ip] = info
	a.mu.Unlock()
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "snmp:updated", info)
	}
	return info, true, nil
}

// EnrichRemoteMACsFromRouter walks a router/L3 switch's SNMP ARP table (ipNetToMediaPhysAddress)
// and fills missing MAC addresses, IEEE vendors, and device types on remote routed subnet hosts.
func (a *App) EnrichRemoteMACsFromRouter(ip, community string) (int, error) {
	ip = strings.TrimSpace(ip)
	if ip == "" && a.activeFP.ID != "" {
		ip = strings.TrimSpace(a.activeFP.GatewayIP)
	}
	if ip == "" {
		return 0, fmt.Errorf("router IP address is empty")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
	defer cancel()
	entries, ok, err := snmp.WalkRouterARP(ctx, ip, community, 1500*time.Millisecond)
	if err != nil {
		return 0, err
	}
	if !ok || len(entries) == 0 {
		return 0, nil
	}
	arpByIP := make(map[string]string, len(entries))
	for _, e := range entries {
		arpByIP[e.IP] = e.MAC
	}

	var toUpdate []models.Host
	a.mu.Lock()
	for _, h := range a.lastScan.Hosts {
		mac, found := arpByIP[h.IP]
		if !found || mac == "" || strings.EqualFold(h.MAC, mac) {
			continue
		}
		if h.MAC != "" {
			continue
		}
		h.MAC = mac
		vendor, randomized := fingerprint.LookupVendor(mac)
		if vendor != "" {
			h.Vendor = vendor
		}
		h.RandomizedMAC = randomized
		if h.TypeOverride == "" && (h.DeviceType == "" || h.DeviceType == "unknown") {
			dt, conf, reason := fingerprint.ClassifyHost(&h)
			h.DeviceType = dt
			h.TypeConfidence = conf
			h.TypeReason = reason
		}
		toUpdate = append(toUpdate, h)
	}
	a.mu.Unlock()

	for _, u := range toUpdate {
		a.storeUpdatedHost(u)
	}
	return len(toUpdate), nil
}

// RememberAdapterSelection persists the active "Name|IP" adapter selection and its target spec
// (so multi-IP adapters switch CIDRs automatically and recall extra subnets across restarts).
func (a *App) RememberAdapterSelection(adapterID, targets string) error {
	s := a.engine.GetSettings()
	adapterID = strings.TrimSpace(adapterID)
	targets = strings.TrimSpace(targets)
	if adapterID != "" {
		s.LastAdapterID = adapterID
		if s.AdapterTargets == nil {
			s.AdapterTargets = make(map[string]string)
		}
		if targets != "" {
			s.AdapterTargets[adapterID] = targets
		}
	}
	return a.engine.SaveSettings(s)
}

// GetCachedSNMP returns previously collected SNMP info for ip, if any.
func (a *App) GetCachedSNMP(ip string) (snmp.Info, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.snmpCache == nil {
		return snmp.Info{}, false
	}
	info, ok := a.snmpCache[strings.TrimSpace(ip)]
	return info, ok
}

// SetHostParked marks or unmarks a known device as temporarily removed (TEMP) in the active profile.
func (a *App) SetHostParked(mac, ip string, parked bool, note string, notifyOnReturn bool) error {
	if err := a.engine.Store.SetHostParked(mac, ip, parked, note, notifyOnReturn); err != nil {
		return err
	}
	a.tracker.SetHostParked(mac, ip, parked, note, notifyOnReturn)
	var updated *models.Host
	a.mu.Lock()
	for i := range a.lastScan.Hosts {
		h := &a.lastScan.Hosts[i]
		if h.IP == ip && (mac == "" || strings.EqualFold(h.MAC, mac)) {
			h.Parked = parked
			if parked {
				h.ParkedNote = strings.TrimSpace(note)
				h.NotifyOnReturn = notifyOnReturn
				h.Online = false
				h.MonitorState = "parked"
				if h.ParkedNote != "" {
					h.LastChange = "Temp: " + h.ParkedNote
				} else {
					h.LastChange = "Temp removed"
				}
			} else {
				h.ParkedNote = ""
				h.NotifyOnReturn = false
				if h.MonitorState == "parked" {
					if h.Online {
						h.MonitorState = "online"
					} else {
						h.MonitorState = "offline"
					}
					h.LastChange = ""
				}
			}
			cp := *h
			updated = &cp
			break
		}
	}
	a.mu.Unlock()
	if a.engine.GetSettings().PersistResults && len(a.lastScan.Hosts) > 0 {
		_ = a.engine.Store.SaveSnapshot(a.engine.GetSettings().ActiveProfileID, a.lastScan)
	}
	if updated != nil && a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "host:updated", *updated)
	}
	a.emitMonitorStatus()
	return nil
}

// SetIPShared marks or unmarks an IPv4 address as a Shared / Test / Bench IP in the active profile.
func (a *App) SetIPShared(ip string, shared bool, label string) error {
	ip = strings.TrimSpace(ip)
	if err := a.engine.Store.SetIPShared(ip, shared, label); err != nil {
		return err
	}
	a.tracker.SetIPShared(ip, shared)
	rec, _ := a.engine.Store.GetIPRecord(ip)
	var updated *models.Host
	a.mu.Lock()
	for i := range a.lastScan.Hosts {
		if a.lastScan.Hosts[i].IP == ip {
			a.lastScan.Hosts[i].SharedIP = shared
			a.lastScan.Hosts[i].IPHistoryCount = len(rec.History)
			cp := a.lastScan.Hosts[i]
			updated = &cp
			break
		}
	}
	a.mu.Unlock()
	if updated != nil && a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "host:updated", *updated)
	}
	return nil
}

// GetIPHistory returns the recent device history and shared/test flag for an IPv4 address.
func (a *App) GetIPHistory(ip string) models.IPRecord {
	rec, _ := a.engine.Store.GetIPRecord(ip)
	return rec
}

// ClearIPHistory clears recorded MAC history for an IPv4 address (keeps Shared flag if set).
func (a *App) ClearIPHistory(ip string) error {
	ip = strings.TrimSpace(ip)
	if err := a.engine.Store.ClearIPHistory(ip); err != nil {
		return err
	}
	var updated *models.Host
	a.mu.Lock()
	for i := range a.lastScan.Hosts {
		if a.lastScan.Hosts[i].IP == ip {
			a.lastScan.Hosts[i].IPHistoryCount = 0
			cp := a.lastScan.Hosts[i]
			updated = &cp
			break
		}
	}
	a.mu.Unlock()
	if updated != nil && a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "host:updated", *updated)
	}
	return nil
}

// RunSecurityAudit inspects the current scan hosts and optionally queries router UPnP IGD port forwards.
func (a *App) RunSecurityAudit(includeUPnP bool) security.AuditReport {
	a.mu.Lock()
	hosts := append([]models.Host(nil), a.lastScan.Hosts...)
	a.mu.Unlock()
	var upnpRep security.UPnPReport
	if includeUPnP {
		ctx, cancel := context.WithTimeout(a.ctx, 8*time.Second)
		defer cancel()
		upnpRep = security.DiscoverUPnP(ctx, 2200*time.Millisecond)
	} else {
		upnpRep = security.UPnPReport{Mappings: []security.PortMapping{}, Note: "UPnP router check skipped."}
	}
	return security.AuditHosts(hosts, upnpRep)
}

// RunTraceroute runs a zero-admin IPv4 traceroute using native Windows iphlpapi IcmpSendEcho TTL hops.
func (a *App) RunTraceroute(target string, maxHops int) (netdiag.TraceResult, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 40*time.Second)
	defer cancel()
	return netdiag.Traceroute(ctx, target, maxHops, 800*time.Millisecond, nil)
}

// RunDNSBenchmark compares lookup latency and answer consistency across gateway, optional custom DNS, 1.1.1.1, 8.8.8.8 & 9.9.9.9.
func (a *App) RunDNSBenchmark(domain, customDNS string) netdiag.DNSReport {
	gw := ""
	a.mu.Lock()
	gw = a.activeFP.GatewayIP
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
	defer cancel()
	return netdiag.BenchmarkDNS(ctx, domain, gw, customDNS, 1200*time.Millisecond)
}

// ExportHTMLReport saves a standalone, printable HTML network & security audit report.
func (a *App) ExportHTMLReport(includeSecurity bool) (string, error) {
	a.mu.Lock()
	summary := a.lastScan
	hosts := append([]models.Host(nil), a.lastScan.Hosts...)
	label := a.activeFP.Name
	a.mu.Unlock()
	if len(hosts) == 0 {
		return "", fmt.Errorf("no hosts loaded to export")
	}
	if label == "" {
		if p, ok := a.engine.Store.GetProfile(a.engine.GetSettings().ActiveProfileID); ok && p.Name != "" {
			label = p.Name
		} else {
			label = "Network Audit Report"
		}
	}
	path, err := wailsRuntime.SaveFileDialog(a.ctx, wailsRuntime.SaveDialogOptions{
		Title:           "Export Printable HTML Audit Report",
		DefaultFilename: fmt.Sprintf("probewire-report-%s.html", time.Now().Format("20060102-150405")),
		Filters:         []wailsRuntime.FileFilter{{DisplayName: "HTML Files (*.html)", Pattern: "*.html"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	var secPtr *security.AuditReport
	if includeSecurity {
		ctx, cancel := context.WithTimeout(a.ctx, 6*time.Second)
		upnpRep := security.DiscoverUPnP(ctx, 1800*time.Millisecond)
		cancel()
		sec := security.AuditHosts(hosts, upnpRep)
		secPtr = &sec
	}
	data, err := report.BuildHTML(report.Data{
		Title:    label,
		Version:  version.Version,
		CIDR:     summary.Targets,
		Summary:  summary,
		Hosts:    hosts,
		Events:   a.tracker.Events(),
		Security: secPtr,
	})
	if err != nil {
		return "", err
	}
	if err := export.WriteFile(path, data); err != nil {
		return "", err
	}
	return path, nil
}
