package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/probewire/probewire/internal/models"
)

const DefaultProfileID = "default"

type diskState struct {
	Settings           models.AppSettings                          `json:"settings"`
	Profiles           []models.NetworkProfile                     `json:"profiles"`
	Annotations        map[string]models.HostAnnotation            `json:"annotations,omitempty"` // legacy migration field
	ProfileAnnotations map[string]map[string]models.HostAnnotation `json:"profileAnnotations,omitempty"`
	ProfileIPHistory   map[string]map[string]models.IPRecord       `json:"profileIpHistory,omitempty"`
	Snapshots          map[string]models.ScanSummary               `json:"snapshots,omitempty"`
	Baselines          map[string]models.ScanSummary               `json:"baselines,omitempty"`
	ProfileSnapshots   map[string][]models.SavedSnapshot           `json:"profileSnapshots,omitempty"`
	Events             map[string][]models.ChangeEvent             `json:"events,omitempty"`
}

// Store persists app settings, network profiles, per-profile annotations (alias/notes/group/color),
// and optional cross-run scan snapshots & event logs.
type Store struct {
	mu       sync.RWMutex
	path     string
	portable bool
	state    diskState
}

// New opens or initializes the local JSON store.
func New() *Store {
	path, portable := resolvePath()
	s := &Store{
		path:     path,
		portable: portable,
		state:    defaultDiskState(portable),
	}
	s.load()
	return s
}

func defaultDiskState(portable bool) diskState {
	return diskState{
		Settings: models.AppSettings{
			Theme:              "dark",
			Density:            "compact",
			DefaultProfile:     "standard",
			ActiveProfileID:    DefaultProfileID,
			PersistResults:     false,
			PersistEvents:      false,
			PersistAnnotations: true,
			PersistOptions:     true,
			PortableMode:       portable,
			Monitor:            models.DefaultMonitorConfig(),
		},
		Profiles:           []models.NetworkProfile{defaultNetworkProfile()},
		ProfileAnnotations: map[string]map[string]models.HostAnnotation{DefaultProfileID: {}},
		ProfileIPHistory:   map[string]map[string]models.IPRecord{DefaultProfileID: {}},
		Snapshots:          make(map[string]models.ScanSummary),
		Baselines:          make(map[string]models.ScanSummary),
		ProfileSnapshots:   make(map[string][]models.SavedSnapshot),
		Events:             make(map[string][]models.ChangeEvent),
	}
}

func defaultNetworkProfile() models.NetworkProfile {
	return models.NetworkProfile{
		ID:          DefaultProfileID,
		Name:        "Default (Temp)",
		Description: "Temporary workspace for quick one-off scans",
		ScanProfile: "standard",
		PortPreset:  "quick",
		TimeoutMs:   500,
		Retries:     1,
		Concurrency: 96,
		Monitor:     models.DefaultMonitorConfig(),
	}
}

func resolvePath() (string, bool) {
	if exe, err := os.Executable(); err == nil {
		portableFile := filepath.Join(filepath.Dir(exe), "probewire-data.json")
		if _, err := os.Stat(portableFile); err == nil {
			return portableFile, true
		}
	}
	if cfgDir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(cfgDir, "probewire", "state.json"), false
	}
	return "probewire-data.json", true
}

func (s *Store) load() {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	var loaded diskState
	if err := json.Unmarshal(data, &loaded); err != nil {
		return
	}
	s.normalizeState(&loaded)
	s.state = loaded
}

func (s *Store) normalizeState(st *diskState) {
	if st.Settings.Theme == "" {
		st.Settings.Theme = "dark"
	}
	if st.Settings.Density == "" {
		st.Settings.Density = "compact"
	}
	if st.Settings.DefaultProfile == "" {
		st.Settings.DefaultProfile = "standard"
	}
	if st.Settings.ActiveProfileID == "" {
		st.Settings.ActiveProfileID = DefaultProfileID
	}
	if st.Settings.Monitor.IntervalSec <= 0 {
		st.Settings.Monitor = models.DefaultMonitorConfig()
	}
	// Preserve old configs where PersistAnnotations/PersistOptions didn't exist yet (default true).
	if len(st.Profiles) == 0 {
		st.Profiles = []models.NetworkProfile{defaultNetworkProfile()}
		st.Settings.PersistAnnotations = true
		st.Settings.PersistOptions = true
	}
	hasDefault := false
	for _, p := range st.Profiles {
		if p.ID == DefaultProfileID {
			hasDefault = true
			break
		}
	}
	if !hasDefault {
		st.Profiles = append([]models.NetworkProfile{defaultNetworkProfile()}, st.Profiles...)
	}
	if st.ProfileAnnotations == nil {
		st.ProfileAnnotations = make(map[string]map[string]models.HostAnnotation)
	}
	if st.ProfileIPHistory == nil {
		st.ProfileIPHistory = make(map[string]map[string]models.IPRecord)
	}
	// Migrate legacy flat annotations into Default profile.
	if len(st.Annotations) > 0 {
		if st.ProfileAnnotations[DefaultProfileID] == nil {
			st.ProfileAnnotations[DefaultProfileID] = make(map[string]models.HostAnnotation)
		}
		for k, v := range st.Annotations {
			if _, exists := st.ProfileAnnotations[DefaultProfileID][k]; !exists {
				st.ProfileAnnotations[DefaultProfileID][k] = v
			}
		}
		st.Annotations = nil
	}
	if st.Snapshots == nil {
		st.Snapshots = make(map[string]models.ScanSummary)
	}
	if st.Baselines == nil {
		st.Baselines = make(map[string]models.ScanSummary)
	}
	if st.ProfileSnapshots == nil {
		st.ProfileSnapshots = make(map[string][]models.SavedSnapshot)
	}
	if st.Events == nil {
		st.Events = make(map[string][]models.ChangeEvent)
	}
	st.Settings.PortableMode = s.portable
}

