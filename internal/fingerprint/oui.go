package fingerprint

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/probewire/probewire/internal/models"
)

//go:embed oui.tsv.gz
var embeddedOUIGz []byte

var (
	ouiOnce    sync.Once
	ouiMu      sync.RWMutex
	ouiExact6  map[string]string // MA-L: 6 hex chars
	ouiExact7  map[string]string // MA-M: 7 hex chars (/28)
	ouiExact9  map[string]string // MA-S: 9 hex chars (/36)
	customOUIs map[string]string
)

func initOUI() {
	ouiOnce.Do(func() {
		ouiExact6 = make(map[string]string, 42000)
		ouiExact7 = make(map[string]string, 6000)
		ouiExact9 = make(map[string]string, 12000)
		customOUIs = make(map[string]string)

		gr, err := gzip.NewReader(bytes.NewReader(embeddedOUIGz))
		if err != nil {
			return
		}
		defer gr.Close()
		parseTSV(gr, false)
	})
}

func parseTSV(r io.Reader, isCustom bool) int {
	loaded := 0
	scanner := bufio.NewScanner(r)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 256*1024)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// Standard probewire TSV: HEXKEY\tVendor Name
		if idx := strings.IndexByte(line, '\t'); idx > 0 {
			key := strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(line[:idx]), ":", ""), "-", ""))
			vendor := strings.TrimSpace(line[idx+1:])
			// Handle Wireshark manuf lines with short\tlong columns.
			if idx2 := strings.IndexByte(vendor, '\t'); idx2 >= 0 {
				long := strings.TrimSpace(vendor[idx2+1:])
				if long != "" {
					vendor = long
				} else {
					vendor = strings.TrimSpace(vendor[:idx2])
				}
			}
			// Strip optional /28 or /36 suffix if reading raw manuf.
			if slash := strings.IndexByte(key, '/'); slash > 0 {
				mask := key[slash+1:]
				base := key[:slash]
				if mask == "28" && len(base) >= 7 {
					key = base[:7]
				} else if mask == "36" && len(base) >= 9 {
					key = base[:9]
				} else {
					continue
				}
			}
			if vendor == "" {
				continue
			}
			if isCustom {
				customOUIs[key] = vendor
				loaded++
				continue
			}
			switch len(key) {
			case 9:
				ouiExact9[key] = vendor
				loaded++
			case 7:
				ouiExact7[key] = vendor
				loaded++
			case 6:
				ouiExact6[key] = vendor
				loaded++
			}
		} else if strings.Contains(line, "(hex)") {
			parts := strings.SplitN(line, "(hex)", 2)
			key := strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(parts[0]), ":", ""), "-", ""))
			vendor := strings.TrimSpace(parts[1])
			if len(key) == 6 && vendor != "" {
				if isCustom {
					customOUIs[key] = vendor
				} else {
					ouiExact6[key] = vendor
				}
				loaded++
			}
		}
	}
	return loaded
}

// OUICount returns total unique loaded vendor prefix entries (embedded + custom overlay).
func OUICount() int {
	initOUI()
	ouiMu.RLock()
	defer ouiMu.RUnlock()
	total := len(ouiExact6) + len(ouiExact7) + len(ouiExact9)
	for key := range customOUIs {
		switch len(key) {
		case 9:
			if _, exists := ouiExact9[key]; !exists {
				total++
			}
		case 7:
			if _, exists := ouiExact7[key]; !exists {
				total++
			}
		case 6:
			if _, exists := ouiExact6[key]; !exists {
				total++
			}
		}
	}
	return total
}

// LoadOUIFile overlays an external IEEE oui.txt, Wireshark manuf, or TSV file.
func LoadOUIFile(path string) (int, error) {
	initOUI()
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	ouiMu.Lock()
	defer ouiMu.Unlock()
	return parseTSV(f, true), nil
}

// NormalizeMAC converts any MAC format to uppercase colon-separated AA:BB:CC:DD:EE:FF.
func NormalizeMAC(mac string) string {
	clean := strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(mac), "-", ""), ":", ""))
	clean = strings.ReplaceAll(clean, ".", "")
	if len(clean) != 12 {
		return strings.ToUpper(strings.TrimSpace(mac))
	}
	var b strings.Builder
	b.Grow(17)
	for i := 0; i < 12; i += 2 {
		if i > 0 {
			b.WriteByte(':')
		}
		b.WriteString(clean[i : i+2])
	}
	return b.String()
}

