package fingerprint

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// builtinOUIs contains a curated offline subset of common LAN/WLAN hardware vendors.
// Users can also load a full IEEE oui.txt / Wireshark manuf file at runtime.
var builtinOUIs = map[string]string{
	// Raspberry Pi
	"B8:27:EB": "Raspberry Pi",
	"DC:A6:32": "Raspberry Pi",
	"E4:5F:01": "Raspberry Pi",
	"28:CD:C1": "Raspberry Pi",
	"D8:3A:DD": "Raspberry Pi",
	"2C:CF:67": "Raspberry Pi",

	// Espressif (ESP8266 / ESP32 / IoT)
	"24:0A:C4": "Espressif",
	"24:62:AB": "Espressif",
	"24:6F:28": "Espressif",
	"30:AE:A4": "Espressif",
	"3C:61:05": "Espressif",
	"3C:71:BF": "Espressif",
	"40:91:51": "Espressif",
	"4C:11:AE": "Espressif",
	"5C:CF:7F": "Espressif",
	"7C:9E:BD": "Espressif",
	"80:7D:3A": "Espressif",
	"84:CC:A8": "Espressif",
	"84:F3:EB": "Espressif",
	"A4:CF:12": "Espressif",
	"AC:67:B2": "Espressif",
	"B4:E6:2D": "Espressif",
	"C4:4F:33": "Espressif",
	"CC:50:E3": "Espressif",
	"D8:A0:1D": "Espressif",
	"EC:FA:BC": "Espressif",

	// Apple
	"00:1C:B3": "Apple",
	"00:25:00": "Apple",
	"04:0C:CE": "Apple",
	"0C:4D:E9": "Apple",
	"10:DD:B1": "Apple",
	"14:7D:DA": "Apple",
	"18:AF:61": "Apple",
	"28:CF:E9": "Apple",
	"3C:15:C2": "Apple",
	"40:6C:8F": "Apple",
	"54:26:96": "Apple",
	"60:F8:1D": "Apple",
	"70:56:81": "Apple",
	"84:38:35": "Apple",
	"90:72:40": "Apple",
	"A4:5E:60": "Apple",
	"A8:66:7F": "Apple",
	"AC:BC:32": "Apple",
	"B8:E8:56": "Apple",
	"C8:69:CD": "Apple",
	"D0:23:DB": "Apple",
	"DC:A9:04": "Apple",
	"F0:18:98": "Apple",
	"F4:5C:89": "Apple",

	// Intel
	"00:1B:21": "Intel",
	"00:1E:67": "Intel",
	"00:24:D7": "Intel",
	"18:3D:A2": "Intel",
	"28:D2:44": "Intel",
	"34:02:86": "Intel",
	"3C:97:0E": "Intel",
	"48:51:B7": "Intel",
	"58:91:CF": "Intel",
	"64:80:99": "Intel",
	"7C:B2:7D": "Intel",
	"80:86:F2": "Intel",
	"8C:EC:4B": "Intel",
	"94:E9:79": "Intel",
	"A0:36:9F": "Intel",
	"A4:34:D9": "Intel",
	"B4:2E:99": "Intel",
	"C8:5B:76": "Intel",
	"D4:3D:7E": "Intel",
	"E8:6A:64": "Intel",
	"F8:63:3F": "Intel",

	// Realtek
	"00:E0:4C": "Realtek",
	"10:FE:ED": "Realtek",
	"20:16:D8": "Realtek",
	"30:B5:C2": "Realtek",
	"52:54:00": "QEMU/KVM",
	"74:D4:35": "Giga-Byte",
	"18:C0:4D": "Giga-Byte",
	"B4:2E:9A": "Giga-Byte",
	"00:1A:4D": "Giga-Byte",
	"D8:BB:C1": "MSI",
	"04:7C:16": "MSI",
	"2C:F0:5D": "MSI",
	"70:85:C2": "ASRock",
	"A8:A1:59": "ASRock",
	"04:D4:C4": "ASUS",
	"08:60:6E": "ASUS",
	"10:BF:48": "ASUS",
	"1C:87:2C": "ASUS",
	"2C:FD:A1": "ASUS",
	"30:85:A9": "ASUS",
	"38:D5:47": "ASUS",
	"40:B0:76": "ASUS",
	"50:46:5D": "ASUS",
	"60:45:CB": "ASUS",
	"70:8B:CD": "ASUS",
	"AC:9E:17": "ASUS",
	"B0:6E:BF": "ASUS",
	"D8:50:E6": "ASUS",
	"F0:79:59": "ASUS",

	// Networking: Ubiquiti, MikroTik, TP-Link, Netgear, Cisco, D-Link, Zyxel
	"00:15:6D": "Ubiquiti",
	"00:27:22": "Ubiquiti",
	"04:18:D6": "Ubiquiti",
	"18:E8:29": "Ubiquiti",
	"24:5A:4C": "Ubiquiti",
	"44:D9:E7": "Ubiquiti",
	"68:72:51": "Ubiquiti",
	"70:A7:41": "Ubiquiti",
	"74:83:C2": "Ubiquiti",
	"78:8A:20": "Ubiquiti",
	"80:2A:A8": "Ubiquiti",
	"B4:FB:E4": "Ubiquiti",
	"DC:9F:DB": "Ubiquiti",
	"F0:9F:C2": "Ubiquiti",
	"FC:EC:DA": "Ubiquiti",
	"00:0C:42": "MikroTik",
	"18:FD:74": "MikroTik",
	"2C:C8:1B": "MikroTik",
	"48:8F:5A": "MikroTik",
	"4C:5E:0C": "MikroTik",
	"64:D1:54": "MikroTik",
	"74:4D:28": "MikroTik",
	"B8:69:F4": "MikroTik",
	"C4:AD:34": "MikroTik",
	"CC:2D:E0": "MikroTik",
	"D4:CA:6D": "MikroTik",
	"E4:8D:8C": "MikroTik",
	"00:27:19": "TP-Link",
	"14:CC:20": "TP-Link",
	"18:A6:F7": "TP-Link",
	"30:DE:4B": "TP-Link",
	"50:C7:BF": "TP-Link",
	"54:AF:97": "TP-Link",
	"60:32:B1": "TP-Link",
	"78:44:76": "TP-Link",
	"84:16:F9": "TP-Link",
	"90:F6:52": "TP-Link",
	"98:DA:C4": "TP-Link",
	"A0:F3:C1": "TP-Link",
	"B0:BE:76": "TP-Link",
	"C0:25:E9": "TP-Link",
	"D4:6E:0E": "TP-Link",
	"E8:DE:27": "TP-Link",
	"EC:08:6B": "TP-Link",
	"F4:F2:6D": "TP-Link",
	"00:14:6C": "Netgear",
	"00:1E:2A": "Netgear",
	"00:24:B2": "Netgear",
	"10:DA:43": "Netgear",
	"20:4E:7F": "Netgear",
	"28:C6:8E": "Netgear",
	"44:94:FC": "Netgear",
	"6C:B0:CE": "Netgear",
	"84:1B:5E": "Netgear",
	"A0:21:B7": "Netgear",
	"C4:04:15": "Netgear",
	"E0:46:9A": "Netgear",
	"00:1B:54": "Cisco",
	"00:24:97": "Cisco",
	"00:26:CB": "Cisco",
	"1C:DF:0F": "Cisco",
	"58:97:BD": "Cisco",
	"00:1E:58": "D-Link",
	"1C:7E:E5": "D-Link",
	"28:10:7B": "D-Link",
	"78:54:2E": "D-Link",
	"B8:A3:86": "D-Link",
	"00:19:CB": "Zyxel",
	"28:28:5D": "Zyxel",
	"40:4A:03": "Zyxel",
	"60:31:97": "Zyxel",
	"B8:EC:A3": "Zyxel",

	// NAS & Servers
	"00:11:32": "Synology",
	"90:09:D0": "Synology",
	"00:08:9B": "QNAP",
	"24:5E:BE": "QNAP",
	"00:90:A9": "Western Digital",
	"00:14:EE": "Western Digital",
	"00:10:75": "Seagate",

	// Virtual Machines / Hypervisors
	"00:05:69": "VMware",
	"00:0C:29": "VMware",
	"00:1C:14": "VMware",
	"00:50:56": "VMware",
	"08:00:27": "VirtualBox",
	"00:15:5D": "Microsoft Hyper-V",
	"00:16:3E": "Xen",

	// OEM PCs / Microsoft / Dell / HP / Lenovo
	"00:14:22": "Dell",
	"18:03:73": "Dell",
	"24:B6:FD": "Dell",
	"34:17:EB": "Dell",
	"54:BF:64": "Dell",
	"78:2B:CB": "Dell",
	"B8:2A:72": "Dell",
	"D4:BE:D9": "Dell",
	"F8:BC:12": "Dell",
	"00:1E:0B": "HP",
	"18:A9:05": "HP",
	"2C:27:D7": "HP",
	"3C:D9:2B": "HP",
	"6C:3B:E5": "HP",
	"80:C1:6E": "HP",
	"A0:D3:C1": "HP",
	"DC:4A:3E": "HP",
	"00:21:CC": "Lenovo",
	"28:D2:45": "Lenovo",
	"54:EE:75": "Lenovo",
	"8C:16:45": "Lenovo",
	"C8:5A:CF": "Lenovo",
	"00:50:F2": "Microsoft",
	"28:18:78": "Microsoft",
	"7C:1E:52": "Microsoft",
	"98:5F:D3": "Microsoft",
	"C8:3F:26": "Microsoft",

	// Mobile / TV / Smart Home / Media
	"00:16:6C": "Samsung",
	"00:21:19": "Samsung",
	"14:49:E0": "Samsung",
	"34:23:BA": "Samsung",
	"50:B7:C3": "Samsung",
	"78:47:1D": "Samsung",
	"8C:71:F8": "Samsung",
	"A0:82:1F": "Samsung",
	"C4:73:1E": "Samsung",
	"E4:7C:F9": "Samsung",
	"00:1C:62": "LG Electronics",
	"10:68:3F": "LG Electronics",
	"2C:54:CF": "LG Electronics",
	"64:99:5D": "LG Electronics",
	"A8:23:FE": "LG Electronics",
	"00:13:A9": "Sony",
	"00:1D:BA": "Sony",
	"30:F9:ED": "Sony",
	"70:9E:29": "Sony PlayStation",
	"F8:46:1C": "Sony PlayStation",
	"00:1A:11": "Google",
	"3C:5A:B4": "Google",
	"54:60:09": "Google",
	"A4:77:33": "Google",
	"D8:6C:63": "Google",
	"F4:F5:D8": "Google",
	"00:FC:8B": "Amazon",
	"18:74:2E": "Amazon",
	"34:D2:70": "Amazon",
	"44:65:0D": "Amazon",
	"68:37:E9": "Amazon",
	"74:C2:46": "Amazon",
	"84:D6:D0": "Amazon",
	"F0:27:2D": "Amazon",
	"00:17:88": "Philips Hue",
	"EC:B5:FA": "Philips Hue",
	"00:0E:58": "Sonos",
	"48:A6:B8": "Sonos",
	"5C:AA:FD": "Sonos",
	"78:28:CA": "Sonos",
	"94:9F:3E": "Sonos",
	"B8:E9:37": "Sonos",
	"B8:3A:08": "Roku",
	"D8:31:34": "Roku",
	"00:1D:72": "Xiaomi",
	"28:6C:07": "Xiaomi",
	"34:CE:00": "Xiaomi",
	"50:64:2B": "Xiaomi",
	"64:09:80": "Xiaomi",
	"78:11:DC": "Xiaomi",
	"8C:BE:BE": "Xiaomi",
	"F8:A4:5F": "Xiaomi",
	"00:E0:FC": "Huawei",
	"28:6E:D4": "Huawei",
	"48:46:FB": "Huawei",
	"70:72:3C": "Huawei",
	"D4:6A:A8": "Huawei",
	"B0:A7:37": "Roku",
	"00:04:4B": "NVIDIA",
	"48:B0:2D": "NVIDIA",

	// Printers & Cameras
	"00:00:48": "Epson",
	"00:26:AB": "Epson",
	"44:D2:44": "Epson",
	"00:1E:8F": "Canon",
	"18:0C:AC": "Canon",
	"60:12:8B": "Canon",
	"00:1B:A9": "Brother",
	"00:80:77": "Brother",
	"30:05:5C": "Brother",
	"C0:56:E3": "Hikvision",
	"44:19:B6": "Hikvision",
	"28:57:BE": "Hikvision",
	"3C:EF:8C": "Dahua",
	"A0:BD:1D": "Dahua",
}

