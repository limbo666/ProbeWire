package monitor

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/probewire/probewire/internal/fingerprint"
	"github.com/probewire/probewire/internal/models"
	"github.com/probewire/probewire/internal/store"
)

const maxEvents = 1000

// ActionHook is invoked for each emitted ChangeEvent (reserved for v0.4 automated actions:
// toast/sound alerts, webhooks, scripts on NEW_HOST / HOST_OFFLINE / MAC_CHANGED).
type ActionHook func(ev models.ChangeEvent)

// Tracker maintains a baseline and tracks host presence/changes across repeated sweeps.
// Safe for concurrent use by both GUI and CLI.
type Tracker struct {
	mu          sync.Mutex
	cfg         models.MonitorConfig
	baselineSet bool
	cycle       int
	nextEventID int64
	hosts       map[string]models.Host // key -> latest known Host
	ipToKey     map[string]string      // IP -> key (for MAC_CHANGED detection)
	events      []models.ChangeEvent
	lastCycleAt time.Time
	lastDurMs   int64
	hook        ActionHook
}

// NewTracker creates a new change-detection tracker with safe defaults.
func NewTracker(cfg models.MonitorConfig) *Tracker {
	if cfg.IntervalSec < 5 {
		cfg.IntervalSec = 30
	}
	if cfg.GraceCycles < 1 {
		cfg.GraceCycles = 2
	}
	if cfg.MinReliableRuns < 3 {
		cfg.MinReliableRuns = 5
	}
	return &Tracker{
		cfg:     cfg,
		hosts:   make(map[string]models.Host),
		ipToKey: make(map[string]string),
	}
}

// SetConfig updates monitoring rules without wiping tracked hosts.
func (t *Tracker) SetConfig(cfg models.MonitorConfig) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if cfg.IntervalSec < 5 {
		cfg.IntervalSec = 5
	}
	if cfg.GraceCycles < 1 {
		cfg.GraceCycles = 1
	}
	if cfg.MinReliableRuns < 3 {
		cfg.MinReliableRuns = 3
	}
	t.cfg = cfg
}

// SetActionHook registers an optional callback invoked whenever a change event occurs.
func (t *Tracker) SetActionHook(h ActionHook) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.hook = h
}

// Restore reloads a persisted baseline/snapshot and event log (used when PersistResults / switching Network Profiles).
func (t *Tracker) Restore(hosts []models.Host, events []models.ChangeEvent) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.hosts = make(map[string]models.Host, len(hosts))
	for _, h := range hosts {
		key := store.HostKey(h.MAC, h.IP)
		if h.DuplicateMAC {
			key = "ip:" + strings.TrimSpace(h.IP)
		}
		t.hosts[key] = h
	}
	t.rebuildIPMapLocked()
	t.baselineSet = len(t.hosts) > 0
	t.events = append([]models.ChangeEvent(nil), events...)
	var maxID int64
	for _, e := range t.events {
		if e.ID > maxID {
			maxID = e.ID
		}
	}
	t.nextEventID = maxID
}

// ClearAll wipes tracked hosts, baseline, and events (clean start when switching to a fresh network).
func (t *Tracker) ClearAll() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.hosts = make(map[string]models.Host)
	t.ipToKey = make(map[string]string)
	t.events = nil
	t.baselineSet = false
	t.cycle = 0
}

