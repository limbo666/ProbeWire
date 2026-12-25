package netinfo

import (
	"fmt"
	"net"
	"strings"

	"github.com/probewire/probewire/internal/fingerprint"
	"github.com/probewire/probewire/internal/models"
)

// ListAdapters returns all active IPv4 network adapters suitable for LAN scanning.
func ListAdapters() ([]models.AdapterInfo, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}

	gateways := lookupDefaultGateways()
	var result []models.AdapterInfo

	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || ip4.IsLinkLocalUnicast() || ip4.IsLoopback() {
				continue
			}

			ones, bits := ipNet.Mask.Size()
			if bits != 32 || ones < 8 {
				continue
			}

			networkIP := ip4.Mask(ipNet.Mask)
			cidr := fmt.Sprintf("%s/%d", networkIP.String(), ones)
			hostCount := calcHostCount(ones)

			ifaceType, isWireless := classifyAdapter(iface.Name)
			gw := gateways[iface.Index]
			if gw == "" {
				gw = gateways[0] // fallback if only global default matched
			}
			// Only attach fallback gateway if it sits inside this adapter's subnet.
			if gw != "" && !ipNet.Contains(net.ParseIP(gw)) {
				gw = ""
			}

			result = append(result, models.AdapterInfo{
				Name:        iface.Name,
				Description: iface.Name,
				Type:        ifaceType,
				IP:          ip4.String(),
				Mask:        net.IP(ipNet.Mask).String(),
				CIDR:        cidr,
				Gateway:     gw,
				MAC:         fingerprint.NormalizeMAC(iface.HardwareAddr.String()),
				IsUp:        true,
				IsWireless:  isWireless,
				HostCount:   hostCount,
			})
		}
	}

	return result, nil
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

func calcHostCount(prefixLen int) int {
	if prefixLen >= 31 {
		return 1 << (32 - prefixLen)
	}
	hostBits := 32 - prefixLen
	if hostBits > 16 {
		return (1 << hostBits) - 2
	}
	return (1 << hostBits) - 2
}
