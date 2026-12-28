package netfp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/probewire/probewire/internal/discovery/lan"
	"github.com/probewire/probewire/internal/fingerprint"
	"github.com/probewire/probewire/internal/models"
	"github.com/probewire/probewire/internal/executil"
	"github.com/probewire/probewire/internal/netinfo"
)

// CustomCommand represents a user-defined launch command associated with a network or device.
// Supports placeholders: {ip}, {mac}, {hostname}.
type CustomCommand struct {
	Label   string `json:"label"`
	Command string `json:"command"`
}

// Record represents one fingerprinted physical network saved in the program folder.
type Record struct {
	ID         string                           `json:"id"`
	Name       string                           `json:"name"`
	Notes      string                           `json:"notes,omitempty"`
	Keep       bool                             `json:"keep"`
	CIDR       string                           `json:"cidr"`
	GatewayIP  string                           `json:"gatewayIp,omitempty"`
	GatewayMAC string                           `json:"gatewayMac,omitempty"`
	SSID       string                           `json:"ssid,omitempty"`
	Adapter    string                           `json:"adapter,omitempty"`
	FirstSeen  time.Time                        `json:"firstSeen"`
	LastSeen   time.Time                        `json:"lastSeen"`
	ScanCount  int                              `json:"scanCount"`
	Commands   []CustomCommand                  `json:"commands,omitempty"`
	Devices    map[string]models.HostAnnotation `json:"devices,omitempty"`
}

// Detected describes the live detected fingerprint for the current adapter/network.
type Detected struct {
	ID         string `json:"id"`
	CIDR       string `json:"cidr"`
	GatewayIP  string `json:"gatewayIp"`
	GatewayMAC string `json:"gatewayMac"`
	SSID       string `json:"ssid"`
	Adapter    string `json:"adapter"`
	Known      bool   `json:"known"`
	Name       string `json:"name"`
	Keep       bool   `json:"keep"`
	Notes      string `json:"notes"`
}

type diskFile struct {
	AutoMatch bool               `json:"autoMatch"`
	Networks  map[string]*Record `json:"networks"`
}

// Manager persists named network fingerprints directly beside the executable (portable by default).
type Manager struct {
	mu   sync.RWMutex
	path string
	data diskFile
}

// New opens or initializes probewire-fingerprints.json in the program folder
// (falls back to %AppData%\probewire if the program folder is read-only).
func New() *Manager {
	path := resolveStorePath()
	m := &Manager{
		path: path,
		data: diskFile{
			AutoMatch: true,
			Networks:  make(map[string]*Record),
		},
	}
	m.load()
	return m
}

func resolveStorePath() string {
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidate := filepath.Join(dir, "probewire-fingerprints.json")
		// Probe write permission once only if file doesn't exist yet.
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
		tmp := filepath.Join(dir, ".pw-write-check")
		if f, err := os.Create(tmp); err == nil {
			_ = f.Close()
			_ = os.Remove(tmp)
			return candidate
		}
	}
	if cfgDir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(cfgDir, "probewire", "probewire-fingerprints.json")
	}
	return "probewire-fingerprints.json"
}

func (m *Manager) load() {
	raw, err := os.ReadFile(m.path)
	if err != nil {
		return
	}
	var df diskFile
	if err := json.Unmarshal(raw, &df); err != nil {
		return
	}
	if df.Networks == nil {
		df.Networks = make(map[string]*Record)
	}
	m.data = df
}

func (m *Manager) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(m.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(m.data, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(m.path, raw, 0o644)
}

func (m *Manager) Path() string { return m.path }

func (m *Manager) AutoMatch() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.data.AutoMatch
}

func (m *Manager) SetAutoMatch(enabled bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data.AutoMatch = enabled
	return m.saveLocked()
}

