package probe

import (
	"context"
	"net"
	"strings"
	"time"
)

// netbiosStatusQuery is a standard UDP/137 NBSTAT wildcard (*) query packet.
var netbiosStatusQuery = []byte{
	0x80, 0x94, // Transaction ID
	0x00, 0x00, // Flags: query
	0x00, 0x01, // Questions: 1
	0x00, 0x00, // Answer RRs
	0x00, 0x00, // Authority RRs
	0x00, 0x00, // Additional RRs
	0x20,       // Name length (32)
	0x43, 0x4b, // "*" encoded
	0x41, 0x41, 0x41, 0x41, 0x41, 0x41, 0x41, 0x41,
	0x41, 0x41, 0x41, 0x41, 0x41, 0x41, 0x41, 0x41,
	0x41, 0x41, 0x41, 0x41, 0x41, 0x41, 0x41, 0x41,
	0x41, 0x41, 0x41, 0x41, 0x41, 0x41,
	0x00,       // End of name
	0x00, 0x21, // Type: NBSTAT
	0x00, 0x01, // Class: IN
}

// QueryNetBIOS requests the Windows/Samba NetBIOS name and workgroup over UDP/137.
func QueryNetBIOS(ctx context.Context, ip string, timeout time.Duration) (name string, workgroup string) {
	if timeout <= 0 {
		timeout = 350 * time.Millisecond
	}
	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "udp4", ip+":137")
	if err != nil {
		return "", ""
	}
	defer conn.Close()

	_ = conn.SetDeadline(time.Now().Add(timeout))
	if _, err := conn.Write(netbiosStatusQuery); err != nil {
		return "", ""
	}

	buf := make([]byte, 1024)
	n, err := conn.Read(buf)
	if err != nil || n < 57 {
		return "", ""
	}

	// Skip 12-byte header, encoded name (34 bytes), type/class (4), TTL (4), rdlen (2) = 56 bytes.
	pos := 12
	for pos < n && buf[pos] != 0 {
		if buf[pos]&0xC0 == 0xC0 {
			pos += 2
			break
		}
		pos += int(buf[pos]) + 1
	}
	if pos < n && buf[pos] == 0 {
		pos++
	}
	pos += 10 // type(2) + class(2) + ttl(4) + rdlen(2)
	if pos >= n {
		return "", ""
	}
	numNames := int(buf[pos])
	pos++

	for i := 0; i < numNames && pos+18 <= n; i++ {
		rawName := strings.TrimSpace(string(buf[pos : pos+15]))
		suffix := buf[pos+15]
		flags := uint16(buf[pos+16])<<8 | uint16(buf[pos+17])
		isGroup := (flags & 0x8000) != 0
		pos += 18

		if rawName == "" || strings.HasPrefix(rawName, "\x01") {
			continue
		}
		if !isGroup && (suffix == 0x00 || suffix == 0x20) && name == "" {
			name = rawName
		} else if isGroup && suffix == 0x00 && workgroup == "" {
			workgroup = rawName
		}
	}
	return name, workgroup
}
