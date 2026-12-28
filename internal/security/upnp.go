package security

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// PortMapping represents one active UPnP IGD port-forwarding rule on the router.
type PortMapping struct {
	ExternalPort   int    `json:"externalPort"`
	Protocol       string `json:"protocol"` // TCP | UDP
	InternalClient string `json:"internalClient"`
	InternalPort   int    `json:"internalPort"`
	Enabled        bool   `json:"enabled"`
	Description    string `json:"description,omitempty"`
	LeaseDuration  int    `json:"leaseDuration,omitempty"`
	Risk           string `json:"risk"` // high | medium | low
	Note           string `json:"note,omitempty"`
}

// UPnPReport summarizes the router UPnP/IGD exposure check.
type UPnPReport struct {
	Found       bool          `json:"found"`
	Location    string        `json:"location,omitempty"`
	RouterName  string        `json:"routerName,omitempty"`
	ExternalIP  string        `json:"externalIp,omitempty"`
	ServiceType string        `json:"serviceType,omitempty"`
	Mappings    []PortMapping `json:"mappings"`
	Note        string        `json:"note,omitempty"`
}

var riskyPorts = map[int]string{
	21:    "FTP (unencrypted)",
	22:    "SSH exposed to WAN",
	23:    "Telnet (unencrypted remote shell)",
	80:    "HTTP admin/web exposed",
	135:   "Windows RPC exposed",
	139:   "NetBIOS/SMB exposed",
	445:   "SMB file sharing exposed",
	554:   "RTSP camera stream exposed",
	1433:  "MSSQL database exposed",
	3306:  "MySQL database exposed",
	3389:  "RDP remote desktop exposed",
	5900:  "VNC remote desktop exposed",
	5901:  "VNC remote desktop exposed",
	8000:  "DVR/camera SDK port exposed",
	8080:  "HTTP alt admin exposed",
	34567: "DVR/camera port exposed",
	37777: "Dahua DVR/camera port exposed",
}

func classifyMappingRisk(extPort, intPort int) (string, string) {
	highSet := map[int]bool{23: true, 135: true, 139: true, 445: true, 1433: true, 3306: true, 3389: true, 5900: true, 5901: true, 554: true, 34567: true, 37777: true}
	if note, ok := riskyPorts[intPort]; ok {
		if highSet[intPort] || highSet[extPort] {
			return "high", note
		}
		return "medium", note
	}
	if note, ok := riskyPorts[extPort]; ok {
		if highSet[extPort] {
			return "high", note
		}
		return "medium", note
	}
	return "low", ""
}

// DiscoverUPnP finds a local UPnP Internet Gateway Device (if enabled) and enumerates its active port forwards.
func DiscoverUPnP(ctx context.Context, timeout time.Duration) UPnPReport {
	if timeout <= 0 {
		timeout = 2200 * time.Millisecond
	}
	loc, err := ssdpDiscoverIGD(ctx, timeout)
	if err != nil || loc == "" {
		return UPnPReport{
			Found:    false,
			Mappings: []PortMapping{},
			Note:     "No UPnP IGD router responded (UPnP may be disabled — which is generally safer).",
		}
	}
	return QueryUPnPLocation(ctx, loc, 4*time.Second)
}

// QueryUPnPLocation fetches an IGD XML description URL and queries external IP + port mappings via SOAP.
func QueryUPnPLocation(ctx context.Context, location string, timeout time.Duration) UPnPReport {
	rep := UPnPReport{
		Found:    true,
		Location: location,
		Mappings: []PortMapping{},
	}
	tr := &http.Transport{
		DisableKeepAlives: true,
		DialContext: (&net.Dialer{
			Timeout: timeout,
		}).DialContext,
	}
	defer tr.CloseIdleConnections()
	cli := &http.Client{Transport: tr, Timeout: timeout}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, location, nil)
	if err != nil {
		rep.Note = err.Error()
		return rep
	}
	resp, err := cli.Do(req)
	if err != nil {
		rep.Note = fmt.Sprintf("Failed to read IGD XML: %v", err)
		return rep
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	_ = resp.Body.Close()

	routerName, ctrlURL, svcType := parseIGDDescription(body, location)
	rep.RouterName = routerName
	rep.ServiceType = svcType
	if ctrlURL == "" {
		rep.Note = "Router responded to UPnP IGD but exposed no WANIPConnection/WANPPPConnection control URL."
		return rep
	}

	if extIP, err := soapGetExternalIP(ctx, cli, ctrlURL, svcType); err == nil {
		rep.ExternalIP = extIP
	}

	for i := 0; i < 64 && ctx.Err() == nil; i++ {
		m, ok := soapGetMapping(ctx, cli, ctrlURL, svcType, i)
		if !ok {
			break
		}
		m.Risk, m.Note = classifyMappingRisk(m.ExternalPort, m.InternalPort)
		rep.Mappings = append(rep.Mappings, m)
	}
	if len(rep.Mappings) == 0 {
		rep.Note = "UPnP IGD is enabled, with 0 active port-forward mappings."
	}
	return rep
}

