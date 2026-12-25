package main

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/probewire/probewire/internal/core"
	"github.com/probewire/probewire/internal/discovery/lan"
	"github.com/probewire/probewire/internal/export"
	"github.com/probewire/probewire/internal/models"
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

// ListAdapters returns active IPv4 network adapters on this machine.
func (a *App) ListAdapters() ([]models.AdapterInfo, error) {
	return a.engine.ListAdapters()
}

// DefaultConfig returns default LAN scan settings.
func (a *App) DefaultConfig() models.ScanConfig {
	return a.engine.DefaultConfig()
}

// StartScan launches an asynchronous LAN scan and streams results via Wails events.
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