func (s *Store) saveLocked() error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	// Atomic temp-file write + rename prevents truncated/corrupt state.json during unexpected crashes.
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return os.WriteFile(s.path, data, 0o644)
	}
	return nil
}

func (s *Store) Path() string        { return s.path }
func (s *Store) Dir() string         { return filepath.Dir(s.path) }
func (s *Store) OUIFilePath() string { return filepath.Join(filepath.Dir(s.path), "oui.tsv") }

func (s *Store) activeProfileLocked() string {
	id := s.state.Settings.ActiveProfileID
	if id == "" {
		return DefaultProfileID
	}
	return id
}

func (s *Store) GetSettings() models.AppSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.Settings
}

func (s *Store) SaveSettings(settings models.AppSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	settings.PortableMode = s.portable
	if settings.ActiveProfileID == "" {
		settings.ActiveProfileID = DefaultProfileID
	}
	s.state.Settings = settings
	return s.saveLocked()
}

// Profiles CRUD
func (s *Store) ListProfiles() []models.NetworkProfile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]models.NetworkProfile, len(s.state.Profiles))
	copy(out, s.state.Profiles)
	return out
}

func (s *Store) GetProfile(id string) (models.NetworkProfile, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.state.Profiles {
		if p.ID == id {
			return p, true
		}
	}
	return defaultNetworkProfile(), false
}

func (s *Store) SaveProfile(p models.NetworkProfile) (models.NetworkProfile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return p, fmt.Errorf("profile name is required")
	}
	if p.ID == "" {
		base := fmt.Sprintf("net-%d", time.Now().UnixNano())
		candidate := base
		for n := 1; ; n++ {
			dup := false
			for _, existing := range s.state.Profiles {
				if existing.ID == candidate {
					dup = true
					break
				}
			}
			if !dup {
				break
			}
			candidate = fmt.Sprintf("%s-%d", base, n)
		}
		p.ID = candidate
	}
	if p.Monitor.IntervalSec <= 0 {
		p.Monitor = models.DefaultMonitorConfig()
	}
	if p.ScanProfile == "" {
		p.ScanProfile = "standard"
	}
	found := false
	for i := range s.state.Profiles {
		if s.state.Profiles[i].ID == p.ID {
			if p.ID == DefaultProfileID {
				p.Name = s.state.Profiles[i].Name
			}
			s.state.Profiles[i] = p
			found = true
			break
		}
	}
	if !found {
		s.state.Profiles = append(s.state.Profiles, p)
	}
	return p, s.saveLocked()
}

func (s *Store) DeleteProfile(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "" || id == DefaultProfileID {
		return fmt.Errorf("the Default profile cannot be deleted")
	}
	next := make([]models.NetworkProfile, 0, len(s.state.Profiles))
	for _, p := range s.state.Profiles {
		if p.ID != id {
			next = append(next, p)
		}
	}
	s.state.Profiles = next
	delete(s.state.ProfileAnnotations, id)
	delete(s.state.ProfileIPHistory, id)
	delete(s.state.Snapshots, id)
	delete(s.state.Baselines, id)
	delete(s.state.ProfileSnapshots, id)
	delete(s.state.Events, id)
	if s.state.Settings.ActiveProfileID == id {
		s.state.Settings.ActiveProfileID = DefaultProfileID
	}
	return s.saveLocked()
}

func (s *Store) SetActiveProfile(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	exists := false
	for _, p := range s.state.Profiles {
		if p.ID == id {
			exists = true
			break
		}
	}
	if !exists {
		return fmt.Errorf("profile %q not found", id)
	}
	s.state.Settings.ActiveProfileID = id
	return s.saveLocked()
}

