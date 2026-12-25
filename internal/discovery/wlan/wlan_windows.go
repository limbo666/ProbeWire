//go:build windows

package wlan

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/probewire/probewire/internal/fingerprint"
)

var (
	modWlanapi                  = syscall.NewLazyDLL("wlanapi.dll")
	procWlanOpenHandle          = modWlanapi.NewProc("WlanOpenHandle")
	procWlanCloseHandle         = modWlanapi.NewProc("WlanCloseHandle")
	procWlanEnumInterfaces      = modWlanapi.NewProc("WlanEnumInterfaces")
	procWlanScan                = modWlanapi.NewProc("WlanScan")
	procWlanGetNetworkBssList   = modWlanapi.NewProc("WlanGetNetworkBssList")
	procWlanQueryInterface      = modWlanapi.NewProc("WlanQueryInterface")
	procWlanRegisterNotif       = modWlanapi.NewProc("WlanRegisterNotification")
	procWlanFreeMemory          = modWlanapi.NewProc("WlanFreeMemory")
)

const (
	errorAccessDenied              = 5
	wlanIntfOpcodeCurrentConn      = 7
	wlanIntfStateConnected         = 1
	dot11BSSInfrastructure         = 1
	wlanNotifSourceNone            = 0x00000000
	wlanNotifSourceACM             = 0x00000008
	wlanNotifACMScanComplete       = 7
	wlanNotifACMScanFail           = 8
	wlanScanWaitTimeout            = 4500 * time.Millisecond
)

type wlanNotificationData struct {
	NotificationSource uint32
	NotificationCode   uint32
	InterfaceGUID      guid
	DataSize           uint32
	Data               uintptr
}

var (
	scanCBOnce sync.Once
	scanCBPtr  uintptr
	scanWaitMu sync.Mutex
	scanWaitCh chan struct{}
)

func getScanCallback() uintptr {
	scanCBOnce.Do(func() {
		scanCBPtr = syscall.NewCallback(func(data *wlanNotificationData, _ uintptr) uintptr {
			if data == nil {
				return 0
			}
			if data.NotificationSource == wlanNotifSourceACM &&
				(data.NotificationCode == wlanNotifACMScanComplete || data.NotificationCode == wlanNotifACMScanFail) {
				scanWaitMu.Lock()
				ch := scanWaitCh
				scanWaitCh = nil
				scanWaitMu.Unlock()
				if ch != nil {
					close(ch)
				}
			}
			return 0
		})
	})
	return scanCBPtr
}

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

func (g guid) String() string {
	return fmt.Sprintf("{%08X-%04X-%04X-%02X%02X-%02X%02X%02X%02X%02X%02X}",
		g.Data1, g.Data2, g.Data3,
		g.Data4[0], g.Data4[1],
		g.Data4[2], g.Data4[3], g.Data4[4], g.Data4[5], g.Data4[6], g.Data4[7])
}

type wlanInterfaceInfo struct {
	InterfaceGUID        guid
	InterfaceDescription [256]uint16
	State                uint32
}

type wlanInterfaceInfoList struct {
	NumberOfItems uint32
	Index         uint32
	InterfaceInfo [1]wlanInterfaceInfo
}

type dot11SSID struct {
	Length uint32
	SSID   [32]byte
}

type wlanAssociationAttrs struct {
	Dot11SSID     dot11SSID
	Dot11BssType  uint32
	Dot11BSSID    [6]byte
	Dot11PhyType  uint32
	Dot11PhyIndex uint32
	SignalQuality uint32
	RxRate        uint32
	TxRate        uint32
}

type wlanSecurityAttrs struct {
	SecurityEnabled  uint32
	OneXEnabled      uint32
	Dot11AuthAlg     uint32
	Dot11CipherAlg   uint32
}

type wlanConnectionAttrs struct {
	State          uint32
	ConnectionMode uint32
	ProfileName    [256]uint16
	AssocAttrs     wlanAssociationAttrs
	SecurityAttrs  wlanSecurityAttrs
}

type wlanRateSet struct {
	RateSetLength uint32
	RateSet       [126]uint16
}

type wlanBssEntry struct {
	Dot11SSID           dot11SSID
	PhyID               uint32
	Dot11BSSID          [6]byte
	Dot11BssType        uint32
	Dot11BssPhyType     uint32
	RSSI                int32
	LinkQuality         uint32
	InRegDomain         uint8
	_                   [1]byte
	BeaconPeriod        uint16
	Timestamp           uint64
	HostTimestamp       uint64
	CapabilityInfo      uint16
	_                   [2]byte
	ChCenterFrequency   uint32
	WlanRateSet         wlanRateSet
	IeOffset            uint32
	IeSize              uint32
}

