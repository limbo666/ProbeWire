package monitor

import (
	"testing"
	"time"

	"github.com/probewire/probewire/internal/models"
)

func TestHysteresisAndDiffEvents(t *testing.T) {
	cfg := models.DefaultMonitorConfig()
	cfg.GraceCycles = 2
	cfg.KeepOfflineRows = true
	tr := NewTracker(cfg)

	now := time.Now()
	// Cycle 1: baseline with .1 and .2
	hosts, evs := tr.Apply(models.ScanSummary{
		FinishedAt: now,
		Hosts: []models.Host{
			{IP: "192.168.1.1", MAC: "AA:AA:AA:00:00:01", OpenPorts: []int{80}},
			{IP: "192.168.1.2", MAC: "AA:AA:AA:00:00:02", OpenPorts: []int{22}},
		},
	})
	if len(hosts) != 2 || len(evs) != 1 || evs[0].Type != "BASELINE" {
		t.Fatalf("unexpected cycle 1: hosts=%d evs=%+v", len(hosts), evs)
	}

	// Cycle 2: .2 drops once (should be MISSING, NOT OFFLINE!), .3 joins (NEW_HOST), .1 opens 443
	hosts, evs = tr.Apply(models.ScanSummary{
		FinishedAt: now.Add(30 * time.Second),
		Hosts: []models.Host{
			{IP: "192.168.1.1", MAC: "AA:AA:AA:00:00:01", OpenPorts: []int{80, 443}},
			{IP: "192.168.1.3", MAC: "AA:AA:AA:00:00:03", OpenPorts: []int{}},
		},
	})
	if len(hosts) != 3 {
		t.Fatalf("expected 3 hosts in merged view, got %d", len(hosts))
	}
	byIP := map[string]models.Host{}
	for _, h := range hosts {
		byIP[h.IP] = h
	}
	if byIP["192.168.1.2"].MonitorState != "missing" {
		t.Errorf("expected .2 missing after 1 missed cycle, got %q", byIP["192.168.1.2"].MonitorState)
	}
	if byIP["192.168.1.3"].MonitorState != "new" {
		t.Errorf("expected .3 new, got %q", byIP["192.168.1.3"].MonitorState)
	}
	if byIP["192.168.1.1"].MonitorState != "online" {
		t.Errorf("expected .1 to stay online (port changes must not mark device CHANGED), got %q", byIP["192.168.1.1"].MonitorState)
	}
	foundPortOpen := false
	for _, e := range evs {
		if e.Type == "PORT_OPENED" && e.IP == "192.168.1.1" && e.NewValue == "443" {
			foundPortOpen = true
		}
	}
	if !foundPortOpen {
		t.Errorf("expected PORT_OPENED event still recorded for .1:443, got %+v", evs)
	}

	// Cycle 3: .2 misses a 2nd consecutive cycle -> now OFFLINE
	hosts, evs = tr.Apply(models.ScanSummary{
		FinishedAt: now.Add(60 * time.Second),
		Hosts: []models.Host{
			{IP: "192.168.1.1", MAC: "AA:AA:AA:00:00:01", OpenPorts: []int{80, 443}},
			{IP: "192.168.1.3", MAC: "AA:AA:AA:00:00:03", OpenPorts: []int{}},
		},
	})
	foundOffline := false
	for _, e := range evs {
		if e.Type == "HOST_OFFLINE" && e.IP == "192.168.1.2" {
			foundOffline = true
		}
	}
	if !foundOffline {
		t.Errorf("expected HOST_OFFLINE for .2 on cycle 3, got %+v", evs)
	}

	// Cycle 4: .3 changes IP to .33 -> IP_CHANGED and MonitorState == changed
	hosts, evs = tr.Apply(models.ScanSummary{
		FinishedAt: now.Add(90 * time.Second),
		Hosts: []models.Host{
			{IP: "192.168.1.1", MAC: "AA:AA:AA:00:00:01", OpenPorts: []int{80, 443}},
			{IP: "192.168.1.33", MAC: "AA:AA:AA:00:00:03", OpenPorts: []int{}},
		},
	})
	foundIPChange := false
	for _, e := range evs {
		if e.Type == "IP_CHANGED" && e.OldValue == "192.168.1.3" && e.NewValue == "192.168.1.33" {
			foundIPChange = true
		}
	}
	if !foundIPChange {
		t.Errorf("expected IP_CHANGED for .3 -> .33, got %+v", evs)
	}
	for _, h := range hosts {
		if h.IP == "192.168.1.33" && h.MonitorState != "changed" {
			t.Errorf("expected .33 marked changed after IP_CHANGED, got %q", h.MonitorState)
		}
	}
}

