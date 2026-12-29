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

func TestAnnotationSurvivesRestartAndRediscoveryOnNewIP(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "state.json")
	s := &Store{
		path:  tmp,
		state: defaultDiskState(true),
	}
	// Save custom alias, color, custom type, group, notes, and uplink with dash-formatted MAC.
	if err := s.SaveAnnotation(models.HostAnnotation{
		Key:          HostKey("aa-bb-cc-11-22-33", "192.168.1.40"),
		Alias:        "Patio Camera",
		Notes:        "PoE port 4",
		Group:        "CCTV",
		Color:        "teal",
		TypeOverride: "camera",
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetHostUplink("AA:BB:CC:11:22:33", "192.168.1.40", "192.168.1.2", "Port 4"); err != nil {
		t.Fatal(err)
	}
	// Trigger RememberObservedNames (must never wipe custom user fields).
	s.RememberObservedNames([]models.Host{{
		IP:         "192.168.1.40",
		MAC:        "AA:BB:CC:11:22:33",
		Hostname:   "IPC-4421",
		NameSource: "mdns",
	}})

	// Simulate full program restart by loading a fresh Store instance from disk.
	reloaded := &Store{
		path:  tmp,
		state: defaultDiskState(true),
	}
	reloaded.load()

	// Simulate device gone for weeks and rediscovered later on a NEW DHCP IP with empty fields.
	rediscovered := models.Host{IP: "192.168.1.188", MAC: "AA:BB:CC:11:22:33"}
	reloaded.ApplyAnnotation(&rediscovered)

	if rediscovered.Alias != "Patio Camera" ||
		rediscovered.Color != "teal" ||
		rediscovered.TypeOverride != "camera" ||
		rediscovered.Group != "CCTV" ||
		rediscovered.Notes != "PoE port 4" ||
		rediscovered.UplinkParent != "192.168.1.2" ||
		rediscovered.UplinkPort != "Port 4" ||
		rediscovered.ObservedName != "IPC-4421" ||
		rediscovered.Hostname != "IPC-4421" {
		t.Fatalf("customized values did not survive restart/rediscovery: %+v", rediscovered)
	}
}

func TestProfileSwitchBackAndForthPreservesAnnotations(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "state.json")
	s := &Store{
		path:  tmp,
		state: defaultDiskState(true),
	}
	settings := s.GetSettings()
	settings.PersistResults = true
	if err := s.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}

	profA, err := s.SaveProfile(models.NetworkProfile{Name: "Site A", Targets: "192.168.1.0/24"})
	if err != nil {
		t.Fatal(err)
	}
	profB, err := s.SaveProfile(models.NetworkProfile{Name: "Site B", Targets: "192.168.1.0/24"})
	if err != nil {
		t.Fatal(err)
	}

	// On Site A: save snapshot + rich custom annotations.
	if err := s.SetActiveProfile(profA.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveSnapshot(profA.ID, models.ScanSummary{
		CIDR:  "192.168.1.0/24",
		Hosts: []models.Host{{IP: "192.168.1.50", MAC: "11:22:33:44:55:66"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveAnnotation(models.HostAnnotation{
		Key:          HostKey("11:22:33:44:55:66", "192.168.1.50"),
		Alias:        "Site A Printer",
		Notes:        "2nd floor",
		Group:        "Office",
		Color:        "indigo",
		TypeOverride: "printer",
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetHostUplink("11:22:33:44:55:66", "192.168.1.50", "192.168.1.2", "Port 12"); err != nil {
		t.Fatal(err)
	}

	// Switch to Site B: Site A values must NOT leak, and Site B gets its own values.
	if err := s.SetActiveProfile(profB.ID); err != nil {
		t.Fatal(err)
	}
	hBCheck := models.Host{IP: "192.168.1.50", MAC: "11:22:33:44:55:66"}
	s.ApplyAnnotation(&hBCheck)
	if hBCheck.Alias != "" || hBCheck.Color != "" || hBCheck.TypeOverride != "" {
		t.Fatalf("Site A annotations leaked into Site B: %+v", hBCheck)
	}
	if err := s.SaveAnnotation(models.HostAnnotation{
		Key:          HostKey("11:22:33:44:55:66", "192.168.1.50"),
		Alias:        "Site B NAS",
		Color:        "pink",
		TypeOverride: "nas",
	}); err != nil {
		t.Fatal(err)
	}

	// Reload from disk (restart) and switch back to Site A -> all Site A values intact!
	reloaded := &Store{
		path:  tmp,
		state: defaultDiskState(true),
	}
	reloaded.load()
	if err := reloaded.SetActiveProfile(profA.ID); err != nil {
		t.Fatal(err)
	}
	snapA, ok := reloaded.LoadSnapshot(profA.ID)
	if !ok || len(snapA.Hosts) != 1 {
		t.Fatalf("expected Site A snapshot restored, ok=%v len=%d", ok, len(snapA.Hosts))
	}
	reloaded.ApplyAnnotation(&snapA.Hosts[0])
	gotA := snapA.Hosts[0]
	if gotA.Alias != "Site A Printer" || gotA.Color != "indigo" || gotA.TypeOverride != "printer" ||
		gotA.Group != "Office" || gotA.Notes != "2nd floor" || gotA.UplinkParent != "192.168.1.2" || gotA.UplinkPort != "Port 12" {
		t.Fatalf("Site A custom values lost after switching A->B->restart->A: %+v", gotA)
	}

	// Switch back to Site B -> Site B values still intact too!
	if err := reloaded.SetActiveProfile(profB.ID); err != nil {
		t.Fatal(err)
	}
	gotB := models.Host{IP: "192.168.1.50", MAC: "11:22:33:44:55:66"}
	reloaded.ApplyAnnotation(&gotB)
	if gotB.Alias != "Site B NAS" || gotB.Color != "pink" || gotB.TypeOverride != "nas" {
		t.Fatalf("Site B custom values lost after A->B->A->B: %+v", gotB)
	}
}

func TestParkedAndIPHistoryPersistenceAndCap(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "state.json")
	s := &Store{
		path:  tmp,
		state: defaultDiskState(true),
	}
	// Save custom alias + park device without wiping alias.
	if err := s.SaveAnnotation(models.HostAnnotation{
		Key:   HostKey("AA:BB:CC:00:00:99", "192.168.1.99"),
		Alias: "Lab Bench",
		Color: "sky",
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetHostParked("AA:BB:CC:00:00:99", "192.168.1.99", true, "Loaned out", true); err != nil {
		t.Fatal(err)
	}
	// Record 15 distinct MACs on one shared/test IP -> capped at 12.
	if err := s.SetIPShared("192.168.1.200", true, "Test bench"); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 15; i++ {
		mac := "DE:AD:BE:EF:00:" + string([]byte{'0' + byte(i/10), '0' + byte(i%10)})
		s.RecordIPDevices([]models.Host{{IP: "192.168.1.200", MAC: mac, Vendor: "TestCo"}}, 12)
	}

	// Reload from disk and verify both parked annotations & capped IP history survived.
	reloaded := &Store{path: tmp, state: defaultDiskState(true)}
	reloaded.load()

	h := models.Host{IP: "192.168.1.99", MAC: "AA:BB:CC:00:00:99"}
	reloaded.ApplyAnnotation(&h)
	if !h.Parked || !h.NotifyOnReturn || h.ParkedNote != "Loaned out" || h.Alias != "Lab Bench" || h.Color != "sky" {
		t.Fatalf("parked fields or alias lost on reload: %+v", h)
	}
	rec, ok := reloaded.GetIPRecord("192.168.1.200")
	if !ok || !rec.Shared || len(rec.History) != 12 {
		t.Fatalf("expected shared IP with capped 12 history entries, got ok=%v shared=%v len=%d", ok, rec.Shared, len(rec.History))
	}
	if err := reloaded.ClearIPHistory("192.168.1.200"); err != nil {
		t.Fatal(err)
	}
	rec2, _ := reloaded.GetIPRecord("192.168.1.200")
	if !rec2.Shared || len(rec2.History) != 0 {
		t.Fatalf("expected Shared preserved and History cleared, got %+v", rec2)
	}
}

func TestPerSiteLoadLastOnStartupIndependentOfGlobalPersist(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "state.json")
	s := &Store{
		path:  tmp,
		state: defaultDiskState(true),
	}
	// Global PersistResults stays FALSE.
	if s.GetSettings().PersistResults {
		t.Fatal("expected global PersistResults false by default")
	}
	office, err := s.SaveProfile(models.NetworkProfile{
		Name:              "Office Site",
		Targets:           "10.10.0.0/24",
		LoadLastOnStartup: true,
		AutoScanOnStartup: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = s.SaveSnapshot(office.ID, models.ScanSummary{
		CIDR:  "10.10.0.0/24",
		Hosts: []models.Host{{IP: "10.10.0.1", MAC: "AA:00:00:00:00:01"}},
	})
	_ = s.SaveSnapshot(DefaultProfileID, models.ScanSummary{
		CIDR:  "192.168.1.0/24",
		Hosts: []models.Host{{IP: "192.168.1.1", MAC: "BB:00:00:00:00:01"}},
	})

	reloaded := &Store{path: tmp, state: defaultDiskState(true)}
	reloaded.load()

	if snap, ok := reloaded.LoadSnapshot(office.ID); !ok || len(snap.Hosts) != 1 {
		t.Fatalf("expected Office saved list restored via per-site LoadLastOnStartup, ok=%v len=%d", ok, len(snap.Hosts))
	}
	if _, ok := reloaded.LoadSnapshot(DefaultProfileID); ok {
		t.Fatal("expected Default profile to stay unpersisted when global PersistResults is false")
	}
}

func TestBaselineAndNamedSnapshotsLifecycle(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "state.json")
	s := &Store{
		path:  tmp,
		state: defaultDiskState(true),
	}
	baseSum := models.ScanSummary{
		CIDR:  "192.168.1.0/24",
		Hosts: []models.Host{{IP: "192.168.1.1", MAC: "AA:00:00:00:00:01"}},
	}
	if err := s.SaveBaseline(DefaultProfileID, baseSum); err != nil {
		t.Fatal(err)
	}
	// Saving a named snapshot must NOT overwrite Baseline.
	sn, err := s.SaveNamedSnapshot(DefaultProfileID, "After Upgrade", "Added switch", models.ScanSummary{
		CIDR: "192.168.1.0/24",
		Hosts: []models.Host{
			{IP: "192.168.1.1", MAC: "AA:00:00:00:00:01"},
			{IP: "192.168.1.2", MAC: "AA:00:00:00:00:02"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	reloaded := &Store{path: tmp, state: defaultDiskState(true)}
	reloaded.load()

	b, ok := reloaded.LoadBaseline(DefaultProfileID)
	if !ok || len(b.Hosts) != 1 {
		t.Fatalf("expected original 1-host Baseline untouched by SaveNamedSnapshot, got ok=%v len=%d", ok, len(b.Hosts))
	}
	list := reloaded.ListNamedSnapshots(DefaultProfileID)
	if len(list) != 1 || list[0].Name != "After Upgrade" || list[0].HostCount != 2 {
		t.Fatalf("unexpected saved snapshots list: %+v", list)
	}

	// Explicit promotion overwrites Baseline with snapshot.
	if _, err := reloaded.PromoteSnapshotToBaseline(DefaultProfileID, sn.ID); err != nil {
		t.Fatal(err)
	}
	b2, ok := reloaded.LoadBaseline(DefaultProfileID)
	if !ok || len(b2.Hosts) != 2 {
		t.Fatalf("expected Baseline updated to 2 hosts after PromoteSnapshotToBaseline, got ok=%v len=%d", ok, len(b2.Hosts))
	}
}

func TestCloneProfileDataPreservesLabelsAndIPHistory(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "state.json")
	s := &Store{
		path:  tmp,
		state: defaultDiskState(true),
	}
	_ = s.SaveAnnotation(models.HostAnnotation{
		Key:          HostKey("AA:00:00:00:00:77", "192.168.1.77"),
		Alias:        "Lab Printer",
		Color:        "purple",
		TypeOverride: "printer",
	})
	_ = s.SetIPShared("192.168.1.200", true, "Bench")
	s.RecordIPDevices([]models.Host{{IP: "192.168.1.200", MAC: "AA:00:00:00:00:88", Vendor: "Dell"}}, 12)

	site, err := s.SaveProfile(models.NetworkProfile{Name: "Converted Site", Targets: "192.168.1.0/24", LoadLastOnStartup: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CloneProfileData(DefaultProfileID, site.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.SetActiveProfile(site.ID); err != nil {
		t.Fatal(err)
	}
	h := models.Host{IP: "192.168.1.77", MAC: "AA:00:00:00:00:77"}
	s.ApplyAnnotation(&h)
	if h.Alias != "Lab Printer" || h.Color != "purple" || h.TypeOverride != "printer" {
		t.Fatalf("expected cloned annotations on new site, got %+v", h)
	}
	rec, ok := s.GetIPRecord("192.168.1.200")
	if !ok || !rec.Shared || len(rec.History) != 1 {
		t.Fatalf("expected cloned IP history on new site, got ok=%v rec=%+v", ok, rec)
	}
}

func TestIncrementalBaselineAndHopping(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "state.json")
	s := &Store{
		path:  tmp,
		state: defaultDiskState(true),
	}
	pid := DefaultProfileID
	h1 := models.Host{IP: "192.168.1.10", MAC: "AA:00:00:00:00:10", Alias: "Server"}
	h2 := models.Host{IP: "192.168.1.20", MAC: "AA:00:00:00:00:20", Alias: "Switch"}
	h3 := models.Host{IP: "192.168.1.30", MAC: "AA:00:00:00:00:30", Alias: "Visitor Phone"}

	if err := s.AddHostToBaseline(pid, h1); err != nil {
		t.Fatal(err)
	}
	if err := s.AddHostToBaseline(pid, h2); err != nil {
		t.Fatal(err)
	}
	if !s.IsHostInBaseline(pid, h1.MAC, h1.IP) || !s.IsHostInBaseline(pid, h2.MAC, h2.IP) {
		t.Fatalf("expected h1 and h2 in baseline")
	}
	if err := s.RemoveHostFromBaseline(pid, h1.MAC, h1.IP); err != nil {
		t.Fatal(err)
	}
	if s.IsHostInBaseline(pid, h1.MAC, h1.IP) || !s.IsHostInBaseline(pid, h2.MAC, h2.IP) {
		t.Fatalf("expected only h2 left in baseline after removing h1")
	}

	if err := s.SaveAnnotation(models.HostAnnotation{Key: HostKey(h3.MAC, h3.IP), Alias: "Visitor Phone", Color: "teal"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetHostHopping(h3.MAC, h3.IP, true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetHostIgnoreReliability(h3.MAC, h3.IP, true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetHostVendorOverride(h3.MAC, h3.IP, "Acme Mobile Inc."); err != nil {
		t.Fatal(err)
	}

	reloaded := &Store{path: tmp, state: defaultDiskState(true)}
	reloaded.load()
	got := models.Host{IP: h3.IP, MAC: h3.MAC, Vendor: "Unknown"}
	reloaded.ApplyAnnotation(&got)
	if !got.Hopping || !got.IgnoreReliability || got.VendorOverride != "Acme Mobile Inc." || got.Vendor != "Acme Mobile Inc." || got.Alias != "Visitor Phone" || got.Color != "teal" {
		t.Fatalf("expected hopping + ignoreReliability + vendorOverride + alias + color persisted across reload, got %+v", got)
	}
	if !reloaded.IsHostInBaseline(pid, h2.MAC, h2.IP) || reloaded.IsHostInBaseline(pid, h1.MAC, h1.IP) {
		t.Fatalf("expected incremental baseline persisted across reload")
	}
}