type wlanBssListHeader struct {
	TotalSize     uint32
	NumberOfItems uint32
}

func utf16ToString(buf []uint16) string {
	return syscall.UTF16ToString(buf)
}

func fmtBSSID(b [6]byte) string {
	return fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X", b[0], b[1], b[2], b[3], b[4], b[5])
}

func phyTypeName(t uint32) string {
	switch t {
	case 1:
		return "FHSS"
	case 2:
		return "802.11b"
	case 3:
		return "IR"
	case 4:
		return "802.11a"
	case 5:
		return "802.11b"
	case 6:
		return "802.11g"
	case 7:
		return "802.11n"
	case 8:
		return "802.11ac"
	case 9:
		return "802.11ad"
	case 10:
		return "802.11ax"
	case 11:
		return "802.11be"
	default:
		return "802.11"
	}
}

func authAlgName(a uint32, secEnabled uint32) string {
	if secEnabled == 0 {
		return "Open"
	}
	switch a {
	case 1:
		return "Open"
	case 2:
		return "WEP"
	case 3:
		return "WPA-Enterprise"
	case 4:
		return "WPA-Personal"
	case 5:
		return "WPA-None"
	case 6:
		return "WPA2-Enterprise"
	case 7:
		return "WPA2-Personal"
	case 8:
		return "WPA3-Enterprise"
	case 9:
		return "WPA3-Personal"
	default:
		return "Secured"
	}
}

func intfStateName(s uint32) string {
	switch s {
	case 0:
		return "not_ready"
	case 1:
		return "connected"
	case 2:
		return "ad_hoc"
	case 3:
		return "disconnecting"
	case 4:
		return "disconnected"
	case 5:
		return "associating"
	case 6:
		return "discovering"
	case 7:
		return "authenticating"
	default:
		return "unknown"
	}
}