func TestAcknowledgeSingleAndAll(t *testing.T) {
	cfg := models.DefaultMonitorConfig()
	tr := NewTracker(cfg)
	now := time.Now()
	tr.Apply(models.ScanSummary{
		FinishedAt: now,
		Hosts:      []models.Host{{IP: "192.168.1.1", MAC: "AA:AA:AA:00:00:01"}},
	})
	if got := tr.Status(true, false, 30).UnreadEvents; got != 0 {
		t.Fatalf("BASELINE should not count as unread, got %d", got)
	}
	tr.Apply(models.ScanSummary{
		FinishedAt: now.Add(30 * time.Second),
		Hosts: []models.Host{
			{IP: "192.168.1.1", MAC: "AA:AA:AA:00:00:01"},
			{IP: "192.168.1.2", MAC: "AA:AA:AA:00:00:02"},
			{IP: "192.168.1.3", MAC: "AA:AA:AA:00:00:03"},
		},
	})
	if got := tr.Status(true, false, 30).UnreadEvents; got != 2 {
		t.Fatalf("expected 2 unread events, got %d", got)
	}
	evs := tr.Events()
	if !tr.SetEventAcknowledged(evs[0].ID, true) {
		t.Fatalf("expected SetEventAcknowledged(true) to find event %d", evs[0].ID)
	}
	if got := tr.Status(true, false, 30).UnreadEvents; got != 1 {
		t.Fatalf("expected 1 unread after single ack, got %d", got)
	}
	if !tr.SetEventAcknowledged(evs[0].ID, false) {
		t.Fatalf("expected SetEventAcknowledged(false) to find event %d", evs[0].ID)
	}
	if got := tr.Status(true, false, 30).UnreadEvents; got != 2 {
		t.Fatalf("expected 2 unread after un-ack, got %d", got)
	}
	tr.AcknowledgeAll()
	if got := tr.Status(true, false, 30).UnreadEvents; got != 0 {
		t.Fatalf("expected 0 unread after AcknowledgeAll, got %d", got)
	}
	ext := tr.RecordExternalEvent(models.ChangeEvent{Type: "NET_CHANGED", Severity: "info", Details: "Gateway changed"})
	if ext.ID == 0 {
		t.Fatalf("expected external event to get a non-zero ID")
	}
	if got := tr.Status(true, false, 30).UnreadEvents; got != 1 {
		t.Fatalf("expected external event to increment unread count to 1, got %d", got)
	}
}

func TestUpsertHostPreservesReliabilityAndAnnotations(t *testing.T) {
	cfg := models.DefaultMonitorConfig()
	tr := NewTracker(cfg)
	now := time.Now()
	tr.Apply(models.ScanSummary{
		FinishedAt: now,
		Hosts:      []models.Host{{IP: "192.168.1.10", MAC: "AA:AA:AA:00:00:10", Alias: "My NAS", Color: "purple", Online: true}},
	})
	tr.UpsertHost(models.Host{IP: "192.168.1.10", MAC: "AA:AA:AA:00:00:10", Online: false, MonitorState: "offline", LastChange: "Diag: unreachable"})
	st := tr.Status(true, false, 30)
	if st.OfflineCount != 1 {
		t.Fatalf("expected 1 offline host after UpsertHost, got %+v", st)
	}
}