// ResetBaseline clears events and promotes the currently online non-parked, non-hopping hosts to the clean baseline.
func (t *Tracker) ResetBaseline() {
	t.mu.Lock()
	defer t.mu.Unlock()
	baseCount := 0
	for k, h := range t.hosts {
		if h.MonitorState == "offline" {
			delete(t.hosts, k)
			continue
		}
		if h.Parked || h.Hopping {
			h.InBaseline = false
			if h.Parked {
				h.MonitorState = "parked"
			} else {
				h.MonitorState = "hopping"
			}
			t.hosts[k] = h
			continue
		}
		h.MonitorState = "baseline"
		h.InBaseline = true
		h.MissedCount = 0
		h.LastChange = ""
		h.WatchSeen = 1
		h.WatchTotal = 1
		h.ReliabilityPct = 0
		h.ReliabilityLabel = ""
		t.hosts[k] = h
		baseCount++
	}
	t.rebuildIPMapLocked()
	t.baselineSet = baseCount > 0
	t.events = nil
	if t.baselineSet {
		t.appendEventLocked(models.ChangeEvent{
			Type:     "BASELINE",
			Severity: "info",
			Details:  fmt.Sprintf("Baseline locked with %d online host(s)", baseCount),
		})
	}
}

// ClearEvents removes recorded change events.
func (t *Tracker) ClearEvents() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.events = nil
}

// AcknowledgeAll marks all recorded events as read.
func (t *Tracker) AcknowledgeAll() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for i := range t.events {
		t.events[i].Acknowledged = true
	}
}

// SetEventAcknowledged marks a single event as read or unread by ID.
func (t *Tracker) SetEventAcknowledged(id int64, ack bool) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	for i := range t.events {
		if t.events[i].ID == id {
			t.events[i].Acknowledged = ack
			return true
		}
	}
	return false
}

// Events returns a newest-first copy of recorded change events.
func (t *Tracker) Events() []models.ChangeEvent {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]models.ChangeEvent, len(t.events))
	for i := range t.events {
		out[i] = t.events[len(t.events)-1-i]
	}
	return out
}