// CloneProfileData copies device annotations and per-IP history from srcProfileID to dstProfileID
// (used when converting Default (Temp) into a named site profile without losing user labels/colors/types).
func (s *Store) CloneProfileData(srcProfileID, dstProfileID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if srcProfileID == "" {
		srcProfileID = DefaultProfileID
	}
	if dstProfileID == "" || dstProfileID == srcProfileID {
		return nil
	}
	if srcAnn := s.state.ProfileAnnotations[srcProfileID]; len(srcAnn) > 0 {
		if s.state.ProfileAnnotations[dstProfileID] == nil {
			s.state.ProfileAnnotations[dstProfileID] = make(map[string]models.HostAnnotation, len(srcAnn))
		}
		for k, v := range srcAnn {
			s.state.ProfileAnnotations[dstProfileID][k] = v
		}
	}
	if srcHist := s.state.ProfileIPHistory[srcProfileID]; len(srcHist) > 0 {
		if s.state.ProfileIPHistory[dstProfileID] == nil {
			s.state.ProfileIPHistory[dstProfileID] = make(map[string]models.IPRecord, len(srcHist))
		}
		for ip, rec := range srcHist {
			cp := rec
			cp.History = append([]models.IPDeviceEntry(nil), rec.History...)
			s.state.ProfileIPHistory[dstProfileID][ip] = cp
		}
	}
	return s.saveLocked()
}

// HostKey chooses normalized MAC (stable across DHCP leases) when valid, otherwise IP.
func HostKey(mac, ip string) string {
	m := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(mac), "-", ":"))
	if m != "" && m != "00:00:00:00:00:00" {
		return "mac:" + m
	}
	return "ip:" + strings.TrimSpace(ip)
}

func (s *Store) SaveAnnotation(ann models.HostAnnotation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.state.Settings.PersistAnnotations {
		return nil
	}
	pid := s.activeProfileLocked()
	if s.state.ProfileAnnotations[pid] == nil {
		s.state.ProfileAnnotations[pid] = make(map[string]models.HostAnnotation)
	}
	ann.Key = strings.TrimSpace(ann.Key)
	if ann.Key == "" {
		return nil
	}
	ann.UpdatedAt = time.Now()
	if prev, ok := s.state.ProfileAnnotations[pid][ann.Key]; ok {
		if ann.VendorOverride == "" {
			ann.VendorOverride = prev.VendorOverride
		}
		if ann.ObservedName == "" {
			ann.ObservedName = prev.ObservedName
		}
		if ann.UplinkParent == "" && ann.UplinkPort == "" {
			ann.UplinkParent = prev.UplinkParent
			ann.UplinkPort = prev.UplinkPort
		}
		if !ann.Parked && ann.ParkedNote == "" {
			ann.Parked = prev.Parked
			ann.ParkedAt = prev.ParkedAt
			ann.ParkedNote = prev.ParkedNote
			ann.NotifyOnReturn = prev.NotifyOnReturn
		}
		if !ann.Hopping {
			ann.Hopping = prev.Hopping
		}
		if !ann.IgnoreReliability {
			ann.IgnoreReliability = prev.IgnoreReliability
		}
	}
	if ann.Alias == "" && ann.Notes == "" && ann.Group == "" && ann.Color == "" && ann.TypeOverride == "" && ann.VendorOverride == "" && ann.ObservedName == "" && ann.UplinkParent == "" && ann.UplinkPort == "" && !ann.Parked && !ann.Hopping && !ann.IgnoreReliability {
		delete(s.state.ProfileAnnotations[pid], ann.Key)
	} else {
		s.state.ProfileAnnotations[pid][ann.Key] = ann
	}
	return s.saveLocked()
}

// SetHostHopping marks or unmarks a device as a hopping/transient device (HOP — e.g. visitor
// phones or laptops coming and going on DHCP) so Watch stays quiet and Set Baseline skips it.
func (s *Store) SetHostHopping(mac, ip string, hopping bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	pid := s.activeProfileLocked()
	if s.state.ProfileAnnotations[pid] == nil {
		s.state.ProfileAnnotations[pid] = make(map[string]models.HostAnnotation)
	}
	key := HostKey(mac, ip)
	if key == "" {
		return nil
	}
	ann := s.state.ProfileAnnotations[pid][key]
	ann.Key = key
	ann.Hopping = hopping
	ann.UpdatedAt = time.Now()
	if ann.Alias == "" && ann.Notes == "" && ann.Group == "" && ann.Color == "" && ann.TypeOverride == "" && ann.VendorOverride == "" && ann.ObservedName == "" && ann.UplinkParent == "" && ann.UplinkPort == "" && !ann.Parked && !ann.Hopping && !ann.IgnoreReliability {
		delete(s.state.ProfileAnnotations[pid], key)
	} else {
		s.state.ProfileAnnotations[pid][key] = ann
	}
	return s.saveLocked()
}