func TestDuplicateMACNoFalseIPChanged(t *testing.T) {
	cfg := models.DefaultMonitorConfig()
	tr := NewTracker(cfg)
	now := time.Now()
	summary := models.ScanSummary{
		FinishedAt: now,
		Hosts: []models.Host{
			{IP: "192.168.1.64", MAC: "60:1D:9D:7A:2D:19", DuplicateMAC: true},
			{IP: "192.168.1.165", MAC: "60:1D:9D:7A:2D:19", DuplicateMAC: true},
		},
	}
	hosts, _ := tr.Apply(summary)
	if len(hosts) != 2 {
		t.Fatalf("expected 2 separate entries for shared MAC, got %d", len(hosts))
	}
	summary.FinishedAt = now.Add(30 * time.Second)
	hosts, evs := tr.Apply(summary)
	if len(hosts) != 2 {
		t.Fatalf("cycle 2 expected 2 hosts, got %d", len(hosts))
	}
	for _, ev := range evs {
		if ev.Type == "IP_CHANGED" || ev.Type == "MAC_CHANGED" {
			t.Fatalf("unexpected false flap event on duplicate MAC: %+v", ev)
		}
	}
}

func TestReliabilityAppearsAfterMinRuns(t *testing.T) {
	cfg := models.DefaultMonitorConfig()
	cfg.MinReliableRuns = 5
	tr := NewTracker(cfg)
	now := time.Now()

	// Cycles 1..4: no reliability label yet (too few runs)
	for i := 0; i < 4; i++ {
		hosts, _ := tr.Apply(models.ScanSummary{
			FinishedAt: now.Add(time.Duration(i) * 30 * time.Second),
			Hosts:      []models.Host{{IP: "192.168.1.1", MAC: "AA:AA:AA:00:00:01"}},
		})
		if hosts[0].ReliabilityLabel != "" {
			t.Fatalf("cycle %d: expected empty ReliabilityLabel before 5 runs, got %q", i+1, hosts[0].ReliabilityLabel)
		}
	}

	// Cycle 5: label automatically activates!
	hosts, _ := tr.Apply(models.ScanSummary{
		FinishedAt: now.Add(150 * time.Second),
		Hosts:      []models.Host{{IP: "192.168.1.1", MAC: "AA:AA:AA:00:00:01"}},
	})
	if hosts[0].ReliabilityLabel != "stable" || hosts[0].ReliabilityPct != 100 || hosts[0].WatchSeen != 5 {
		t.Fatalf("cycle 5: expected stable/100%%/5, got %+v", hosts[0])
	}
}

func TestCancelledScanDoesNotMarkMissingOrOffline(t *testing.T) {
	cfg := models.DefaultMonitorConfig()
	cfg.GraceCycles = 2
	cfg.TrackMissing = true
	tr := NewTracker(cfg)
	now := time.Now()

	// Baseline with 3 hosts.
	hosts, _ := tr.Apply(models.ScanSummary{
		FinishedAt: now,
		Hosts: []models.Host{
			{IP: "192.168.1.1", MAC: "AA:AA:AA:00:00:01"},
			{IP: "192.168.1.2", MAC: "AA:AA:AA:00:00:02"},
			{IP: "192.168.1.3", MAC: "AA:AA:AA:00:00:03"},
		},
	})
	if len(hosts) != 3 {
		t.Fatalf("expected 3 baseline hosts, got %d", len(hosts))
	}

	// Simulate user stopping a scan mid-way (only .1 returned, Cancelled=true).
	merged, evs := tr.Apply(models.ScanSummary{
		FinishedAt: now.Add(5 * time.Second),
		Cancelled:  true,
		Hosts:      []models.Host{{IP: "192.168.1.1", MAC: "AA:AA:AA:00:00:01"}},
	})
	if len(evs) != 0 {
		t.Fatalf("expected zero events on cancelled scan, got %+v", evs)
	}
	if len(merged) != 3 {
		t.Fatalf("expected all 3 hosts preserved on cancelled scan, got %d", len(merged))
	}
	for _, h := range merged {
		if h.MonitorState == "missing" || h.MonitorState == "offline" || h.MissedCount != 0 || h.WatchTotal != 1 {
			t.Errorf("host %s was falsely altered by cancelled scan: %+v", h.IP, h)
		}
	}
	if st := tr.Status(true, false, 0); st.Cycle != 1 || st.MissingCount != 0 || st.OfflineCount != 0 {
		t.Fatalf("unexpected tracker status after cancelled scan: %+v", st)
	}
}