// ComputeID derives a deterministic short fingerprint ID from gateway MAC/IP, CIDR, and optional SSID.
func ComputeID(cidr, gwIP, gwMAC, ssid string) string {
	parts := []string{
		strings.TrimSpace(cidr),
		strings.TrimSpace(gwIP),
		strings.ToUpper(strings.TrimSpace(gwMAC)),
		strings.TrimSpace(ssid),
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return "fp-" + hex.EncodeToString(sum[:4])
}

// Detect inspects the active network adapter (supports "Name|IP" for multi-IP adapters) and computes its fingerprint.
func (m *Manager) Detect(adapterRef string) (Detected, error) {
	adapters, err := netinfo.ListAdapters()
	if err != nil || len(adapters) == 0 {
		return Detected{}, fmt.Errorf("no active network adapter found")
	}

	wantName, wantIP := netinfo.SplitAdapterRef(adapterRef)
	var chosen *models.AdapterInfo
	if wantName != "" && wantIP != "" {
		for i := range adapters {
			if strings.EqualFold(adapters[i].Name, wantName) && adapters[i].IP == wantIP {
				chosen = &adapters[i]
				break
			}
		}
	}
	if chosen == nil && wantName != "" {
		for i := range adapters {
			if strings.EqualFold(adapters[i].Name, wantName) {
				chosen = &adapters[i]
				break
			}
		}
	}
	if chosen == nil {
		// Prefer physical adapter with gateway.
		bestScore := -1
		for i := range adapters {
			s := 0
			if adapters[i].Type != "virtual" {
				s += 100
			}
			if adapters[i].Gateway != "" {
				s += 50
			}
			if adapters[i].Type == "ethernet" {
				s += 20
			} else if adapters[i].IsWireless {
				s += 10
			}
			if s > bestScore {
				bestScore = s
				chosen = &adapters[i]
			}
		}
	}

	gwMAC := ""
	if chosen.Gateway != "" {
		if ip := net.ParseIP(chosen.Gateway).To4(); ip != nil {
			if mac, ok := lan.ProbeARP(ip); ok {
				gwMAC = fingerprint.NormalizeMAC(mac)
			}
		}
	}
	ssid := ""
	if chosen.IsWireless {
		ssid = detectWiFiSSID()
	}

	id := ComputeID(chosen.CIDR, chosen.Gateway, gwMAC, ssid)
	det := Detected{
		ID:         id,
		CIDR:       chosen.CIDR,
		GatewayIP:  chosen.Gateway,
		GatewayMAC: gwMAC,
		SSID:       ssid,
		Adapter:    chosen.ID,
	}

	m.mu.RLock()
	if rec, ok := m.data.Networks[id]; ok {
		det.Known = true
		det.Name = rec.Name
		det.Keep = rec.Keep
		det.Notes = rec.Notes
	}
	m.mu.RUnlock()
	return det, nil
}

func detectWiFiSSID() string {
	cmd := executil.HideWindow(exec.Command("netsh", "wlan", "show", "interfaces"))
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "SSID") && !strings.HasPrefix(trim, "SSID ") == false {
			parts := strings.SplitN(trim, ":", 2)
			if len(parts) == 2 && strings.TrimSpace(parts[0]) == "SSID" {
				return strings.TrimSpace(parts[1])
			}
		}
	}
	return ""
}

// SaveNetwork creates or updates a named/kept network fingerprint record.
func (m *Manager) SaveNetwork(det Detected, name, notes string, keep bool, commands []CustomCommand) (Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if det.ID == "" {
		return Record{}, fmt.Errorf("empty fingerprint ID")
	}
	now := time.Now()
	rec, ok := m.data.Networks[det.ID]
	if !ok {
		rec = &Record{
			ID:        det.ID,
			FirstSeen: now,
			Devices:   make(map[string]models.HostAnnotation),
		}
		m.data.Networks[det.ID] = rec
	}
	rec.Name = strings.TrimSpace(name)
	rec.Notes = strings.TrimSpace(notes)
	rec.Keep = keep
	rec.CIDR = det.CIDR
	rec.GatewayIP = det.GatewayIP
	rec.GatewayMAC = det.GatewayMAC
	rec.SSID = det.SSID
	rec.Adapter = det.Adapter
	rec.LastSeen = now
	if commands != nil {
		rec.Commands = commands
	}
	if rec.Devices == nil {
		rec.Devices = make(map[string]models.HostAnnotation)
	}
	if err := m.saveLocked(); err != nil {
		return Record{}, err
	}
	return *rec, nil
}

// TouchScan updates LastSeen / ScanCount for an already-known fingerprint.
func (m *Manager) TouchScan(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if rec, ok := m.data.Networks[id]; ok {
		rec.LastSeen = time.Now()
		rec.ScanCount++
		_ = m.saveLocked()
	}
}

