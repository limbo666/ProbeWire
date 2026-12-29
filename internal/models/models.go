package models

import "time"

// AdapterInfo describes a local network interface usable for scanning.
type AdapterInfo struct {
	ID           string `json:"id"` // Unique key: "Name|IP"
	Name         string `json:"name"`
	Description  string `json:"description"`
	Type         string `json:"type"` // wifi, ethernet, virtual, other
	IP           string `json:"ip"`
	Mask         string `json:"mask"`
	CIDR         string `json:"cidr"`
	FirstIP      string `json:"firstIp,omitempty"`
	LastIP       string `json:"lastIp,omitempty"`
	Gateway      string `json:"gateway"`
	MAC          string `json:"mac"`
	IfIndex      int    `json:"ifIndex,omitempty"`
	SiblingCount int    `json:"siblingCount,omitempty"` // Number of IPv4 addresses on this same adapter
	AllSubnets   string `json:"allSubnets,omitempty"`   // Comma-separated unique CIDRs on this adapter
	IsUp         bool   `json:"isUp"`
	IsWireless   bool   `json:"isWireless"`
	HostCount    int    `json:"hostCount"`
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
	Subnet         string        `json:"subnet,omitempty"`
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
	MonitorState   string        `json:"monitorState,omitempty"` // baseline, new, online, changed, missing, offline, parked, hopping
	MissedCount    int           `json:"missedCount,omitempty"`
	LastChange     string        `json:"lastChange,omitempty"`
	WatchSeen        int           `json:"watchSeen,omitempty"`
	WatchTotal       int           `json:"watchTotal,omitempty"`
	ReliabilityPct   float64       `json:"reliabilityPct,omitempty"`
	ReliabilityLabel string        `json:"reliabilityLabel,omitempty"` // "", stable, fair, unstable (only set once WatchTotal >= MinReliableSamples)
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
	Color        string `json:"color,omitempty"` // "", red, amber, green, blue, purple, cyan, gray
	TypeOverride string `json:"typeOverride,omitempty"`
	VendorOverride    string `json:"vendorOverride,omitempty"`
	ObservedName      string `json:"observedName,omitempty"`
	NameSource     string `json:"nameSource,omitempty"` // dns, gw-dns, mdns, netbios, ssdp, wsd, llmnr, remembered
	UplinkParent   string `json:"uplinkParent,omitempty"`
	UplinkPort     string `json:"uplinkPort,omitempty"`
	Parked         bool   `json:"parked,omitempty"`
	ParkedNote     string `json:"parkedNote,omitempty"`
	NotifyOnReturn bool   `json:"notifyOnReturn,omitempty"`
	Hopping           bool   `json:"hopping,omitempty"`
	InBaseline        bool   `json:"inBaseline,omitempty"`
	IgnoreReliability bool   `json:"ignoreReliability,omitempty"`
	SharedIP          bool   `json:"sharedIp,omitempty"`
	IPHistoryCount int    `json:"ipHistoryCount,omitempty"`
}

