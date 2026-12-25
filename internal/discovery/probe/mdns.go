package probe

import (
	"context"
	"encoding/binary"
	"net"
	"sort"
	"strings"
	"time"
)

// MDNSResult stores discovered hostname & advertised DNS-SD services for an IP.
type MDNSResult struct {
	Hostname string
	Services []string
}

var commonMDNSServices = []string{
	"_services._dns-sd._udp.local",
	"_http._tcp.local",
	"_https._tcp.local",
	"_airplay._tcp.local",
	"_raop._tcp.local",
	"_apple-mobdev2._tcp.local",
	"_companion-link._tcp.local",
	"_device-info._tcp.local",
	"_googlecast._tcp.local",
	"_androidtvremote2._tcp.local",
	"_adb-tls-connect._tcp.local",
	"_hap._tcp.local",
	"_homekit._tcp.local",
	"_matter._tcp.local",
	"_mqtt._tcp.local",
	"_nut._tcp.local",
	"_printer._tcp.local",
	"_ipp._tcp.local",
	"_smb._tcp.local",
	"_ssh._tcp.local",
	"_sftp-ssh._tcp.local",
	"_workstation._tcp.local",
	"_rtsp._tcp.local",
	"_spotify-connect._tcp.local",
}

// DiscoverMDNS sends multicast DNS-SD queries and listens for responses for the given duration.
func DiscoverMDNS(ctx context.Context, listenFor time.Duration) map[string]MDNSResult {
	out := make(map[string]MDNSResult)
	if listenFor <= 0 {
		listenFor = 1200 * time.Millisecond
	}

	maddr, err := net.ResolveUDPAddr("udp4", "224.0.0.251:5353")
	if err != nil {
		return out
	}

	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return out
	}
	defer conn.Close()

	// Send 2 multicast PTR bursts to improve reliability over lossy Wi-Fi links.
	sendBurst := func() {
		for i, svc := range commonMDNSServices {
			pkt := buildDNSQuery(uint16(i+1), svc, 12) // PTR
			_, _ = conn.WriteToUDP(pkt, maddr)
		}
	}
	sendBurst()
	secondSent := false
	secondAt := time.Now().Add(600 * time.Millisecond)

	deadline := time.Now().Add(listenFor)
	buf := make([]byte, 4096)

	svcSet := make(map[string]map[string]struct{})
	hostMap := make(map[string]string)

	for {
		if ctx.Err() != nil {
			break
		}
		if !secondSent && time.Now().After(secondAt) {
			sendBurst()
			secondSent = true
		}
		step := time.Now().Add(250 * time.Millisecond)
		if step.After(deadline) {
			step = deadline
		}
		if !time.Now().Before(deadline) {
			break
		}
		_ = conn.SetReadDeadline(step)
		n, src, err := conn.ReadFromUDP(buf)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			break
		}
		if src == nil || src.IP == nil {
			continue
		}
		ip := src.IP.String()
		names, host := parseMDNSResponse(buf[:n])
		if host != "" && hostMap[ip] == "" {
			hostMap[ip] = host
		}
		for _, nm := range names {
			if svcSet[ip] == nil {
				svcSet[ip] = make(map[string]struct{})
			}
			svcSet[ip][nm] = struct{}{}
		}
	}

	for ip, host := range hostMap {
		r := out[ip]
		r.Hostname = host
		out[ip] = r
	}
	for ip, set := range svcSet {
		r := out[ip]
		svcs := make([]string, 0, len(set))
		for s := range set {
			svcs = append(svcs, s)
		}
		sort.Strings(svcs)
		r.Services = svcs
		out[ip] = r
	}
	return out
}