func macHex(mac string) string {
	clean := strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(mac), "-", ""), ":", ""))
	return strings.ReplaceAll(clean, ".", "")
}

// IsRandomizedMAC reports true when the locally administered bit (bit 1 of first octet) is set.
func IsRandomizedMAC(mac string) bool {
	norm := NormalizeMAC(mac)
	if len(norm) < 2 {
		return false
	}
	b, err := strconv.ParseUint(norm[0:2], 16, 8)
	if err != nil || b == 0xFF {
		return false
	}
	return (b&0x02) != 0 && (b&0x01) == 0
}

// LookupVendor resolves the hardware vendor using longest-prefix matching (/36 -> /28 -> /24).
func LookupVendor(mac string) (vendor string, randomized bool) {
	initOUI()
	norm := NormalizeMAC(mac)
	if norm == "" || norm == "00:00:00:00:00:00" {
		return "", false
	}
	randomized = IsRandomizedMAC(norm)
	hex := macHex(norm)

	ouiMu.RLock()
	defer ouiMu.RUnlock()

	for _, length := range []int{9, 7, 6} {
		if len(hex) < length {
			continue
		}
		key := hex[:length]
		if v, ok := customOUIs[key]; ok {
			return v, randomized
		}
		switch length {
		case 9:
			if v, ok := ouiExact9[key]; ok {
				return v, randomized
			}
		case 7:
			if v, ok := ouiExact7[key]; ok {
				return v, randomized
			}
		case 6:
			if v, ok := ouiExact6[key]; ok {
				return v, randomized
			}
		}
	}

	if randomized {
		return "Randomized / Private MAC", true
	}
	return "Unknown", false
}

// OSHintFromTTL returns a rough OS family guess based on observed ICMP TTL.
func OSHintFromTTL(ttl int) string {
	switch {
	case ttl <= 0:
		return ""
	case ttl <= 64:
		return "Linux / Embedded / macOS / Mobile"
	case ttl <= 128:
		return "Windows"
	case ttl <= 255:
		return "Network Appliance / BSD / Cisco"
	default:
		return ""
	}
}

