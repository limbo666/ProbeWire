package probe

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"strings"
	"time"
)

// ResolvePTRWithFallback resolves an IPv4 address using the OS resolver first, then falls back
// to a direct UDP/53 PTR query against gatewayIP (e.g. home/office router DHCP DNS) so names
// are still recovered when the PC uses public DNS (1.1.1.1, 8.8.8.8, or DoH).
// Returns (hostname, source) where source is "dns", "gw-dns", or "".
func ResolvePTRWithFallback(ctx context.Context, ip, gatewayIP string, timeout time.Duration) (string, string) {
	if timeout <= 0 {
		timeout = 600 * time.Millisecond
	}
	rCtx, cancel := context.WithTimeout(ctx, timeout)
	names, err := net.DefaultResolver.LookupAddr(rCtx, ip)
	cancel()
	if err == nil && len(names) > 0 {
		if clean := strings.TrimSuffix(strings.TrimSpace(names[0]), "."); clean != "" && !strings.EqualFold(clean, ip) {
			return clean, "dns"
		}
	}
	gw := strings.TrimSpace(gatewayIP)
	if gw == "" || gw == ip || ctx.Err() != nil {
		return "", ""
	}
	if name := QueryPTRServer(ctx, ip, net.JoinHostPort(gw, "53"), timeout); name != "" {
		return name, "gw-dns"
	}
	return "", ""
}

// QueryPTRServer sends a single UDP DNS PTR query for ip directly to dnsAddr (host:port).
func QueryPTRServer(ctx context.Context, ip, dnsAddr string, timeout time.Duration) string {
	arpa := reverseIPv4(ip)
	if arpa == "" || ctx.Err() != nil {
		return ""
	}
	if timeout <= 0 {
		timeout = 500 * time.Millisecond
	}
	d := net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(ctx, "udp4", dnsAddr)
	if err != nil {
		return ""
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))

	txID := uint16(time.Now().UnixNano() & 0xFFFF)
	pkt := buildDNSQuery(txID, arpa, 12)
	// Set RD (Recursion Desired) bit for standard unicast DNS resolvers.
	pkt[2] = 0x01
	if _, err := conn.Write(pkt); err != nil {
		return ""
	}
	buf := make([]byte, 1500)
	n, err := conn.Read(buf)
	if err != nil || n < 12 {
		return ""
	}
	return parsePTRResponse(buf[:n], txID)
}

func reverseIPv4(ipStr string) string {
	parsed := net.ParseIP(strings.TrimSpace(ipStr)).To4()
	if parsed == nil {
		return ""
	}
	return fmt.Sprintf("%d.%d.%d.%d.in-addr.arpa", parsed[3], parsed[2], parsed[1], parsed[0])
}

func parsePTRResponse(msg []byte, wantID uint16) string {
	if len(msg) < 12 {
		return ""
	}
	if wantID != 0 && binary.BigEndian.Uint16(msg[0:2]) != wantID {
		return ""
	}
	rcode := msg[3] & 0x0F
	if rcode != 0 {
		return ""
	}
	qd := int(binary.BigEndian.Uint16(msg[4:6]))
	an := int(binary.BigEndian.Uint16(msg[6:8]))
	pos := 12
	for i := 0; i < qd; i++ {
		var ok bool
		_, pos, ok = readDNSName(msg, pos)
		if !ok || pos+4 > len(msg) {
			return ""
		}
		pos += 4
	}
	for i := 0; i < an && pos < len(msg); i++ {
		_, next, ok := readDNSName(msg, pos)
		if !ok || next+10 > len(msg) {
			break
		}
		rtype := binary.BigEndian.Uint16(msg[next : next+2])
		rdlen := int(binary.BigEndian.Uint16(msg[next+8 : next+10]))
		rdataStart := next + 10
		if rdataStart+rdlen > len(msg) {
			break
		}
		if rtype == 12 { // PTR
			if target, _, ok := readDNSName(msg, rdataStart); ok {
				clean := strings.TrimSuffix(strings.TrimSpace(target), ".")
				if clean != "" {
					return clean
				}
			}
		}
		pos = rdataStart + rdlen
	}
	return ""
}