func buildDNSQuery(id uint16, name string, qtype uint16) []byte {
	var pkt []byte
	hdr := make([]byte, 12)
	binary.BigEndian.PutUint16(hdr[0:2], id)
	binary.BigEndian.PutUint16(hdr[4:6], 1) // 1 question
	pkt = append(pkt, hdr...)
	for _, label := range strings.Split(strings.TrimSuffix(name, "."), ".") {
		if label == "" || len(label) > 63 {
			continue
		}
		pkt = append(pkt, byte(len(label)))
		pkt = append(pkt, label...)
	}
	pkt = append(pkt, 0x00)
	tail := make([]byte, 4)
	binary.BigEndian.PutUint16(tail[0:2], qtype)
	binary.BigEndian.PutUint16(tail[2:4], 0x0001) // IN (avoid QU bit for wide compatibility)
	pkt = append(pkt, tail...)
	return pkt
}

func parseMDNSResponse(msg []byte) (services []string, hostname string) {
	if len(msg) < 12 {
		return nil, ""
	}
	qd := int(binary.BigEndian.Uint16(msg[4:6]))
	an := int(binary.BigEndian.Uint16(msg[6:8]))
	ns := int(binary.BigEndian.Uint16(msg[8:10]))
	ar := int(binary.BigEndian.Uint16(msg[10:12]))

	pos := 12
	for i := 0; i < qd; i++ {
		var ok bool
		_, pos, ok = readDNSName(msg, pos)
		if !ok || pos+4 > len(msg) {
			return services, hostname
		}
		pos += 4
	}

	totalRR := an + ns + ar
	for i := 0; i < totalRR && pos < len(msg); i++ {
		name, next, ok := readDNSName(msg, pos)
		if !ok || next+10 > len(msg) {
			break
		}
		rtype := binary.BigEndian.Uint16(msg[next : next+2])
		rdlen := int(binary.BigEndian.Uint16(msg[next+8 : next+10]))
		rdataStart := next + 10
		if rdataStart+rdlen > len(msg) {
			break
		}

		switch rtype {
		case 1: // A record
			if strings.HasSuffix(name, ".local") && hostname == "" {
				hostname = strings.TrimSuffix(name, ".local")
			}
		case 12: // PTR record
			if target, _, ok := readDNSName(msg, rdataStart); ok {
				svc := extractServiceTag(target)
				if svc != "" {
					services = append(services, svc)
				}
				if svc == "" {
					svc = extractServiceTag(name)
					if svc != "" {
						services = append(services, svc)
					}
				}
			}
		case 33: // SRV record (priority 2, weight 2, port 2, target)
			if rdlen > 6 {
				if target, _, ok := readDNSName(msg, rdataStart+6); ok && strings.HasSuffix(target, ".local") {
					if hostname == "" {
						hostname = strings.TrimSuffix(target, ".local")
					}
				}
			}
		}
		pos = rdataStart + rdlen
	}
	return services, hostname
}

func extractServiceTag(s string) string {
	s = strings.TrimSuffix(strings.ToLower(s), ".local")
	for _, proto := range []string{"._tcp", "._udp"} {
		if idx := strings.Index(s, proto); idx > 0 {
			prefix := s[:idx]
			if under := strings.LastIndex(prefix, "_"); under >= 0 {
				return prefix[under:] + proto
			}
		}
	}
	return ""
}

func readDNSName(msg []byte, offset int) (string, int, bool) {
	var parts []string
	pos := offset
	nextPos := 0
	jumped := false
	seen := 0

	for pos < len(msg) && seen < 32 {
		seen++
		l := int(msg[pos])
		if l == 0 {
			if !jumped {
				nextPos = pos + 1
			}
			return strings.Join(parts, "."), nextPos, true
		}
		if l&0xC0 == 0xC0 {
			if pos+1 >= len(msg) {
				return "", 0, false
			}
			ptr := int(binary.BigEndian.Uint16(msg[pos:pos+2]) & 0x3FFF)
			if !jumped {
				nextPos = pos + 2
				jumped = true
			}
			pos = ptr
			continue
		}
		pos++
		if pos+l > len(msg) {
			return "", 0, false
		}
		parts = append(parts, string(msg[pos:pos+l]))
		pos += l
	}
	return "", 0, false
}
