package netinfo

import (
	"encoding/binary"
	"fmt"
	"net"
	"sort"
	"strings"

	"github.com/probewire/probewire/internal/fingerprint"
	"github.com/probewire/probewire/internal/models"
)

// SplitAdapterRef splits a combined "AdapterName|IP" selector key into its name and IP parts.
// Plain adapter names (without "|") return (ref, "").
func SplitAdapterRef(ref string) (name, ip string) {
	ref = strings.TrimSpace(ref)
	if idx := strings.LastIndex(ref, "|"); idx >= 0 {
		return strings.TrimSpace(ref[:idx]), strings.TrimSpace(ref[idx+1:])
	}
	return ref, ""
}

// AdapterID returns the unique selector key for an adapter IP entry.
func AdapterID(name, ip string) string {
	return strings.TrimSpace(name) + "|" + strings.TrimSpace(ip)
}

// SubnetBounds calculates the canonical CIDR, first/last usable IPv4 addresses, and usable host count.
func SubnetBounds(ip4 net.IP, mask net.IPMask) (cidr, firstIP, lastIP string, hostCount int) {
	ip4 = ip4.To4()
	if ip4 == nil || len(mask) != 4 {
		return "", "", "", 0
	}
	ones, bits := mask.Size()
	if bits != 32 || ones < 8 {
		return "", "", "", 0
	}
	netIP := ip4.Mask(mask).To4()
	cidr = fmt.Sprintf("%s/%d", netIP.String(), ones)

	netVal := binary.BigEndian.Uint32(netIP)
	maskVal := binary.BigEndian.Uint32(mask)
	bcastVal := netVal | ^maskVal

	if ones >= 31 {
		firstIP = uint32ToIP(netVal).String()
		lastIP = uint32ToIP(bcastVal).String()
		hostCount = 1 << (32 - ones)
		return cidr, firstIP, lastIP, hostCount
	}
	firstIP = uint32ToIP(netVal + 1).String()
	lastIP = uint32ToIP(bcastVal - 1).String()
	hostCount = int(bcastVal - netVal - 1)
	return cidr, firstIP, lastIP, hostCount
}

func uint32ToIP(v uint32) net.IP {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], v)
	return net.IPv4(b[0], b[1], b[2], b[3])
}

// ListAdapters returns all active IPv4 network adapter addresses suitable for LAN scanning.
// Multi-IP adapters return one entry per IPv4 address with a unique ID ("Name|IP") and accurate
// supernet/subnet CIDR, usable range, sibling count, and subnet-matched gateway.
func ListAdapters() ([]models.AdapterInfo, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}

	gateways := lookupDefaultGateways()
	var globalGWs []string
	for _, list := range gateways {
		globalGWs = append(globalGWs, list...)
	}

	var result []models.AdapterInfo
	siblingMap := make(map[string][]int)
	subnetMap := make(map[string][]string)
	subnetSeen := make(map[string]map[string]bool)

	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		ifaceType, isWireless := classifyAdapter(iface.Name)
		mac := fingerprint.NormalizeMAC(iface.HardwareAddr.String())

		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || ip4.IsLinkLocalUnicast() || ip4.IsLoopback() {
				continue
			}
			mask := ipNet.Mask
			if len(mask) == 16 {
				mask = mask[12:16]
			}
			cidr, firstIP, lastIP, hostCount := SubnetBounds(ip4, mask)
			if cidr == "" {
				continue
			}

			// Pick the lowest-metric gateway belonging to this exact subnet.
			gw := pickGatewayForSubnet(ipNet, gateways[iface.Index])
			if gw == "" {
				gw = pickGatewayForSubnet(ipNet, globalGWs)
			}

			idx := len(result)
			result = append(result, models.AdapterInfo{
				ID:          AdapterID(iface.Name, ip4.String()),
				Name:        iface.Name,
				Description: iface.Name,
				Type:        ifaceType,
				IP:          ip4.String(),
				Mask:        net.IP(mask).String(),
				CIDR:        cidr,
				FirstIP:     firstIP,
				LastIP:      lastIP,
				Gateway:     gw,
				MAC:         mac,
				IfIndex:     iface.Index,
				IsUp:        true,
				IsWireless:  isWireless,
				HostCount:   hostCount,
			})
			siblingMap[iface.Name] = append(siblingMap[iface.Name], idx)
			if subnetSeen[iface.Name] == nil {
				subnetSeen[iface.Name] = make(map[string]bool)
			}
			if !subnetSeen[iface.Name][cidr] {
				subnetSeen[iface.Name][cidr] = true
				subnetMap[iface.Name] = append(subnetMap[iface.Name], cidr)
			}
		}
	}

	// Populate sibling counts and combined subnet list per adapter.
	for name, idxs := range siblingMap {
		allSubs := strings.Join(subnetMap[name], ", ")
		for _, idx := range idxs {
			result[idx].SiblingCount = len(idxs)
			result[idx].AllSubnets = allSubs
		}
	}

	// Sort deterministically: physical+GW Ethernet first, then Wi-Fi+GW, then other;
	// within the same adapter keep gateway-bearing IP first, then numeric IPv4 order.
	sort.SliceStable(result, func(i, j int) bool {
		si, sj := adapterSortScore(result[i]), adapterSortScore(result[j])
		if si != sj {
			return si > sj
		}
		if result[i].Name != result[j].Name {
			return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
		}
		pi, pj := net.ParseIP(result[i].IP).To4(), net.ParseIP(result[j].IP).To4()
		if pi != nil && pj != nil {
			return binary.BigEndian.Uint32(pi) < binary.BigEndian.Uint32(pj)
		}
		return result[i].IP < result[j].IP
	})

	return result, nil
}

func pickGatewayForSubnet(ipNet *net.IPNet, candidates []string) string {
	for _, gw := range candidates {
		if parsed := net.ParseIP(gw).To4(); parsed != nil && ipNet.Contains(parsed) {
			return gw
		}
	}
	return ""
}

func adapterSortScore(a models.AdapterInfo) int {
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

func classifyAdapter(name string) (adapterType string, isWireless bool) {
	n := strings.ToLower(name)
	switch {
	case strings.Contains(n, "wi-fi") || strings.Contains(n, "wifi") || strings.Contains(n, "wlan") || strings.Contains(n, "wireless"):
		return "wifi", true
	case strings.Contains(n, "vethernet") || strings.Contains(n, "vmware") || strings.Contains(n, "virtualbox") || strings.Contains(n, "hyper-v") || strings.Contains(n, "wsl") || strings.Contains(n, "loopback") || strings.Contains(n, "tailscale") || strings.Contains(n, "wireguard") || strings.Contains(n, "vpn"):
		return "virtual", false
	case strings.Contains(n, "ethernet") || strings.Contains(n, "lan") || strings.HasPrefix(n, "eth") || strings.HasPrefix(n, "en"):
		return "ethernet", false
	default:
		return "other", false
	}
}
