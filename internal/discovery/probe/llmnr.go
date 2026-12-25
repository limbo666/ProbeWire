package probe

import (
	"context"
	"net"
	"strings"
	"time"
)

// QueryLLMNR sends a unicast LLMNR (UDP 5355) PTR query directly to target IP.
// Helps discover Windows 10/11 PCs and Linux systemd-resolved devices with NetBIOS disabled.
func QueryLLMNR(ctx context.Context, ip string, timeout time.Duration) string {
	arpa := reverseIPv4(ip)
	if arpa == "" || ctx.Err() != nil {
		return ""
	}
	if timeout <= 0 {
		timeout = 350 * time.Millisecond
	}
	d := net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(ctx, "udp4", net.JoinHostPort(ip, "5355"))
	if err != nil {
		return ""
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))

	txID := uint16((time.Now().UnixNano() >> 4) & 0xFFFF)
	pkt := buildDNSQuery(txID, arpa, 12)
	if _, err := conn.Write(pkt); err != nil {
		return ""
	}
	buf := make([]byte, 1024)
	n, err := conn.Read(buf)
	if err != nil || n < 12 {
		return ""
	}
	return strings.TrimSuffix(parsePTRResponse(buf[:n], txID), ".local")
}