// Apply ingests a completed ScanSummary, updates hysteresis presence states, detects diffs,
// returns the merged host slice (including missing/offline hosts if configured), and newly emitted events.
func (t *Tracker) Apply(summary models.ScanSummary) ([]models.Host, []models.ChangeEvent) {
	t.mu.Lock()
	defer t.mu.Unlock()

	// Never treat an aborted / partial scan as a full sweep — avoids false MISS / OFFLINE
	// states, MissedCount bumps, reliability drops, and spurious offline alerts.
	if summary.Cancelled {
		merged := make([]models.Host, 0, len(t.hosts))
		for _, h := range t.hosts {
			if h.MonitorState == "offline" && !t.cfg.KeepOfflineRows && !h.InBaseline {
				continue
			}
			merged = append(merged, h)
		}
		sort.Slice(merged, func(i, j int) bool {
			return ipSortKey(merged[i].IP) < ipSortKey(merged[j].IP)
		})
		return merged, nil
	}

	t.cycle++
	t.lastCycleAt = summary.FinishedAt
	if t.lastCycleAt.IsZero() {
		t.lastCycleAt = time.Now()
	}
	t.lastDurMs = summary.DurationMs

	seenKeys := make(map[string]struct{}, len(summary.Hosts))
	var emitted []models.ChangeEvent
	var curHost models.Host
	record := func(ev models.ChangeEvent) {
		if ev.DeviceType == "" {
			if curHost.IP != "" && curHost.IP == ev.IP {
				ev.DeviceType = curHost.DeviceType
				ev.Group = curHost.Group
				ev.RandomizedMAC = curHost.RandomizedMAC
			} else if ev.Key != "" {
				if h, ok := t.hosts[ev.Key]; ok {
					ev.DeviceType = h.DeviceType
					ev.Group = h.Group
					ev.RandomizedMAC = h.RandomizedMAC
				}
			}
		}
		ev = t.appendEventLocked(ev)
		emitted = append(emitted, ev)
	}

	firstBaseline := !t.baselineSet

	// Detect MACs shared by multiple distinct IPs in this sweep (proxy ARP / repeater / bridge).
	// Key those hosts by IP instead of MAC so they never overwrite each other or emit false IP_CHANGED flaps.
	macCounts := make(map[string]int, len(summary.Hosts))
	for _, h := range summary.Hosts {
		if h.MAC != "" && h.MAC != "00:00:00:00:00:00" {
			macCounts[strings.ToUpper(h.MAC)]++
		}
	}
	dupMACs := make(map[string]bool)
	for m, c := range macCounts {
		if c > 1 {
			dupMACs[m] = true
		}
	}
	// Keep previously split duplicate-MAC entries stable even if one IP temporarily sleeps.
	for k, h := range t.hosts {
		if strings.HasPrefix(k, "ip:") && h.DuplicateMAC && h.MAC != "" {
			dupMACs[strings.ToUpper(h.MAC)] = true
		}
	}

	hostTrackKey := func(h models.Host) string {
		if h.DuplicateMAC || dupMACs[strings.ToUpper(h.MAC)] {
			return "ip:" + strings.TrimSpace(h.IP)
		}
		return store.HostKey(h.MAC, h.IP)
	}

	// If a previously MAC-keyed host just became a duplicate-MAC pair, migrate it to ip:<IP> key silently.
	for m := range dupMACs {
		oldKey := "mac:" + m
		if oldHost, exists := t.hosts[oldKey]; exists {
			newKey := "ip:" + oldHost.IP
			oldHost.DuplicateMAC = true
			t.hosts[newKey] = oldHost
			delete(t.hosts, oldKey)
		}
	}

	for _, incoming := range summary.Hosts {
		curHost = incoming
		if dupMACs[strings.ToUpper(incoming.MAC)] {
			incoming.DuplicateMAC = true
		}
		key := hostTrackKey(incoming)
		seenKeys[key] = struct{}{}

		// Detect IP reassignment by MAC or MAC replacement on same IP.
		if !firstBaseline && t.cfg.TrackIPMAC {
			if prevKey, ok := t.ipToKey[incoming.IP]; ok && prevKey != key {
				if prevHost, exists := t.hosts[prevKey]; exists && prevHost.MAC != "" && incoming.MAC != "" && prevHost.MAC != incoming.MAC {
					if incoming.SharedIP || prevHost.SharedIP {
						// Quiet note on Shared/Test/Bench IPs instead of red MAC_CHANGED alert spam.
						record(models.ChangeEvent{
							Type:     "IP_DEVICE_SWAP",
							Severity: "info",
							Key:      key,
							IP:       incoming.IP,
							MAC:      incoming.MAC,
							Name:     bestName(incoming),
							Vendor:   incoming.Vendor,
							OldValue: prevHost.MAC,
							NewValue: incoming.MAC,
							Details:  fmt.Sprintf("Test/shared IP %s swapped %s → %s", incoming.IP, prevHost.MAC, incoming.MAC),
						})
					} else {
						record(models.ChangeEvent{
							Type:     "MAC_CHANGED",
							Severity: "alert",
							Key:      key,
							IP:       incoming.IP,
							MAC:      incoming.MAC,
							Name:     bestName(incoming),
							Vendor:   incoming.Vendor,
							OldValue: prevHost.MAC,
							NewValue: incoming.MAC,
							Details:  fmt.Sprintf("MAC on %s changed %s → %s", incoming.IP, prevHost.MAC, incoming.MAC),
						})
					}
				}
			}
		}

		prev, existed := t.hosts[key]
		if !existed {
			if incoming.Hopping {
				incoming.MonitorState = "hopping"
				incoming.LastChange = "Hopping (online)"
			} else if firstBaseline {
				incoming.MonitorState = "baseline"
				incoming.InBaseline = true
			} else {
				incoming.MonitorState = "new"
				incoming.LastChange = "New host joined"
				record(models.ChangeEvent{
					Type:     "NEW_HOST",
					Severity: "warn",
					Key:      key,
					IP:       incoming.IP,
					MAC:      incoming.MAC,
					Name:     bestName(incoming),
					Vendor:   incoming.Vendor,
					NewValue: incoming.IP,
					Details:  fmt.Sprintf("New device discovered at %s (%s)", incoming.IP, fallback(incoming.Vendor, "Unknown")),
				})
			}
			incoming.Online = true
			incoming.MissedCount = 0
			incoming.WatchSeen = 1
			incoming.WatchTotal = 1
			t.updateReliabilityLocked(&incoming)
			t.hosts[key] = incoming
			continue
		}

		// Known host seen again: preserve FirstSeen and accumulate Watch reliability stats.
		incoming.FirstSeen = prev.FirstSeen
		incoming.Online = true
		incoming.MissedCount = 0
		incoming.WatchSeen = prev.WatchSeen + 1
		incoming.WatchTotal = prev.WatchTotal + 1
		incoming.Hopping = incoming.Hopping || prev.Hopping
		incoming.InBaseline = prev.InBaseline
		incoming.IgnoreReliability = incoming.IgnoreReliability || prev.IgnoreReliability
		t.updateReliabilityLocked(&incoming)
		changed := false
		changeNotes := []string{}

		if incoming.Hopping {
			incoming.MonitorState = "hopping"
			incoming.LastChange = "Hopping (online)"
			t.hosts[key] = incoming
			continue
		}

		if prev.Parked {
			// Device was temporarily removed (TEMP) and has now returned!
			incoming.Parked = false
			incoming.ParkedNote = ""
			incoming.NotifyOnReturn = false
			changeNotes = append(changeNotes, "Returned from temp removal")
			if prev.NotifyOnReturn || t.cfg.NotifyParkedReturn {
				record(models.ChangeEvent{
					Type:     "HOST_RETURNED",
					Severity: "warn",
					Key:      key,
					IP:       incoming.IP,
					MAC:      incoming.MAC,
					Name:     bestName(incoming),
					Vendor:   incoming.Vendor,
					Details:  fmt.Sprintf("Temporarily removed device returned online at %s", incoming.IP),
				})
			}
		} else if !firstBaseline && (prev.MonitorState == "offline") {
			record(models.ChangeEvent{
				Type:     "HOST_ONLINE",
				Severity: "info",
				Key:      key,
				IP:       incoming.IP,
				MAC:      incoming.MAC,
				Name:     bestName(incoming),
				Vendor:   incoming.Vendor,
				Details:  fmt.Sprintf("Device returned online at %s", incoming.IP),
			})
			changeNotes = append(changeNotes, "Returned online")
		}

		if !firstBaseline && t.cfg.TrackIPMAC && prev.IP != "" && prev.IP != incoming.IP && prev.MAC != "" {
			changed = true
			changeNotes = append(changeNotes, fmt.Sprintf("IP %s→%s", prev.IP, incoming.IP))
			record(models.ChangeEvent{
				Type:     "IP_CHANGED",
				Severity: "warn",
				Key:      key,
				IP:       incoming.IP,
				MAC:      incoming.MAC,
				Name:     bestName(incoming),
				Vendor:   incoming.Vendor,
				OldValue: prev.IP,
				NewValue: incoming.IP,
				Details:  fmt.Sprintf("IP changed %s → %s", prev.IP, incoming.IP),
			})
		}

		if !firstBaseline && t.cfg.TrackPorts && !prev.Probing {
			opened, closed := diffPorts(prev.OpenPorts, incoming.OpenPorts)
			if len(opened) > 0 {
				pStr := joinInts(opened)
				record(models.ChangeEvent{
					Type:     "PORT_OPENED",
					Severity: "warn",
					Key:      key,
					IP:       incoming.IP,
					MAC:      incoming.MAC,
					Name:     bestName(incoming),
					Vendor:   incoming.Vendor,
					NewValue: pStr,
					Details:  fmt.Sprintf("Port(s) opened: %s", pStr),
				})
			}
			if len(closed) > 0 {
				pStr := joinInts(closed)
				record(models.ChangeEvent{
					Type:     "PORT_CLOSED",
					Severity: "info",
					Key:      key,
					IP:       incoming.IP,
					MAC:      incoming.MAC,
					Name:     bestName(incoming),
					Vendor:   incoming.Vendor,
					OldValue: pStr,
					Details:  fmt.Sprintf("Port(s) closed: %s", pStr),
				})
			}
		}

		if !firstBaseline && t.cfg.EmitDupMAC && incoming.DuplicateMAC && !prev.DuplicateMAC {
			changed = true
			changeNotes = append(changeNotes, "Duplicate MAC")
			record(models.ChangeEvent{
				Type:     "DUP_MAC",
				Severity: "warn",
				Key:      key,
				IP:       incoming.IP,
				MAC:      incoming.MAC,
				Name:     bestName(incoming),
				Vendor:   incoming.Vendor,
				Details:  fmt.Sprintf("Duplicate MAC %s observed across multiple IPs", incoming.MAC),
			})
		}

		switch {
		case firstBaseline:
			incoming.MonitorState = "baseline"
		case changed:
			incoming.MonitorState = "changed"
		case prev.MonitorState == "new":
			incoming.MonitorState = "new"
		default:
			incoming.MonitorState = "online"
		}
		if len(changeNotes) > 0 {
			incoming.LastChange = strings.Join(changeNotes, "; ")
		} else if incoming.MonitorState == "new" {
			incoming.LastChange = prev.LastChange
		}
		t.hosts[key] = incoming
	}

	curHost = models.Host{}
	// Handle hosts NOT seen on this sweep (hysteresis prevents Wi-Fi flapping!).
	if !firstBaseline {
		for key, h := range t.hosts {
			if _, ok := seenKeys[key]; ok {
				continue
			}
			// Temporarily removed (TEMP/parked) known devices stay quiet: no MISS/OFFLINE,
			// no MissedCount bump, no reliability drop, no alert spam.
			if h.Parked {
				h.Online = false
				h.MonitorState = "parked"
				if h.ParkedNote != "" {
					h.LastChange = "Temp: " + h.ParkedNote
				} else {
					h.LastChange = "Temp removed"
				}
				t.hosts[key] = h
				continue
			}
			// Hopping/transient devices (visitors, colleagues' phones) stay quiet: no MISS/OFFLINE,
			// no MissedCount bump, no reliability drop, no alert spam.
			if h.Hopping {
				h.Online = false
				h.MonitorState = "hopping"
				h.LastChange = "Hopping (away)"
				t.hosts[key] = h
				continue
			}
			h.MissedCount++
			h.WatchTotal++
			h.Online = false
			t.updateReliabilityLocked(&h)
			if h.MissedCount < t.cfg.GraceCycles {
				h.MonitorState = "missing"
				h.LastChange = fmt.Sprintf("Missed %d/%d", h.MissedCount, t.cfg.GraceCycles)
				if t.cfg.TrackMissing {
					record(models.ChangeEvent{
						Type:     "HOST_MISSING",
						Severity: "info",
						Key:      key,
						IP:       h.IP,
						MAC:      h.MAC,
						Name:     bestName(h),
						Vendor:   h.Vendor,
						Details:  fmt.Sprintf("No response (%d/%d before offline)", h.MissedCount, t.cfg.GraceCycles),
					})
				}
			} else if h.MonitorState != "offline" {
				h.MonitorState = "offline"
				h.LastChange = "Offline"
				record(models.ChangeEvent{
					Type:     "HOST_OFFLINE",
					Severity: "alert",
					Key:      key,
					IP:       h.IP,
					MAC:      h.MAC,
					Name:     bestName(h),
					Vendor:   h.Vendor,
					Details:  fmt.Sprintf("Device went offline (missed %d sweeps)", h.MissedCount),
				})
			}
			t.hosts[key] = h
		}
	}

	if firstBaseline {
		t.baselineSet = true
		record(models.ChangeEvent{
			Type:     "BASELINE",
			Severity: "info",
			Details:  fmt.Sprintf("Baseline initialized with %d host(s)", len(summary.Hosts)),
		})
	}

	t.rebuildIPMapLocked()

	// Build sorted merged host list (never drop hosts enrolled in Baseline even if KeepOfflineRows is false).
	merged := make([]models.Host, 0, len(t.hosts))
	for _, h := range t.hosts {
		if h.MonitorState == "offline" && !t.cfg.KeepOfflineRows && !h.InBaseline {
			continue
		}
		merged = append(merged, h)
	}
	sort.Slice(merged, func(i, j int) bool {
		return ipSortKey(merged[i].IP) < ipSortKey(merged[j].IP)
	})

	hook := t.hook
	if hook != nil && len(emitted) > 0 {
		go func(evs []models.ChangeEvent) {
			for _, ev := range evs {
				hook(ev)
			}
		}(append([]models.ChangeEvent(nil), emitted...))
	}

	return merged, emitted
}

