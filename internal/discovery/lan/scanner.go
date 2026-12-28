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

	"github.com/probewire/probewire/internal/discovery/probe"
	"github.com/probewire/probewire/internal/fingerprint"
	"github.com/probewire/probewire/internal/models"
	"github.com/probewire/probewire/internal/netinfo"
)

// Callbacks receives real-time updates while a scan is running.
type Callbacks struct {
	OnProgress func(p models.ScanProgress)
	OnHost     func(h models.Host)
	EnrichMeta func(h *models.Host)
}

// Scan executes a two-phase concurrent LAN sweep:
//   - Phase 1: fast host discovery (ICMP + retries, ARP cache + SendARP, parallel mDNS/SSDP)
//   - Phase 2: targeted enrichment ONLY on live hosts (rDNS, NetBIOS, TCP ports, banners, TLS, classification)
func Scan(ctx context.Context, cfg models.ScanConfig, cb Callbacks) (models.ScanSummary, error) {
	started := time.Now()
	defaults := models.DefaultScanConfig()

	if cfg.TimeoutMs <= 0 {
		cfg.TimeoutMs = defaults.TimeoutMs
	}
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = defaults.Concurrency
	}
	if cfg.Concurrency > 256 {
		cfg.Concurrency = 256
	}
	if cfg.Retries < 0 {
		cfg.Retries = 0
	}
	if cfg.Retries > 3 {
		cfg.Retries = 3
	}
	if cfg.Profile == "" {
		cfg.Profile = "standard"
	}
	if !cfg.UseARP && !cfg.UseICMP && !cfg.UseTCP {
		cfg.UseARP = true
		cfg.UseICMP = true
	}

	// Resolve port list from preset or custom spec.
	if cfg.UseTCP {
		if cfg.PortPreset == "custom" || strings.TrimSpace(cfg.CustomPorts) != "" {
			parsed, err := ParsePortList(cfg.CustomPorts)
			if err != nil {
				return models.ScanSummary{}, err
			}
			cfg.Ports = parsed
		} else if len(cfg.Ports) == 0 {
			if preset, ok := models.PortPresets[cfg.PortPreset]; ok {
				cfg.Ports = append([]int(nil), preset...)
			} else {
				cfg.Ports = defaults.Ports
			}
		}
	} else {
		cfg.Ports = nil
	}

	targetSpec := strings.TrimSpace(cfg.Targets)
	if targetSpec == "" {
		targetSpec = strings.TrimSpace(cfg.CIDR)
	}

	adapters, _ := netinfo.ListAdapters()
	selected := pickAdapter(adapters, cfg.AdapterName, targetSpec)
	if targetSpec == "" {
		if selected == nil {
			return models.ScanSummary{}, errors.New("no active IPv4 network adapter found")
		}
		targetSpec = selected.CIDR
	}

	ips, err := ParseTargets(targetSpec, cfg.Exclude)
	if err != nil {
		return models.ScanSummary{}, err
	}
	if len(ips) == 0 {
		return models.ScanSummary{}, errors.New("all targets were excluded")
	}

	selfIP, selfMAC, gatewayIP, adapterName := "", "", "", cfg.AdapterName
	if selected != nil {
		selfIP = selected.IP
		selfMAC = selected.MAC
		gatewayIP = selected.Gateway
		if adapterName == "" {
			adapterName = selected.Name
		}
	}

	timeout := time.Duration(cfg.TimeoutMs) * time.Millisecond
	total := len(ips)

	var (
		scanned  atomic.Int64
		found    atomic.Int64
		enriched atomic.Int64
		cbMu     sync.Mutex
		hostMu   sync.Mutex
		lastPct  int64 = -1
	)

	emitHost := func(h models.Host) {
		if cb.OnHost == nil {
			return
		}
		hostMu.Lock()
		cb.OnHost(h)
		hostMu.Unlock()
	}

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
			Enriched:  int(enriched.Load()),
			Percent:   pct,
			Phase:     phase,
			CurrentIP: currentIP,
		})
	}

	// Launch multicast discovery (mDNS, SSDP & WS-Discovery) in parallel with Phase 1 so it adds zero wait time!
	var (
		mdnsResults map[string]probe.MDNSResult
		ssdpResults map[string]probe.SSDPResult
		wsdResults  map[string]probe.WSDResult
		mcastWG     sync.WaitGroup
	)
	if cfg.UseMDNS {
		mcastWG.Add(1)
		go func() {
			defer mcastWG.Done()
			mdnsResults = probe.DiscoverMDNS(ctx, 2200*time.Millisecond)
		}()
	}
	if cfg.UseSSDP {
		mcastWG.Add(1)
		go func() {
			defer mcastWG.Done()
			ssdpResults = probe.DiscoverSSDP(ctx, 2200*time.Millisecond)
		}()
	}
	if cfg.UseMDNS || cfg.UseSSDP {
		mcastWG.Add(1)
		go func() {
			defer mcastWG.Done()
			wsdResults = probe.DiscoverWSD(ctx, 1800*time.Millisecond)
		}()
	}

	// Snapshot Windows ARP cache right before sweeping.
	arpCache := map[string]string{}
	if cfg.UseARP {
		arpCache = readARPTable()
	}

	// Keep SendARP bounded because unreachable ARP probes block in Windows kernel.
	arpSem := make(chan struct{}, 64)

	emitProgress("Phase 1/2: Host sweep", targetSpec, true)

	type aliveEntry struct {
		ip        string
		mac       string
		rtt       float64
		ttl       int
		modes     []string
		isSelf    bool
		isGateway bool
	}

	var (
		aliveMu sync.Mutex
		alives  []aliveEntry
	)

	jobs := make(chan net.IP, total)
	for _, ip := range ips {
		jobs <- ip
	}
	close(jobs)

	workers := cfg.Concurrency
	if workers > total {
		workers = total
	}

	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ip := range jobs {
				if ctx.Err() != nil {
					return
				}
				ipStr := ip.String()
				isSelf := ipStr == selfIP
				isGateway := ipStr == gatewayIP

				var (
					alive bool
					rtt   float64
					ttl   int
					mac   string
					modes []string
				)

				if isSelf {
					alive = true
					mac = selfMAC
					modes = append(modes, "self")
				} else {
					// 1. ICMP Echo (with retry backoff for sleepy Wi-Fi devices)
					if cfg.UseICMP {
						for attempt := 0; attempt <= cfg.Retries; attempt++ {
							if ctx.Err() != nil {
								break
							}
							if ok, ms, t := icmpPing(ip, timeout); ok {
								alive = true
								rtt = ms
								ttl = t
								modes = append(modes, "icmp")
								break
							}
							if attempt < cfg.Retries {
								select {
								case <-ctx.Done():
								case <-time.After(60 * time.Millisecond):
								}
							}
						}
					}

					// 2. Cached ARP hit check (instant)
					if cfg.UseARP {
						if cached, ok := arpCache[ipStr]; ok {
							mac = cached
						}
					}

					// 3. Active SendARP probe (skip on non-responders if AliveOnlyARP is enabled for fast large sweeps).
					// Retry once for already-alive hosts so ARP confirmation stays deterministic across runs.
					if cfg.UseARP && (!cfg.AliveOnlyARP || alive || mac != "") && ctx.Err() == nil {
						arpAttempts := 1
						if alive {
							arpAttempts = 2
						}
						for a := 0; a < arpAttempts; a++ {
							if ctx.Err() != nil {
								break
							}
							arpSem <- struct{}{}
							activeMAC, ok := sendARP(ip)
							<-arpSem
							if ok {
								alive = true
								mac = activeMAC
								modes = appendUnique(modes, "arp")
								break
							}
							if a+1 < arpAttempts {
								time.Sleep(50 * time.Millisecond)
							}
						}
					}

					// 4. TCP quick fallback when ICMP + ARP both missed
					if !alive && cfg.UseTCP && len(cfg.Ports) > 0 && ctx.Err() == nil {
						if ok, ms, _ := tcpAlive(ctx, ipStr, cfg.Ports, timeout); ok {
							alive = true
							rtt = ms
							modes = append(modes, "tcp")
						}
					}
				}

				if alive {
					now := time.Now()
					entry := aliveEntry{
						ip:        ipStr,
						mac:       mac,
						rtt:       rtt,
						ttl:       ttl,
						modes:     modes,
						isSelf:    isSelf,
						isGateway: isGateway,
					}
					aliveMu.Lock()
					alives = append(alives, entry)
					aliveMu.Unlock()
					found.Add(1)

					// Stream preliminary row immediately so the list fills live during discovery.
					// Skip streaming unfiltered preliminary rows when pre-filters (vendor/type) are active.
					if cfg.FilterVendor == "" && cfg.FilterType == "" {
						normMAC := fingerprint.NormalizeMAC(mac)
						vendor, randMAC := fingerprint.LookupVendor(normMAC)
						prelim := models.Host{
							IP:             ipStr,
							MAC:            normMAC,
							Vendor:         vendor,
							RandomizedMAC:  randMAC,
							OSHint:         fingerprint.OSHintFromTTL(ttl),
							TTL:            ttl,
							Online:         true,
							Probing:        true,
							IsSelf:         isSelf,
							IsGateway:      isGateway,
							RTTMs:          round1(rtt),
							DiscoveryModes: append([]string(nil), modes...),
							FirstSeen:      now,
							LastSeen:       now,
						}
						if cb.EnrichMeta != nil {
							cb.EnrichMeta(&prelim)
						}
						dt, conf, reason := fingerprint.ClassifyHost(&prelim)
						prelim.DeviceType = dt
						prelim.TypeConfidence = conf
						prelim.TypeReason = reason
						emitHost(prelim)
					}
				}

				scanned.Add(1)
				emitProgress("Phase 1/2: Host sweep", ipStr, false)
			}
		}()
	}
	wg.Wait()

	// Wait for parallel mDNS / SSDP collectors before enriching hosts.
	mcastWG.Wait()

	// Refresh ARP cache once more (ICMP/TCP traffic may have populated neighbors).
	if cfg.UseARP {
		for ip, m := range readARPTable() {
			if _, ok := arpCache[ip]; !ok {
				arpCache[ip] = m
			}
		}
	}

	// Phase 2: Targeted enrichment ONLY on discovered alive hosts!
	scanned.Store(0)
	total = len(alives)
	lastPct = -1
	emitProgress("Phase 2/2: Fingerprinting", "", true)

	var (
		hostsMu sync.Mutex
		hosts   []models.Host
	)

	enrichJobs := make(chan aliveEntry, len(alives))
	for _, entry := range alives {
		enrichJobs <- entry
	}
	close(enrichJobs)

	enrichWorkers := 12
	if enrichWorkers > len(alives) {
		enrichWorkers = len(alives)
	}
	if enrichWorkers < 1 {
		enrichWorkers = 1
	}

	for w := 0; w < enrichWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for entry := range enrichJobs {
				if ctx.Err() != nil {
					return
				}
				now := time.Now()
				mac := entry.mac
				if mac == "" {
					mac = arpCache[entry.ip]
				}
				mac = fingerprint.NormalizeMAC(mac)

				modes := append([]string(nil), entry.modes...)

				// DNS PTR (OS resolver first, then direct Gateway UDP/53 fallback for DHCP names!)
				hostname, nameSource := "", ""
				if cfg.ResolveDNS {
					hostname, nameSource = probe.ResolvePTRWithFallback(ctx, entry.ip, gatewayIP, minDur(timeout, 650*time.Millisecond))
					if nameSource == "gw-dns" {
						modes = appendUnique(modes, "gw-dns")
					}
				}

				// NetBIOS (UDP 137)
				nbName, nbGroup := "", ""
				if cfg.UseNetBIOS && !entry.isSelf {
					nbName, nbGroup = probe.QueryNetBIOS(ctx, entry.ip, minDur(timeout, 400*time.Millisecond))
					if nbName != "" {
						modes = appendUnique(modes, "netbios")
					}
				}

				// mDNS / DNS-SD results
				mdnsHost := ""
				var mdnsSvcs []string
				if res, ok := mdnsResults[entry.ip]; ok {
					mdnsHost = res.Hostname
					mdnsSvcs = res.Services
					if mdnsHost != "" || len(mdnsSvcs) > 0 {
						modes = appendUnique(modes, "mdns")
					}
				}

				// SSDP / UPnP results
				upnpName, upnpMfg, upnpModel, upnpServer := "", "", "", ""
				if res, ok := ssdpResults[entry.ip]; ok {
					upnpName = res.FriendlyName
					upnpMfg = res.Manufacturer
					upnpModel = res.ModelName
					upnpServer = res.Server
					modes = appendUnique(modes, "ssdp")
				}

				// WS-Discovery / ONVIF results
				wsdName := ""
				if res, ok := wsdResults[entry.ip]; ok {
					wsdName = res.Name
					modes = appendUnique(modes, "wsd")
				}

				// Best display hostname fallback chain
				if hostname == "" {
					switch {
					case mdnsHost != "":
						hostname, nameSource = mdnsHost, "mdns"
					case nbName != "":
						hostname, nameSource = nbName, "netbios"
					case upnpName != "":
						hostname, nameSource = upnpName, "ssdp"
					case wsdName != "":
						hostname, nameSource = wsdName, "wsd"
					}
				}

				// LLMNR (UDP 5355) unicast fallback only for hosts still lacking a name
				if hostname == "" && !entry.isSelf && cfg.ResolveDNS && ctx.Err() == nil {
					if ln := probe.QueryLLMNR(ctx, entry.ip, minDur(timeout, 350*time.Millisecond)); ln != "" {
						hostname, nameSource = ln, "llmnr"
						modes = appendUnique(modes, "llmnr")
					}
				}

				// TCP port scan
				var openPorts []int
				if cfg.UseTCP && len(cfg.Ports) > 0 && ctx.Err() == nil {
					openPorts = probePorts(ctx, entry.ip, cfg.Ports, timeout)
				}

				// Banner / TLS / SSH / RTSP probing
				httpTitle, httpServer, tlsSubj, tlsIss, sshBanner, rtspServer := "", "", "", "", "", ""
				var services []models.ServiceInfo
				hasPort := func(p int) bool {
					for _, op := range openPorts {
						if op == p {
							return true
						}
					}
					return false
				}

				if cfg.GrabBanners && ctx.Err() == nil {
					bt := minDur(timeout+200*time.Millisecond, 900*time.Millisecond)
					if hasPort(22) {
						sshBanner = probe.GrabSSH(ctx, entry.ip, 22, bt)
					}
					if hasPort(554) {
						rtspServer = probe.GrabRTSP(ctx, entry.ip, 554, bt)
					}
					for _, hp := range []int{80, 8080, 8000, 81, 8123, 5000} {
						if hasPort(hp) && httpTitle == "" {
							t, s := probe.GrabHTTP(ctx, entry.ip, hp, false, bt)
							if t != "" {
								httpTitle = t
							}
							if s != "" && httpServer == "" {
								httpServer = s
							}
						}
					}
					for _, sp := range []int{443, 8443, 8006, 5001, 9443} {
						if hasPort(sp) {
							if tlsSubj == "" {
								tlsSubj, tlsIss = probe.GrabTLSCert(ctx, entry.ip, sp, bt)
							}
							if httpTitle == "" {
								t, s := probe.GrabHTTP(ctx, entry.ip, sp, true, bt)
								if t != "" {
									httpTitle = t
								}
								if s != "" && httpServer == "" {
									httpServer = s
								}
							}
						}
					}
				}

				for _, p := range openPorts {
					svc := models.ServiceInfo{
						Port:  p,
						Proto: "tcp",
						Name:  probe.ServiceName(p),
					}
					switch p {
					case 22:
						svc.Banner = sshBanner
					case 554:
						svc.Banner = rtspServer
					case 80, 81, 8080, 8000, 8123, 5000:
						svc.Banner = firstNonEmpty(httpTitle, httpServer)
					case 443, 8443, 8006, 5001, 9443:
						svc.Banner = firstNonEmpty(httpTitle, tlsSubj, httpServer)
					}
					services = append(services, svc)
				}

				vendor, randomized := fingerprint.LookupVendor(mac)
				h := models.Host{
					IP:             entry.ip,
					Subnet:         MatchSubnet(entry.ip, targetSpec),
					MAC:            mac,
					Hostname:       hostname,
					NameSource:     nameSource,
					NetBIOSName:    nbName,
					Workgroup:      nbGroup,
					MDNSHostname:   mdnsHost,
					MDNSServices:   mdnsSvcs,
					UPNPName:       upnpName,
					UPNPMfg:        upnpMfg,
					UPNPModel:      upnpModel,
					UPNPServer:     upnpServer,
					HTTPTitle:      httpTitle,
					HTTPServer:     httpServer,
					TLSSubject:     tlsSubj,
					TLSIssuer:      tlsIss,
					SSHBanner:      sshBanner,
					RTSPServer:     rtspServer,
					Vendor:         vendor,
					RandomizedMAC:  randomized,
					OSHint:         fingerprint.OSHintFromTTL(entry.ttl),
					TTL:            entry.ttl,
					Online:         true,
					IsSelf:         entry.isSelf,
					IsGateway:      entry.isGateway,
					RTTMs:          round1(entry.rtt),
					OpenPorts:      openPorts,
					Services:       services,
					DiscoveryModes: modes,
					FirstSeen:      now,
					LastSeen:       now,
				}

				if cb.EnrichMeta != nil {
					cb.EnrichMeta(&h)
				}

				dt, conf, reason := fingerprint.ClassifyHost(&h)
				h.DeviceType = dt
				h.TypeConfidence = conf
				h.TypeReason = reason

				// Optional targeted filters (vendor / device type)
				if cfg.FilterVendor != "" && !strings.Contains(strings.ToLower(h.Vendor), strings.ToLower(cfg.FilterVendor)) {
					enriched.Add(1)
					scanned.Add(1)
					emitProgress("Phase 2/2: Fingerprinting", entry.ip, false)
					continue
				}
				if cfg.FilterType != "" && !strings.EqualFold(h.DeviceType, cfg.FilterType) {
					enriched.Add(1)
					scanned.Add(1)
					emitProgress("Phase 2/2: Fingerprinting", entry.ip, false)
					continue
				}

				h.Probing = false
				hostsMu.Lock()
				hosts = append(hosts, h)
				hostsMu.Unlock()
				emitHost(h)

				enriched.Add(1)
				scanned.Add(1)
				emitProgress("Phase 2/2: Fingerprinting", entry.ip, false)
			}
		}()
	}
	wg.Wait()

	// Sort hosts cleanly by numeric IPv4 address.
	sort.Slice(hosts, func(i, j int) bool {
		return ipLess(hosts[i].IP, hosts[j].IP)
	})

	// Detect duplicate MAC addresses across distinct IPs (proxy ARP / repeater / conflict).
	macCounts := make(map[string]int, len(hosts))
	for _, h := range hosts {
		if h.MAC != "" && h.MAC != "00:00:00:00:00:00" {
			macCounts[h.MAC]++
		}
	}
	dupMACs := 0
	for i := range hosts {
		if macCounts[hosts[i].MAC] > 1 {
			hosts[i].DuplicateMAC = true
			dupMACs++
		}
	}

	finished := time.Now()
	cancelled := ctx.Err() != nil
	phase := "Complete"
	if cancelled {
		phase = "Cancelled"
	}
	emitProgress(phase, "", true)

	return models.ScanSummary{
		Targets:       targetSpec,
		CIDR:          targetSpec,
		Adapter:       adapterName,
		Profile:       cfg.Profile,
		StartedAt:     started,
		FinishedAt:    finished,
		DurationMs:    finished.Sub(started).Milliseconds(),
		TotalIPs:      len(ips),
		FoundHosts:    len(hosts),
		DuplicateMACs: dupMACs,
		Cancelled:     cancelled,
		Hosts:         hosts,
	}, nil
}

