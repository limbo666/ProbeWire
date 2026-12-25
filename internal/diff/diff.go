package diff

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/probewire/probewire/internal/models"
)

// Item represents one host comparison row between two scan snapshots.
type Item struct {
	Status       string `json:"status"` // added | removed | changed | unchanged
	Key          string `json:"key"`
	IP           string `json:"ip"`
	OldIP        string `json:"oldIp,omitempty"`
	MAC          string `json:"mac"`
	OldMAC       string `json:"oldMac,omitempty"`
	Name         string `json:"name"`
	Vendor       string `json:"vendor"`
	DeviceType   string `json:"deviceType"`
	PortsAdded   []int  `json:"portsAdded,omitempty"`
	PortsRemoved []int  `json:"portsRemoved,omitempty"`
	Details      string `json:"details"`
}

// Report summarizes differences between a baseline (old) and target (new) snapshot.
type Report struct {
	BaseLabel      string    `json:"baseLabel"`
	TargetLabel    string    `json:"targetLabel"`
	GeneratedAt    time.Time `json:"generatedAt"`
	BaseCount      int       `json:"baseCount"`
	TargetCount    int       `json:"targetCount"`
	AddedCount     int       `json:"addedCount"`
	RemovedCount   int       `json:"removedCount"`
	ChangedCount   int       `json:"changedCount"`
	UnchangedCount int       `json:"unchangedCount"`
	Items          []Item    `json:"items"`
}

// LoadHosts reads a ProbeWire JSON export (supports either ScanSummary object or raw []Host array).
func LoadHosts(path string) ([]models.Host, string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, path, fmt.Errorf("snapshot file is empty")
	}
	if trimmed[0] == '[' {
		var hosts []models.Host
		if err := json.Unmarshal(trimmed, &hosts); err != nil {
			return nil, path, fmt.Errorf("invalid host list JSON: %w", err)
		}
		return hosts, path, nil
	}
	var sum models.ScanSummary
	if err := json.Unmarshal(trimmed, &sum); err != nil {
		return nil, path, fmt.Errorf("invalid scan summary JSON: %w", err)
	}
	label := path
	if !sum.FinishedAt.IsZero() {
		label = fmt.Sprintf("%s (%s)", path, sum.FinishedAt.Format("2006-01-02 15:04"))
	}
	return sum.Hosts, label, nil
}

// Compare computes added, removed, changed, and unchanged hosts between oldHosts and newHosts.
// Duplicate MACs appearing across multiple IPs are keyed by IP to avoid false IP_CHANGED flaps.
func Compare(oldHosts, newHosts []models.Host, baseLabel, targetLabel string) Report {
	dupMAC := map[string]bool{}
	countMACs := func(list []models.Host) {
		c := map[string]int{}
		for _, h := range list {
			m := strings.ToUpper(strings.TrimSpace(h.MAC))
			if m != "" && m != "00:00:00:00:00:00" {
				c[m]++
			}
		}
		for m, n := range c {
			if n > 1 {
				dupMAC[m] = true
			}
		}
	}
	countMACs(oldHosts)
	countMACs(newHosts)

	keyOf := func(h models.Host) string {
		m := strings.ToUpper(strings.TrimSpace(h.MAC))
		if m == "" || m == "00:00:00:00:00:00" || dupMAC[m] || h.DuplicateMAC {
			return "ip:" + strings.TrimSpace(h.IP)
		}
		return "mac:" + m
	}

	oldMap := make(map[string]models.Host, len(oldHosts))
	newMap := make(map[string]models.Host, len(newHosts))
	oldByIP := make(map[string]string, len(oldHosts))
	for _, h := range oldHosts {
		k := keyOf(h)
		oldMap[k] = h
		oldByIP[strings.TrimSpace(h.IP)] = k
	}
	for _, h := range newHosts {
		newMap[keyOf(h)] = h
	}

	rep := Report{
		BaseLabel:   baseLabel,
		TargetLabel: targetLabel,
		GeneratedAt: time.Now(),
		BaseCount:   len(oldHosts),
		TargetCount: len(newHosts),
	}

	// Track keys matched by IP-replacement so we emit one clean "changed" item instead of add+remove.
	matchedOld := map[string]bool{}
	for nk, nh := range newMap {
		if oh, ok := oldMap[nk]; ok {
			matchedOld[nk] = true
			item := diffPair(nk, oh, nh)
			rep.Items = append(rep.Items, item)
			switch item.Status {
			case "changed":
				rep.ChangedCount++
			default:
				rep.UnchangedCount++
			}
			continue
		}
		// Check if an old unmatched MAC-keyed host existed on this exact IP (MAC replaced).
		if okKey, exists := oldByIP[strings.TrimSpace(nh.IP)]; exists && !matchedOld[okKey] {
			if _, stillPresent := newMap[okKey]; !stillPresent {
				oh := oldMap[okKey]
				matchedOld[okKey] = true
				item := diffPair(nk, oh, nh)
				rep.Items = append(rep.Items, item)
				rep.ChangedCount++
				continue
			}
		}
		rep.AddedCount++
		rep.Items = append(rep.Items, Item{
			Status:     "added",
			Key:        nk,
			IP:         nh.IP,
			MAC:        nh.MAC,
			Name:       bestName(nh),
			Vendor:     nh.Vendor,
			DeviceType: nh.DeviceType,
			PortsAdded: append([]int(nil), nh.OpenPorts...),
			Details:    fmt.Sprintf("New host in target (%s)", emptyOr(nh.Vendor, "Unknown")),
		})
	}

	for okKey, oh := range oldMap {
		if matchedOld[okKey] {
			continue
		}
		rep.RemovedCount++
		rep.Items = append(rep.Items, Item{
			Status:       "removed",
			Key:          okKey,
			IP:           oh.IP,
			MAC:          oh.MAC,
			Name:         bestName(oh),
			Vendor:       oh.Vendor,
			DeviceType:   oh.DeviceType,
			PortsRemoved: append([]int(nil), oh.OpenPorts...),
			Details:      fmt.Sprintf("Missing from target (was %s)", emptyOr(oh.Vendor, "Unknown")),
		})
	}

	rank := map[string]int{"added": 0, "removed": 1, "changed": 2, "unchanged": 3}
	sort.Slice(rep.Items, func(i, j int) bool {
		if rank[rep.Items[i].Status] != rank[rep.Items[j].Status] {
			return rank[rep.Items[i].Status] < rank[rep.Items[j].Status]
		}
		return ipLess(rep.Items[i].IP, rep.Items[j].IP)
	})
	return rep
}