// StatusLocked returns live summary counts.
func (t *Tracker) Status(active, sweeping bool, nextSweepSec int) models.MonitorStatus {
	t.mu.Lock()
	defer t.mu.Unlock()
	st := models.MonitorStatus{
		Active:       active,
		Sweeping:     sweeping,
		Cycle:        t.cycle,
		IntervalSec:  t.cfg.IntervalSec,
		GraceCycles:  t.cfg.GraceCycles,
		NextSweepSec: nextSweepSec,
		BaselineSet:  t.baselineSet,
		LastCycleAt:  t.lastCycleAt,
		LastDurMs:    t.lastDurMs,
	}
	for _, h := range t.hosts {
		switch h.MonitorState {
		case "parked":
			st.ParkedCount++
		case "hopping":
			if h.Online {
				st.OnlineCount++
			}
		case "new":
			st.NewCount++
			st.OnlineCount++
		case "changed":
			st.ChangedCount++
			st.OnlineCount++
		case "missing":
			st.MissingCount++
		case "offline":
			st.OfflineCount++
		default:
			st.OnlineCount++
		}
	}
	for _, ev := range t.events {
		if !ev.Acknowledged && ev.Type != "BASELINE" {
			st.UnreadEvents++
		}
	}
	return st
}

// SetHostParked toggles the TEMP/parked state on an already-tracked host in memory.
func (t *Tracker) SetHostParked(mac, ip string, parked bool, note string, notifyOnReturn bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	targetKey := store.HostKey(mac, ip)
	for k, h := range t.hosts {
		if k == targetKey || (ip != "" && h.IP == ip && (mac == "" || strings.EqualFold(h.MAC, mac))) {
			h.Parked = parked
			if parked {
				h.ParkedNote = strings.TrimSpace(note)
				h.NotifyOnReturn = notifyOnReturn
				h.Online = false
				h.MonitorState = "parked"
				if h.ParkedNote != "" {
					h.LastChange = "Temp: " + h.ParkedNote
				} else {
					h.LastChange = "Temp removed"
				}
			} else {
				h.ParkedNote = ""
				h.NotifyOnReturn = false
				if h.MonitorState == "parked" {
					if h.Online {
						h.MonitorState = "online"
					} else {
						h.MonitorState = "offline"
					}
					h.LastChange = ""
				}
			}
			t.hosts[k] = h
		}
	}
}

