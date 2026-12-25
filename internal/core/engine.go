package core

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/probewire/probewire/internal/discovery/lan"
	"github.com/probewire/probewire/internal/discovery/wlan"
	"github.com/probewire/probewire/internal/export"
	"github.com/probewire/probewire/internal/fingerprint"
	"github.com/probewire/probewire/internal/models"
	"github.com/probewire/probewire/internal/netfp"
	"github.com/probewire/probewire/internal/netinfo"
	"github.com/probewire/probewire/internal/store"
	"github.com/probewire/probewire/internal/utilities"
	"github.com/probewire/probewire/internal/version"
)

// Engine is the shared facade consumed by both the GUI and CLI.
type Engine struct {
	Store *store.Store
	NetFP *netfp.Manager
}

// NewEngine creates a new probewire core engine instance and loads any local OUI overlay.
func NewEngine() *Engine {
	st := store.New()
	if _, err := os.Stat(st.OUIFilePath()); err == nil {
		_, _ = fingerprint.LoadOUIFile(st.OUIFilePath())
	}
	return &Engine{
		Store: st,
		NetFP: netfp.New(),
	}
}

// Version returns the semantic version string.
func (e *Engine) Version() string {
	return version.Version
}

// OUICount returns total loaded IEEE OUI prefixes.
func (e *Engine) OUICount() int {
	return fingerprint.OUICount()
}

// ListAdapters returns active local IPv4 adapters with CIDR & default gateway.
func (e *Engine) ListAdapters() ([]models.AdapterInfo, error) {
	return netinfo.ListAdapters()
}

// DefaultConfig returns recommended LAN scan defaults.
func (e *Engine) DefaultConfig() models.ScanConfig {
	return models.DefaultScanConfig()
}

// ProfileConfig returns a tuned scan profile ("quick", "standard", "deep").
func (e *Engine) ProfileConfig(profile string) models.ScanConfig {
	return models.ProfileConfig(profile)
}

// Scan runs a two-phase LAN discovery sweep and merges saved device annotations.
func (e *Engine) Scan(ctx context.Context, cfg models.ScanConfig, cb lan.Callbacks) (models.ScanSummary, error) {
	if cb.EnrichMeta == nil {
		cb.EnrichMeta = e.Store.ApplyAnnotation
	}
	return lan.Scan(ctx, cfg, cb)
}

// ScanWiFi queries Windows' native wlanapi.dll for interfaces, active link, APs, and channel analysis.
func (e *Engine) ScanWiFi(active bool) wlan.ScanReport {
	return wlan.Scan(active)
}

// ExportJSON encodes a scan summary to JSON bytes.
func (e *Engine) ExportJSON(summary models.ScanSummary) ([]byte, error) {
	return export.ToJSON(summary)
}

// ExportCSV encodes hosts to RFC-4180 CSV bytes.
func (e *Engine) ExportCSV(hosts []models.Host) ([]byte, error) {
	return export.ToCSV(hosts)
}

// LoadOUIFile enriches vendor resolution from an external IEEE/manuf file.
func (e *Engine) LoadOUIFile(path string) (int, error) {
	return fingerprint.LoadOUIFile(path)
}

// UpdateOUIDB downloads the latest Wireshark IEEE manuf database into the local store folder.
func (e *Engine) UpdateOUIDB(ctx context.Context) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.wireshark.org/download/automated/data/manuf", nil)
	if err != nil {
		return 0, err
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("download returned HTTP %d", resp.StatusCode)
	}
	dst := e.Store.OUIFilePath()
	f, err := os.Create(dst)
	if err != nil {
		return 0, err
	}
	if _, err := io.Copy(f, io.LimitReader(resp.Body, 20*1024*1024)); err != nil {
		_ = f.Close()
		return 0, err
	}
	_ = f.Close()

	count, err := fingerprint.LoadOUIFile(dst)
	if err != nil {
		return 0, err
	}
	settings := e.Store.GetSettings()
	settings.OUIUpdatedAt = time.Now().Format("2006-01-02 15:04")
	settings.OUICount = fingerprint.OUICount()
	_ = e.Store.SaveSettings(settings)
	return count, nil
}

// LookupMAC resolves vendor and randomized flag for a MAC address.
func (e *Engine) LookupMAC(mac string) (string, bool) {
	return fingerprint.LookupVendor(mac)
}

// WakeOnLAN sends a magic packet to wake a sleeping NIC.
func (e *Engine) WakeOnLAN(mac, broadcast string, port int) error {
	return utilities.WakeOnLAN(mac, broadcast, port)
}

// PingHost runs a multi-probe ICMP latency test against one host.
func (e *Engine) PingHost(ctx context.Context, ip string, count, timeoutMs int) (models.PingResult, error) {
	return utilities.PingHost(ctx, ip, count, timeoutMs)
}

// CalcSubnet computes IPv4 network details for a CIDR.
func (e *Engine) CalcSubnet(cidr string) (models.SubnetInfo, error) {
	return utilities.CalcSubnet(cidr)
}

// SaveAnnotation persists alias, notes, group, color, or type override for a device in the active profile.
func (e *Engine) SaveAnnotation(mac, ip, alias, notes, group, color, typeOverride string) error {
	return e.Store.SaveAnnotation(models.HostAnnotation{
		Key:          store.HostKey(mac, ip),
		Alias:        alias,
		Notes:        notes,
		Group:        group,
		Color:        color,
		TypeOverride: typeOverride,
	})
}

// GetSettings returns current persisted app settings (with live OUI count).
func (e *Engine) GetSettings() models.AppSettings {
	s := e.Store.GetSettings()
	s.OUICount = fingerprint.OUICount()
	return s
}

// SaveSettings persists UI & default scan settings.
func (e *Engine) SaveSettings(settings models.AppSettings) error {
	return e.Store.SaveSettings(settings)
}