// SaveDeviceAnnotation saves alias/notes/group/color/typeOverride under a saved fingerprint.
func (m *Manager) SaveDeviceAnnotation(fpID string, ann models.HostAnnotation) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.data.Networks[fpID]
	if !ok {
		return nil
	}
	if rec.Devices == nil {
		rec.Devices = make(map[string]models.HostAnnotation)
	}
	if prev, exists := rec.Devices[ann.Key]; exists {
		if ann.ObservedName == "" {
			ann.ObservedName = prev.ObservedName
		}
		if ann.UplinkParent == "" && ann.UplinkPort == "" {
			ann.UplinkParent = prev.UplinkParent
			ann.UplinkPort = prev.UplinkPort
		}
	}
	ann.UpdatedAt = time.Now()
	if ann.Alias == "" && ann.Notes == "" && ann.Group == "" && ann.Color == "" && ann.TypeOverride == "" && ann.ObservedName == "" && ann.UplinkParent == "" && ann.UplinkPort == "" {
		delete(rec.Devices, ann.Key)
	} else {
		rec.Devices[ann.Key] = ann
	}
	return m.saveLocked()
}

// ApplyAnnotations merges saved device remarks/colors/types from a matched fingerprint.
func (m *Manager) ApplyAnnotations(fpID string, h *models.Host) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if !m.data.AutoMatch {
		return false
	}
	rec, ok := m.data.Networks[fpID]
	if !ok || len(rec.Devices) == 0 {
		return false
	}
	for _, key := range []string{hostKey(h.MAC, h.IP), "ip:" + strings.TrimSpace(h.IP)} {
		if ann, exists := rec.Devices[key]; exists {
			if ann.Alias != "" {
				h.Alias = ann.Alias
			}
			if ann.Notes != "" {
				h.Notes = ann.Notes
			}
			if ann.Group != "" {
				h.Group = ann.Group
			}
			if ann.Color != "" {
				h.Color = ann.Color
			}
			if ann.TypeOverride != "" {
				h.TypeOverride = ann.TypeOverride
			}
			if ann.ObservedName != "" {
				h.ObservedName = ann.ObservedName
				if strings.TrimSpace(h.Hostname) == "" {
					h.Hostname = ann.ObservedName
					h.NameSource = "remembered"
				}
			}
			if ann.UplinkParent != "" || ann.UplinkPort != "" {
				h.UplinkParent = ann.UplinkParent
				h.UplinkPort = ann.UplinkPort
			}
			return true
		}
	}
	return false
}

// List returns all saved network fingerprints sorted with Kept first, then most recently seen.
func (m *Manager) List() []Record {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Record, 0, len(m.data.Networks))
	for _, r := range m.data.Networks {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Keep != out[j].Keep {
			return out[i].Keep
		}
		return out[i].LastSeen.After(out[j].LastSeen)
	})
	return out
}

// SetKeep toggles whether a fingerprint is protected from ClearUnkept.
func (m *Manager) SetKeep(id string, keep bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.data.Networks[id]
	if !ok {
		return fmt.Errorf("fingerprint %q not found", id)
	}
	rec.Keep = keep
	return m.saveLocked()
}

// Rename updates a saved fingerprint's display name and site notes.
func (m *Manager) Rename(id, name, notes string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.data.Networks[id]
	if !ok {
		return fmt.Errorf("fingerprint %q not found", id)
	}
	rec.Name = strings.TrimSpace(name)
	rec.Notes = strings.TrimSpace(notes)
	return m.saveLocked()
}

// Delete removes one network fingerprint completely.
func (m *Manager) Delete(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.data.Networks, id)
	return m.saveLocked()
}

// ClearUnkept discards all fingerprints NOT marked Keep. Returns count removed.
func (m *Manager) ClearUnkept() (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	removed := 0
	for id, rec := range m.data.Networks {
		if !rec.Keep {
			delete(m.data.Networks, id)
			removed++
		}
	}
	return removed, m.saveLocked()
}

// ClearAll removes all saved fingerprints.
func (m *Manager) ClearAll() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data.Networks = make(map[string]*Record)
	return m.saveLocked()
}

func hostKey(mac, ip string) string {
	norm := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(mac), "-", ":"))
	if norm != "" && norm != "00:00:00:00:00:00" {
		return "mac:" + norm
	}
	return "ip:" + strings.TrimSpace(ip)
}
