package bgwatch

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/probewire/probewire/internal/discovery/lan"
	"github.com/probewire/probewire/internal/fingerprint"
	"github.com/probewire/probewire/internal/models"
	"github.com/probewire/probewire/internal/netinfo"
)

const (
	mdnsAddr        = "224.0.0.251:5353"
	ssdpAddr        = "239.255.255.250:1900"
	passiveCooldown = 5 * time.Minute
	heartbeatGrace  = 2
)

// Target represents a single known host monitored by the lightweight heartbeat sensor.
type Target struct {
	IP         string
	MAC        string
	Name       string
	Vendor     string
	DeviceType string
	Group      string
}

// Callbacks connects Guard events back into ProbeWire's Tracker / Actions / UI.
type Callbacks struct {
	OnEvent       func(models.ChangeEvent)
	GetTargets    func() []Target
	IsKnownOnline func(ip string) bool
	GetNetSig     func() string
	OnNetChanged  func(oldSig, newSig string)
}

type hbState struct {
	missed  int
	offline bool
}

// Guard runs lightweight, zero-driver background detection independently of full Watch sweeps:
//   - Passive multicast listener (mDNS / SSDP — zero probe traffic)
//   - Fast known-host heartbeat (SendARP + ICMP only on important/known hosts)
//   - OS network-change hook (Windows NotifyIpInterfaceChange — zero polling)
type Guard struct {
	cb         Callbacks
	mu         sync.Mutex
	running    bool
	cfg        models.BackgroundConfig
	cancel     context.CancelFunc
	stopOSHook func()
	seen       map[string]time.Time
	hb         map[string]*hbState
	lastNetSig string
	probeFn    func(ctx context.Context, ip string) (bool, string)
}

// NewGuard creates a new stopped Guard instance.
func NewGuard(cb Callbacks) *Guard {
	return &Guard{
		cb:      cb,
		seen:    make(map[string]time.Time),
		hb:      make(map[string]*hbState),
		probeFn: defaultProbeHost,
	}
}

func defaultProbeHost(_ context.Context, ip string) (bool, string) {
	parsed := net.ParseIP(strings.TrimSpace(ip)).To4()
	if parsed == nil {
		return false, ""
	}
	if ok, _, _ := lan.PingOnce(parsed, 500*time.Millisecond); ok {
		mac := lan.ReadARPTable()[parsed.String()]
		return true, mac
	}
	if mac, ok := lan.ProbeARP(parsed); ok {
		return true, mac
	}
	return false, ""
}

// Running reports whether any Background Guard sensor is currently active.
func (g *Guard) Running() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.running
}

// Apply stops any existing background loops and starts whichever sensors are enabled in cfg.
func (g *Guard) Apply(cfg models.BackgroundConfig) {
	g.Stop()
	if !cfg.PassiveEnabled && !cfg.HeartbeatEnabled && !cfg.NetChangeEnabled {
		return
	}
	if cfg.HeartbeatSec < 5 {
		cfg.HeartbeatSec = 10
	}
	if cfg.HeartbeatSec > 120 {
		cfg.HeartbeatSec = 120
	}

	ctx, cancel := context.WithCancel(context.Background())
	g.mu.Lock()
	g.cfg = cfg
	g.cancel = cancel
	g.running = true
	if g.cb.GetNetSig != nil {
		g.lastNetSig = g.cb.GetNetSig()
	} else {
		g.lastNetSig = defaultNetSig()
	}
	g.mu.Unlock()

	if cfg.PassiveEnabled {
		go g.runPassiveMulticast(ctx, mdnsAddr, "mDNS")
		go g.runPassiveMulticast(ctx, ssdpAddr, "SSDP")
	}
	if cfg.HeartbeatEnabled {
		go g.runHeartbeat(ctx, time.Duration(cfg.HeartbeatSec)*time.Second)
	}
	if cfg.NetChangeEnabled {
		g.startNetChangeWatcher(ctx)
	}
}

// Stop cancels all active Background Guard goroutines and OS callbacks cleanly.
func (g *Guard) Stop() {
	g.mu.Lock()
	cancel := g.cancel
	stopOS := g.stopOSHook
	g.cancel = nil
	g.stopOSHook = nil
	g.running = false
	g.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if stopOS != nil {
		stopOS()
	}
}

func (g *Guard) emit(ev models.ChangeEvent) {
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now()
	}
	if g.cb.OnEvent != nil {
		g.cb.OnEvent(ev)
	}
}

func (g *Guard) shouldEmitPassive(ip string, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if last, ok := g.seen[ip]; ok && now.Sub(last) < passiveCooldown {
		return false
	}
	g.seen[ip] = now
	return true
}

func (g *Guard) handleAnnouncement(ip, proto string) {
	parsed := net.ParseIP(strings.TrimSpace(ip)).To4()
	if parsed == nil || parsed.IsLoopback() || parsed.IsMulticast() || parsed.IsUnspecified() {
		return
	}
	ipStr := parsed.String()
	if !g.shouldEmitPassive(ipStr, time.Now()) {
		return
	}
	if g.cb.IsKnownOnline != nil && g.cb.IsKnownOnline(ipStr) {
		return
	}
	mac := lan.ReadARPTable()[ipStr]
	vendor, isRand := fingerprint.LookupVendor(mac)
	g.emit(models.ChangeEvent{
		Type:          "NEW_HOST",
		Severity:      "warn",
		Key:           "ip:" + ipStr,
		IP:            ipStr,
		MAC:           mac,
		Vendor:        vendor,
		RandomizedMAC: isRand,
		Details:       fmt.Sprintf("Passively heard via %s announcement (Background Guard)", proto),
	})
}

