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
	Snapshots          map[string]models.ScanSummary               `json:"snapshots,omitempty"`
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
		Snapshots:          make(map[string]models.ScanSummary),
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
	if st.Events == nil {
		st.Events = make(map[string][]models.ChangeEvent)
	}
	st.Settings.PortableMode = s.portable
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0o644)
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
		p.ID = fmt.Sprintf("net-%d", time.Now().UnixMilli())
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
	delete(s.state.Snapshots, id)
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

// HostKey chooses MAC (stable across DHCP leases) when valid, otherwise IP.
func HostKey(mac, ip string) string {
	m := strings.ToUpper(strings.TrimSpace(mac))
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
		if ann.ObservedName == "" {
			ann.ObservedName = prev.ObservedName
		}
		if ann.UplinkParent == "" && ann.UplinkPort == "" {
			ann.UplinkParent = prev.UplinkParent
			ann.UplinkPort = prev.UplinkPort
		}
	}
	if ann.Alias == "" && ann.Notes == "" && ann.Group == "" && ann.Color == "" && ann.TypeOverride == "" && ann.ObservedName == "" && ann.UplinkParent == "" && ann.UplinkPort == "" {
		delete(s.state.ProfileAnnotations[pid], ann.Key)
	} else {
		s.state.ProfileAnnotations[pid][ann.Key] = ann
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
	if ann.Alias == "" && ann.Notes == "" && ann.Group == "" && ann.Color == "" && ann.TypeOverride == "" && ann.ObservedName == "" && ann.UplinkParent == "" && ann.UplinkPort == "" {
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
	m := s.state.ProfileAnnotations[pid]
	if m == nil {
		return
	}
	for _, key := range []string{HostKey(h.MAC, h.IP), "ip:" + h.IP} {
		if ann, ok := m[key]; ok {
			h.Alias = ann.Alias
			h.Notes = ann.Notes
			h.Group = ann.Group
			h.Color = ann.Color
			h.TypeOverride = ann.TypeOverride
			h.ObservedName = ann.ObservedName
			h.UplinkParent = ann.UplinkParent
			h.UplinkPort = ann.UplinkPort
			if strings.TrimSpace(h.Hostname) == "" && strings.TrimSpace(ann.ObservedName) != "" {
				h.Hostname = ann.ObservedName
				h.NameSource = "remembered"
			}
			return
		}
	}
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
	if s.state.Settings.PersistResults {
		s.state.Snapshots[profileID] = summary
	}
	return s.saveLocked()
}

func (s *Store) LoadSnapshot(profileID string) (models.ScanSummary, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.state.Settings.PersistResults {
		return models.ScanSummary{}, false
	}
	if profileID == "" {
		profileID = s.activeProfileLocked()
	}
	snap, ok := s.state.Snapshots[profileID]
	return snap, ok && len(snap.Hosts) > 0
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
