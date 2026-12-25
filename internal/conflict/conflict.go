package conflict

import (
	"context"
	"fmt"
	"net"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/probewire/probewire/internal/discovery/lan"
	"github.com/probewire/probewire/internal/executil"
	"github.com/probewire/probewire/internal/fingerprint"
	"github.com/probewire/probewire/internal/netinfo"
)

// ObservedMAC summarizes how often a distinct MAC answered for a target IP.
type ObservedMAC struct {
	MAC       string    `json:"mac"`
	Vendor    string    `json:"vendor"`
	Count     int       `json:"count"`
	FirstSeen time.Time `json:"firstSeen"`
	LastSeen  time.Time `json:"lastSeen"`
}

// Report contains the result of a multi-sample active IP conflict check.
type Report struct {
	IP               string        `json:"ip"`
	Samples          int           `json:"samples"`
	ConflictDetected bool          `json:"conflictDetected"`
	Confidence       string        `json:"confidence"` // none, suspected, confirmed
	MACs             []ObservedMAC `json:"macs"`
	TTLs             []int         `json:"ttls"`
	Reasons          []string      `json:"reasons"`
	Recommendation   string        `json:"recommendation"`
	IsSelfIP         bool          `json:"isSelfIp"`
	SelfAdapter      string        `json:"selfAdapter,omitempty"`
	GatewayURL       string        `json:"gatewayUrl,omitempty"`
	CheckedAt        time.Time     `json:"checkedAt"`
}

// OSFamily maps an ICMP TTL to a coarse OS stack bucket (used to spot OS flipping on one IP).
func OSFamily(ttl int) string {
	switch {
	case ttl <= 0:
		return ""
	case ttl <= 64:
		return "linux_64"
	case ttl <= 128:
		return "windows_128"
	default:
		return "net_255"
	}
}

// CheckIP runs a bounded multi-sample SendARP + ICMP TTL probe on an IPv4 address.
// Zero raw sockets or packet spoofing — safe for production LANs.
func CheckIP(ctx context.Context, ipStr string, samples int) (Report, error) {
	ip := net.ParseIP(strings.TrimSpace(ipStr)).To4()
	if ip == nil {
		return Report{}, fmt.Errorf("invalid IPv4 address %q", ipStr)
	}
	if samples < 3 {
		samples = 5
	}
	if samples > 15 {
		samples = 15
	}

	rep := Report{
		IP:         ip.String(),
		Samples:    samples,
		Confidence: "none",
		CheckedAt:  time.Now(),
	}

	// Determine if target is our own PC IP and locate the gateway URL for quick remediation.
	adapters, _ := netinfo.ListAdapters()
	for _, a := range adapters {
		if a.IP == rep.IP {
			rep.IsSelfIP = true
			rep.SelfAdapter = a.Name
		}
		if a.Gateway != "" && rep.GatewayURL == "" {
			if _, ipNet, err := net.ParseCIDR(a.CIDR); err == nil && ipNet.Contains(ip) {
				rep.GatewayURL = "http://" + a.Gateway
			}
		}
	}

	macSeen := make(map[string]*ObservedMAC)
	ttlSeen := make(map[int]bool)
	ttlFamilies := make(map[string]bool)

	recordMAC := func(raw string, ts time.Time) {
		norm := fingerprint.NormalizeMAC(raw)
		if norm == "" || norm == "00:00:00:00:00:00" {
			return
		}
		if cur, ok := macSeen[norm]; ok {
			cur.Count++
			cur.LastSeen = ts
		} else {
			vendor, _ := fingerprint.LookupVendor(norm)
			macSeen[norm] = &ObservedMAC{
				MAC:       norm,
				Vendor:    vendor,
				Count:     1,
				FirstSeen: ts,
				LastSeen:  ts,
			}
		}
	}

	for i := 0; i < samples; i++ {
		if ctx.Err() != nil {
			rep.Samples = i
			break
		}
		now := time.Now()
		if mac, ok := lan.ProbeARP(ip); ok {
			recordMAC(mac, now)
		}
		if ok, _, ttl := lan.PingOnce(ip, 600*time.Millisecond); ok && ttl > 0 {
			ttlSeen[ttl] = true
			if fam := OSFamily(ttl); fam != "" {
				ttlFamilies[fam] = true
			}
		}
		if i+1 < samples {
			select {
			case <-ctx.Done():
			case <-time.After(180 * time.Millisecond):
			}
		}
	}

	for _, entry := range macSeen {
		rep.MACs = append(rep.MACs, *entry)
	}
	sort.Slice(rep.MACs, func(i, j int) bool {
		if rep.MACs[i].Count != rep.MACs[j].Count {
			return rep.MACs[i].Count > rep.MACs[j].Count
		}
		return rep.MACs[i].MAC < rep.MACs[j].MAC
	})

	for t := range ttlSeen {
		rep.TTLs = append(rep.TTLs, t)
	}
	sort.Ints(rep.TTLs)

	// Evaluate evidence
	if len(rep.MACs) > 1 {
		rep.ConflictDetected = true
		rep.Confidence = "confirmed"
		rep.Reasons = append(rep.Reasons, fmt.Sprintf("%d distinct MAC addresses answered for %s during %d probes", len(rep.MACs), rep.IP, rep.Samples))
	}
	if len(ttlFamilies) > 1 {
		rep.ConflictDetected = true
		if rep.Confidence == "none" {
			rep.Confidence = "suspected"
		}
		rep.Reasons = append(rep.Reasons, fmt.Sprintf("ICMP TTL flipped across OS stacks (%v)", rep.TTLs))
	}

	if rep.ConflictDetected {
		if rep.IsSelfIP {
			rep.Recommendation = "This conflict involves your own PC. Try 'Renew DHCP' to request a clean lease, then check static IP assignments on your router."
		} else {
			rep.Recommendation = "Open your router/DHCP admin panel to inspect leases, reserve separate static IPs per MAC, or exclude static devices (cameras/printers) from the DHCP pool."
		}
	} else if len(rep.MACs) == 0 && len(rep.TTLs) == 0 {
		rep.Recommendation = "No host answered. If you expect a conflict, run continuous Host Diagnostic to catch intermittent flapping."
	} else {
		rep.Recommendation = "No active IP conflict detected during this check. Keep Watch or Host Diagnostic running if drops occur intermittently."
	}

	return rep, nil
}

// CheckWindowsEvent4199 inspects the Windows System Event Log for recent Event ID 4199
// (Tcpip duplicate IPv4 address conflict detected by the OS).
func CheckWindowsEvent4199(ctx context.Context) (string, error) {
	cCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := executil.HideWindow(exec.CommandContext(cCtx, "wevtutil", "qe", "System",
		"/q:*[System[(EventID=4199)]]", "/c:5", "/rd:true", "/f:text"))
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		if text == "" {
			return "No Windows Event ID 4199 records (or Event Log access restricted).", nil
		}
		return text, nil
	}
	if text == "" {
		return "No Windows duplicate-IP conflict events (Event ID 4199) found.", nil
	}
	return text, nil
}
