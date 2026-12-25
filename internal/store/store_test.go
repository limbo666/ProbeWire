package store

import (
	"path/filepath"
	"testing"

	"github.com/probewire/probewire/internal/models"
)

func TestProfileIsolationAndOptInPersistence(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "state.json")
	s := &Store{
		path:  tmp,
		state: defaultDiskState(true),
	}

	// Default: PersistResults is OFF, so snapshots do not reload.
	_ = s.SaveSnapshot(DefaultProfileID, models.ScanSummary{
		Hosts: []models.Host{{IP: "192.168.1.1", MAC: "AA:AA:AA:00:00:01"}},
	})
	if _, ok := s.LoadSnapshot(DefaultProfileID); ok {
		t.Fatal("expected snapshot load to be disabled when PersistResults is false")
	}

	// Enable PersistResults and create a second site profile.
	settings := s.GetSettings()
	settings.PersistResults = true
	if err := s.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	home, err := s.SaveProfile(models.NetworkProfile{Name: "Home LAN", Targets: "192.168.1.0/24"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetActiveProfile(home.ID); err != nil {
		t.Fatal(err)
	}
	// Save color annotation on Home profile.
	if err := s.SaveAnnotation(models.HostAnnotation{
		Key:   HostKey("AA:AA:AA:00:00:01", "192.168.1.1"),
		Alias: "Main Router",
		Color: "blue",
	}); err != nil {
		t.Fatal(err)
	}
	hHome := models.Host{IP: "192.168.1.1", MAC: "AA:AA:AA:00:00:01"}
	s.ApplyAnnotation(&hHome)
	if hHome.Color != "blue" || hHome.Alias != "Main Router" {
		t.Fatalf("expected blue / Main Router on Home profile, got %+v", hHome)
	}

	// Switch back to Default profile: annotation must NOT leak across profiles.
	_ = s.SetActiveProfile(DefaultProfileID)
	hDef := models.Host{IP: "192.168.1.1", MAC: "AA:AA:AA:00:00:01"}
	s.ApplyAnnotation(&hDef)
	if hDef.Color != "" || hDef.Alias != "" {
		t.Fatalf("expected isolated empty annotation on Default profile, got %+v", hDef)
	}
}