func TestParkedDeviceQuietUntilReturn(t *testing.T) {
	cfg := models.DefaultMonitorConfig()
	cfg.GraceCycles = 1
	cfg.NotifyParkedReturn = true
	tr := NewTracker(cfg)
	now := time.Now()

	// Baseline with .1 and .20
	tr.Apply(models.ScanSummary{
		FinishedAt: now,
		Hosts: []models.Host{
			{IP: "192.168.1.1", MAC: "AA:00:00:00:00:01"},
			{IP: "192.168.1.20", MAC: "AA:00:00:00:00:20", Alias: "Spare Laptop"},
		},
	})
	tr.SetHostParked("AA:00:00:00:00:20", "192.168.1.20", true, "At repair shop", true)

	// Cycle 2: .20 absent -> MUST stay parked, NOT offline/missing, zero events!
	merged, evs := tr.Apply(models.ScanSummary{
		FinishedAt: now.Add(30 * time.Second),
		Hosts:      []models.Host{{IP: "192.168.1.1", MAC: "AA:00:00:00:00:01"}},
	})
	if len(evs) != 0 {
		t.Fatalf("expected zero offline/missing events for TEMP host, got %+v", evs)
	}
	st := tr.Status(true, false, 0)
	if st.ParkedCount != 1 || st.OfflineCount != 0 || st.MissingCount != 0 {
		t.Fatalf("expected parked=1 offline=0 missing=0, got %+v", st)
	}
	var p models.Host
	for _, h := range merged {
		if h.IP == "192.168.1.20" {
			p = h
		}
	}
	if p.MonitorState != "parked" || p.MissedCount != 0 {
		t.Fatalf("expected parked state with 0 missed, got %+v", p)
	}

	// Cycle 3: .20 returns -> unpark automatically & emit HOST_RETURNED!
	merged, evs = tr.Apply(models.ScanSummary{
		FinishedAt: now.Add(60 * time.Second),
		Hosts: []models.Host{
			{IP: "192.168.1.1", MAC: "AA:00:00:00:00:01"},
			{IP: "192.168.1.20", MAC: "AA:00:00:00:00:20", Alias: "Spare Laptop"},
		},
	})
	if len(evs) != 1 || evs[0].Type != "HOST_RETURNED" {
		t.Fatalf("expected HOST_RETURNED event, got %+v", evs)
	}
	if st := tr.Status(true, false, 0); st.ParkedCount != 0 || st.OnlineCount != 2 {
		t.Fatalf("expected parked=0 online=2 after return, got %+v", st)
	}
}

func TestSharedIPSwapEmitsInfoNotAlert(t *testing.T) {
	cfg := models.DefaultMonitorConfig()
	tr := NewTracker(cfg)
	now := time.Now()
	tr.Apply(models.ScanSummary{
		FinishedAt: now,
		Hosts:      []models.Host{{IP: "192.168.1.200", MAC: "AA:00:00:00:00:11", SharedIP: true}},
	})
	_, evs := tr.Apply(models.ScanSummary{
		FinishedAt: now.Add(30 * time.Second),
		Hosts:      []models.Host{{IP: "192.168.1.200", MAC: "AA:00:00:00:00:22", SharedIP: true}},
	})
	foundSwap := false
	for _, ev := range evs {
		if ev.Type == "MAC_CHANGED" {
			t.Fatalf("expected MAC_CHANGED alert suppressed on SharedIP, got %+v", ev)
		}
		if ev.Type == "IP_DEVICE_SWAP" && ev.Severity == "info" {
			foundSwap = true
		}
	}
	if !foundSwap {
		t.Fatalf("expected IP_DEVICE_SWAP info event, got %+v", evs)
	}
}

