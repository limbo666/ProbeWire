package netdiag

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"sort"
	"strings"
	"time"
)

// DNSResult holds the latency and returned IPv4 answers for one DNS resolver.
type DNSResult struct {
	Label   string   `json:"label"`
	Server  string   `json:"server"`
	OK      bool     `json:"ok"`
	RTTMs   float64  `json:"rttMs"`
	Answers []string `json:"answers,omitempty"`
	Error   string   `json:"error,omitempty"`
}

// DNSReport compares multiple DNS resolvers for speed & answer consistency (hijack/poison check).
type DNSReport struct {
	Domain     string      `json:"domain"`
	Fastest    string      `json:"fastest,omitempty"`
	Consistent bool        `json:"consistent"`
	Note       string      `json:"note,omitempty"`
	Results    []DNSResult `json:"results"`
}

// BenchmarkDNS queries A records for domain against the optional gateway/local DNS plus 1.1.1.1, 8.8.8.8, and 9.9.9.9.
func BenchmarkDNS(ctx context.Context, domain, gatewayIP, extraServer string, timeout time.Duration) DNSReport {
	domain = strings.TrimSpace(strings.TrimSuffix(domain, "."))
	if domain == "" {
		domain = "example.com"
	}
	if timeout <= 0 {
		timeout = 1200 * time.Millisecond
	}
	type target struct{ label, server string }
	targets := []target{}
	seen := map[string]bool{}
	add := func(label, srv string) {
		srv = strings.TrimSpace(srv)
		if srv == "" || seen[srv] {
			return
		}
		if !strings.Contains(srv, ":") {
			srv = net.JoinHostPort(srv, "53")
		}
		seen[srv] = true
		targets = append(targets, target{label, srv})
	}
	if gatewayIP != "" {
		add("Router / GW", gatewayIP)
	}
	if extraServer != "" {
		add("Custom DNS", extraServer)
	}
	add("Cloudflare", "1.1.1.1")
	add("Google", "8.8.8.8")
	add("Quad9", "9.9.9.9")

	rep := DNSReport{
		Domain:     domain,
		Consistent: true,
		Results:    make([]DNSResult, 0, len(targets)),
	}
	bestRTT := 1e9
	ansSets := []string{}
	for _, tg := range targets {
		r := queryARecord(ctx, tg.label, tg.server, domain, timeout)
		rep.Results = append(rep.Results, r)
		if r.OK {
			if r.RTTMs < bestRTT {
				bestRTT = r.RTTMs
				rep.Fastest = fmt.Sprintf("%s (%s · %.1f ms)", r.Label, strings.TrimSuffix(r.Server, ":53"), r.RTTMs)
			}
			cp := append([]string(nil), r.Answers...)
			sort.Strings(cp)
			ansSets = append(ansSets, strings.Join(cp, ","))
		}
	}
	// Check whether resolvers returned matching IPv4 answers (allow CDN variance only as soft notice).
	if len(ansSets) >= 2 {
		base := ansSets[0]
		for _, a := range ansSets[1:] {
			if a != base {
				rep.Consistent = false
				rep.Note = "Resolvers returned different IP sets (normal for global CDNs, or check for DNS filtering/hijacking)."
				break
			}
		}
	}
	if rep.Note == "" && len(ansSets) >= 2 {
		rep.Note = "All responding resolvers agreed on the exact same IPv4 answer."
	}
	return rep
}

func queryARecord(ctx context.Context, label, serverAddr, domain string, timeout time.Duration) DNSResult {
	res := DNSResult{Label: label, Server: serverAddr}
	pkt := buildDNSAQuery(0x4242, domain)
	d := net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(ctx, "udp4", serverAddr)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	start := time.Now()
	if _, err := conn.Write(pkt); err != nil {
		res.Error = err.Error()
		return res
	}
	buf := make([]byte, 512)
	n, err := conn.Read(buf)
	elapsed := float64(time.Since(start).Microseconds()) / 1000.0
	if err != nil {
		res.Error = "timeout / no response"
		return res
	}
	ips, err := parseDNSAAnswers(buf[:n])
	if err != nil {
		res.Error = err.Error()
		return res
	}
	res.OK = true
	res.RTTMs = float64(int(elapsed*10+0.5)) / 10.0
	res.Answers = ips
	return res
}

func buildDNSAQuery(id uint16, domain string) []byte {
	var pkt []byte
	hdr := make([]byte, 12)
	binary.BigEndian.PutUint16(hdr[0:2], id)
	binary.BigEndian.PutUint16(hdr[2:4], 0x0100) // recursion desired
	binary.BigEndian.PutUint16(hdr[4:6], 1)      // QDCOUNT = 1
	pkt = append(pkt, hdr...)
	for _, lbl := range strings.Split(domain, ".") {
		if lbl == "" || len(lbl) > 63 {
			continue
		}
		pkt = append(pkt, byte(len(lbl)))
		pkt = append(pkt, []byte(lbl)...)
	}
	pkt = append(pkt, 0)         // root label
	pkt = append(pkt, 0, 1, 0, 1) // QTYPE=A, QCLASS=IN
	return pkt
}

func parseDNSAAnswers(pkt []byte) ([]string, error) {
	if len(pkt) < 12 {
		return nil, fmt.Errorf("short DNS response")
	}
	rcode := pkt[3] & 0x0f
	if rcode != 0 {
		return nil, fmt.Errorf("DNS error rcode=%d", rcode)
	}
	qd := int(binary.BigEndian.Uint16(pkt[4:6]))
	an := int(binary.BigEndian.Uint16(pkt[6:8]))
	off := 12
	skipName := func() bool {
		for off < len(pkt) {
			l := int(pkt[off])
			if l == 0 {
				off++
				return true
			}
			if (l & 0xc0) == 0xc0 {
				off += 2
				return off <= len(pkt)
			}
			off += 1 + l
		}
		return false
	}
	for i := 0; i < qd; i++ {
		if !skipName() || off+4 > len(pkt) {
			return nil, fmt.Errorf("malformed question")
		}
		off += 4
	}
	var ips []string
	for i := 0; i < an; i++ {
		if !skipName() || off+10 > len(pkt) {
			break
		}
		typ := binary.BigEndian.Uint16(pkt[off : off+2])
		rdLen := int(binary.BigEndian.Uint16(pkt[off+8 : off+10]))
		off += 10
		if off+rdLen > len(pkt) {
			break
		}
		if typ == 1 && rdLen == 4 {
			ips = append(ips, net.IPv4(pkt[off], pkt[off+1], pkt[off+2], pkt[off+3]).String())
		}
		off += rdLen
	}
	return ips, nil
}