// SetHostIgnoreReliability disables or re-enables Watch reliability tracking & % indicator for one device.
func (s *Store) SetHostIgnoreReliability(mac, ip string, ignore bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	pid := s.activeProfileLocked()
	if s.state.ProfileAnnotations[pid] == nil {
		s.state.ProfileAnnotations[pid] = make(map[string]models.HostAnnotation)
	}
	key := HostKey(mac, ip)
	if key == "" {
		return nil
	}
	ann := s.state.ProfileAnnotations[pid][key]
	ann.Key = key
	ann.IgnoreReliability = ignore
	ann.UpdatedAt = time.Now()
	if ann.Alias == "" && ann.Notes == "" && ann.Group == "" && ann.Color == "" && ann.TypeOverride == "" && ann.VendorOverride == "" && ann.ObservedName == "" && ann.UplinkParent == "" && ann.UplinkPort == "" && !ann.Parked && !ann.Hopping && !ann.IgnoreReliability {
		delete(s.state.ProfileAnnotations[pid], key)
	} else {
		s.state.ProfileAnnotations[pid][key] = ann
	}
	return s.saveLocked()
}

// SetHostVendorOverride saves a user-confirmed hardware vendor name for one device
// (or clears it when vendor is empty to revert to automatic embedded IEEE OUI lookup).
func (s *Store) SetHostVendorOverride(mac, ip, vendor string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	pid := s.activeProfileLocked()
	if s.state.ProfileAnnotations[pid] == nil {
		s.state.ProfileAnnotations[pid] = make(map[string]models.HostAnnotation)
	}
	key := HostKey(mac, ip)
	if key == "" {
		return nil
	}
	ann := s.state.ProfileAnnotations[pid][key]
	ann.Key = key
	ann.VendorOverride = strings.TrimSpace(vendor)
	ann.UpdatedAt = time.Now()
	if ann.Alias == "" && ann.Notes == "" && ann.Group == "" && ann.Color == "" && ann.TypeOverride == "" && ann.VendorOverride == "" && ann.ObservedName == "" && ann.UplinkParent == "" && ann.UplinkPort == "" && !ann.Parked && !ann.Hopping && !ann.IgnoreReliability {
		delete(s.state.ProfileAnnotations[pid], key)
	} else {
		s.state.ProfileAnnotations[pid][key] = ann
	}
	return s.saveLocked()
}

// SetHostParked marks or unmarks a known device as temporarily removed (TEMP/parked)
// without wiping its alias, color, group, notes, custom type, or uplink.
func (s *Store) SetHostParked(mac, ip string, parked bool, note string, notifyOnReturn bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	pid := s.activeProfileLocked()
	if s.state.ProfileAnnotations[pid] == nil {
		s.state.ProfileAnnotations[pid] = make(map[string]models.HostAnnotation)
	}
	key := HostKey(mac, ip)
	if key == "" {
		return nil
	}
	ann := s.state.ProfileAnnotations[pid][key]
	ann.Key = key
	ann.Parked = parked
	if parked {
		ann.ParkedAt = time.Now()
		ann.ParkedNote = strings.TrimSpace(note)
		ann.NotifyOnReturn = notifyOnReturn
	} else {
		ann.ParkedAt = time.Time{}
		ann.ParkedNote = ""
		ann.NotifyOnReturn = false
	}
	ann.UpdatedAt = time.Now()
	if ann.Alias == "" && ann.Notes == "" && ann.Group == "" && ann.Color == "" && ann.TypeOverride == "" && ann.VendorOverride == "" && ann.ObservedName == "" && ann.UplinkParent == "" && ann.UplinkPort == "" && !ann.Parked && !ann.Hopping && !ann.IgnoreReliability {
		delete(s.state.ProfileAnnotations[pid], key)
	} else {
		s.state.ProfileAnnotations[pid][key] = ann
	}
	return s.saveLocked()
}