// SetHostHopping toggles the HOP (hopping/transient) state on an already-tracked host in memory.
func (t *Tracker) SetHostHopping(mac, ip string, hopping bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	targetKey := store.HostKey(mac, ip)
	for k, h := range t.hosts {
		if k == targetKey || (ip != "" && h.IP == ip && (mac == "" || strings.EqualFold(h.MAC, mac))) {
			h.Hopping = hopping
			if hopping {
				h.InBaseline = false
				h.MonitorState = "hopping"
				if h.Online {
					h.LastChange = "Hopping (online)"
				} else {
					h.LastChange = "Hopping (away)"
				}
			} else if h.MonitorState == "hopping" {
				if h.Online {
					h.MonitorState = "online"
				} else {
					h.MonitorState = "offline"
				}
				h.LastChange = ""
			}
			t.hosts[k] = h
		}
	}
}

// ResetHostReliability clears Watch reliability counters for one device so it starts fresh.
func (t *Tracker) ResetHostReliability(mac, ip string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	targetKey := store.HostKey(mac, ip)
	for k, h := range t.hosts {
		if k == targetKey || (ip != "" && h.IP == ip && (mac == "" || strings.EqualFold(h.MAC, mac))) {
			h.WatchSeen = 0
			h.WatchTotal = 0
			h.ReliabilityPct = 0
			h.ReliabilityLabel = ""
			t.hosts[k] = h
		}
	}
}

