package core

import (
	"context"

	"github.com/probewire/probewire/internal/discovery/lan"
	"github.com/probewire/probewire/internal/export"
	"github.com/probewire/probewire/internal/fingerprint"
	"github.com/probewire/probewire/internal/models"
	"github.com/probewire/probewire/internal/netinfo"
	"github.com/probewire/probewire/internal/version"
)

// Engine is the shared facade consumed by both the GUI and CLI.
type Engine struct{}

// NewEngine creates a new probewire core engine instance.
func NewEngine() *Engine {
	return &Engine{}
}

// Version returns the semantic version string.
func (e *Engine) Version() string {
	return version.Version
}

// ListAdapters returns active local IPv4 adapters with CIDR & default gateway.
func (e *Engine) ListAdapters() ([]models.AdapterInfo, error) {
	return netinfo.ListAdapters()
}

// DefaultConfig returns recommended LAN scan defaults.
func (e *Engine) DefaultConfig() models.ScanConfig {
	return models.DefaultScanConfig()
}

// Scan runs a LAN discovery sweep and streams progress/hosts via callbacks.
func (e *Engine) Scan(ctx context.Context, cfg models.ScanConfig, cb lan.Callbacks) (models.ScanSummary, error) {
	return lan.Scan(ctx, cfg, cb)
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