// RecordIPDevices records observed MAC->IP associations into the active profile's per-IP history
// (capped at maxEntries per IP, default 12) so shared/test bench IPs keep a lightweight audit trail.
func (s *Store) RecordIPDevices(hosts []models.Host, maxEntries int) int {
	if maxEntries <= 0 {
		maxEntries = 12
	}
	if maxEntries > 50 {
		maxEntries = 50
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	pid := s.activeProfileLocked()
	if s.state.ProfileIPHistory[pid] == nil {
		s.state.ProfileIPHistory[pid] = make(map[string]models.IPRecord)
	}
	now := time.Now()
	changed := 0
	for _, h := range hosts {
		ip := strings.TrimSpace(h.IP)
		mac := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(h.MAC), "-", ":"))
		if ip == "" || mac == "" || mac == "00:00:00:00:00:00" {
			continue
		}
		name := strings.TrimSpace(h.Alias)
		if name == "" {
			name = strings.TrimSpace(h.Hostname)
		}
		rec := s.state.ProfileIPHistory[pid][ip]
		rec.IP = ip
		idx := -1
		for i := range rec.History {
			if strings.EqualFold(rec.History[i].MAC, mac) {
				idx = i
				break
			}
		}
		if idx >= 0 {
			e := rec.History[idx]
			e.LastSeen = now
			e.Count++
			if h.Vendor != "" && h.Vendor != "Unknown" {
				e.Vendor = h.Vendor
			}
			if name != "" {
				e.Name = name
			}
			// Move updated entry to front (most recent first).
			rec.History = append(rec.History[:idx], rec.History[idx+1:]...)
			rec.History = append([]models.IPDeviceEntry{e}, rec.History...)
		} else {
			entry := models.IPDeviceEntry{
				MAC:       mac,
				Vendor:    h.Vendor,
				Name:      name,
				FirstSeen: now,
				LastSeen:  now,
				Count:     1,
			}
			rec.History = append([]models.IPDeviceEntry{entry}, rec.History...)
			if len(rec.History) > maxEntries {
				rec.History = rec.History[:maxEntries]
			}
		}
		s.state.ProfileIPHistory[pid][ip] = rec
		changed++
	}
	if changed > 0 {
		_ = s.saveLocked()
	}
	return changed
}

// GetIPRecord returns the device history and shared/test flag for an IP in the active profile.
func (s *Store) GetIPRecord(ip string) (models.IPRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	pid := s.activeProfileLocked()
	m := s.state.ProfileIPHistory[pid]
	if m == nil {
		return models.IPRecord{IP: strings.TrimSpace(ip)}, false
	}
	rec, ok := m[strings.TrimSpace(ip)]
	if !ok {
		return models.IPRecord{IP: strings.TrimSpace(ip)}, false
	}
	rec.History = append([]models.IPDeviceEntry(nil), rec.History...)
	return rec, true
}

// SetIPShared marks or unmarks an IPv4 address as a Shared / Test / Bench IP in the active profile.
func (s *Store) SetIPShared(ip string, shared bool, label string) error {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	pid := s.activeProfileLocked()
	if s.state.ProfileIPHistory[pid] == nil {
		s.state.ProfileIPHistory[pid] = make(map[string]models.IPRecord)
	}
	rec := s.state.ProfileIPHistory[pid][ip]
	rec.IP = ip
	rec.Shared = shared
	if shared {
		rec.Label = strings.TrimSpace(label)
	} else {
		rec.Label = ""
	}
	if !rec.Shared && len(rec.History) == 0 {
		delete(s.state.ProfileIPHistory[pid], ip)
	} else {
		s.state.ProfileIPHistory[pid][ip] = rec
	}
	return s.saveLocked()
}

// ClearIPHistory clears recorded MAC history for an IP (preserving Shared flag if set).
func (s *Store) ClearIPHistory(ip string) error {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	pid := s.activeProfileLocked()
	m := s.state.ProfileIPHistory[pid]
	if m == nil {
		return nil
	}
	rec, ok := m[ip]
	if !ok {
		return nil
	}
	rec.History = nil
	if !rec.Shared {
		delete(m, ip)
	} else {
		m[ip] = rec
	}
	return s.saveLocked()
}

// SetHostUplink persists a manual "Connected To / Port" topology link for a device
// without overwriting its existing alias, notes, color, or type override.
func (s *Store) SetHostUplink(mac, ip, parent, port string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	pid := s.activeProfileLocked()
	if s.state.ProfileAnnotations[pid] == nil {
		s.state.ProfileAnnotations[pid] = make(map[string]models.HostAnnotation)
	}
	key := HostKey(mac, ip)
	if key == "" {
		return nil
	}
	ann := s.state.ProfileAnnotations[pid][key]
	ann.Key = key
	ann.UplinkParent = strings.TrimSpace(parent)
	ann.UplinkPort = strings.TrimSpace(port)
	ann.UpdatedAt = time.Now()
	if ann.Alias == "" && ann.Notes == "" && ann.Group == "" && ann.Color == "" && ann.TypeOverride == "" && ann.VendorOverride == "" && ann.ObservedName == "" && ann.UplinkParent == "" && ann.UplinkPort == "" && !ann.Parked && !ann.Hopping && !ann.IgnoreReliability {
		delete(s.state.ProfileAnnotations[pid], key)
	} else {
		s.state.ProfileAnnotations[pid][key] = ann
	}
	return s.saveLocked()
}