// Scan queries Windows' native wlanapi.dll for interfaces, active connection, and nearby BSSIDs.
// Handles Windows 11 Location Privacy restrictions (ERROR_ACCESS_DENIED = 5) gracefully.
func Scan(triggerActiveScan bool) ScanReport {
	started := time.Now()
	report := ScanReport{
		Timestamp: started,
	}

	var negotiated uint32
	var handle uintptr
	ret, _, _ := procWlanOpenHandle.Call(2, 0, uintptr(unsafe.Pointer(&negotiated)), uintptr(unsafe.Pointer(&handle)))
	if ret != 0 {
		if ret == errorAccessDenied {
			return permissionDeniedReport(report, started)
		}
		report.ErrorMessage = fmt.Sprintf("WlanOpenHandle failed (code %d) — is the Wi-Fi service running?", ret)
		report.DurationMs = time.Since(started).Milliseconds()
		return report
	}
	defer procWlanCloseHandle.Call(handle, 0)

	var listPtr uintptr
	ret, _, _ = procWlanEnumInterfaces.Call(handle, 0, uintptr(unsafe.Pointer(&listPtr)))
	if ret != 0 {
		if ret == errorAccessDenied {
			return permissionDeniedReport(report, started)
		}
		report.ErrorMessage = fmt.Sprintf("WlanEnumInterfaces failed (code %d)", ret)
		report.DurationMs = time.Since(started).Milliseconds()
		return report
	}
	defer procWlanFreeMemory.Call(listPtr)

	listHdr := (*wlanInterfaceInfoList)(unsafe.Pointer(listPtr))
	count := int(listHdr.NumberOfItems)
	if count == 0 {
		report.ErrorMessage = "No Wi-Fi adapters detected on this system."
		report.DurationMs = time.Since(started).Milliseconds()
		return report
	}

	entrySize := unsafe.Sizeof(wlanInterfaceInfo{})
	base := uintptr(unsafe.Pointer(&listHdr.InterfaceInfo[0]))

	var chosen *wlanInterfaceInfo
	for i := 0; i < count; i++ {
		info := (*wlanInterfaceInfo)(unsafe.Pointer(base + uintptr(i)*entrySize))
		desc := utf16ToString(info.InterfaceDescription[:])
		report.Interfaces = append(report.Interfaces, WLANInterface{
			GUID:        info.InterfaceGUID.String(),
			Description: desc,
			State:       intfStateName(info.State),
		})
		if chosen == nil || info.State == wlanIntfStateConnected {
			chosen = info
		}
	}

	if chosen == nil {
		report.DurationMs = time.Since(started).Milliseconds()
		return report
	}
	report.ActiveInterface = utf16ToString(chosen.InterfaceDescription[:])

	// Trigger fresh radio scan if requested, waiting for OS scan-complete notification
	// (drivers such as Realtek RTL8852AE clear their BSS cache mid-sweep and take 2–4s).
	if triggerActiveScan {
		waitCh := make(chan struct{})
		scanWaitMu.Lock()
		scanWaitCh = waitCh
		scanWaitMu.Unlock()

		var prevSrc uint32
		regRet, _, _ := procWlanRegisterNotif.Call(
			handle,
			wlanNotifSourceACM,
			1,
			getScanCallback(),
			0,
			0,
			uintptr(unsafe.Pointer(&prevSrc)),
		)

		scanRet, _, _ := procWlanScan.Call(handle, uintptr(unsafe.Pointer(&chosen.InterfaceGUID)), 0, 0, 0)
		if scanRet == errorAccessDenied {
			scanWaitMu.Lock()
			scanWaitCh = nil
			scanWaitMu.Unlock()
			if regRet == 0 {
				procWlanRegisterNotif.Call(handle, wlanNotifSourceNone, 1, 0, 0, 0, uintptr(unsafe.Pointer(&prevSrc)))
			}
			return permissionDeniedReport(report, started)
		}
		if scanRet == 0 {
			if regRet == 0 {
				select {
				case <-waitCh:
				case <-time.After(wlanScanWaitTimeout):
				}
			} else {
				time.Sleep(3500 * time.Millisecond)
			}
		}
		scanWaitMu.Lock()
		scanWaitCh = nil
		scanWaitMu.Unlock()
		if regRet == 0 {
			procWlanRegisterNotif.Call(handle, wlanNotifSourceNone, 1, 0, 0, 0, uintptr(unsafe.Pointer(&prevSrc)))
		}
	}

	// Query active connection attributes.
	connectedBSSID := ""
	var dataSize uint32
	var connPtr uintptr
	var opcodeVal uint32
	ret, _, _ = procWlanQueryInterface.Call(
		handle,
		uintptr(unsafe.Pointer(&chosen.InterfaceGUID)),
		wlanIntfOpcodeCurrentConn,
		0,
		uintptr(unsafe.Pointer(&dataSize)),
		uintptr(unsafe.Pointer(&connPtr)),
		uintptr(unsafe.Pointer(&opcodeVal)),
	)
	if ret == errorAccessDenied {
		return permissionDeniedReport(report, started)
	}
	if ret == 0 && connPtr != 0 {
		conn := (*wlanConnectionAttrs)(unsafe.Pointer(connPtr))
		ssid := string(conn.AssocAttrs.Dot11SSID.SSID[:conn.AssocAttrs.Dot11SSID.Length])
		bssid := fmtBSSID(conn.AssocAttrs.Dot11BSSID)
		connectedBSSID = bssid
		vendor, _ := fingerprint.LookupVendor(bssid)
		report.Connection = &WLANConnection{
			InterfaceDesc: report.ActiveInterface,
			SSID:          ssid,
			BSSID:         bssid,
			Vendor:        vendor,
			SignalPct:     int(conn.AssocAttrs.SignalQuality),
			RxRateMbps:    float64(conn.AssocAttrs.RxRate) / 1000.0,
			TxRateMbps:    float64(conn.AssocAttrs.TxRate) / 1000.0,
			PHYType:       phyTypeName(conn.AssocAttrs.Dot11PhyType),
			Security:      authAlgName(conn.SecurityAttrs.Dot11AuthAlg, conn.SecurityAttrs.SecurityEnabled),
		}
		procWlanFreeMemory.Call(connPtr)
	}

	// Query full BSS list (all visible BSSIDs + raw IEs).
	var bssPtr uintptr
	ret, _, _ = procWlanGetNetworkBssList.Call(
		handle,
		uintptr(unsafe.Pointer(&chosen.InterfaceGUID)),
		0,
		dot11BSSInfrastructure,
		0,
		0,
		uintptr(unsafe.Pointer(&bssPtr)),
	)
	if ret == errorAccessDenied {
		return permissionDeniedReport(report, started)
	}
	if ret != 0 || bssPtr == 0 {
		report.ErrorMessage = fmt.Sprintf("WlanGetNetworkBssList failed (code %d)", ret)
		report.DurationMs = time.Since(started).Milliseconds()
		return report
	}
	defer procWlanFreeMemory.Call(bssPtr)

	hdr := (*wlanBssListHeader)(unsafe.Pointer(bssPtr))
	bssCount := int(hdr.NumberOfItems)
	bssEntrySize := unsafe.Sizeof(wlanBssEntry{})
	bssBase := bssPtr + unsafe.Sizeof(wlanBssListHeader{})
	totalBytes := uintptr(hdr.TotalSize)

	aps := make([]AccessPoint, 0, bssCount)
	for i := 0; i < bssCount; i++ {
		entryPtr := bssBase + uintptr(i)*bssEntrySize
		if entryPtr+bssEntrySize > bssPtr+totalBytes {
			break
		}
		e := (*wlanBssEntry)(unsafe.Pointer(entryPtr))

		ssidLen := int(e.Dot11SSID.Length)
		if ssidLen > 32 {
			ssidLen = 32
		}
		ssid := strings.TrimSpace(string(e.Dot11SSID.SSID[:ssidLen]))
		hidden := ssid == ""
		if hidden {
			ssid = "<Hidden Network>"
		}

		bssid := fmtBSSID(e.Dot11BSSID)
		vendor, _ := fingerprint.LookupVendor(bssid)
		band, ch, freqMHz := FreqToBandAndChannel(e.ChCenterFrequency)
		rssi := int(e.RSSI)
		qual := int(e.LinkQuality)
		if qual == 0 {
			qual = RSSIToQualityPct(rssi)
		}

		// Parse raw 802.11 Information Elements for width, Wi-Fi gen, security, BSS Load.
		var ies ParsedIEs
		ies.WidthMHz = 20
		if e.IeSize > 0 && uintptr(e.IeOffset)+uintptr(e.IeSize) <= totalBytes-(entryPtr-bssPtr) {
			ieSlice := unsafe.Slice((*byte)(unsafe.Pointer(entryPtr+uintptr(e.IeOffset))), int(e.IeSize))
			ies = ParseIEs(ieSlice)
		}

		phy := phyTypeName(e.Dot11BssPhyType)
		wifiGen := DeriveWiFiGen(ies, band, phy)
		secFallback := "Open"
		if (e.CapabilityInfo & 0x0010) != 0 {
			secFallback = "Secured (WEP/WPA)"
		}
		sec := DeriveSecurity(ies, secFallback)

		widthMHz := ClampWidthForBand(band, ies.WidthMHz)
		isConn := connectedBSSID != "" && bssid == connectedBSSID
		ap := AccessPoint{
			SSID:           ssid,
			Hidden:         hidden,
			BSSID:          bssid,
			Vendor:         vendor,
			RSSIdBm:        rssi,
			SignalPct:      qual,
			FreqMHz:        freqMHz,
			Band:           band,
			Channel:        ch,
			WidthMHz:       widthMHz,
			PHYType:        phy,
			WiFiGen:        wifiGen,
			Security:       sec,
			StationCount:   ies.StationCount,
			ChannelUtilPct: ies.ChannelUtilPct,
			HasBSSLoad:     ies.HasBSSLoad,
			IsConnected:    isConn,
		}
		aps = append(aps, ap)

		if isConn && report.Connection != nil {
			report.Connection.Channel = ch
			report.Connection.FreqMHz = freqMHz
			report.Connection.Band = band
			report.Connection.WidthMHz = widthMHz
			report.Connection.RSSIdBm = rssi
			report.Connection.WiFiGen = wifiGen
			if sec != "" {
				report.Connection.Security = sec
			}
		}
	}

	sort.Slice(aps, func(i, j int) bool {
		if aps[i].IsConnected != aps[j].IsConnected {
			return aps[i].IsConnected
		}
		return aps[i].RSSIdBm > aps[j].RSSIdBm
	})

	report.AccessPoints = aps
	report.Bands = AnalyzeChannels(aps)
	report.DurationMs = time.Since(started).Milliseconds()
	return report
}

func permissionDeniedReport(report ScanReport, started time.Time) ScanReport {
	report.PermissionDenied = true
	report.PermissionMessage = "Windows 11 gates Wi-Fi BSSID/SSID scanning (wlanapi.dll / netsh) behind Location access because nearby router MAC addresses can be used to estimate physical location. ProbeWire never queries GPS, never calculates your location, and never sends scan data off your PC. To use the Wi-Fi Analyzer, enable Location services → 'Let desktop apps access your location' (you can turn it back off afterward). All LAN tools work without it."
	report.DurationMs = time.Since(started).Milliseconds()
	return report
}
