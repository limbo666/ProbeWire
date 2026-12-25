package lan

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/probewire/probewire/internal/fingerprint"
	"github.com/probewire/probewire/internal/models"
	"github.com/probewire/probewire/internal/netinfo"
)

const maxScanIPs = 1024 // Safety guard for v0.1.0 (/22 max unless raised in later versions)

// Callbacks receives real-time updates while a scan is running.
type Callbacks struct {
	OnProgress func(p models.ScanProgress)
	OnHost     func(h models.Host)
}

// Scan executes a concurrent LAN sweep over cfg.CIDR (or the first active adapter).
func Scan(ctx context.Context, cfg models.ScanConfig, cb Callbacks) (models.ScanSummary, error) {
	started := time.Now()
	defaults := models.DefaultScanConfig()

	if cfg.TimeoutMs <= 0 {
		cfg.TimeoutMs = defaults.TimeoutMs
	}
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = defaults.Concurrency
	}
	if cfg.Concurrency > 128 {
		cfg.Concurrency = 128
	}
	if !cfg.UseARP && !cfg.UseICMP && !cfg.UseTCP {
		cfg.UseARP = true
		cfg.UseICMP = true
	}
	if cfg.UseTCP && len(cfg.Ports) == 0 {
		cfg.Ports = defaults.Ports
	}

	adapters, _ := netinfo.ListAdapters()
	selected := pickAdapter(adapters, cfg.AdapterName, cfg.CIDR)

	if cfg.CIDR == "" {
		if selected == nil {
			return models.ScanSummary{}, errors.New("no active IPv4 network adapter found")
		}
		cfg.CIDR = selected.CIDR
	}

	ips, err := expandCIDR(cfg.CIDR)
	if err != nil {
		return models.ScanSummary{}, err
	}
	if len(ips) == 0 {
		return models.ScanSummary{}, fmt.Errorf("no scannable host IPs in %s", cfg.CIDR)
	}
	if len(ips) > maxScanIPs {
		return models.ScanSummary{}, fmt.Errorf("subnet %s has %d hosts (v0.1.0 cap is %d; narrow CIDR e.g. /24)", cfg.CIDR, len(ips), maxScanIPs)
	}

	selfIP := ""
	selfMAC := ""
	gatewayIP := ""
	adapterName := cfg.AdapterName
	if selected != nil {
		selfIP = selected.IP
		selfMAC = selected.MAC
		gatewayIP = selected.Gateway
		if adapterName == "" {
			adapterName = selected.Name
		}
	}

	// Snapshot current ARP cache before active probes.
	arpCache := map[string]string{}
	if cfg.UseARP {
		arpCache = readARPTable()
	}

	timeout := time.Duration(cfg.TimeoutMs) * time.Millisecond
	total := len(ips)
	var (
		scanned atomic.Int64
		found   atomic.Int64
		mu      sync.Mutex
		cbMu    sync.Mutex
		lastPct int64 = -1
		hosts   []models.Host
	)

	emitProgress := func(phase, currentIP string, force bool) {
		if cb.OnProgress == nil {
			return
		}
		cbMu.Lock()
		defer cbMu.Unlock()
		s := int(scanned.Load())
		pct := 0
		if total > 0 {
			pct = (s * 100) / total
		}
		if !force && int64(pct) <= lastPct && s < total {
			return
		}
		lastPct = int64(pct)
		cb.OnProgress(models.ScanProgress{
			Scanned:   s,
			Total:     total,
			Found:     int(found.Load()),
			Percent:   pct,
			Phase:     phase,
			CurrentIP: currentIP,
		})
	}

	emitProgress("Scanning subnet", cfg.CIDR, true)

	jobs := make(chan net.IP, total)
	for _, ip := range ips {
		jobs <- ip
	}
	close(jobs)

	var wg sync.WaitGroup
	workers := cfg.Concurrency
	if workers > total {
		workers = total
	}

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ip := range jobs {
				if ctx.Err() != nil {
					return
				}
				ipStr := ip.String()
				now := time.Now()
				var (
					alive bool
					rtt   float64
					mac   string
					modes []string
				)

				isSelf := ipStr == selfIP
				isGateway := ipStr == gatewayIP

				if isSelf {
					alive = true
					mac = selfMAC
					modes = append(modes, "self")
				} else {
					// 1. ICMP Echo probe (fast, native, accurate RTT)
					if cfg.UseICMP {
						if ok, ms := icmpPing(ip, timeout); ok {
							alive = true
							rtt = ms
							modes = append(modes, "icmp")
						}
					}

					// 2. ARP Layer-2 probe (catches ICMP-stealth hosts & fetches exact MAC)
					if cfg.UseARP {
						if cached, ok := arpCache[ipStr]; ok {
							mac = cached
						}
						if activeMAC, ok := sendARP(ip); ok {
							alive = true
							mac = activeMAC
							modes = append(modes, "arp")
						} else if mac != "" && !alive {
							// Keep cached ARP only if confirmed by ICMP/TCP later unless ARP-only mode.
							if !cfg.UseICMP && !cfg.UseTCP {
								alive = true
								modes = append(modes, "arp-cache")
							}
						}
					}

					// 3. TCP quick fallback if ICMP + ARP both missed
					if !alive && cfg.UseTCP && ctx.Err() == nil {
						if ok, ms, _ := tcpAlive(ctx, ipStr, cfg.Ports, timeout); ok {
							alive = true
							if rtt == 0 {
								rtt = ms
							}
							modes = append(modes, "tcp")
						}
					}
				}

				if alive {
					// Re-check ARP table for MAC if we got reply via ICMP/TCP.
					if cfg.UseARP && mac == "" {
						if activeMAC, ok := sendARP(ip); ok {
							mac = activeMAC
						}
					}

					var openPorts []int
					if cfg.UseTCP && ctx.Err() == nil {
						openPorts = probePorts(ctx, ipStr, cfg.Ports, timeout)
					}

					hostname := ""
					if cfg.ResolveDNS && ctx.Err() == nil {
						hostname = resolvePTR(ctx, ipStr)
					}

					vendor, randomized := fingerprint.LookupVendor(mac)
					deviceType := fingerprint.GuessDeviceType(vendor, hostname, openPorts, isGateway)

					h := models.Host{
						IP:             ipStr,
						MAC:            mac,
						Hostname:       hostname,
						Vendor:         vendor,
						RandomizedMAC:  randomized,
						DeviceType:     deviceType,
						Online:         true,
						IsSelf:         isSelf,
						IsGateway:      isGateway,
						RTTMs:          round1(rtt),
						OpenPorts:      openPorts,
						DiscoveryModes: modes,
						FirstSeen:      now,
						LastSeen:       now,
					}

					mu.Lock()
					hosts = append(hosts, h)
					mu.Unlock()
					found.Add(1)
					if cb.OnHost != nil {
						cb.OnHost(h)
					}
				}

				scanned.Add(1)
				emitProgress("Scanning subnet", ipStr, false)
			}
		}()
	}

	wg.Wait()

	// Sort hosts cleanly by numeric IPv4 address.
	sort.Slice(hosts, func(i, j int) bool {
		return ipLess(hosts[i].IP, hosts[j].IP)
	})

	finished := time.Now()
	cancelled := ctx.Err() != nil
	phase := "Complete"
	if cancelled {
		phase = "Cancelled"
	}
	emitProgress(phase, "", true)

	return models.ScanSummary{
		CIDR:       cfg.CIDR,
		Adapter:    adapterName,
		StartedAt:  started,
		FinishedAt: finished,
		DurationMs: finished.Sub(started).Milliseconds(),
		TotalIPs:   total,
		FoundHosts: len(hosts),
		Cancelled:  cancelled,
		Hosts:      hosts,
	}, nil
}

