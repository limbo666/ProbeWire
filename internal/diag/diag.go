package diag

import (
	"context"
	"fmt"
	"math"
	"net"
	"strings"
	"time"

	"github.com/probewire/probewire/internal/discovery/lan"
	"github.com/probewire/probewire/internal/fingerprint"
)

// Config configures a targeted host reliability test (works for discovered or unreachable/new IPs).
type Config struct {
	Target      string `json:"target"`      // IPv4 or hostname
	Count       int    `json:"count"`       // 0 = continuous until stopped
	IntervalMs  int    `json:"intervalMs"`  // Delay between probes (default 1000ms)
	TimeoutMs   int    `json:"timeoutMs"`   // Per-probe timeout (default 1000ms)
	CheckARP    bool   `json:"checkArp"`    // Also probe Layer-2 SendARP (catches ICMP-blocking LAN devices)
	TCPPort     int    `json:"tcpPort"`     // Optional TCP port check (0 = disabled)
	StopOnReply bool   `json:"stopOnReply"` // Optional "alert & keep tracking" mode flag
}

// Sample records a single probe cycle against the target host.
type Sample struct {
	Seq       int       `json:"seq"`
	Timestamp time.Time `json:"timestamp"`
	IP        string    `json:"ip"`
	ICMPOK    bool      `json:"icmpOk"`
	RTTMs     float64   `json:"rttMs"`
	TTL       int       `json:"ttl"`
	ARPOK     bool      `json:"arpOk"`
	MAC       string    `json:"mac,omitempty"`
	Vendor    string    `json:"vendor,omitempty"`
	TCPState  string    `json:"tcpState,omitempty"` // "", "open", "closed", "timeout"
	TCPMs     float64   `json:"tcpMs,omitempty"`
	Reachable bool      `json:"reachable"` // True if ICMP, ARP, or TCP OPEN succeeded
	Event     string    `json:"event,omitempty"` // "came_online" or "went_offline"
}

// Stats holds running reliability statistics for a diagnostic session.
type Stats struct {
	Target           string    `json:"target"`
	ResolvedIP       string    `json:"resolvedIp"`
	Running          bool      `json:"running"`
	Sent             int       `json:"sent"`
	Received         int       `json:"received"`
	ICMPReceived     int       `json:"icmpReceived"`
	ARPReceived      int       `json:"arpReceived"`
	TCPOpenCount     int       `json:"tcpOpenCount"`
	Lost             int       `json:"lost"`
	LossPct          float64   `json:"lossPct"`
	ReliabilityPct   float64   `json:"reliabilityPct"`
	Verdict          string    `json:"verdict"` // Waiting, Stable, Fair, Unstable, Unreachable
	MinMs            float64   `json:"minMs"`
	AvgMs            float64   `json:"avgMs"`
	MaxMs            float64   `json:"maxMs"`
	JitterMs         float64   `json:"jitterMs"`
	LastTTL          int       `json:"lastTtl"`
	LastMAC          string    `json:"lastMac"`
	LastVendor       string    `json:"lastVendor"`
	ObservedMACs     []string  `json:"observedMacs,omitempty"`
	ObservedTTLs     []int     `json:"observedTtls,omitempty"`
	ConflictDetected bool      `json:"conflictDetected,omitempty"`
	Online           bool      `json:"online"`
	CurrentStreak    int       `json:"currentStreak"` // consecutive OK (>0) or Lost (<0)
	MaxOutageStreak  int       `json:"maxOutageStreak"`
	StateChanges     int       `json:"stateChanges"`
	LastStateChange  time.Time `json:"lastStateChange,omitempty"`
	StartedAt        time.Time `json:"startedAt"`
	LastError        string    `json:"lastError,omitempty"`
}

// ResolveTarget resolves an IPv4 literal or hostname into an IPv4 address.
func ResolveTarget(target string) (net.IP, error) {
	t := strings.TrimSpace(target)
	if t == "" {
		return nil, fmt.Errorf("enter an IPv4 address or hostname")
	}
	if ip := net.ParseIP(t).To4(); ip != nil {
		return ip, nil
	}
	addrs, err := net.LookupIP(t)
	if err != nil {
		return nil, fmt.Errorf("could not resolve %q: %w", t, err)
	}
	for _, a := range addrs {
		if v4 := a.To4(); v4 != nil {
			return v4, nil
		}
	}
	return nil, fmt.Errorf("no IPv4 address found for %q", t)
}