// customOUIs holds optional externally loaded IEEE/manuf entries.
var customOUIs = map[string]string{}

// LoadOUIFile optionally loads an IEEE oui.txt or Wireshark manuf file to enrich lookups.
func LoadOUIFile(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	loaded := 0
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// Supports formats:
		//   AA:BB:CC\tVendor Name
		//   AA-BB-CC   (hex)\t\tVendor Name
		if strings.Contains(line, "(hex)") {
			parts := strings.SplitN(line, "(hex)", 2)
			if len(parts) == 2 {
				prefix := normalizePrefix(parts[0])
				vendor := strings.TrimSpace(parts[1])
				if len(prefix) == 8 && vendor != "" {
					customOUIs[prefix] = vendor
					loaded++
				}
			}
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			prefix := normalizePrefix(fields[0])
			if len(prefix) == 8 {
				vendor := strings.TrimSpace(strings.TrimPrefix(line, fields[0]))
				if vendor != "" {
					customOUIs[prefix] = vendor
					loaded++
				}
			}
		}
	}
	return loaded, scanner.Err()
}

// NormalizeMAC converts any MAC format to uppercase colon-separated AA:BB:CC:DD:EE:FF.
func NormalizeMAC(mac string) string {
	clean := strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(mac), "-", ""), ":", ""))
	clean = strings.ReplaceAll(clean, ".", "")
	if len(clean) != 12 {
		return strings.ToUpper(strings.TrimSpace(mac))
	}
	var b strings.Builder
	for i := 0; i < 12; i += 2 {
		if i > 0 {
			b.WriteByte(':')
		}
		b.WriteString(clean[i : i+2])
	}
	return b.String()
}