// HostAnnotation holds user-defined persistent metadata for a device (keyed by MAC or IP).
type HostAnnotation struct {
	Key            string    `json:"key"`
	Alias          string    `json:"alias"`
	Notes          string    `json:"notes"`
	Group          string    `json:"group"`
	Color          string    `json:"color"`
	TypeOverride   string    `json:"typeOverride"`
	VendorOverride    string    `json:"vendorOverride,omitempty"`
	ObservedName      string    `json:"observedName,omitempty"`
	UplinkParent   string    `json:"uplinkParent,omitempty"`
	UplinkPort     string    `json:"uplinkPort,omitempty"`
	Parked         bool      `json:"parked,omitempty"`
	ParkedAt       time.Time `json:"parkedAt,omitempty"`
	ParkedNote     string    `json:"parkedNote,omitempty"`
	NotifyOnReturn bool      `json:"notifyOnReturn,omitempty"`
	Hopping           bool      `json:"hopping,omitempty"`
	IgnoreReliability bool      `json:"ignoreReliability,omitempty"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

// IPDeviceEntry records one device (MAC) observed using a specific IPv4 address.
type IPDeviceEntry struct {
	MAC       string    `json:"mac"`
	Vendor    string    `json:"vendor,omitempty"`
	Name      string    `json:"name,omitempty"`
	FirstSeen time.Time `json:"firstSeen"`
	LastSeen  time.Time `json:"lastSeen"`
	Count     int       `json:"count"`
}

// IPRecord tracks whether an IP is a Shared/Test/Bench IP and its recent device history.
type IPRecord struct {
	IP      string          `json:"ip"`
	Shared  bool            `json:"shared,omitempty"`
	Label   string          `json:"label,omitempty"`
	History []IPDeviceEntry `json:"history,omitempty"`
}

// NetworkProfile isolates target settings, scan parameters, monitor rules, and optional saved
// baseline/results per network site (e.g., Default, Home, Office, Client A).
type NetworkProfile struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Description string        `json:"description,omitempty"`
	AdapterName string        `json:"adapterName,omitempty"`
	Targets     string        `json:"targets,omitempty"`
	Exclude     string        `json:"exclude,omitempty"`
	ScanProfile string        `json:"scanProfile,omitempty"` // quick, standard, deep, custom
	PortPreset  string        `json:"portPreset,omitempty"`
	CustomPorts string        `json:"customPorts,omitempty"`
	TimeoutMs   int           `json:"timeoutMs,omitempty"`
	Retries     int           `json:"retries,omitempty"`
	Concurrency int           `json:"concurrency,omitempty"`
	Monitor           MonitorConfig `json:"monitor"`
	LoadLastOnStartup bool          `json:"loadLastOnStartup,omitempty"` // Per-site: save & show previous host list immediately on startup/switch
	AutoScanOnStartup bool          `json:"autoScanOnStartup,omitempty"` // Per-site: immediately scan on startup/switch to refresh states
	LastScanAt        time.Time     `json:"lastScanAt,omitempty"`
	HostCount         int           `json:"hostCount,omitempty"`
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

// SavedSnapshot is an on-demand named scan snapshot stored per Network Profile
// for targeted comparison against the profile's authoritative Baseline.
type SavedSnapshot struct {
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	Note      string      `json:"note,omitempty"`
	CreatedAt time.Time   `json:"createdAt"`
	HostCount int         `json:"hostCount"`
	CIDR      string      `json:"cidr,omitempty"`
	Summary   ScanSummary `json:"summary"`
}

// WindowBounds stores position, size, and maximize state for multi-monitor restoration.
type WindowBounds struct {
	X         int  `json:"x"`
	Y         int  `json:"y"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximized bool `json:"maximized,omitempty"`
}