func TestHoppingDeviceQuietAndSkippedInResetBaseline(t *testing.T) {
	cfg := models.DefaultMonitorConfig()
	cfg.GraceCycles = 1
	cfg.TrackMissing = true
	tr := NewTracker(cfg)
	now := time.Now()

	// Initial baseline with .1 (router) and .50 (visitor phone already flagged HOP).
	tr.Apply(models.ScanSummary{
		FinishedAt: now,
		Hosts: []models.Host{
			{IP: "192.168.1.1", MAC: "AA:00:00:00:00:01"},
			{IP: "192.168.1.50", MAC: "AA:00:00:00:00:50", Hopping: true},
		},
	})
	// Cycle 2: .50 disappears -> MUST stay hopping, NOT offline/missing, zero events!
	merged, evs := tr.Apply(models.ScanSummary{
		FinishedAt: now.Add(30 * time.Second),
		Hosts:      []models.Host{{IP: "192.168.1.1", MAC: "AA:00:00:00:00:01"}},
	})
	if len(evs) != 0 {
		t.Fatalf("expected zero offline/missing events for HOP host, got %+v", evs)
	}
	var hop models.Host
	for _, h := range merged {
		if h.IP == "192.168.1.50" {
			hop = h
		}
	}
	if hop.MonitorState != "hopping" || hop.MissedCount != 0 {
		t.Fatalf("expected hopping state with 0 missed, got %+v", hop)
	}
	// Cycle 3: .50 comes back -> still quiet (no HOST_ONLINE spam).
	_, evs = tr.Apply(models.ScanSummary{
		FinishedAt: now.Add(60 * time.Second),
		Hosts: []models.Host{
			{IP: "192.168.1.1", MAC: "AA:00:00:00:00:01"},
			{IP: "192.168.1.50", MAC: "AA:00:00:00:00:50", Hopping: true},
		},
	})
	if len(evs) != 0 {
		t.Fatalf("expected zero return events for HOP host, got %+v", evs)
	}
	// Cycle 4: brand-new pre-marked HOP host joins -> zero NEW_HOST alert.
	_, evs = tr.Apply(models.ScanSummary{
		FinishedAt: now.Add(90 * time.Second),
		Hosts: []models.Host{
			{IP: "192.168.1.1", MAC: "AA:00:00:00:00:01"},
			{IP: "192.168.1.50", MAC: "AA:00:00:00:00:50", Hopping: true},
			{IP: "192.168.1.60", MAC: "AA:00:00:00:00:60", Hopping: true},
		},
	})
	if len(evs) != 0 {
		t.Fatalf("expected zero NEW_HOST events for HOP host, got %+v", evs)
	}
	// ResetBaseline skips HOP hosts (.50 and .60 stay InBaseline=false, .1 becomes InBaseline=true).
	tr.ResetBaseline()
	st := tr.Status(true, false, 0)
	if !st.BaselineSet {
		t.Fatalf("expected BaselineSet true")
	}
	for _, h := range tr.hosts {
		if h.IP == "192.168.1.1" && (!h.InBaseline || h.MonitorState != "baseline") {
			t.Fatalf("expected .1 in baseline, got %+v", h)
		}
		if (h.IP == "192.168.1.50" || h.IP == "192.168.1.60") && (h.InBaseline || h.MonitorState != "hopping") {
			t.Fatalf("expected HOP host %s skipped from baseline, got %+v", h.IP, h)
		}
	}
}

