package snmp

import (
	"context"
	"net"
	"strings"
	"time"
)

// Standard read-only MIB-2 ipNetToMediaPhysAddress OID (router/L3 switch ARP table).
const oidIPNetToMediaPhysAddr = "1.3.6.1.2.1.4.22.1.2"

// ARPEntry maps one IPv4 address to a MAC address learned by a router/L3 switch.
type ARPEntry struct {
	IP  string `json:"ip"`
	MAC string `json:"mac"`
}

// WalkRouterARP reads the IPv4 ARP table (ipNetToMediaPhysAddress) from a managed router/L3 switch.
// Useful for filling real MAC addresses & vendors on remote routed subnets.
func WalkRouterARP(ctx context.Context, ip, community string, timeout time.Duration) ([]ARPEntry, bool, error) {
	return WalkRouterARPAddr(ctx, net.JoinHostPort(strings.TrimSpace(ip), "161"), community, timeout)
}

// WalkRouterARPAddr walks ipNetToMediaPhysAddress against a specific host:port UDP endpoint.
func WalkRouterARPAddr(ctx context.Context, addr, community string, timeout time.Duration) ([]ARPEntry, bool, error) {
	comm := strings.TrimSpace(community)
	if comm == "" {
		comm = "public"
	}
	if timeout <= 0 {
		timeout = 1200 * time.Millisecond
	}
	d := net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(ctx, "udp4", addr)
	if err != nil {
		return nil, false, nil
	}
	defer conn.Close()

	ver := byte(1)
	if vbs, err := sendGet(conn, 1, comm, []string{oidSysUpTime}, timeout); err != nil || len(vbs) == 0 {
		if vbs1, err1 := sendGet(conn, 0, comm, []string{oidSysUpTime}, timeout); err1 != nil || len(vbs1) == 0 {
			return nil, false, nil
		}
		ver = 0
	}

	stepTimeout := timeout / 2
	if stepTimeout < 200*time.Millisecond {
		stepTimeout = 200 * time.Millisecond
	}
	seen := map[string]bool{}
	var out []ARPEntry
	cur := oidIPNetToMediaPhysAddr
	for i := 0; i < 512 && ctx.Err() == nil; i++ {
		vbs, err := sendGetNext(conn, ver, comm, cur, stepTimeout)
		if err != nil || len(vbs) == 0 || vbs[0].isError {
			break
		}
		vb := vbs[0]
		if !strings.HasPrefix(vb.oid, oidIPNetToMediaPhysAddr+".") {
			break
		}
		cur = vb.oid
		// Suffix format: ifIndex.a.b.c.d
		parts := strings.Split(strings.TrimPrefix(vb.oid, oidIPNetToMediaPhysAddr+"."), ".")
		if len(parts) < 5 {
			continue
		}
		ipStr := strings.Join(parts[len(parts)-4:], ".")
		if net.ParseIP(ipStr).To4() == nil || len(vb.rawVal) != 6 {
			continue
		}
		b := vb.rawVal
		mac := oidSuffixToMAC(strings.Join([]string{
			itoa(b[0]), itoa(b[1]), itoa(b[2]), itoa(b[3]), itoa(b[4]), itoa(b[5]),
		}, "."))
		if mac == "" || mac == "00:00:00:00:00:00" || seen[ipStr] {
			continue
		}
		seen[ipStr] = true
		out = append(out, ARPEntry{IP: ipStr, MAC: mac})
	}
	return out, len(out) > 0, nil
}

func itoa(b byte) string {
	// Small allocation-free helper for 0..255 bytes
	if b < 10 {
		return string('0' + b)
	}
	if b < 100 {
		return string([]byte{'0' + b/10, '0' + b%10})
	}
	return string([]byte{'0' + b/100, '0' + (b/10)%10, '0' + b%10})
}