// RememberObservedNames persists newly discovered non-empty device hostnames per MAC/IP
// (separate from user Aliases) so sleeping phones & IoT devices stay labeled when silent.
func (s *Store) RememberObservedNames(hosts []models.Host) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	pid := s.activeProfileLocked()
	if s.state.ProfileAnnotations[pid] == nil {
		s.state.ProfileAnnotations[pid] = make(map[string]models.HostAnnotation)
	}
	changed := 0
	for _, h := range hosts {
		name := strings.TrimSpace(h.Hostname)
		if name == "" || name == h.IP || h.NameSource == "remembered" || h.NameSource == "" {
			continue
		}
		key := HostKey(h.MAC, h.IP)
		if key == "" {
			continue
		}
		ann := s.state.ProfileAnnotations[pid][key]
		if ann.ObservedName == name {
			continue
		}
		ann.Key = key
		ann.ObservedName = name
		ann.UpdatedAt = time.Now()
		s.state.ProfileAnnotations[pid][key] = ann
		changed++
	}
	if changed > 0 {
		_ = s.saveLocked()
	}
	return changed
}

func (s *Store) ApplyAnnotation(h *models.Host) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	pid := s.activeProfileLocked()
	if ipm := s.state.ProfileIPHistory[pid]; ipm != nil {
		if rec, ok := ipm[strings.TrimSpace(h.IP)]; ok {
			h.SharedIP = rec.Shared
			h.IPHistoryCount = len(rec.History)
		}
	}
	m := s.state.ProfileAnnotations[pid]
	if m == nil {
		return
	}
	for _, key := range []string{HostKey(h.MAC, h.IP), "ip:" + strings.TrimSpace(h.IP)} {
		if ann, ok := m[key]; ok {
			h.Alias = ann.Alias
			h.Notes = ann.Notes
			h.Group = ann.Group
			h.Color = ann.Color
			h.TypeOverride = ann.TypeOverride
			h.VendorOverride = ann.VendorOverride
			if strings.TrimSpace(ann.VendorOverride) != "" {
				h.Vendor = strings.TrimSpace(ann.VendorOverride)
			}
			h.ObservedName = ann.ObservedName
			h.UplinkParent = ann.UplinkParent
			h.UplinkPort = ann.UplinkPort
			h.Parked = ann.Parked
			h.ParkedNote = ann.ParkedNote
			h.NotifyOnReturn = ann.NotifyOnReturn
			h.Hopping = ann.Hopping
			h.IgnoreReliability = ann.IgnoreReliability
			if strings.TrimSpace(h.Hostname) == "" && strings.TrimSpace(ann.ObservedName) != "" {
				h.Hostname = ann.ObservedName
				h.NameSource = "remembered"
			}
			return
		}
	}
}

func (s *Store) profilePersistsSnapshotLocked(profileID string) bool {
	if s.state.Settings.PersistResults {
		return true
	}
	for _, p := range s.state.Profiles {
		if p.ID == profileID && p.LoadLastOnStartup {
			return true
		}
	}
	return false
}

// Optional cross-run snapshot & event persistence
func (s *Store) SaveSnapshot(profileID string, summary models.ScanSummary) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if profileID == "" {
		profileID = s.activeProfileLocked()
	}
	// Always update lightweight profile metadata (last scan time / host count).
	for i := range s.state.Profiles {
		if s.state.Profiles[i].ID == profileID {
			s.state.Profiles[i].LastScanAt = summary.FinishedAt
			s.state.Profiles[i].HostCount = len(summary.Hosts)
			break
		}
	}
	if s.profilePersistsSnapshotLocked(profileID) {
		s.state.Snapshots[profileID] = summary
	}
	return s.saveLocked()
}

func (s *Store) LoadSnapshot(profileID string) (models.ScanSummary, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if profileID == "" {
		profileID = s.activeProfileLocked()
	}
	if !s.profilePersistsSnapshotLocked(profileID) {
		return models.ScanSummary{}, false
	}
	snap, ok := s.state.Snapshots[profileID]
	if !ok || len(snap.Hosts) == 0 {
		return models.ScanSummary{}, false
	}
	// Deep-copy Hosts slice so callers applying annotations never mutate stored snapshots directly.
	snap.Hosts = append([]models.Host(nil), snap.Hosts...)
	return snap, true
}

func (s *Store) SaveEvents(profileID string, events []models.ChangeEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.state.Settings.PersistEvents {
		return nil
	}
	if profileID == "" {
		profileID = s.activeProfileLocked()
	}
	s.state.Events[profileID] = events
	return s.saveLocked()
}

func (s *Store) LoadEvents(profileID string) []models.ChangeEvent {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.state.Settings.PersistEvents {
		return nil
	}
	if profileID == "" {
		profileID = s.activeProfileLocked()
	}
	out := make([]models.ChangeEvent, len(s.state.Events[profileID]))
	copy(out, s.state.Events[profileID])
	return out
}