func ssdpDiscoverIGD(ctx context.Context, timeout time.Duration) (string, error) {
	conn, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		return "", err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))

	mcast := &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 1900}
	targets := []string{
		"urn:schemas-upnp-org:device:InternetGatewayDevice:1",
		"urn:schemas-upnp-org:device:InternetGatewayDevice:2",
		"urn:schemas-upnp-org:service:WANIPConnection:1",
		"urn:schemas-upnp-org:service:WANPPPConnection:1",
	}
	for _, st := range targets {
		msg := fmt.Sprintf("M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 1\r\nST: %s\r\n\r\n", st)
		_, _ = conn.WriteTo([]byte(msg), mcast)
	}

	buf := make([]byte, 4096)
	for ctx.Err() == nil {
		n, _, err := conn.ReadFrom(buf)
		if err != nil {
			break
		}
		for _, line := range strings.Split(string(buf[:n]), "\n") {
			trim := strings.TrimSpace(line)
			if len(trim) > 9 && strings.EqualFold(trim[:9], "LOCATION:") {
				return strings.TrimSpace(trim[9:]), nil
			}
		}
	}
	return "", nil
}

func parseIGDDescription(data []byte, baseLoc string) (friendlyName, controlURL, serviceType string) {
	type xmlService struct {
		ServiceType string `xml:"serviceType"`
		ControlURL  string `xml:"controlURL"`
	}
	type xmlDevice struct {
		FriendlyName string       `xml:"friendlyName"`
		Services     []xmlService `xml:"serviceList>service"`
		Devices      []xmlDevice  `xml:"deviceList>device"`
	}
	type xmlRoot struct {
		Device xmlDevice `xml:"device"`
	}
	var root xmlRoot
	if err := xml.Unmarshal(data, &root); err != nil {
		return "", "", ""
	}
	friendlyName = strings.TrimSpace(root.Device.FriendlyName)
	var walk func(d xmlDevice)
	walk = func(d xmlDevice) {
		for _, s := range d.Services {
			st := strings.TrimSpace(s.ServiceType)
			if strings.Contains(st, "WANIPConnection") || strings.Contains(st, "WANPPPConnection") {
				if controlURL == "" {
					controlURL = resolveURL(baseLoc, strings.TrimSpace(s.ControlURL))
					serviceType = st
				}
			}
		}
		for _, sub := range d.Devices {
			walk(sub)
		}
	}
	walk(root.Device)
	return friendlyName, controlURL, serviceType
}

func resolveURL(baseStr, refStr string) string {
	if refStr == "" {
		return ""
	}
	base, err := url.Parse(baseStr)
	if err != nil {
		return refStr
	}
	ref, err := url.Parse(refStr)
	if err != nil {
		return refStr
	}
	return base.ResolveReference(ref).String()
}

func soapCall(ctx context.Context, cli *http.Client, ctrlURL, svcType, action, innerXML string) ([]byte, error) {
	env := fmt.Sprintf(`<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:%s xmlns:u="%s">%s</u:%s></s:Body></s:Envelope>`, action, svcType, innerXML, action)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ctrlURL, bytes.NewBufferString(env))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	req.Header.Set("SOAPAction", fmt.Sprintf(`"%s#%s"`, svcType, action))
	resp, err := cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return body, nil
}

func xmlTagValue(data []byte, tag string) string {
	dec := xml.NewDecoder(bytes.NewReader(data))
	in := false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if strings.EqualFold(t.Name.Local, tag) {
				in = true
			}
		case xml.CharData:
			if in {
				return strings.TrimSpace(string(t))
			}
		case xml.EndElement:
			if strings.EqualFold(t.Name.Local, tag) {
				in = false
			}
		}
	}
	return ""
}

func soapGetExternalIP(ctx context.Context, cli *http.Client, ctrlURL, svcType string) (string, error) {
	body, err := soapCall(ctx, cli, ctrlURL, svcType, "GetExternalIPAddress", "")
	if err != nil {
		return "", err
	}
	return xmlTagValue(body, "NewExternalIPAddress"), nil
}

func soapGetMapping(ctx context.Context, cli *http.Client, ctrlURL, svcType string, index int) (PortMapping, bool) {
	body, err := soapCall(ctx, cli, ctrlURL, svcType, "GetGenericPortMappingEntry", fmt.Sprintf("<NewPortMappingIndex>%d</NewPortMappingIndex>", index))
	if err != nil {
		return PortMapping{}, false
	}
	extPort, _ := strconv.Atoi(xmlTagValue(body, "NewExternalPort"))
	intPort, _ := strconv.Atoi(xmlTagValue(body, "NewInternalPort"))
	intClient := xmlTagValue(body, "NewInternalClient")
	if extPort == 0 && intClient == "" {
		return PortMapping{}, false
	}
	lease, _ := strconv.Atoi(xmlTagValue(body, "NewLeaseDuration"))
	enStr := xmlTagValue(body, "NewEnabled")
	return PortMapping{
		ExternalPort:   extPort,
		Protocol:       strings.ToUpper(xmlTagValue(body, "NewProtocol")),
		InternalClient: intClient,
		InternalPort:   intPort,
		Enabled:        enStr == "1" || strings.EqualFold(enStr, "true"),
		Description:    xmlTagValue(body, "NewPortMappingDescription"),
		LeaseDuration:  lease,
	}, true
}
