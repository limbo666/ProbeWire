package wlan

import "time"

// WLANInterface describes a wireless network adapter reported by Windows wlanapi.dll.
type WLANInterface struct {
	GUID        string `json:"guid"`
	Description string `json:"description"`
	State       string `json:"state"` // connected, disconnected, etc.
}

// WLANConnection describes the currently associated Wi-Fi link.
type WLANConnection struct {
	InterfaceDesc string  `json:"interfaceDesc"`
	SSID          string  `json:"ssid"`
	BSSID         string  `json:"bssid"`
	Vendor        string  `json:"vendor"`
	Channel       int     `json:"channel"`
	FreqMHz       int     `json:"freqMHz"`
	Band          string  `json:"band"` // 2.4 GHz, 5 GHz, 6 GHz
	WidthMHz      int     `json:"widthMHz"`
	RSSIdBm       int     `json:"rssiDbm"`
	SignalPct     int     `json:"signalPct"`
	RxRateMbps    float64 `json:"rxRateMbps"`
	TxRateMbps    float64 `json:"txRateMbps"`
	PHYType       string  `json:"phyType"`
	WiFiGen       string  `json:"wifiGen"`
	Security      string  `json:"security"`
}

// AccessPoint represents a single BSSID entry from WlanGetNetworkBssList.
type AccessPoint struct {
	SSID           string `json:"ssid"`
	Hidden         bool   `json:"hidden"`
	BSSID          string `json:"bssid"`
	Vendor         string `json:"vendor"`
	RSSIdBm        int    `json:"rssiDbm"`
	SignalPct      int    `json:"signalPct"`
	FreqMHz        int    `json:"freqMHz"`
	Band           string `json:"band"` // 2.4 GHz, 5 GHz, 6 GHz
	Channel        int    `json:"channel"`
	WidthMHz       int    `json:"widthMHz"`
	PHYType        string `json:"phyType"`
	WiFiGen        string `json:"wifiGen"` // Wi-Fi 4, Wi-Fi 5, Wi-Fi 6, Wi-Fi 6E, Wi-Fi 7, 802.11g/a/b
	Security       string `json:"security"`
	StationCount   int    `json:"stationCount,omitempty"`   // From BSS Load IE (tag 11), if present
	ChannelUtilPct int    `json:"channelUtilPct,omitempty"` // From BSS Load IE (tag 11), if present
	HasBSSLoad     bool   `json:"hasBssLoad,omitempty"`
	IsConnected    bool   `json:"isConnected,omitempty"`
}

// ChannelStat summarizes congestion & overlap for one Wi-Fi channel.
type ChannelStat struct {
	Band            string  `json:"band"`
	Channel         int     `json:"channel"`
	CenterFreqMHz   int     `json:"centerFreqMHz"`
	APCount         int     `json:"apCount"`         // Exact channel count
	OverlapCount    int     `json:"overlapCount"`    // Overlapping neighbors (2.4 GHz)
	StrongestRSSI   int     `json:"strongestRssi"`   // dBm (0 if none)
	AvgUtilPct      int     `json:"avgUtilPct"`      // Average BSS load utilization if available
	CongestionScore float64 `json:"congestionScore"` // 0 (cleanest) .. 100 (heavily congested)
	Recommended     bool    `json:"recommended"`
}

// BandSummary captures aggregate stats and best-channel advice for one band.
type BandSummary struct {
	Band               string        `json:"band"`
	APCount            int           `json:"apCount"`
	RecommendedChannel int           `json:"recommendedChannel"`
	Channels           []ChannelStat `json:"channels"`
}

// RoamingEvent records when the active Wi-Fi connection switches BSSID.
type RoamingEvent struct {
	Timestamp time.Time `json:"timestamp"`
	SSID      string    `json:"ssid"`
	FromBSSID string    `json:"fromBssid"`
	ToBSSID   string    `json:"toBssid"`
	FromCh    int       `json:"fromChannel"`
	ToCh      int       `json:"toChannel"`
	RSSIdBm   int       `json:"rssiDbm"`
}

// ScanReport is returned to both GUI and CLI for every WLAN scan.
type ScanReport struct {
	Timestamp         time.Time       `json:"timestamp"`
	Interfaces        []WLANInterface `json:"interfaces"`
	ActiveInterface   string          `json:"activeInterface"`
	Connection        *WLANConnection `json:"connection,omitempty"`
	AccessPoints      []AccessPoint   `json:"accessPoints"`
	Bands             []BandSummary   `json:"bands"`
	PermissionDenied  bool            `json:"permissionDenied,omitempty"`
	PermissionMessage string          `json:"permissionMessage,omitempty"`
	ErrorMessage      string          `json:"errorMessage,omitempty"`
	DurationMs        int64           `json:"durationMs"`
}
