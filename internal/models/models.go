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

// ServiceInfo describes an open TCP port and optional probed banner metadata.
type ServiceInfo struct {
	Port    int    `json:"port"`
	Proto   string `json:"proto"` // tcp
	Name    string `json:"name"`
	Banner  string `json:"banner,omitempty"`
	Product string `json:"product,omitempty"`
}

// Host represents a single discovered device on the LAN.
type Host struct {
	IP             string        `json:"ip"`
	MAC            string        `json:"mac"`
	Hostname       string        `json:"hostname"`
	NetBIOSName    string        `json:"netbiosName,omitempty"`
	Workgroup      string        `json:"workgroup,omitempty"`
	MDNSHostname   string        `json:"mdnsHostname,omitempty"`
	MDNSServices   []string      `json:"mdnsServices,omitempty"`
	UPNPName       string        `json:"upnpName,omitempty"`
	UPNPMfg        string        `json:"upnpManufacturer,omitempty"`
	UPNPModel      string        `json:"upnpModel,omitempty"`
	UPNPServer     string        `json:"upnpServer,omitempty"`
	HTTPTitle      string        `json:"httpTitle,omitempty"`
	HTTPServer     string        `json:"httpServer,omitempty"`
	TLSSubject     string        `json:"tlsSubject,omitempty"`
	TLSIssuer      string        `json:"tlsIssuer,omitempty"`
	SSHBanner      string        `json:"sshBanner,omitempty"`
	RTSPServer     string        `json:"rtspServer,omitempty"`
	Vendor         string        `json:"vendor"`
	RandomizedMAC  bool          `json:"randomizedMac"`
	DuplicateMAC   bool          `json:"duplicateMac,omitempty"`
	DeviceType     string        `json:"deviceType"`
	TypeReason     string        `json:"typeReason,omitempty"`
	TypeConfidence int           `json:"typeConfidence,omitempty"` // 0-100
	OSHint         string        `json:"osHint,omitempty"`
	TTL            int           `json:"ttl,omitempty"`
	Online         bool          `json:"online"`
	Probing        bool          `json:"probing,omitempty"`
	IsSelf         bool          `json:"isSelf"`
	IsGateway      bool          `json:"isGateway"`
	RTTMs          float64       `json:"rttMs"`
	OpenPorts      []int         `json:"openPorts"`
	Services       []ServiceInfo `json:"services,omitempty"`
	DiscoveryModes []string      `json:"discoveryModes"`
	FirstSeen      time.Time     `json:"firstSeen"`
	LastSeen       time.Time     `json:"lastSeen"`

	// User-saved annotations (merged from local store).
	Alias        string `json:"alias,omitempty"`
	Notes        string `json:"notes,omitempty"`
	Group        string `json:"group,omitempty"` // trusted, guest, iot, watchlist, ""
	TypeOverride string `json:"typeOverride,omitempty"`
}

