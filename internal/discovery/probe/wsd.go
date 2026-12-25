package probe

import (
	"context"
	"crypto/rand"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// WSDResult stores device name/metadata discovered via WS-Discovery (UDP 3702).
// Commonly advertised by ONVIF IP cameras, NVRs, Windows PCs, and network printers.
type WSDResult struct {
	Name   string
	Types  string
	Scopes string
}

var (
	reWSDTypes  = regexp.MustCompile(`(?is)<[^>]*:Types[^>]*>([^<]+)</`)
	reWSDScopes = regexp.MustCompile(`(?is)<[^>]*:Scopes[^>]*>([^<]+)</`)
)

// DiscoverWSD sends a WS-Discovery multicast Probe (239.255.255.250:3702) and listens for replies.
func DiscoverWSD(ctx context.Context, listenFor time.Duration) map[string]WSDResult {
	out := make(map[string]WSDResult)
	if listenFor <= 0 {
		listenFor = 1200 * time.Millisecond
	}
	maddr, err := net.ResolveUDPAddr("udp4", "239.255.255.250:3702")
	if err != nil {
		return out
	}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return out
	}
	defer conn.Close()

	probeMsg := buildWSDProbe()
	_, _ = conn.WriteToUDP(probeMsg, maddr)
	secondSent := false
	secondAt := time.Now().Add(600 * time.Millisecond)

	deadline := time.Now().Add(listenFor)
	buf := make([]byte, 8192)
	for {
		if ctx.Err() != nil {
			break
		}
		if !secondSent && time.Now().After(secondAt) {
			_, _ = conn.WriteToUDP(probeMsg, maddr)
			secondSent = true
		}
		if !time.Now().Before(deadline) {
			break
		}
		step := time.Now().Add(250 * time.Millisecond)
		if step.After(deadline) {
			step = deadline
		}
		_ = conn.SetReadDeadline(step)
		n, src, err := conn.ReadFromUDP(buf)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			break
		}
		if src == nil || src.IP == nil {
			continue
		}
		res := parseWSDResponse(string(buf[:n]))
		if res.Name == "" && res.Types == "" && res.Scopes == "" {
			continue
		}
		ip := src.IP.String()
		if prev, ok := out[ip]; !ok || (prev.Name == "" && res.Name != "") {
			out[ip] = res
		}
	}
	return out
}

func buildWSDProbe() []byte {
	var b [16]byte
	_, _ = rand.Read(b[:])
	msgID := fmt.Sprintf("urn:uuid:%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
	xml := `<?xml version="1.0" encoding="utf-8"?>` +
		`<soap:Envelope xmlns:soap="http://www.w3.org/2003/05/soap-envelope" ` +
		`xmlns:wsa="http://schemas.xmlsoap.org/ws/2004/08/addressing" ` +
		`xmlns:wsd="http://schemas.xmlsoap.org/ws/2005/04/discovery">` +
		`<soap:Header>` +
		`<wsa:To>urn:schemas-xmlsoap-org:ws:2005:04:discovery</wsa:To>` +
		`<wsa:Action>http://schemas.xmlsoap.org/ws/2005/04/discovery/Probe</wsa:Action>` +
		`<wsa:MessageID>` + msgID + `</wsa:MessageID>` +
		`</soap:Header>` +
		`<soap:Body><wsd:Probe/></soap:Body></soap:Envelope>`
	return []byte(xml)
}

func parseWSDResponse(xml string) WSDResult {
	var res WSDResult
	if m := reWSDTypes.FindStringSubmatch(xml); len(m) > 1 {
		res.Types = strings.TrimSpace(m[1])
	}
	if m := reWSDScopes.FindStringSubmatch(xml); len(m) > 1 {
		res.Scopes = strings.TrimSpace(m[1])
		res.Name = extractWSDName(res.Scopes)
	}
	return res
}

func extractWSDName(scopes string) string {
	var name, hw string
	for _, tok := range strings.Fields(scopes) {
		low := strings.ToLower(tok)
		if idx := strings.Index(low, "onvif://www.onvif.org/name/"); idx >= 0 {
			raw := tok[idx+len("onvif://www.onvif.org/name/"):]
			if dec, err := url.PathUnescape(raw); err == nil {
				name = strings.TrimSpace(strings.ReplaceAll(dec, "_", " "))
			} else {
				name = strings.TrimSpace(raw)
			}
		} else if idx := strings.Index(low, "onvif://www.onvif.org/hardware/"); idx >= 0 {
			raw := tok[idx+len("onvif://www.onvif.org/hardware/"):]
			if dec, err := url.PathUnescape(raw); err == nil {
				hw = strings.TrimSpace(dec)
			} else {
				hw = strings.TrimSpace(raw)
			}
		}
	}
	if name != "" {
		return name
	}
	return hw
}