// SaveBaseline stores the authoritative per-profile Baseline (only changed by Set Baseline
// or explicit Snapshot -> Baseline promotion). Always persisted to disk.
func (s *Store) SaveBaseline(profileID string, summary models.ScanSummary) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if profileID == "" {
		profileID = s.activeProfileLocked()
	}
	if s.state.Baselines == nil {
		s.state.Baselines = make(map[string]models.ScanSummary)
	}
	cp := summary
	cp.Hosts = append([]models.Host(nil), summary.Hosts...)
	if cp.FinishedAt.IsZero() {
		cp.FinishedAt = time.Now()
	}
	cp.FoundHosts = len(cp.Hosts)
	s.state.Baselines[profileID] = cp
	return s.saveLocked()
}

// LoadBaseline returns the authoritative per-profile Baseline (deep-copied Hosts slice).
func (s *Store) LoadBaseline(profileID string) (models.ScanSummary, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if profileID == "" {
		profileID = s.activeProfileLocked()
	}
	b, ok := s.state.Baselines[profileID]
	if !ok || len(b.Hosts) == 0 {
		return models.ScanSummary{}, false
	}
	b.Hosts = append([]models.Host(nil), b.Hosts...)
	return b, true
}

// BaselineKeySet returns normalized HostKey entries present in the profile's authoritative Baseline.
func (s *Store) BaselineKeySet(profileID string) map[string]bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if profileID == "" {
		profileID = s.activeProfileLocked()
	}
	b, ok := s.state.Baselines[profileID]
	if !ok || len(b.Hosts) == 0 {
		return nil
	}
	keys := make(map[string]bool, len(b.Hosts))
	for _, h := range b.Hosts {
		k := HostKey(h.MAC, h.IP)
		if k != "" {
			keys[k] = true
		}
	}
	return keys
}

// IsHostInBaseline checks whether a host (matched by normalized MAC, or IP when no MAC) is in Baseline.
func (s *Store) IsHostInBaseline(profileID, mac, ip string) bool {
	keys := s.BaselineKeySet(profileID)
	if len(keys) == 0 {
		return false
	}
	return keys[HostKey(mac, ip)]
}

// AddHostToBaseline incrementally inserts or updates a single device in the profile's Baseline
// without replacing other baseline devices.
func (s *Store) AddHostToBaseline(profileID string, h models.Host) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if profileID == "" {
		profileID = s.activeProfileLocked()
	}
	if s.state.Baselines == nil {
		s.state.Baselines = make(map[string]models.ScanSummary)
	}
	key := HostKey(h.MAC, h.IP)
	if key == "" {
		return fmt.Errorf("invalid host key")
	}
	h.InBaseline = true
	h.Hopping = false
	h.Parked = false
	h.MonitorState = "baseline"
	h.MissedCount = 0
	h.LastChange = ""

	b := s.state.Baselines[profileID]
	replaced := false
	for i := range b.Hosts {
		if HostKey(b.Hosts[i].MAC, b.Hosts[i].IP) == key {
			b.Hosts[i] = h
			replaced = true
			break
		}
	}
	if !replaced {
		b.Hosts = append(b.Hosts, h)
	}
	b.FoundHosts = len(b.Hosts)
	if b.FinishedAt.IsZero() {
		b.FinishedAt = time.Now()
	}
	s.state.Baselines[profileID] = b
	return s.saveLocked()
}

// RemoveHostFromBaseline removes a single device from the profile's Baseline without affecting others.
func (s *Store) RemoveHostFromBaseline(profileID, mac, ip string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if profileID == "" {
		profileID = s.activeProfileLocked()
	}
	b, ok := s.state.Baselines[profileID]
	if !ok || len(b.Hosts) == 0 {
		return nil
	}
	target := HostKey(mac, ip)
	next := make([]models.Host, 0, len(b.Hosts))
	for _, h := range b.Hosts {
		if HostKey(h.MAC, h.IP) != target {
			next = append(next, h)
		}
	}
	if len(next) == 0 {
		delete(s.state.Baselines, profileID)
	} else {
		b.Hosts = next
		b.FoundHosts = len(next)
		s.state.Baselines[profileID] = b
	}
	return s.saveLocked()
}