// SetHostIgnoreReliability disables or re-enables Watch reliability tracking for one device.
func (t *Tracker) SetHostIgnoreReliability(mac, ip string, ignore bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	targetKey := store.HostKey(mac, ip)
	for k, h := range t.hosts {
		if k == targetKey || (ip != "" && h.IP == ip && (mac == "" || strings.EqualFold(h.MAC, mac))) {
			h.IgnoreReliability = ignore
			if ignore {
				h.WatchSeen = 0
				h.WatchTotal = 0
				h.ReliabilityPct = 0
				h.ReliabilityLabel = ""
			}
			t.hosts[k] = h
		}
	}
}

// SetHostInBaseline toggles a single tracked host's Baseline membership in memory.
func (t *Tracker) SetHostInBaseline(mac, ip string, inBase bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	targetKey := store.HostKey(mac, ip)
	for k, h := range t.hosts {
		if k == targetKey || (ip != "" && h.IP == ip && (mac == "" || strings.EqualFold(h.MAC, mac))) {
			h.InBaseline = inBase
			if inBase {
				h.Hopping = false
				h.MonitorState = "baseline"
				h.MissedCount = 0
				h.LastChange = ""
				t.baselineSet = true
			} else if h.MonitorState == "baseline" {
				if h.Online {
					h.MonitorState = "online"
				} else {
					h.MonitorState = "offline"
				}
			}
			t.hosts[k] = h
		}
	}
}