func normalizePrefix(p string) string {
	clean := strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(p), "-", ""), ":", ""))
	if len(clean) < 6 {
		return ""
	}
	return clean[0:2] + ":" + clean[2:4] + ":" + clean[4:6]
}

// IsRandomizedMAC reports true when the locally administered bit (bit 1 of first octet) is set.
// Note: Broadcast/multicast addresses are excluded.
func IsRandomizedMAC(mac string) bool {
	norm := NormalizeMAC(mac)
	if len(norm) < 2 {
		return false
	}
	b, err := strconv.ParseUint(norm[0:2], 16, 8)
	if err != nil {
		return false
	}
	if b == 0xFF {
		return false
	}
	return (b&0x02) != 0 && (b&0x01) == 0
}

// LookupVendor resolves a vendor name from a MAC address and flags randomized MACs.
func LookupVendor(mac string) (vendor string, randomized bool) {
	norm := NormalizeMAC(mac)
	if norm == "" || norm == "00:00:00:00:00:00" {
		return "", false
	}
	randomized = IsRandomizedMAC(norm)
	if len(norm) >= 8 {
		prefix := norm[:8]
		if v, ok := customOUIs[prefix]; ok {
			return v, randomized
		}
		if v, ok := builtinOUIs[prefix]; ok {
			return v, randomized
		}
	}
	if randomized {
		return "Randomized / Private MAC", true
	}
	return "Unknown", false
}