// SaveNamedSnapshot stores an on-demand named snapshot for targeted comparison against Baseline
// without modifying the profile's Baseline. Keeps up to 30 newest snapshots per profile.
func (s *Store) SaveNamedSnapshot(profileID, name, note string, summary models.ScanSummary) (models.SavedSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if profileID == "" {
		profileID = s.activeProfileLocked()
	}
	if len(summary.Hosts) == 0 {
		return models.SavedSnapshot{}, fmt.Errorf("no hosts to save in snapshot")
	}
	now := time.Now()
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Snapshot " + now.Format("2006-01-02 15:04")
	}
	baseID := fmt.Sprintf("snap-%d", now.UnixNano())
	if s.state.ProfileSnapshots == nil {
		s.state.ProfileSnapshots = make(map[string][]models.SavedSnapshot)
	}
	cp := summary
	cp.Hosts = append([]models.Host(nil), summary.Hosts...)
	cp.FoundHosts = len(cp.Hosts)
	if cp.FinishedAt.IsZero() {
		cp.FinishedAt = now
	}
	cidr := cp.CIDR
	if cidr == "" {
		cidr = cp.Targets
	}
	rec := models.SavedSnapshot{
		ID:        baseID,
		Name:      name,
		Note:      strings.TrimSpace(note),
		CreatedAt: now,
		HostCount: len(cp.Hosts),
		CIDR:      cidr,
		Summary:   cp,
	}
	list := append([]models.SavedSnapshot{rec}, s.state.ProfileSnapshots[profileID]...)
	if len(list) > 30 {
		list = list[:30]
	}
	s.state.ProfileSnapshots[profileID] = list
	if err := s.saveLocked(); err != nil {
		return models.SavedSnapshot{}, err
	}
	return rec, nil
}

// ListNamedSnapshots returns saved snapshots for profileID (newest first).
func (s *Store) ListNamedSnapshots(profileID string) []models.SavedSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if profileID == "" {
		profileID = s.activeProfileLocked()
	}
	src := s.state.ProfileSnapshots[profileID]
	out := make([]models.SavedSnapshot, len(src))
	for i, sn := range src {
		sn.Summary.Hosts = append([]models.Host(nil), sn.Summary.Hosts...)
		out[i] = sn
	}
	return out
}

// GetNamedSnapshot fetches one saved snapshot by ID for profileID.
func (s *Store) GetNamedSnapshot(profileID, snapID string) (models.SavedSnapshot, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if profileID == "" {
		profileID = s.activeProfileLocked()
	}
	for _, sn := range s.state.ProfileSnapshots[profileID] {
		if sn.ID == snapID {
			sn.Summary.Hosts = append([]models.Host(nil), sn.Summary.Hosts...)
			return sn, true
		}
	}
	return models.SavedSnapshot{}, false
}

// RenameNamedSnapshot updates the name and note of a saved snapshot.
func (s *Store) RenameNamedSnapshot(profileID, snapID, name, note string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if profileID == "" {
		profileID = s.activeProfileLocked()
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("snapshot name is required")
	}
	list := s.state.ProfileSnapshots[profileID]
	for i := range list {
		if list[i].ID == snapID {
			list[i].Name = name
			list[i].Note = strings.TrimSpace(note)
			return s.saveLocked()
		}
	}
	return fmt.Errorf("snapshot not found")
}

// DeleteNamedSnapshot deletes a saved snapshot by ID.
func (s *Store) DeleteNamedSnapshot(profileID, snapID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if profileID == "" {
		profileID = s.activeProfileLocked()
	}
	src := s.state.ProfileSnapshots[profileID]
	next := make([]models.SavedSnapshot, 0, len(src))
	for _, sn := range src {
		if sn.ID != snapID {
			next = append(next, sn)
		}
	}
	s.state.ProfileSnapshots[profileID] = next
	return s.saveLocked()
}

// PromoteSnapshotToBaseline overwrites the profile's authoritative Baseline with a saved snapshot.
func (s *Store) PromoteSnapshotToBaseline(profileID, snapID string) (models.ScanSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if profileID == "" {
		profileID = s.activeProfileLocked()
	}
	for _, sn := range s.state.ProfileSnapshots[profileID] {
		if sn.ID == snapID {
			cp := sn.Summary
			cp.Hosts = append([]models.Host(nil), sn.Summary.Hosts...)
			cp.FoundHosts = len(cp.Hosts)
			if s.state.Baselines == nil {
				s.state.Baselines = make(map[string]models.ScanSummary)
			}
			s.state.Baselines[profileID] = cp
			return cp, s.saveLocked()
		}
	}
	return models.ScanSummary{}, fmt.Errorf("snapshot not found")
}

func (s *Store) ClearSavedResults() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Snapshots = make(map[string]models.ScanSummary)
	s.state.Events = make(map[string][]models.ChangeEvent)
	return s.saveLocked()
}

func (s *Store) ResetAllSettings() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = defaultDiskState(s.portable)
	return s.saveLocked()
}

func (s *Store) ExportBackupJSON() ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return json.MarshalIndent(s.state, "", "  ")
}

func (s *Store) ImportBackupJSON(data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var loaded diskState
	if err := json.Unmarshal(data, &loaded); err != nil {
		return fmt.Errorf("invalid backup JSON: %w", err)
	}
	s.normalizeState(&loaded)
	s.state = loaded
	return s.saveLocked()
}