// AppSettings stores persistent UI & default scan preferences.
type AppSettings struct {
	Theme                  string        `json:"theme"` // dark, light
	Density                string        `json:"density"` // compact, normal
	DefaultProfile         string        `json:"defaultProfile"`
	ActiveProfileID        string        `json:"activeProfileId"`
	PersistResults         bool          `json:"persistResults"`     // Opt-in: save last scan & baseline across runs
	PersistEvents          bool          `json:"persistEvents"`      // Opt-in: save event history across runs
	PersistAnnotations     bool          `json:"persistAnnotations"` // Save aliases, notes, groups, color tags
	PersistOptions         bool          `json:"persistOptions"`     // Remember last scan options & theme
	GroupByColor           bool              `json:"groupByColor"`
	GroupBySubnet          bool              `json:"groupBySubnet,omitempty"`
	HideMobileAndHopping   bool              `json:"hideMobileAndHopping,omitempty"` // Quick declutter toggle: hide non-baseline mobile phones & HOP devices
	LastTargets            string        `json:"lastTargets"`
	LastExclude            string        `json:"lastExclude"`
	OUIUpdatedAt           string        `json:"ouiUpdatedAt"`
	OUICount               int           `json:"ouiCount"`
	PortableMode           bool          `json:"portableMode"`
	MinimizeToTray         bool          `json:"minimizeToTray"`          // Legacy alias synced with CloseAction == "tray"
	CloseAction            string        `json:"closeAction"`             // "" (ask) | "tray" | "exit"
	ScanOnStartup          bool          `json:"scanOnStartup"`           // Automatically run a LAN scan when ProbeWire starts
	WatchOnStartup         bool          `json:"watchOnStartup,omitempty"` // Automatically start continuous Watch Mode on launch (with saved settings)
	ScanOnStartupKnownOnly bool          `json:"scanOnStartupKnownOnly"`  // Only auto-scan when matched to a saved/kept network fingerprint
	ColumnOrder            []string          `json:"columnOrder,omitempty"`   // Custom Monitor table column order
	HiddenColumns          []string          `json:"hiddenColumns,omitempty"` // Hidden Monitor table column IDs
	ColumnWidths           map[string]int    `json:"columnWidths,omitempty"`  // Custom Monitor table column widths (px)
	HiddenCtxItems         []string          `json:"hiddenCtxItems,omitempty"` // Hidden host right-click menu item IDs
	InspectorDisabled      bool              `json:"inspectorDisabled,omitempty"` // Keep Details pane closed on row click until re-enabled
	LastAdapterID          string            `json:"lastAdapterId,omitempty"`  // Remembered "Name|IP" selection
	AdapterTargets         map[string]string `json:"adapterTargets,omitempty"` // Remembered target specs per "Name|IP"
	MainWindow             *WindowBounds `json:"mainWindow,omitempty"`    // Remembered main window geometry (multi-monitor safe)
	DiagWindow             *WindowBounds `json:"diagWindow,omitempty"`    // Remembered floating Host Diagnostic window geometry
	Monitor                MonitorConfig `json:"monitor"`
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

// HostActionRule defines per-host Event Action behavior for a known device (matched by MAC, then IP).
type HostActionRule struct {
	Key              string   `json:"key"`              // Normalized MAC (preferred) or IPv4
	Label            string   `json:"label,omitempty"`  // Friendly name shown in Options → Event Actions
	Mode             string   `json:"mode"`             // mute | custom
	Events           []string `json:"events,omitempty"` // Event types when Mode == "custom" (empty = all non-BASELINE)
	OverrideChannels bool     `json:"overrideChannels,omitempty"`
	PopupEnabled     bool     `json:"popupEnabled,omitempty"`
	SoundEnabled     bool     `json:"soundEnabled,omitempty"`
	WebhookEnabled   bool     `json:"webhookEnabled,omitempty"`
	ScriptEnabled    bool     `json:"scriptEnabled,omitempty"`
}

// BackgroundConfig configures lightweight zero-driver background sensors that run
// independently of full periodic Watch Mode subnet sweeps.
type BackgroundConfig struct {
	PassiveEnabled   bool `json:"passiveEnabled"`   // Listen passively for mDNS/SSDP announcements (0 scan traffic)
	HeartbeatEnabled bool `json:"heartbeatEnabled"` // Fast SendARP+ICMP heartbeat on known/important hosts only
	HeartbeatSec     int  `json:"heartbeatSec"`     // Seconds between heartbeats (5-120, default 10)
	NetChangeEnabled bool `json:"netChangeEnabled"` // OS NotifyIpInterfaceChange hook when this PC changes network
}

// DefaultBackgroundConfig returns safe defaults (off until enabled by the user).
func DefaultBackgroundConfig() BackgroundConfig {
	return BackgroundConfig{
		HeartbeatSec: 10,
	}
}

// ActionConfig configures automated reactions when Watch Mode or Background Guard emits ChangeEvents.
type ActionConfig struct {
	SoundEnabled        bool             `json:"soundEnabled"`
	ActionsMuted        bool             `json:"actionsMuted,omitempty"` // Master tray mute toggle
	PopupEnabled        bool             `json:"popupEnabled"`
	PopupCorner         string           `json:"popupCorner"`         // bottom-right | bottom-left | top-right | top-left
	PopupDurationSec    int              `json:"popupDurationSec"`    // Auto-dismiss seconds (2-60, default 6)
	WebhookEnabled      bool             `json:"webhookEnabled"`
	WebhookURL          string           `json:"webhookUrl"`
	WebhookFormat       string           `json:"webhookFormat"` // generic | slack | discord | ntfy
	WebhookToken        string           `json:"webhookToken"`
	ScriptEnabled       bool             `json:"scriptEnabled"`
	ScriptCommand       string           `json:"scriptCommand"`
	Events              []string         `json:"events"`              // e.g. NEW_HOST, HOST_OFFLINE, MAC_CHANGED, DUP_MAC, NET_CHANGED
	IgnoreRandomizedMAC bool             `json:"ignoreRandomizedMac"` // Silence sleeping phones/laptops using rotating private MACs
	IgnoreTypes         []string         `json:"ignoreTypes"`         // e.g. mobile, media, iot
	IgnoreHosts         []string         `json:"ignoreHosts"`         // MAC, IP, range, CIDR, name:/vendor:/group: rules
	HostRules           []HostActionRule `json:"hostRules,omitempty"` // Per-host overrides for known devices
	Background          BackgroundConfig `json:"background"`          // Independent zero-driver Background Guard sensors
}

// DefaultActionConfig returns safe defaults (all actions disabled until opted in).
func DefaultActionConfig() ActionConfig {
	return ActionConfig{
		PopupCorner:      "bottom-right",
		PopupDurationSec: 6,
		WebhookFormat:    "generic",
		Events:           []string{"NEW_HOST", "HOST_OFFLINE", "MAC_CHANGED", "DUP_MAC"},
	}
}

// MonitorConfig configures continuous scheduled LAN monitoring & change detection.
type MonitorConfig struct {
	Enabled         bool         `json:"enabled"`
	IntervalSec     int          `json:"intervalSec"`     // Seconds between sweep completions (min 5s)
	GraceCycles     int          `json:"graceCycles"`     // Consecutive missed sweeps before OFFLINE (default 2)
	TrackPorts      bool         `json:"trackPorts"`      // Emit PORT_OPENED / PORT_CLOSED diffs
	TrackIPMAC      bool         `json:"trackIpMac"`      // Emit IP_CHANGED / MAC_CHANGED diffs
	TrackMissing    bool         `json:"trackMissing"`    // Emit info event on first missed sweep
	EmitDupMAC      bool         `json:"emitDupMac"`      // Emit DUP_MAC event when conflict first appears
	NotifySound     bool         `json:"notifySound"`     // Legacy alias synced with Actions.SoundEnabled
	KeepOfflineRows    bool         `json:"keepOfflineRows"`              // Keep offline hosts visible in Monitor grid
	ShowParkedRows     bool         `json:"showParkedRows,omitempty"`     // Show TEMP/parked rows (hidden by default)
	NotifyParkedReturn bool         `json:"notifyParkedReturn,omitempty"` // Default notify flag when parking a known device
	TrackIPHistory     bool         `json:"trackIpHistory,omitempty"`     // Track recent devices seen per IP (non-intrusive history)
	IPHistoryMax       int          `json:"ipHistoryMax,omitempty"`       // Max devices kept per IP history (default 12)
	MinReliableRuns    int          `json:"minReliableRuns"`              // Minimum Watch cycles before showing reliability rating (default 5)
	Actions            ActionConfig `json:"actions"`                      // Automated event actions (sound/webhook/script)
}

// DefaultMonitorConfig returns reliable engineering defaults (avoids Wi-Fi flapping).
func DefaultMonitorConfig() MonitorConfig {
	return MonitorConfig{
		IntervalSec:        30,
		GraceCycles:        2,
		TrackPorts:         true,
		TrackIPMAC:         true,
		TrackMissing:       false,
		EmitDupMAC:         true,
		NotifySound:        false,
		KeepOfflineRows:    true,
		ShowParkedRows:     false,
		NotifyParkedReturn: true,
		TrackIPHistory:     true,
		IPHistoryMax:       12,
		MinReliableRuns:    5,
		Actions:            DefaultActionConfig(),
	}
}

// ChangeEvent records a single detected network state change.
type ChangeEvent struct {
	ID           int64     `json:"id"`
	Timestamp    time.Time `json:"timestamp"`
	Cycle        int       `json:"cycle"`
	Type         string    `json:"type"`     // BASELINE, NEW_HOST, HOST_ONLINE, HOST_MISSING, HOST_OFFLINE, IP_CHANGED, MAC_CHANGED, PORT_OPENED, PORT_CLOSED, DUP_MAC
	Severity     string    `json:"severity"` // info, warn, alert
	Key          string    `json:"key"`
	IP           string    `json:"ip"`
	MAC          string    `json:"mac"`
	Name         string    `json:"name"`
	Vendor        string    `json:"vendor"`
	DeviceType    string    `json:"deviceType,omitempty"`
	Group         string    `json:"group,omitempty"`
	RandomizedMAC bool      `json:"randomizedMac,omitempty"`
	Details       string    `json:"details"`
	OldValue     string    `json:"oldValue,omitempty"`
	NewValue     string    `json:"newValue,omitempty"`
	Acknowledged bool      `json:"acknowledged,omitempty"`
}

// MonitorStatus reports live continuous monitoring state to the UI.
type MonitorStatus struct {
	Active       bool      `json:"active"`
	Sweeping     bool      `json:"sweeping"`
	Cycle        int       `json:"cycle"`
	IntervalSec  int       `json:"intervalSec"`
	GraceCycles  int       `json:"graceCycles"`
	NextSweepSec int       `json:"nextSweepSec"`
	BaselineSet  bool      `json:"baselineSet"`
	OnlineCount  int       `json:"onlineCount"`
	NewCount     int       `json:"newCount"`
	MissingCount int       `json:"missingCount"`
	OfflineCount int       `json:"offlineCount"`
	ParkedCount  int       `json:"parkedCount,omitempty"`
	ChangedCount int       `json:"changedCount"`
	UnreadEvents int       `json:"unreadEvents"`
	LastCycleAt  time.Time `json:"lastCycleAt,omitempty"`
	LastDurMs    int64     `json:"lastDurMs,omitempty"`
}