// SetIPShared updates the Shared/Test/Bench IP flag on tracked hosts sharing ip.
func (t *Tracker) SetIPShared(ip string, shared bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	ip = strings.TrimSpace(ip)
	for k, h := range t.hosts {
		if h.IP == ip {
			h.SharedIP = shared
			t.hosts[k] = h
		}
	}
}

// UpdateAnnotation updates an already-tracked host's alias/notes/group/color in memory.
func (t *Tracker) UpdateAnnotation(mac, ip, alias, notes, group, color, typeOverride string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, h := range t.hosts {
		if h.IP == ip && (mac == "" || h.MAC == mac) {
			h.Alias = alias
			h.Notes = notes
			h.Group = group
			h.Color = color
			h.TypeOverride = typeOverride
			dt, conf, reason := fingerprint.ClassifyHost(&h)
			h.DeviceType = dt
			h.TypeConfidence = conf
			h.TypeReason = reason
			t.hosts[k] = h
		}
	}
}

func (t *Tracker) updateReliabilityLocked(h *models.Host) {
	if h.IgnoreReliability {
		h.WatchSeen = 0
		h.WatchTotal = 0
		h.ReliabilityPct = 0
		h.ReliabilityLabel = ""
		return
	}
	if h.WatchTotal <= 0 {
		h.ReliabilityPct = 0
		h.ReliabilityLabel = ""
		return
	}
	pct := float64(h.WatchSeen) * 100.0 / float64(h.WatchTotal)
	pct = float64(int(pct*10+0.5)) / 10
	h.ReliabilityPct = pct
	minRuns := t.cfg.MinReliableRuns
	if minRuns < 3 {
		minRuns = 5
	}
	if h.WatchTotal < minRuns {
		h.ReliabilityLabel = ""
		return
	}
	switch {
	case pct >= 98:
		h.ReliabilityLabel = "stable"
	case pct >= 85:
		h.ReliabilityLabel = "fair"
	default:
		h.ReliabilityLabel = "unstable"
	}
}

