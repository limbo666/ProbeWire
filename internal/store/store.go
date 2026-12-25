package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/probewire/probewire/internal/models"
)

type diskState struct {
	Settings    models.AppSettings               `json:"settings"`
	Annotations map[string]models.HostAnnotation `json:"annotations"`
}

// Store persists app settings and per-host user annotations (aliases, notes, groups).
// Supports portable mode: if probewire-data.json sits beside the executable, it is used.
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
		state: diskState{
			Settings: models.AppSettings{
				Theme:          "dark",
				Density:        "compact",
				DefaultProfile: "standard",
				PortableMode:   portable,
			},
			Annotations: make(map[string]models.HostAnnotation),
		},
	}
	s.load()
	return s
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
	if loaded.Annotations == nil {
		loaded.Annotations = make(map[string]models.HostAnnotation)
	}
	if loaded.Settings.Theme == "" {
		loaded.Settings.Theme = "dark"
	}
	if loaded.Settings.Density == "" {
		loaded.Settings.Density = "compact"
	}
	if loaded.Settings.DefaultProfile == "" {
		loaded.Settings.DefaultProfile = "standard"
	}
	loaded.Settings.PortableMode = s.portable
	s.state = loaded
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

// Path returns the active state file location.
func (s *Store) Path() string {
	return s.path
}

// OUIFilePath returns the local updatable OUI override file path beside state.json.
func (s *Store) OUIFilePath() string {
	return filepath.Join(filepath.Dir(s.path), "oui.tsv")
}

// GetSettings returns a copy of persisted settings.
func (s *Store) GetSettings() models.AppSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.Settings
}

// SaveSettings updates persisted settings.
func (s *Store) SaveSettings(settings models.AppSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	settings.PortableMode = s.portable
	s.state.Settings = settings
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

// SaveAnnotation persists alias, notes, group, or type override for a device.
func (s *Store) SaveAnnotation(ann models.HostAnnotation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ann.Key = strings.TrimSpace(ann.Key)
	if ann.Key == "" {
		return nil
	}
	ann.UpdatedAt = time.Now()
	if ann.Alias == "" && ann.Notes == "" && ann.Group == "" && ann.TypeOverride == "" {
		delete(s.state.Annotations, ann.Key)
	} else {
		s.state.Annotations[ann.Key] = ann
	}
	return s.saveLocked()
}

// ApplyAnnotation merges any saved annotation onto a discovered host.
func (s *Store) ApplyAnnotation(h *models.Host) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, key := range []string{HostKey(h.MAC, h.IP), "ip:" + h.IP} {
		if ann, ok := s.state.Annotations[key]; ok {
			h.Alias = ann.Alias
			h.Notes = ann.Notes
			h.Group = ann.Group
			h.TypeOverride = ann.TypeOverride
			return
		}
	}
}

// ListAnnotations returns all saved host annotations.
func (s *Store) ListAnnotations() []models.HostAnnotation {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]models.HostAnnotation, 0, len(s.state.Annotations))
	for _, v := range s.state.Annotations {
		out = append(out, v)
	}
	return out
}