func resolvePTR(ctx context.Context, ip string) string {
	rCtx, cancel := context.WithTimeout(ctx, 350*time.Millisecond)
	defer cancel()
	names, err := net.DefaultResolver.LookupAddr(rCtx, ip)
	if err != nil || len(names) == 0 {
		return ""
	}
	return strings.TrimSuffix(names[0], ".")
}

func expandCIDR(cidr string) ([]net.IP, error) {
	_, ipNet, err := net.ParseCIDR(strings.TrimSpace(cidr))
	if err != nil {
		return nil, fmt.Errorf("invalid CIDR %q: %w", cidr, err)
	}
	v4 := ipNet.IP.To4()
	if v4 == nil {
		return nil, errors.New("only IPv4 CIDRs are supported in v0.1.0")
	}

	ones, bits := ipNet.Mask.Size()
	if bits != 32 {
		return nil, errors.New("invalid IPv4 mask")
	}

	start := binary.BigEndian.Uint32(v4)
	hostCount := uint32(1) << (32 - ones)

	var ips []net.IP
	first := start
	last := start + hostCount
	if ones <= 30 {
		// Exclude network and broadcast addresses.
		first++
		last--
	}
	for n := first; n < last; n++ {
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], n)
		ips = append(ips, net.IPv4(b[0], b[1], b[2], b[3]))
	}
	return ips, nil
}

func ipLess(a, b string) bool {
	pa := net.ParseIP(a).To4()
	pb := net.ParseIP(b).To4()
	if pa == nil || pb == nil {
		return a < b
	}
	return binary.BigEndian.Uint32(pa) < binary.BigEndian.Uint32(pb)
}

func round1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10
}

// pickAdapter selects the explicit adapter, matches by CIDR subnet, or prefers a real
// physical interface with a default gateway (Ethernet before Wi-Fi, skipping virtual NICs).
func pickAdapter(adapters []models.AdapterInfo, name, cidr string) *models.AdapterInfo {
	if len(adapters) == 0 {
		return nil
	}
	if name != "" {
		for i := range adapters {
			if strings.EqualFold(adapters[i].Name, name) {
				return &adapters[i]
			}
		}
	}
	if cidr != "" {
		if _, targetNet, err := net.ParseCIDR(strings.TrimSpace(cidr)); err == nil {
			for i := range adapters {
				if ip := net.ParseIP(adapters[i].IP); ip != nil && targetNet.Contains(ip) {
					return &adapters[i]
				}
			}
		}
	}
	rank := func(a models.AdapterInfo) int {
		score := 0
		if a.Type != "virtual" {
			score += 100
		}
		if a.Gateway != "" {
			score += 50
		}
		if a.Type == "ethernet" {
			score += 20
		} else if a.IsWireless {
			score += 10
		}
		return score
	}
	best := 0
	for i := 1; i < len(adapters); i++ {
		if rank(adapters[i]) > rank(adapters[best]) {
			best = i
		}
	}
	return &adapters[best]
}