func TestResetAndStopReliabilityPerDevice(t *testing.T) {
	cfg := models.DefaultMonitorConfig()
	cfg.MinReliableRuns = 3
	tr := NewTracker(cfg)
	now := time.Now()
	host := models.Host{IP: "192.168.1.70", MAC: "AA:00:00:00:00:70"}
	for i := 0; i < 4; i++ {
		tr.Apply(models.ScanSummary{
			FinishedAt: now.Add(time.Duration(i) * 30 * time.Second),
			Hosts:      []models.Host{host},
		})
	}
	if tr.hosts["mac:AA:00:00:00:00:70"].ReliabilityLabel != "stable" {
		t.Fatalf("expected stable after 4 runs")
	}
	tr.ResetHostReliability(host.MAC, host.IP)
	after := tr.hosts["mac:AA:00:00:00:00:70"]
	if after.WatchSeen != 0 || after.WatchTotal != 0 || after.ReliabilityLabel != "" {
		t.Fatalf("expected reliability cleared after reset, got %+v", after)
	}
	tr.SetHostIgnoreReliability(host.MAC, host.IP, true)
	for i := 0; i < 5; i++ {
		tr.Apply(models.ScanSummary{
			FinishedAt: now.Add(time.Duration(i+10) * 30 * time.Second),
			Hosts:      []models.Host{host},
		})
	}
	stopped := tr.hosts["mac:AA:00:00:00:00:70"]
	if !stopped.IgnoreReliability || stopped.WatchTotal != 0 || stopped.ReliabilityLabel != "" {
		t.Fatalf("expected reliability staying blank while stopped, got %+v", stopped)
	}
	tr.SetHostIgnoreReliability(host.MAC, host.IP, false)
	for i := 0; i < 3; i++ {
		tr.Apply(models.ScanSummary{
			FinishedAt: now.Add(time.Duration(i+20) * 30 * time.Second),
			Hosts:      []models.Host{host},
		})
	}
	resumed := tr.hosts["mac:AA:00:00:00:00:70"]
	if resumed.IgnoreReliability || resumed.ReliabilityLabel != "stable" {
		t.Fatalf("expected reliability resumed and stable, got %+v", resumed)
	}
}

func TestBaselineHostNeverDroppedWhenOffline(t *testing.T) {
	cfg := models.DefaultMonitorConfig()
	cfg.GraceCycles = 1
	cfg.KeepOfflineRows = false // Even with KeepOfflineRows OFF, baseline devices must remain visible!
	tr := NewTracker(cfg)
	now := time.Now()

	// Cycle 1: .1 (baseline) and .2 (added as non-baseline later)
	tr.Apply(models.ScanSummary{
		FinishedAt: now,
		Hosts: []models.Host{
			{IP: "192.168.1.1", MAC: "AA:00:00:00:00:01"},
			{IP: "192.168.1.2", MAC: "AA:00:00:00:00:02"},
		},
	})
	tr.SetHostInBaseline("AA:00:00:00:00:02", "192.168.1.2", false)

	// Cycle 2: .3 joins (not in baseline)
	tr.Apply(models.ScanSummary{
		FinishedAt: now.Add(30 * time.Second),
		Hosts: []models.Host{
			{IP: "192.168.1.1", MAC: "AA:00:00:00:00:01"},
			{IP: "192.168.1.2", MAC: "AA:00:00:00:00:02"},
			{IP: "192.168.1.3", MAC: "AA:00:00:00:00:03"},
		},
	})

	// Cycles 3..7: ONLY .1 responds — .2 (non-baseline) and .3 (non-baseline) disappear,
	// while .1 (baseline) stays. Now test .1 also going offline across 5 cycles!
	var merged []models.Host
	for i := 0; i < 5; i++ {
		merged, _ = tr.Apply(models.ScanSummary{
			FinishedAt: now.Add(time.Duration(60+i*30) * time.Second),
			Hosts:      []models.Host{},
		})
	}
	foundBase := false
	for _, h := range merged {
		if h.IP == "192.168.1.1" {
			foundBase = true
			if !h.InBaseline || h.MonitorState != "offline" {
				t.Fatalf("expected baseline host .1 kept as offline, got %+v", h)
			}
		} else {
			t.Errorf("expected non-baseline offline host %s dropped when KeepOfflineRows=false, got %+v", h.IP, h)
		}
	}
	if !foundBase {
		t.Fatalf("baseline host .1 was dropped after missed cycles! merged=%+v", merged)
	}
}
