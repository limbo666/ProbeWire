package security

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/probewire/probewire/internal/models"
)

// Finding describes one LAN security or hygiene issue detected locally.
type Finding struct {
	Severity       string `json:"severity"` // high | medium | low | info
	Category       string `json:"category"` // port | camera | upnp | conflict | mac
	IP             string `json:"ip,omitempty"`
	Name           string `json:"name,omitempty"`
	Port           int    `json:"port,omitempty"`
	Title          string `json:"title"`
	Recommendation string `json:"recommendation"`
}

// AuditReport is the combined local security & UPnP exposure snapshot.
type AuditReport struct {
	GeneratedAt time.Time  `json:"generatedAt"`
	HostCount   int        `json:"hostCount"`
	Score       int        `json:"score"` // 100 = clean, lower = more findings
	HighCount   int        `json:"highCount"`
	MediumCount int        `json:"mediumCount"`
	LowCount    int        `json:"lowCount"`
	UPnP        UPnPReport `json:"upnp"`
	Findings    []Finding  `json:"findings"`
}

// AuditHosts inspects discovered LAN hosts and an optional UPnP report for common security risks.
func AuditHosts(hosts []models.Host, upnp UPnPReport) AuditReport {
	rep := AuditReport{
		GeneratedAt: time.Now(),
		HostCount:   len(hosts),
		UPnP:        upnp,
		Findings:    []Finding{},
	}

	add := func(f Finding) {
		switch f.Severity {
		case "high":
			rep.HighCount++
		case "medium":
			rep.MediumCount++
		default:
			rep.LowCount++
		}
		rep.Findings = append(rep.Findings, f)
	}

	// 1. UPnP router port-forward exposures
	for _, m := range upnp.Mappings {
		if !m.Enabled {
			continue
		}
		sev := m.Risk
		if sev == "" {
			sev = "low"
		}
		desc := m.Description
		if desc == "" {
			desc = "UPnP forward"
		}
		note := m.Note
		if note == "" {
			note = fmt.Sprintf("WAN %s:%d → %s:%d", m.Protocol, m.ExternalPort, m.InternalClient, m.InternalPort)
		}
		add(Finding{
			Severity:       sev,
			Category:       "upnp",
			IP:             m.InternalClient,
			Port:           m.ExternalPort,
			Title:          fmt.Sprintf("UPnP forward %s:%d → %s:%d (%s)", m.Protocol, m.ExternalPort, m.InternalClient, m.InternalPort, desc),
			Recommendation: note + ". Confirm this forward is intentional or disable UPnP on the router.",
		})
	}

	// 2. Host-level risky ports, exposed cameras, and conflicts
	for _, h := range hosts {
		if h.Parked {
			continue
		}
		name := strings.TrimSpace(h.Alias)
		if name == "" {
			name = strings.TrimSpace(h.Hostname)
		}
		if name == "" {
			name = h.Vendor
		}
		if h.DuplicateMAC {
			add(Finding{
				Severity:       "medium",
				Category:       "conflict",
				IP:             h.IP,
				Name:           name,
				Title:          fmt.Sprintf("Duplicate MAC %s on %s", h.MAC, h.IP),
				Recommendation: "Often caused by a Wi-Fi extender/bridge or proxy ARP; verify no IP conflict or spoofing exists.",
			})
		}
		if strings.Contains(strings.ToLower(h.LastChange), "conflict:") || strings.Contains(strings.ToLower(h.LastChange), "ip conflict") {
			add(Finding{
				Severity:       "high",
				Category:       "conflict",
				IP:             h.IP,
				Name:           name,
				Title:          fmt.Sprintf("Active IP conflict on %s", h.IP),
				Recommendation: "Assign a static DHCP reservation or renew leases to stop two devices fighting for this IP.",
			})
		}

		portSet := map[int]bool{}
		for _, p := range h.OpenPorts {
			portSet[p] = true
		}
		for _, p := range h.OpenPorts {
			switch p {
			case 23:
				add(Finding{
					Severity:       "high",
					Category:       "port",
					IP:             h.IP,
					Name:           name,
					Port:           23,
					Title:          "Telnet (TCP/23) open — unencrypted shell",
					Recommendation: "Disable Telnet and switch to SSH (TCP/22) or HTTPS management.",
				})
			case 21:
				add(Finding{
					Severity:       "medium",
					Category:       "port",
					IP:             h.IP,
					Name:           name,
					Port:           21,
					Title:          "FTP (TCP/21) open — plaintext credentials",
					Recommendation: "Replace FTP with SFTP or FTPS if file transfers are needed.",
				})
			case 5900, 5901:
				add(Finding{
					Severity:       "medium",
					Category:       "port",
					IP:             h.IP,
					Name:           name,
					Port:           p,
					Title:          fmt.Sprintf("VNC (TCP/%d) remote desktop exposed on LAN", p),
					Recommendation: "Restrict VNC to trusted VLANs/VPN and ensure strong password authentication.",
				})
			case 3389:
				add(Finding{
					Severity:       "low",
					Category:       "port",
					IP:             h.IP,
					Name:           name,
					Port:           3389,
					Title:          "RDP (TCP/3389) open",
					Recommendation: "Ensure Network Level Authentication (NLA) is on and never forward TCP/3389 directly to the internet.",
				})
			case 554, 34567, 37777:
				add(Finding{
					Severity:       "medium",
					Category:       "camera",
					IP:             h.IP,
					Name:           name,
					Port:           p,
					Title:          fmt.Sprintf("Camera / DVR stream port (TCP/%d) open", p),
					Recommendation: "Verify default passwords are changed and isolate IP cameras on a separate VLAN if possible.",
				})
			case 80:
				if !portSet[443] && (h.IsGateway || h.DeviceType == "router" || h.DeviceType == "switch" || h.DeviceType == "ap" || h.DeviceType == "nas" || h.DeviceType == "camera") {
					add(Finding{
						Severity:       "low",
						Category:       "port",
						IP:             h.IP,
						Name:           name,
						Port:           80,
						Title:          "HTTP-only admin interface (no HTTPS/443)",
						Recommendation: "Enable HTTPS on this device's management UI if supported.",
					})
				}
			}
		}
	}

	rank := map[string]int{"high": 0, "medium": 1, "low": 2, "info": 3}
	sort.Slice(rep.Findings, func(i, j int) bool {
		if rank[rep.Findings[i].Severity] != rank[rep.Findings[j].Severity] {
			return rank[rep.Findings[i].Severity] < rank[rep.Findings[j].Severity]
		}
		if rep.Findings[i].IP != rep.Findings[j].IP {
			return rep.Findings[i].IP < rep.Findings[j].IP
		}
		return rep.Findings[i].Port < rep.Findings[j].Port
	})

	score := 100 - rep.HighCount*18 - rep.MediumCount*8 - rep.LowCount*2
	if score < 0 {
		score = 0
	}
	rep.Score = score
	return rep
}