// ClassifyHost uses vendor, banners, mDNS/UPnP, NetBIOS, ports, and TTL to classify a host.
// Returns (deviceType, confidence 0-100, human-readable reason).
func ClassifyHost(h *models.Host) (string, int, string) {
	if h.TypeOverride != "" {
		return h.TypeOverride, 100, "Manual override"
	}

	hasPort := func(target int) bool {
		for _, p := range h.OpenPorts {
			if p == target {
				return true
			}
		}
		return false
	}

	blob := strings.ToLower(strings.Join([]string{
		h.Vendor, h.Hostname, h.NetBIOSName, h.MDNSHostname,
		h.UPNPName, h.UPNPMfg, h.UPNPModel, h.UPNPServer,
		h.HTTPTitle, h.HTTPServer, h.TLSSubject, h.SSHBanner, h.RTSPServer,
		strings.Join(h.MDNSServices, " "),
	}, " | "))

	v := strings.ToLower(h.Vendor)
	reasons := []string{}
	add := func(r string) {
		if len(reasons) < 3 {
			reasons = append(reasons, r)
		}
	}

	// Gateway check (highest priority).
	if h.IsGateway {
		add("Default gateway")
		if strings.Contains(blob, "routeros") || strings.Contains(blob, "rosssh") || strings.Contains(v, "routerboard") || strings.Contains(v, "mikrotik") {
			add("MikroTik/RouterOS")
		} else if h.HTTPTitle != "" {
			add(fmt.Sprintf("HTTP: %s", truncate(h.HTTPTitle, 28)))
		}
		return "router", 98, strings.Join(reasons, "; ")
	}

	// Routers / APs / Switches
	if strings.Contains(blob, "rosssh") || strings.Contains(blob, "routeros") || strings.Contains(v, "routerboard") || strings.Contains(v, "mikrotik") || hasPort(8291) || hasPort(8728) {
		add("MikroTik / RouterOS")
		if hasPort(8291) {
			add("WinBox 8291")
		}
		return "router", 95, strings.Join(reasons, "; ")
	}
	if strings.Contains(blob, "openwrt") || strings.Contains(blob, "opnsense") || strings.Contains(blob, "pfsense") || strings.Contains(blob, "dd-wrt") || strings.Contains(blob, "fritz!box") || strings.Contains(blob, "speedport") {
		add("Router firmware signature")
		return "router", 92, strings.Join(reasons, "; ")
	}
	if strings.Contains(blob, "unifi") || strings.Contains(v, "ubiquiti") || strings.Contains(blob, "access point") || strings.Contains(blob, "deco") || strings.Contains(blob, "omada") || strings.Contains(blob, "eap") {
		add("AP / mesh signature")
		return "ap", 85, strings.Join(reasons, "; ")
	}
	if strings.Contains(v, "cisco") || strings.Contains(v, "zyxel") || strings.Contains(v, "tp-link") || strings.Contains(v, "netgear") || strings.Contains(v, "d-link") || strings.Contains(v, "aruba") || strings.Contains(v, "juniper") || strings.Contains(v, "ruijie") {
		if strings.Contains(blob, "switch") {
			return "switch", 82, "Network vendor + switch hint"
		}
		if hasPort(80) || hasPort(443) || hasPort(22) {
			return "router", 72, fmt.Sprintf("Network vendor (%s)", h.Vendor)
		}
	}

	// Cameras / NVR
	if hasPort(554) || hasPort(37777) || hasPort(34567) || strings.Contains(blob, "hikvision") || strings.Contains(blob, "dahua") || strings.Contains(blob, "reolink") || strings.Contains(blob, "onvif") || strings.Contains(blob, "ipcam") || strings.Contains(blob, "ip camera") || strings.Contains(blob, "nvr") || h.RTSPServer != "" {
		if h.RTSPServer != "" {
			add("RTSP: " + truncate(h.RTSPServer, 26))
		} else if hasPort(554) {
			add("RTSP port 554")
		}
		if strings.Contains(v, "hikvision") || strings.Contains(v, "dahua") || strings.Contains(v, "reolink") || strings.Contains(v, "axis") || strings.Contains(v, "amcrest") || strings.Contains(v, "ezviz") {
			add("Vendor: " + h.Vendor)
		}
		return "camera", 90, strings.Join(reasons, "; ")
	}

	// Printers
	if hasPort(9100) || hasPort(631) || hasPort(515) || strings.Contains(blob, "_ipp._tcp") || strings.Contains(blob, "_printer._tcp") || strings.Contains(v, "epson") || strings.Contains(v, "canon") || strings.Contains(v, "brother") || strings.Contains(v, "xerox") || strings.Contains(v, "lexmark") || strings.Contains(v, "kyocera") {
		if hasPort(9100) {
			add("JetDirect 9100")
		} else if hasPort(631) {
			add("IPP 631")
		} else {
			add("Printer signature")
		}
		return "printer", 90, strings.Join(reasons, "; ")
	}

	// NAS / Storage
	if strings.Contains(blob, "synology") || strings.Contains(blob, "diskstation") || strings.Contains(blob, "qnap") || strings.Contains(blob, "truenas") || strings.Contains(blob, "freenas") || strings.Contains(blob, "unraid") || strings.Contains(blob, "my cloud") || hasPort(5000) && hasPort(5001) {
		add("NAS signature")
		return "nas", 92, strings.Join(reasons, "; ")
	}

	// VMs / Hypervisors
	if hasPort(8006) || strings.Contains(blob, "proxmox") || strings.Contains(v, "vmware") || strings.Contains(v, "virtualbox") || strings.Contains(v, "hyper-v") || strings.Contains(v, "qemu") || strings.Contains(v, "xen") {
		if hasPort(8006) {
			return "server", 92, "Proxmox VE (8006)"
		}
		return "vm", 85, fmt.Sprintf("Hypervisor MAC (%s)", h.Vendor)
	}

	// IoT / Smart Home
	if hasPort(1883) || hasPort(8883) || hasPort(8123) || strings.Contains(blob, "home assistant") || strings.Contains(blob, "shelly") || strings.Contains(blob, "tasmota") || strings.Contains(blob, "esphome") || strings.Contains(blob, "espressif") || strings.Contains(blob, "philips hue") || strings.Contains(blob, "tuya") || strings.Contains(blob, "sonoff") || strings.Contains(blob, "aqara") || strings.Contains(blob, "_matter._tcp") || strings.Contains(blob, "_hap._tcp") || strings.Contains(blob, "_homekit._tcp") || strings.Contains(blob, "_mqtt._tcp") || strings.Contains(blob, "_nut._tcp") {
		add("Smart home / IoT signature")
		return "iot", 86, strings.Join(reasons, "; ")
	}

	// Mobile phones / tablets (Apple & Android mDNS signatures)
	if strings.Contains(blob, "_apple-mobdev2._tcp") || strings.Contains(blob, "_adb-tls-connect._tcp") || (strings.Contains(blob, "_companion-link._tcp") && (strings.Contains(blob, "iphone") || strings.Contains(blob, "ipad"))) {
		add("Mobile mDNS signature")
		return "mobile", 88, strings.Join(reasons, "; ")
	}

	// Media / TV / Audio / Consoles
	if strings.Contains(blob, "_googlecast._tcp") || strings.Contains(blob, "_androidtvremote2._tcp") || strings.Contains(blob, "_airplay._tcp") || strings.Contains(blob, "_spotify-connect._tcp") || strings.Contains(blob, "chromecast") || strings.Contains(blob, "sonos") || strings.Contains(blob, "roku") || strings.Contains(blob, "playstation") || strings.Contains(blob, "xbox") || strings.Contains(blob, "nintendo") || strings.Contains(blob, "apple tv") || strings.Contains(blob, "webos") || strings.Contains(blob, "bravia") || strings.Contains(blob, "samsung tv") || strings.Contains(blob, "shield") || strings.Contains(blob, "kodi") || strings.Contains(blob, "plex") {
		add("Media / streaming signature")
		return "media", 84, strings.Join(reasons, "; ")
	}

	// Servers / Linux appliances
	if strings.Contains(v, "raspberry pi") || (hasPort(22) && !hasPort(3389) && !hasPort(135) && !hasPort(445)) || hasPort(3306) || hasPort(5432) || hasPort(6379) || hasPort(2049) {
		if strings.Contains(v, "raspberry pi") {
			add("Vendor: Raspberry Pi")
		} else if hasPort(22) {
			add("SSH service")
		}
		if h.SSHBanner != "" {
			add(truncate(h.SSHBanner, 28))
		}
		return "server", 76, strings.Join(reasons, "; ")
	}

	// PCs / Workstations
	if hasPort(3389) || hasPort(135) || hasPort(445) || h.NetBIOSName != "" || strings.Contains(blob, "_smb._tcp") || strings.Contains(blob, "_workstation._tcp") || h.TTL > 64 && h.TTL <= 128 {
		if hasPort(3389) {
			add("RDP 3389")
		} else if hasPort(445) {
			add("SMB 445")
		} else if h.NetBIOSName != "" {
			add("NetBIOS: " + h.NetBIOSName)
		} else if h.TTL > 64 && h.TTL <= 128 {
			add("Windows TTL hint")
		}
		return "pc", 80, strings.Join(reasons, "; ")
	}

	// Mobile devices
	if strings.Contains(blob, "iphone") || strings.Contains(blob, "ipad") || strings.Contains(blob, "android") || strings.Contains(blob, "pixel") || strings.Contains(blob, "galaxy") || strings.Contains(blob, "oneplus") {
		return "mobile", 82, "Hostname/service mobile hint"
	}
	if h.RandomizedMAC {
		return "mobile", 40, "Randomized MAC (common on phones/laptops)"
	}

	if strings.Contains(v, "apple") || strings.Contains(v, "samsung") || strings.Contains(v, "xiaomi") || strings.Contains(v, "huawei") || strings.Contains(v, "google") || strings.Contains(v, "oppo") || strings.Contains(v, "motorola") {
		return "mobile", 55, fmt.Sprintf("Vendor: %s", h.Vendor)
	}
	if strings.Contains(v, "intel") || strings.Contains(v, "liteon") || strings.Contains(v, "dell") || strings.Contains(v, "hewlett") || strings.Contains(v, "hp ") || strings.Contains(v, "lenovo") || strings.Contains(v, "asus") || strings.Contains(v, "micro-star") || strings.Contains(v, "giga-byte") || strings.Contains(v, "asrock") || strings.Contains(v, "realtek") {
		return "pc", 60, fmt.Sprintf("Vendor: %s", h.Vendor)
	}

	return "unknown", 0, "Insufficient signals"
}

// GuessDeviceType preserves backwards compatibility for existing unit tests/callers.
func GuessDeviceType(vendor, hostname string, openPorts []int, isGateway bool) string {
	h := &models.Host{
		Vendor:    vendor,
		Hostname:  hostname,
		OpenPorts: openPorts,
		IsGateway: isGateway,
	}
	dt, _, _ := ClassifyHost(h)
	return dt
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-1] + "…"
}
