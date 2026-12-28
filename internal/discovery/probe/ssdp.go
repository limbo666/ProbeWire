package probe

import (
	"bufio"
	"context"
	"encoding/xml"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// SSDPResult holds UPnP / SSDP metadata discovered for an IP.
type SSDPResult struct {
	Server       string
	Location     string
	FriendlyName string
	Manufacturer string
	ModelName    string
}

// DiscoverSSDP sends an SSDP M-SEARCH multicast probe and fetches device XML descriptors.
func DiscoverSSDP(ctx context.Context, listenFor time.Duration) map[string]SSDPResult {
	out := make(map[string]SSDPResult)
	if listenFor <= 0 {
		listenFor = 1300 * time.Millisecond
	}

	maddr, err := net.ResolveUDPAddr("udp4", "239.255.255.250:1900")
	if err != nil {
		return out
	}

	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return out
	}
	defer conn.Close()

	req := "M-SEARCH * HTTP/1.1\r\n" +
		"HOST: 239.255.255.250:1900\r\n" +
		"MAN: \"ssdp:discover\"\r\n" +
		"MX: 1\r\n" +
		"ST: ssdp:all\r\n\r\n"
	sendSearch := func() {
		_, _ = conn.WriteToUDP([]byte(req), maddr)
		_, _ = conn.WriteToUDP([]byte(strings.Replace(req, "ssdp:all", "upnp:rootdevice", 1)), maddr)
	}
	sendSearch()
	secondSent := false
	secondAt := time.Now().Add(600 * time.Millisecond)

	deadline := time.Now().Add(listenFor)
	buf := make([]byte, 4096)
	raw := make(map[string]SSDPResult)

	for {
		if ctx.Err() != nil {
			break
		}
		if !secondSent && time.Now().After(secondAt) {
			sendSearch()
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
		ip := src.IP.String()
		srv, loc := parseSSDPHeaders(string(buf[:n]))
		cur := raw[ip]
		if cur.Server == "" && srv != "" {
			cur.Server = srv
		}
		if cur.Location == "" && loc != "" {
			cur.Location = loc
		}
		raw[ip] = cur
	}

	// Fetch UPnP XML descriptors concurrently (short timeout, bounded read).
	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	tr := &http.Transport{
		DisableKeepAlives: true,
		DialContext: (&net.Dialer{
			Timeout: 500 * time.Millisecond,
		}).DialContext,
	}
	defer tr.CloseIdleConnections()
	client := &http.Client{
		Transport: tr,
		Timeout:   700 * time.Millisecond,
	}

	for ip, res := range raw {
		if res.Location == "" || ctx.Err() != nil {
			out[ip] = res
			continue
		}
		wg.Add(1)
		go func(ip string, r SSDPResult) {
			defer wg.Done()
			if fn, mfg, model := fetchUPNPDesc(ctx, client, r.Location); fn != "" || mfg != "" || model != "" {
				r.FriendlyName = fn
				r.Manufacturer = mfg
				r.ModelName = model
			}
			mu.Lock()
			out[ip] = r
			mu.Unlock()
		}(ip, res)
	}
	wg.Wait()
	return out
}

func parseSSDPHeaders(raw string) (server, location string) {
	sc := bufio.NewScanner(strings.NewReader(raw))
	for sc.Scan() {
		line := sc.Text()
		idx := strings.IndexByte(line, ':')
		if idx <= 0 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(line[:idx]))
		v := strings.TrimSpace(line[idx+1:])
		if k == "server" && server == "" {
			server = v
		} else if k == "location" && location == "" {
			location = v
		}
	}
	return server, location
}

type upnpRoot struct {
	Device struct {
		FriendlyName string `xml:"friendlyName"`
		Manufacturer string `xml:"manufacturer"`
		ModelName    string `xml:"modelName"`
	} `xml:"device"`
}

func fetchUPNPDesc(ctx context.Context, client *http.Client, location string) (friendly, mfg, model string) {
	if !strings.HasPrefix(location, "http://") && !strings.HasPrefix(location, "https://") {
		return "", "", ""
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, location, nil)
	if err != nil {
		return "", "", ""
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", ""
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 32*1024))
	if err != nil {
		return "", "", ""
	}
	var root upnpRoot
	if err := xml.Unmarshal(body, &root); err != nil {
		return "", "", ""
	}
	return strings.TrimSpace(root.Device.FriendlyName),
		strings.TrimSpace(root.Device.Manufacturer),
		strings.TrimSpace(root.Device.ModelName)
}
