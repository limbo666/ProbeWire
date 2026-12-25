package models

import "time"

// AdapterInfo describes a local network interface usable for scanning.
type AdapterInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Type        string `json:"type"` // wifi, ethernet, virtual, other
	IP          string `json:"ip"`
	Mask        string `json:"mask"`
	CIDR        string `json:"cidr"`
	Gateway     string `json:"gateway"`
	MAC         string `json:"mac"`
	IsUp        bool   `json:"isUp"`
	IsWireless  bool   `json:"isWireless"`
	HostCount   int    `json:"hostCount"`
}

// Host represents a single discovered device on the LAN.
type Host struct {
	IP             string    `json:"ip"`
	MAC            string    `json:"mac"`
	Hostname       string    `json:"hostname"`
	Vendor         string    `json:"vendor"`
	RandomizedMAC  bool      `json:"randomizedMac"`
	DeviceType     string    `json:"deviceType"` // router, pc, mobile, iot, printer, nas, media, vm, unknown
	Online         bool      `json:"online"`
	IsSelf         bool      `json:"isSelf"`
	IsGateway      bool      `json:"isGateway"`
	RTTMs          float64   `json:"rttMs"`
	OpenPorts      []int     `json:"openPorts"`
	DiscoveryModes []string  `json:"discoveryModes"` // arp, icmp, tcp, self
	FirstSeen      time.Time `json:"firstSeen"`
	LastSeen       time.Time `json:"lastSeen"`
}

// ScanConfig configures a LAN discovery sweep.
type ScanConfig struct {
	CIDR        string `json:"cidr"`
	AdapterName string `json:"adapterName"`
	TimeoutMs   int    `json:"timeoutMs"`
	Concurrency int    `json:"concurrency"`
	UseARP      bool   `json:"useArp"`
	UseICMP     bool   `json:"useIcmp"`
	UseTCP      bool   `json:"useTcp"`
	ResolveDNS  bool   `json:"resolveDns"`
	Ports       []int  `json:"ports"`
}

// DefaultScanConfig returns balanced v0.1.0 defaults for typical /24 home & office LANs.
func DefaultScanConfig() ScanConfig {
	return ScanConfig{
		TimeoutMs:   450,
		Concurrency: 64,
		UseARP:      true,
		UseICMP:     true,
		UseTCP:      true,
		ResolveDNS:  true,
		Ports:       []int{22, 53, 80, 135, 139, 443, 445, 554, 1883, 3389, 8080, 8443, 9100},
	}
}

// ScanProgress reports live progress during a scan.
type ScanProgress struct {
	Scanned   int    `json:"scanned"`
	Total     int    `json:"total"`
	Found     int    `json:"found"`
	Percent   int    `json:"percent"`
	Phase     string `json:"phase"`
	CurrentIP string `json:"currentIp"`
}

// ScanSummary summarizes a completed or cancelled scan.
type ScanSummary struct {
	CIDR       string    `json:"cidr"`
	Adapter    string    `json:"adapter"`
	StartedAt  time.Time `json:"startedAt"`
	FinishedAt time.Time `json:"finishedAt"`
	DurationMs int64     `json:"durationMs"`
	TotalIPs   int       `json:"totalIps"`
	FoundHosts int       `json:"foundHosts"`
	Cancelled  bool      `json:"cancelled"`
	Hosts      []Host    `json:"hosts"`
}
