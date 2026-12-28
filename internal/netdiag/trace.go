package netdiag

import (
	"context"
	"net"
	"strings"
	"time"

	"github.com/probewire/probewire/internal/discovery/lan"
)

// TraceHop describes one hop along a Traceroute path.
type TraceHop struct {
	Hop       int     `json:"hop"`
	IP        string  `json:"ip,omitempty"`
	Hostname  string  `json:"hostname,omitempty"`
	RTTMs     float64 `json:"rttMs,omitempty"`
	TimedOut  bool    `json:"timedOut,omitempty"`
	IsPrivate bool    `json:"isPrivate,omitempty"`
}

// TraceResult summarizes a full zero-admin Traceroute run.
type TraceResult struct {
	Target     string     `json:"target"`
	TargetIP   string     `json:"targetIp"`
	MaxHops    int        `json:"maxHops"`
	Completed  bool       `json:"completed"`
	DurationMs int64      `json:"durationMs"`
	Hops       []TraceHop `json:"hops"`
}

// Traceroute runs a zero-admin IPv4 traceroute using Windows iphlpapi IcmpSendEcho with incrementing TTL.
func Traceroute(ctx context.Context, target string, maxHops int, timeout time.Duration, onHop func(TraceHop)) (TraceResult, error) {
	target = strings.TrimSpace(target)
	if maxHops <= 0 {
		maxHops = 20
	}
	if maxHops > 40 {
		maxHops = 40
	}
	if timeout <= 0 {
		timeout = 800 * time.Millisecond
	}
	res := TraceResult{
		Target:  target,
		MaxHops: maxHops,
		Hops:    []TraceHop{},
	}
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", target)
	if err != nil || len(ips) == 0 {
		ip := net.ParseIP(target).To4()
		if ip == nil {
			return res, err
		}
		ips = []net.IP{ip}
	}
	dstIP := ips[0].To4()
	res.TargetIP = dstIP.String()
	start := time.Now()

	for ttl := 1; ttl <= maxHops && ctx.Err() == nil; ttl++ {
		hop := TraceHop{Hop: ttl}
		ipStr, reached, expired, rtt := lan.PingWithTTL(dstIP, byte(ttl), timeout)
		if !reached && !expired {
			hop.TimedOut = true
		} else {
			hop.IP = ipStr
			hop.RTTMs = float64(int(rtt*10+0.5)) / 10.0
			if parsed := net.ParseIP(ipStr); parsed != nil {
				hop.IsPrivate = parsed.IsPrivate() || parsed.IsLoopback()
			}
			rCtx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
			if names, err := net.DefaultResolver.LookupAddr(rCtx, ipStr); err == nil && len(names) > 0 {
				hop.Hostname = strings.TrimSuffix(names[0], ".")
			}
			cancel()
		}
		res.Hops = append(res.Hops, hop)
		if onHop != nil {
			onHop(hop)
		}
		if reached || hop.IP == res.TargetIP {
			res.Completed = true
			break
		}
	}
	res.DurationMs = time.Since(start).Milliseconds()
	return res, nil
}