func (g *Guard) runPassiveMulticast(ctx context.Context, addrStr, proto string) {
	maddr, err := net.ResolveUDPAddr("udp4", addrStr)
	if err != nil {
		return
	}
	conn, err := net.ListenMulticastUDP("udp4", nil, maddr)
	if err != nil {
		return
	}
	defer conn.Close()
	_ = conn.SetReadBuffer(256 * 1024)

	buf := make([]byte, 4096)
	for {
		if ctx.Err() != nil {
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(1 * time.Second))
		_, src, err := conn.ReadFromUDP(buf)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			if ctx.Err() != nil {
				return
			}
			time.Sleep(500 * time.Millisecond)
			continue
		}
		if src != nil && src.IP != nil {
			g.handleAnnouncement(src.IP.String(), proto)
		}
	}
}

func (g *Guard) runHeartbeat(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			g.runHeartbeatOnce(ctx)
		}
	}
}

func (g *Guard) runHeartbeatOnce(ctx context.Context) {
	if g.cb.GetTargets == nil {
		return
	}
	targets := g.cb.GetTargets()
	if len(targets) == 0 {
		return
	}

	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for _, tgt := range targets {
		if ctx.Err() != nil {
			break
		}
		if strings.TrimSpace(tgt.IP) == "" {
			continue
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(t Target) {
			defer wg.Done()
			defer func() { <-sem }()
			ok, seenMAC := g.probeFn(ctx, t.IP)
			g.applyHeartbeatOutcome(t, ok, seenMAC)
		}(tgt)
	}
	wg.Wait()
}

func (g *Guard) applyHeartbeatOutcome(t Target, alive bool, seenMAC string) {
	g.mu.Lock()
	st, ok := g.hb[t.IP]
	if !ok {
		st = &hbState{}
		g.hb[t.IP] = st
	}
	mac := t.MAC
	if seenMAC != "" {
		mac = seenMAC
	}
	vendor := t.Vendor
	var isRand bool
	if mac != "" {
		v, r := fingerprint.LookupVendor(mac)
		if vendor == "" {
			vendor = v
		}
		isRand = r
	}
	if alive {
		wasOffline := st.offline
		st.missed = 0
		st.offline = false
		g.mu.Unlock()
		if wasOffline {
			g.emit(models.ChangeEvent{
				Type:          "HOST_ONLINE",
				Severity:      "info",
				Key:           "ip:" + t.IP,
				IP:            t.IP,
				MAC:           mac,
				Name:          t.Name,
				Vendor:        vendor,
				DeviceType:    t.DeviceType,
				Group:         t.Group,
				RandomizedMAC: isRand,
				Details:       fmt.Sprintf("Heartbeat recovered on %s (Background Guard)", t.IP),
			})
		}
		return
	}
	st.missed++
	triggerOffline := !st.offline && st.missed >= heartbeatGrace
	if triggerOffline {
		st.offline = true
	}
	g.mu.Unlock()
	if triggerOffline {
		g.emit(models.ChangeEvent{
			Type:          "HOST_OFFLINE",
			Severity:      "alert",
			Key:           "ip:" + t.IP,
			IP:            t.IP,
			MAC:           mac,
			Name:          t.Name,
			Vendor:        vendor,
			DeviceType:    t.DeviceType,
			Group:         t.Group,
			RandomizedMAC: isRand,
			Details:       fmt.Sprintf("No heartbeat response on %s (%d misses, Background Guard)", t.IP, heartbeatGrace),
		})
	}
}

func (g *Guard) startNetChangeWatcher(ctx context.Context) {
	var debounceMu sync.Mutex
	var debounceTimer *time.Timer

	stop := watchOSNetChange(func() {
		if ctx.Err() != nil {
			return
		}
		debounceMu.Lock()
		defer debounceMu.Unlock()
		if debounceTimer != nil {
			debounceTimer.Stop()
		}
		debounceTimer = time.AfterFunc(1200*time.Millisecond, func() {
			if ctx.Err() != nil {
				return
			}
			g.checkNetChange()
		})
	})

	g.mu.Lock()
	g.stopOSHook = func() {
		debounceMu.Lock()
		if debounceTimer != nil {
			debounceTimer.Stop()
		}
		debounceMu.Unlock()
		stop()
	}
	g.mu.Unlock()
}

func (g *Guard) checkNetChange() {
	var sig string
	if g.cb.GetNetSig != nil {
		sig = g.cb.GetNetSig()
	} else {
		sig = defaultNetSig()
	}
	g.mu.Lock()
	prev := g.lastNetSig
	if sig == "" || sig == prev {
		g.mu.Unlock()
		return
	}
	g.lastNetSig = sig
	g.mu.Unlock()

	if g.cb.OnNetChanged != nil {
		g.cb.OnNetChanged(prev, sig)
	}
	g.emit(models.ChangeEvent{
		Type:     "NET_CHANGED",
		Severity: "info",
		Details:  fmt.Sprintf("Active network changed: %s → %s", emptyDash(prev), sig),
	})
}

func defaultNetSig() string {
	ads, err := netinfo.ListAdapters()
	if err != nil || len(ads) == 0 {
		return ""
	}
	a := ads[0]
	return fmt.Sprintf("%s (%s, gw %s)", a.Name, a.CIDR, emptyDash(a.Gateway))
}

func emptyDash(s string) string {
	if s == "" {
		return "none"
	}
	return s
}