// HostAnnotation holds user-defined persistent metadata for a device (keyed by MAC or IP).
type HostAnnotation struct {
	Key          string    `json:"key"`
	Alias        string    `json:"alias"`
	Notes        string    `json:"notes"`
	Group        string    `json:"group"`
	TypeOverride string    `json:"typeOverride"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// ScanConfig configures a two-phase LAN discovery sweep.
type ScanConfig struct {
	Profile       string `json:"profile"` // quick, standard, deep, custom
	CIDR          string `json:"cidr"`    // legacy/primary target input
	Targets       string `json:"targets"` // multi-target spec: CIDRs, IP ranges, comma-separated
	Exclude       string `json:"exclude"` // IPs/ranges/CIDRs to skip
	AdapterName   string `json:"adapterName"`
	TimeoutMs     int    `json:"timeoutMs"`
	Retries       int    `json:"retries"`
	Concurrency   int    `json:"concurrency"`
	PortPreset    string `json:"portPreset"` // none, quick, web, remote, iot, top50, custom
	CustomPorts   string `json:"customPorts"`
	UseARP        bool   `json:"useArp"`
	UseICMP       bool   `json:"useIcmp"`
	UseTCP        bool   `json:"useTcp"`
	UseNetBIOS    bool   `json:"useNetbios"`
	UseMDNS       bool   `json:"useMdns"`
	UseSSDP       bool   `json:"useSsdp"`
	ResolveDNS    bool   `json:"resolveDns"`
	GrabBanners   bool   `json:"grabBanners"`
	FilterVendor  string `json:"filterVendor,omitempty"`
	FilterType    string `json:"filterType,omitempty"`
	AliveOnlyARP  bool   `json:"aliveOnlyArp"` // Skip slow SendARP on non-responding hosts for fast large sweeps
	Ports         []int  `json:"ports"`
}

// PortPresets lists named TCP port lists exposed to both CLI and GUI.
var PortPresets = map[string][]int{
	"none":   {},
	"quick":  {22, 53, 80, 135, 139, 443, 445, 554, 1883, 3389, 8080, 8443, 9100},
	"web":    {80, 81, 443, 3000, 5000, 5001, 8000, 8006, 8080, 8081, 8123, 8443, 8888, 9000, 9443},
	"remote": {21, 22, 23, 3389, 5900, 5901, 5985, 5986, 8291, 8728},
	"iot":    {80, 443, 554, 1883, 5000, 5353, 8000, 8080, 8123, 8443, 8883, 9100, 34567, 37777},
	"top50": {
		21, 22, 23, 25, 53, 67, 69, 80, 81, 110, 123, 135, 137, 139, 143, 161, 443, 445, 465,
		515, 548, 554, 587, 631, 853, 993, 995, 1433, 1883, 1900, 2049, 2222, 3000, 3306, 3389,
		5000, 5001, 5353, 5357, 5432, 5900, 6379, 8000, 8006, 8080, 8123, 8291, 8443, 8883, 9000, 9100, 37777,
	},
}

// DefaultScanConfig returns balanced v0.2.0 "standard" defaults.
func DefaultScanConfig() ScanConfig {
	return ProfileConfig("standard")
}

// ProfileConfig returns a pre-tuned ScanConfig for quick, standard, or deep scans.
func ProfileConfig(profile string) ScanConfig {
	switch profile {
	case "quick":
		return ScanConfig{
			Profile:      "quick",
			TimeoutMs:    350,
			Retries:      0,
			Concurrency:  128,
			PortPreset:   "none",
			UseARP:       true,
			UseICMP:      true,
			UseTCP:       false,
			UseNetBIOS:   false,
			UseMDNS:      false,
			UseSSDP:      false,
			ResolveDNS:   true,
			GrabBanners:  false,
			AliveOnlyARP: true,
			Ports:        nil,
		}
	case "deep":
		return ScanConfig{
			Profile:      "deep",
			TimeoutMs:    700,
			Retries:      2,
			Concurrency:  64,
			PortPreset:   "top50",
			UseARP:       true,
			UseICMP:      true,
			UseTCP:       true,
			UseNetBIOS:   true,
			UseMDNS:      true,
			UseSSDP:      true,
			ResolveDNS:   true,
			GrabBanners:  true,
			AliveOnlyARP: false,
			Ports:        append([]int(nil), PortPresets["top50"]...),
		}
	default: // standard
		return ScanConfig{
			Profile:      "standard",
			TimeoutMs:    500,
			Retries:      1,
			Concurrency:  96,
			PortPreset:   "quick",
			UseARP:       true,
			UseICMP:      true,
			UseTCP:       true,
			UseNetBIOS:   true,
			UseMDNS:      true,
			UseSSDP:      true,
			ResolveDNS:   true,
			GrabBanners:  true,
			AliveOnlyARP: true,
			Ports:        append([]int(nil), PortPresets["quick"]...),
		}
	}
}

// ScanProgress reports live progress during a scan.
type ScanProgress struct {
	Scanned   int    `json:"scanned"`
	Total     int    `json:"total"`
	Found     int    `json:"found"`
	Enriched  int    `json:"enriched"`
	Percent   int    `json:"percent"`
	Phase     string `json:"phase"`
	CurrentIP string `json:"currentIp"`
}

// ScanSummary summarizes a completed or cancelled scan.
type ScanSummary struct {
	Targets       string    `json:"targets"`
	CIDR          string    `json:"cidr"`
	Adapter       string    `json:"adapter"`
	Profile       string    `json:"profile"`
	StartedAt     time.Time `json:"startedAt"`
	FinishedAt    time.Time `json:"finishedAt"`
	DurationMs    int64     `json:"durationMs"`
	TotalIPs      int       `json:"totalIps"`
	FoundHosts    int       `json:"foundHosts"`
	DuplicateMACs int       `json:"duplicateMacs"`
	Cancelled     bool      `json:"cancelled"`
	Hosts         []Host    `json:"hosts"`
}

// AppSettings stores persistent UI & default scan preferences.
type AppSettings struct {
	Theme          string `json:"theme"` // dark, light
	Density        string `json:"density"` // compact, normal
	DefaultProfile string `json:"defaultProfile"`
	LastTargets    string `json:"lastTargets"`
	LastExclude    string `json:"lastExclude"`
	OUIUpdatedAt   string `json:"ouiUpdatedAt"`
	OUICount       int    `json:"ouiCount"`
	PortableMode   bool   `json:"portableMode"`
}

// PingSample represents a single ICMP probe outcome.
type PingSample struct {
	Seq   int     `json:"seq"`
	OK    bool    `json:"ok"`
	RTTMs float64 `json:"rttMs"`
	TTL   int     `json:"ttl"`
}

// PingResult summarizes a multi-probe ping test against one host.
type PingResult struct {
	IP       string       `json:"ip"`
	Sent     int          `json:"sent"`
	Received int          `json:"received"`
	LossPct  float64      `json:"lossPct"`
	MinMs    float64      `json:"minMs"`
	AvgMs    float64      `json:"avgMs"`
	MaxMs    float64      `json:"maxMs"`
	TTL      int          `json:"ttl"`
	Samples  []PingSample `json:"samples"`
}

// SubnetInfo holds calculated IPv4 subnet parameters.
type SubnetInfo struct {
	CIDR        string `json:"cidr"`
	Network     string `json:"network"`
	Broadcast   string `json:"broadcast"`
	Mask        string `json:"mask"`
	Wildcard    string `json:"wildcard"`
	FirstUsable string `json:"firstUsable"`
	LastUsable  string `json:"lastUsable"`
	TotalIPs    int    `json:"totalIps"`
	UsableHosts int    `json:"usableHosts"`
	PrefixLen   int    `json:"prefixLen"`
	IsPrivate   bool   `json:"isPrivate"`
}
