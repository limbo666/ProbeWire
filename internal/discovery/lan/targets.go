package lan

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
)

const maxScanIPs = 65536 // Up to /16 supported cleanly

// ParseTargets parses comma/space-separated IPv4 targets:
//   - Single IPs: 192.168.1.10
//   - CIDRs:      192.168.1.0/24
//   - Ranges:     192.168.1.1-50  or  192.168.1.10-192.168.1.40
// And removes any addresses matching excludeSpec.
func ParseTargets(targetSpec, excludeSpec string) ([]net.IP, error) {
	included, err := expandSpec(targetSpec)
	if err != nil {
		return nil, err
	}
	if len(included) == 0 {
		return nil, errors.New("no valid IPv4 targets specified")
	}

	excluded := make(map[uint32]struct{})
	if strings.TrimSpace(excludeSpec) != "" {
		exList, err := expandSpec(excludeSpec)
		if err != nil {
			return nil, fmt.Errorf("invalid exclude list: %w", err)
		}
		for _, ip := range exList {
			excluded[ipUint32(ip)] = struct{}{}
		}
	}

	seen := make(map[uint32]struct{}, len(included))
	nums := make([]uint32, 0, len(included))
	for _, ip := range included {
		n := ipUint32(ip)
		if _, skip := excluded[n]; skip {
			continue
		}
		if _, dup := seen[n]; dup {
			continue
		}
		seen[n] = struct{}{}
		nums = append(nums, n)
	}
	sort.Slice(nums, func(i, j int) bool { return nums[i] < nums[j] })

	ips := make([]net.IP, len(nums))
	for i, n := range nums {
		ips[i] = uint32ToIP(n)
	}
	return ips, nil
}

func expandSpec(spec string) ([]net.IP, error) {
	parts := strings.FieldsFunc(spec, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	})
	var out []net.IP
	for _, raw := range parts {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		var (
			chunk []net.IP
			err   error
		)
		switch {
		case strings.Contains(tok, "/"):
			chunk, err = expandCIDR(tok)
		case strings.Contains(tok, "-"):
			chunk, err = expandRange(tok)
		default:
			ip := net.ParseIP(tok).To4()
			if ip == nil {
				return nil, fmt.Errorf("invalid IPv4 target %q", tok)
			}
			chunk = []net.IP{ip}
		}
		if err != nil {
			return nil, err
		}
		if len(out)+len(chunk) > maxScanIPs {
			return nil, fmt.Errorf("target set exceeds safety cap of %d IPs (/16 max)", maxScanIPs)
		}
		out = append(out, chunk...)
	}
	return out, nil
}

func expandRange(tok string) ([]net.IP, error) {
	sides := strings.SplitN(tok, "-", 2)
	left := strings.TrimSpace(sides[0])
	right := strings.TrimSpace(sides[1])

	startIP := net.ParseIP(left).To4()
	if startIP == nil {
		return nil, fmt.Errorf("invalid range start IP %q", tok)
	}

	var endNum uint32
	if endIP := net.ParseIP(right).To4(); endIP != nil {
		endNum = ipUint32(endIP)
	} else {
		// Short form: 192.168.1.10-50
		lastOctet, err := strconv.Atoi(right)
		if err != nil || lastOctet < 0 || lastOctet > 255 {
			return nil, fmt.Errorf("invalid range end %q", tok)
		}
		endIP := net.IPv4(startIP[0], startIP[1], startIP[2], byte(lastOctet)).To4()
		endNum = ipUint32(endIP)
	}

	startNum := ipUint32(startIP)
	if endNum < startNum {
		return nil, fmt.Errorf("range end precedes start in %q", tok)
	}
	count := int(endNum - startNum + 1)
	if count > maxScanIPs {
		return nil, fmt.Errorf("range %q exceeds %d IPs", tok, maxScanIPs)
	}
	ips := make([]net.IP, count)
	for i := 0; i < count; i++ {
		ips[i] = uint32ToIP(startNum + uint32(i))
	}
	return ips, nil
}

// ParsePortList parses custom port specs like "22, 80, 443, 8000-8010".
func ParsePortList(spec string) ([]int, error) {
	if strings.TrimSpace(spec) == "" {
		return nil, nil
	}
	seen := make(map[int]struct{})
	var out []int
	parts := strings.FieldsFunc(spec, func(r rune) bool {
		return r == ',' || r == ' ' || r == ';'
	})
	for _, raw := range parts {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		if strings.Contains(tok, "-") {
			sides := strings.SplitN(tok, "-", 2)
			a, err1 := strconv.Atoi(strings.TrimSpace(sides[0]))
			b, err2 := strconv.Atoi(strings.TrimSpace(sides[1]))
			if err1 != nil || err2 != nil || a < 1 || b > 65535 || b < a {
				return nil, fmt.Errorf("invalid port range %q", tok)
			}
			for p := a; p <= b && len(out) < 1024; p++ {
				if _, ok := seen[p]; !ok {
					seen[p] = struct{}{}
					out = append(out, p)
				}
			}
			continue
		}
		p, err := strconv.Atoi(tok)
		if err != nil || p < 1 || p > 65535 {
			return nil, fmt.Errorf("invalid port %q", tok)
		}
		if _, ok := seen[p]; !ok {
			seen[p] = struct{}{}
			out = append(out, p)
		}
	}
	sort.Ints(out)
	return out, nil
}

func ipUint32(ip net.IP) uint32 {
	v4 := ip.To4()
	if v4 == nil {
		return 0
	}
	return binary.BigEndian.Uint32(v4)
}

func uint32ToIP(n uint32) net.IP {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], n)
	return net.IPv4(b[0], b[1], b[2], b[3])
}

// MatchSubnet returns the matching CIDR/range token from targetSpec for ipStr,
// falling back to the host's /24 network (e.g. "192.168.126.0/24") when unconfigured.
func MatchSubnet(ipStr, targetSpec string) string {
	ip := net.ParseIP(strings.TrimSpace(ipStr)).To4()
	if ip == nil {
		return ""
	}
	parts := strings.FieldsFunc(targetSpec, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	})
	bestCIDR := ""
	bestOnes := -1
	for _, raw := range parts {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		if strings.Contains(tok, "/") {
			if _, ipNet, err := net.ParseCIDR(tok); err == nil && ipNet.Contains(ip) {
				ones, bits := ipNet.Mask.Size()
				if bits == 32 && ones > bestOnes {
					bestOnes = ones
					bestCIDR = ipNet.String()
				}
			}
			continue
		}
		if strings.Contains(tok, "-") {
			if ips, err := expandRange(tok); err == nil {
				targetU := ipUint32(ip)
				if len(ips) > 0 && targetU >= ipUint32(ips[0]) && targetU <= ipUint32(ips[len(ips)-1]) {
					return tok
				}
			}
			continue
		}
		if tok == ip.String() {
			return fmt.Sprintf("%d.%d.%d.0/24", ip[0], ip[1], ip[2])
		}
	}
	if bestCIDR != "" {
		return bestCIDR
	}
	return fmt.Sprintf("%d.%d.%d.0/24", ip[0], ip[1], ip[2])
}