func diffPair(key string, oh, nh models.Host) Item {
	var notes []string
	oldIP, oldMAC := "", ""
	if oh.IP != nh.IP {
		oldIP = oh.IP
		notes = append(notes, fmt.Sprintf("IP %s → %s", oh.IP, nh.IP))
	}
	if !strings.EqualFold(oh.MAC, nh.MAC) {
		oldMAC = oh.MAC
		notes = append(notes, fmt.Sprintf("MAC %s → %s", emptyOr(oh.MAC, "-"), emptyOr(nh.MAC, "-")))
	}
	pAdd, pRem := diffPorts(oh.OpenPorts, nh.OpenPorts)
	if len(pAdd) > 0 {
		notes = append(notes, fmt.Sprintf("+ports [%s]", joinInts(pAdd)))
	}
	if len(pRem) > 0 {
		notes = append(notes, fmt.Sprintf("-ports [%s]", joinInts(pRem)))
	}
	if on, nn := bestName(oh), bestName(nh); on != nn && (on != "" || nn != "") {
		notes = append(notes, fmt.Sprintf("Name %q → %q", on, nn))
	}
	if oh.DeviceType != nh.DeviceType && (oh.DeviceType != "" || nh.DeviceType != "") {
		notes = append(notes, fmt.Sprintf("Type %s → %s", emptyOr(oh.DeviceType, "-"), emptyOr(nh.DeviceType, "-")))
	}

	status := "unchanged"
	details := "No changes"
	if len(notes) > 0 {
		status = "changed"
		details = strings.Join(notes, "; ")
	}
	return Item{
		Status:       status,
		Key:          key,
		IP:           nh.IP,
		OldIP:        oldIP,
		MAC:          nh.MAC,
		OldMAC:       oldMAC,
		Name:         bestName(nh),
		Vendor:       emptyOr(nh.Vendor, oh.Vendor),
		DeviceType:   emptyOr(nh.DeviceType, oh.DeviceType),
		PortsAdded:   pAdd,
		PortsRemoved: pRem,
		Details:      details,
	}
}

func diffPorts(oldP, newP []int) (added, removed []int) {
	om := make(map[int]bool, len(oldP))
	nm := make(map[int]bool, len(newP))
	for _, p := range oldP {
		om[p] = true
	}
	for _, p := range newP {
		nm[p] = true
	}
	for p := range nm {
		if !om[p] {
			added = append(added, p)
		}
	}
	for p := range om {
		if !nm[p] {
			removed = append(removed, p)
		}
	}
	sort.Ints(added)
	sort.Ints(removed)
	return added, removed
}

// ToJSON serializes rep as formatted JSON.
func ToJSON(rep Report) ([]byte, error) {
	return json.MarshalIndent(rep, "", "  ")
}

// ToCSV serializes non-unchanged (or all) items to RFC-4180 CSV.
func ToCSV(rep Report, includeUnchanged bool) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"Status", "IP", "OldIP", "MAC", "OldMAC", "Name", "Vendor", "Type", "PortsAdded", "PortsRemoved", "Details"})
	for _, it := range rep.Items {
		if it.Status == "unchanged" && !includeUnchanged {
			continue
		}
		_ = w.Write([]string{
			strings.ToUpper(it.Status), it.IP, it.OldIP, it.MAC, it.OldMAC,
			it.Name, it.Vendor, it.DeviceType, joinInts(it.PortsAdded), joinInts(it.PortsRemoved), it.Details,
		})
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

func bestName(h models.Host) string {
	for _, v := range []string{h.Alias, h.Hostname, h.NetBIOSName, h.MDNSHostname, h.HTTPTitle} {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func emptyOr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func joinInts(nums []int) string {
	if len(nums) == 0 {
		return ""
	}
	s := make([]string, len(nums))
	for i, n := range nums {
		s[i] = strconv.Itoa(n)
	}
	return strings.Join(s, ",")
}

func ipLess(a, b string) bool {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	if len(pa) == 4 && len(pb) == 4 {
		for i := 0; i < 4; i++ {
			na, ea := strconv.Atoi(pa[i])
			nb, eb := strconv.Atoi(pb[i])
			if ea == nil && eb == nil && na != nb {
				return na < nb
			}
		}
	}
	return a < b
}