// Run executes the diagnostic loop, calling onUpdate after every sample.
func Run(ctx context.Context, cfg Config, onUpdate func(Sample, Stats)) (Stats, error) {
	ip, err := ResolveTarget(cfg.Target)
	if err != nil {
		return Stats{}, err
	}
	if cfg.IntervalMs < 200 {
		cfg.IntervalMs = 1000
	}
	if cfg.TimeoutMs < 150 {
		cfg.TimeoutMs = 1000
	}
	timeout := time.Duration(cfg.TimeoutMs) * time.Millisecond
	interval := time.Duration(cfg.IntervalMs) * time.Millisecond

	st := Stats{
		Target:     strings.TrimSpace(cfg.Target),
		ResolvedIP: ip.String(),
		Running:    true,
		Verdict:    "Testing",
		StartedAt:  time.Now(),
	}

	var (
		rttSum     float64
		rttCount   int
		prevRTT    float64
		hasPrevRTT bool
		jitterSum  float64
		jitterCnt  int
		hasState   bool
		prevOnline bool
		missRun    int
		macSet     = make(map[string]bool)
		ttlSet     = make(map[int]bool)
		ttlFamSet  = make(map[string]bool)
	)

	ipStr := ip.String()

	for seq := 1; cfg.Count == 0 || seq <= cfg.Count; seq++ {
		if ctx.Err() != nil {
			break
		}
		cycleStart := time.Now()
		s := Sample{
			Seq:       seq,
			Timestamp: cycleStart,
			IP:        ipStr,
		}

		// 1. ICMP Echo probe
		icmpOK, rtt, ttl := lan.PingOnce(ip, timeout)
		if icmpOK {
			s.ICMPOK = true
			s.RTTMs = round1(rtt)
			s.TTL = ttl
		}

		// 2. Optional Layer-2 ARP probe (works even when ICMP is blocked on LAN)
		if cfg.CheckARP {
			if mac, ok := lan.ProbeARP(ip); ok {
				s.ARPOK = true
				s.MAC = mac
				vendor, _ := fingerprint.LookupVendor(mac)
				s.Vendor = vendor
			}
		}

		// 3. Optional TCP port check
		if cfg.TCPPort > 0 && cfg.TCPPort <= 65535 && ctx.Err() == nil {
			tcpStart := time.Now()
			dialer := net.Dialer{Timeout: timeout}
			conn, err := dialer.DialContext(ctx, "tcp", fmt.Sprintf("%s:%d", ipStr, cfg.TCPPort))
			elapsed := round1(float64(time.Since(tcpStart).Microseconds()) / 1000.0)
			if err == nil {
				_ = conn.Close()
				s.TCPState = "open"
				s.TCPMs = elapsed
			} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
				s.TCPState = "timeout"
			} else {
				s.TCPState = "closed"
				s.TCPMs = elapsed
			}
		}

		s.Reachable = s.ICMPOK || s.ARPOK || s.TCPState == "open"

		// Update running statistics
		st.Sent = seq
		if s.ICMPOK {
			st.ICMPReceived++
			rttCount++
			rttSum += s.RTTMs
			if rttCount == 1 || s.RTTMs < st.MinMs {
				st.MinMs = s.RTTMs
			}
			if s.RTTMs > st.MaxMs {
				st.MaxMs = s.RTTMs
			}
			st.AvgMs = round1(rttSum / float64(rttCount))
			if hasPrevRTT {
				jitterSum += math.Abs(s.RTTMs - prevRTT)
				jitterCnt++
				st.JitterMs = round1(jitterSum / float64(jitterCnt))
			}
			prevRTT = s.RTTMs
			hasPrevRTT = true
			if s.TTL > 0 {
				st.LastTTL = s.TTL
				if !ttlSet[s.TTL] {
					ttlSet[s.TTL] = true
					st.ObservedTTLs = append(st.ObservedTTLs, s.TTL)
				}
				fam := "net"
				if s.TTL <= 64 {
					fam = "linux"
				} else if s.TTL <= 128 {
					fam = "win"
				}
				if !ttlFamSet[fam] {
					ttlFamSet[fam] = true
					if len(ttlFamSet) > 1 {
						st.ConflictDetected = true
						s.Event = "ip_conflict"
					}
				}
			}
		}
		if s.ARPOK {
			st.ARPReceived++
			st.LastMAC = s.MAC
			st.LastVendor = s.Vendor
			if !macSet[s.MAC] {
				macSet[s.MAC] = true
				st.ObservedMACs = append(st.ObservedMACs, s.MAC)
				if len(macSet) > 1 {
					st.ConflictDetected = true
					s.Event = "ip_conflict"
				}
			}
		}
		if s.TCPState == "open" {
			st.TCPOpenCount++
		}

		if s.Reachable {
			st.Received++
			missRun = 0
			if st.CurrentStreak >= 0 {
				st.CurrentStreak++
			} else {
				st.CurrentStreak = 1
			}
		} else {
			st.Lost++
			missRun++
			if missRun > st.MaxOutageStreak {
				st.MaxOutageStreak = missRun
			}
			if st.CurrentStreak <= 0 {
				st.CurrentStreak--
			} else {
				st.CurrentStreak = -1
			}
		}

		if hasState && prevOnline != s.Reachable {
			st.StateChanges++
			st.LastStateChange = s.Timestamp
			if s.Reachable {
				s.Event = "came_online"
			} else {
				s.Event = "went_offline"
			}
		}
		hasState = true
		prevOnline = s.Reachable
		st.Online = s.Reachable

		st.LossPct = round1(float64(st.Lost) * 100.0 / float64(st.Sent))
		st.ReliabilityPct = round1(float64(st.Received) * 100.0 / float64(st.Sent))
		st.Verdict = calcVerdict(st)

		if onUpdate != nil {
			onUpdate(s, st)
		}

		if cfg.Count > 0 && seq >= cfg.Count {
			break
		}
		wait := interval - time.Since(cycleStart)
		if wait < 50*time.Millisecond {
			wait = 50 * time.Millisecond
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}

	st.Running = false
	if onUpdate != nil {
		// Emit final status update with empty zero-seq sentinel? Better handled by caller diag:done!
	}
	return st, nil
}

func calcVerdict(st Stats) string {
	if st.ConflictDetected {
		return "IP CONFLICT"
	}
	if st.Sent == 0 {
		return "Waiting"
	}
	if st.Received == 0 {
		return "Unreachable / Waiting"
	}
	if st.LossPct == 0 && st.JitterMs < 15 && st.AvgMs < 50 {
		return "Stable"
	}
	if st.LossPct <= 5 && st.JitterMs < 40 {
		return "Good"
	}
	if st.LossPct <= 25 {
		return "Fair / Lossy"
	}
	return "Unstable"
}

func round1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10
}
