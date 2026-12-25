package main

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/probewire/probewire/internal/core"
	"github.com/probewire/probewire/internal/discovery/lan"
	"github.com/probewire/probewire/internal/export"
	"github.com/probewire/probewire/internal/models"
	"github.com/probewire/probewire/internal/version"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// App exposes probewire's backend capabilities to the Wails frontend.
type App struct {
	ctx        context.Context
	engine     *core.Engine
	mu         sync.Mutex
	scanning   bool
	cancelScan context.CancelFunc
	lastScan   models.ScanSummary
}

// NewApp creates a new App instance.
func NewApp() *App {
	return &App{
		engine: core.NewEngine(),
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

func (a *App) shutdown(_ context.Context) {
	a.StopScan()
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
	return a.engine.SaveSettings(settings)
}

// StartScan launches an asynchronous two-phase LAN scan and streams results via Wails events.
func (a *App) StartScan(cfg models.ScanConfig) error {
	a.mu.Lock()
	if a.scanning {
		a.mu.Unlock()
		return fmt.Errorf("a scan is already running")
	}
	scanCtx, cancel := context.WithCancel(a.ctx)
	a.scanning = true
	a.cancelScan = cancel
	a.mu.Unlock()

	// Remember last target spec for convenience.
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
			a.mu.Lock()
			a.scanning = false
			a.cancelScan = nil
			a.mu.Unlock()
		}()

		summary, err := a.engine.Scan(scanCtx, cfg, lan.Callbacks{
			OnProgress: func(p models.ScanProgress) {
				wailsRuntime.EventsEmit(a.ctx, "scan:progress", p)
			},
			OnHost: func(h models.Host) {
				wailsRuntime.EventsEmit(a.ctx, "scan:host", h)
			},
		})
		if err != nil {
			wailsRuntime.EventsEmit(a.ctx, "scan:error", err.Error())
			return
		}

		a.mu.Lock()
		a.lastScan = summary
		a.mu.Unlock()
		wailsRuntime.EventsEmit(a.ctx, "scan:done", summary)
	}()

	return nil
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

// SaveAnnotation persists alias, notes, group, or type override for a device.
func (a *App) SaveAnnotation(mac, ip, alias, notes, group, typeOverride string) error {
	if err := a.engine.SaveAnnotation(mac, ip, alias, notes, group, typeOverride); err != nil {
		return err
	}
	// Also update cached lastScan entry so exports reflect edits immediately.
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.lastScan.Hosts {
		h := &a.lastScan.Hosts[i]
		if h.IP == ip && (mac == "" || h.MAC == mac) {
			h.Alias = alias
			h.Notes = notes
			h.Group = group
			h.TypeOverride = typeOverride
			if typeOverride != "" {
				h.DeviceType = typeOverride
				h.TypeConfidence = 100
				h.TypeReason = "Manual override"
			}
			break
		}
	}
	return nil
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
	return exec.Command("cmd", "/c", "start", "ssh", strings.TrimSpace(ip)).Start()
}