// GuessDeviceType applies lightweight heuristics to categorize a discovered host.
func GuessDeviceType(vendor, hostname string, openPorts []int, isGateway bool) string {
	if isGateway {
		return "router"
	}
	v := strings.ToLower(vendor)
	h := strings.ToLower(hostname)

	hasPort := func(target int) bool {
		for _, p := range openPorts {
			if p == target {
				return true
			}
		}
		return false
	}

	switch {
	case hasPort(9100) || strings.Contains(v, "epson") || strings.Contains(v, "canon") || strings.Contains(v, "brother"):
		return "printer"
	case strings.Contains(v, "synology") || strings.Contains(v, "qnap") || strings.Contains(h, "nas"):
		return "nas"
	case strings.Contains(v, "vmware") || strings.Contains(v, "virtualbox") || strings.Contains(v, "hyper-v") || strings.Contains(v, "qemu") || strings.Contains(v, "xen"):
		return "vm"
	case strings.Contains(v, "ubiquiti") || strings.Contains(v, "mikrotik") || strings.Contains(v, "cisco") || strings.Contains(v, "zyxel") || strings.Contains(h, "router") || strings.Contains(h, "gateway"):
		return "router"
	case strings.Contains(v, "espressif") || strings.Contains(v, "philips hue") || strings.Contains(h, "esp") || strings.Contains(h, "shelly") || hasPort(1883):
		return "iot"
	case strings.Contains(v, "hikvision") || strings.Contains(v, "dahua") || hasPort(554) || strings.Contains(h, "cam"):
		return "iot"
	case strings.Contains(v, "sonos") || strings.Contains(v, "roku") || strings.Contains(v, "playstation") || strings.Contains(h, "tv") || strings.Contains(h, "chromecast"):
		return "media"
	case strings.Contains(h, "iphone") || strings.Contains(h, "ipad") || strings.Contains(h, "android") || strings.Contains(h, "pixel") || strings.Contains(h, "galaxy"):
		return "mobile"
	case strings.Contains(v, "raspberry pi") || hasPort(22) && !hasPort(3389):
		return "pc"
	case hasPort(3389) || hasPort(445) || hasPort(135) || strings.Contains(v, "intel") || strings.Contains(v, "dell") || strings.Contains(v, "hp") || strings.Contains(v, "lenovo") || strings.Contains(v, "microsoft") || strings.Contains(v, "asus") || strings.Contains(v, "msi") || strings.Contains(v, "giga-byte"):
		return "pc"
	case strings.Contains(v, "apple") || strings.Contains(v, "samsung") || strings.Contains(v, "xiaomi") || strings.Contains(v, "huawei") || strings.Contains(v, "google"):
		return "mobile"
	}
	return "unknown"
}