// RecordExternalEvent appends an event emitted outside full Watch sweeps (e.g. Background Guard)
// so it receives a stable ID, counts toward unread badges, supports Mark Read, and exports cleanly.
func (t *Tracker) RecordExternalEvent(ev models.ChangeEvent) models.ChangeEvent {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.appendEventLocked(ev)
}

// UpsertHost updates an already-tracked host's live status in memory (preserving Watch reliability
// and user annotations) when refreshed on demand or live-tested via Host Diagnostic.
func (t *Tracker) UpsertHost(updated models.Host) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, h := range t.hosts {
		if h.IP == updated.IP {
			updated.WatchSeen = h.WatchSeen
			updated.WatchTotal = h.WatchTotal
			updated.ReliabilityPct = h.ReliabilityPct
			updated.ReliabilityLabel = h.ReliabilityLabel
			if updated.Alias == "" {
				updated.Alias = h.Alias
			}
			if updated.Notes == "" {
				updated.Notes = h.Notes
			}
			if updated.Group == "" {
				updated.Group = h.Group
			}
			if updated.Color == "" {
				updated.Color = h.Color
			}
			if updated.TypeOverride == "" {
				updated.TypeOverride = h.TypeOverride
			}
			updated.Hopping = h.Hopping
			updated.InBaseline = h.InBaseline
			updated.IgnoreReliability = h.IgnoreReliability
			if updated.VendorOverride == "" && h.VendorOverride != "" {
				updated.VendorOverride = h.VendorOverride
				updated.Vendor = h.Vendor
			}
			t.hosts[k] = updated
			t.rebuildIPMapLocked()
			return
		}
	}
}

func (t *Tracker) appendEventLocked(ev models.ChangeEvent) models.ChangeEvent {
	t.nextEventID++
	ev.ID = t.nextEventID
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now()
	}
	ev.Cycle = t.cycle
	t.events = append(t.events, ev)
	if len(t.events) > maxEvents {
		t.events = append([]models.ChangeEvent(nil), t.events[len(t.events)-maxEvents:]...)
	}
	return ev
}

func (t *Tracker) rebuildIPMapLocked() {
	m := make(map[string]string, len(t.hosts))
	for k, h := range t.hosts {
		if h.IP != "" && h.MonitorState != "offline" {
			m[h.IP] = k
		}
	}
	t.ipToKey = m
}

func diffPorts(prev, curr []int) (opened, closed []int) {
	pm := make(map[int]bool, len(prev))
	cm := make(map[int]bool, len(curr))
	for _, p := range prev {
		pm[p] = true
	}
	for _, p := range curr {
		cm[p] = true
		if !pm[p] {
			opened = append(opened, p)
		}
	}
	for _, p := range prev {
		if !cm[p] {
			closed = append(closed, p)
		}
	}
	sort.Ints(opened)
	sort.Ints(closed)
	return opened, closed
}

func joinInts(vals []int) string {
	s := make([]string, len(vals))
	for i, v := range vals {
		s[i] = strconv.Itoa(v)
	}
	return strings.Join(s, ",")
}

func bestName(h models.Host) string {
	for _, v := range []string{h.Alias, h.Hostname, h.UPNPName, h.HTTPTitle, h.NetBIOSName} {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func fallback(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

func ipSortKey(ip string) uint32 {
	parts := strings.Split(ip, ".")
	if len(parts) != 4 {
		return 0
	}
	var out uint32
	for _, p := range parts {
		v, err := strconv.Atoi(p)
		if err != nil {
			return 0
		}
		out = (out << 8) | uint32(v&0xFF)
	}
	return out
}