func resolvePTR(ctx context.Context, ip string) string {
	rCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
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
		return nil, errors.New("only IPv4 CIDRs are supported")
	}

	ones, bits := ipNet.Mask.Size()
	if bits != 32 || ones < 16 {
		return nil, fmt.Errorf("CIDR %q exceeds max /16 size", cidr)
	}

	start := binary.BigEndian.Uint32(v4)
	hostCount := uint32(1) << (32 - ones)

	first := start
	last := start + hostCount
	if ones <= 30 {
		first++
		last--
	}
	ips := make([]net.IP, 0, last-first)
	for n := first; n < last; n++ {
		ips = append(ips, uint32ToIP(n))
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

func minDur(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}

func appendUnique(slice []string, item string) []string {
	for _, s := range slice {
		if s == item {
			return slice
		}
	}
	return append(slice, item)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// pickAdapter selects the explicit "Name|IP" entry, matches same adapter name + target CIDR,
// falls back to plain adapter name / CIDR match, or prefers a physical NIC with a gateway.
func pickAdapter(adapters []models.AdapterInfo, adapterRef, cidr string) *models.AdapterInfo {
	if len(adapters) == 0 {
		return nil
	}
	name, refIP := netinfo.SplitAdapterRef(adapterRef)

	// 1. Exact adapter name + IP match (multi-IP safe).
	if name != "" && refIP != "" {
		for i := range adapters {
			if strings.EqualFold(adapters[i].Name, name) && adapters[i].IP == refIP {
				return &adapters[i]
			}
		}
	}

	// Parse first CIDR/IP target token so plain adapter names still pick the right sibling IP.
	var targetNet *net.IPNet
	var targetIP net.IP
	if cidr != "" {
		firstTok := strings.TrimSpace(strings.Split(cidr, ",")[0])
		if _, n, err := net.ParseCIDR(firstTok); err == nil {
			targetNet = n
		} else if p := net.ParseIP(firstTok).To4(); p != nil {
			targetIP = p
		}
	}

	// 2. Same adapter name whose subnet contains the target CIDR or IP.
	if name != "" && (targetNet != nil || targetIP != nil) {
		for i := range adapters {
			if !strings.EqualFold(adapters[i].Name, name) {
				continue
			}
			_, adNet, err := net.ParseCIDR(adapters[i].CIDR)
			if err != nil {
				continue
			}
			if targetNet != nil && adNet.Contains(targetNet.IP) {
				return &adapters[i]
			}
			if targetIP != nil && adNet.Contains(targetIP) {
				return &adapters[i]
			}
		}
	}

	// 3. Plain adapter name match.
	if name != "" {
		for i := range adapters {
			if strings.EqualFold(adapters[i].Name, name) {
				return &adapters[i]
			}
		}
	}

	// 4. Any adapter whose subnet matches the target CIDR or IP.
	if targetNet != nil || targetIP != nil {
		for i := range adapters {
			_, adNet, err := net.ParseCIDR(adapters[i].CIDR)
			if err != nil {
				continue
			}
			if targetNet != nil && adNet.Contains(targetNet.IP) {
				return &adapters[i]
			}
			if targetIP != nil && adNet.Contains(targetIP) {
				return &adapters[i]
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
