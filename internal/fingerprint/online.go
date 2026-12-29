package fingerprint

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

var (
	macLookupBaseURL  = "https://api.maclookup.app/v2/macs/"
	macVendorsBaseURL = "https://api.macvendors.com/"
)

// OnlineVendorMatch represents the response from one external MAC vendor registry.
type OnlineVendorMatch struct {
	Source    string `json:"source"`
	Vendor    string `json:"vendor,omitempty"`
	Found     bool   `json:"found"`
	IsPrivate bool   `json:"isPrivate,omitempty"`
	BlockType string `json:"blockType,omitempty"`
	Country   string `json:"country,omitempty"`
	Updated   string `json:"updated,omitempty"`
	Error     string `json:"error,omitempty"`
}

// VendorCrossCheck compares ProbeWire's embedded IEEE OUI lookup against online MAC registries.
// Only invoked on explicit user request (never automatically during scans).
type VendorCrossCheck struct {
	MAC         string              `json:"mac"`
	Randomized  bool                `json:"randomized"`
	LocalVendor string              `json:"localVendor"`
	Matches     []OnlineVendorMatch `json:"matches"`
	Different   bool                `json:"different"`
	BestOnline  string              `json:"bestOnline,omitempty"`
	CheckedAt   time.Time           `json:"checkedAt"`
}

type macLookupResp struct {
	Success bool   `json:"success"`
	Found   bool   `json:"found"`
	IsRand  bool   `json:"isRand"`
	Company string `json:"company"`
	Country string `json:"country"`
	Type    string `json:"type"`
	Updated string `json:"updated"`
}

// CheckVendorOnline queries online MAC vendor references on demand and compares them against localVendor.
func CheckVendorOnline(ctx context.Context, mac, localVendor string) VendorCrossCheck {
	norm := NormalizeMAC(mac)
	randMAC := IsRandomizedMAC(norm)
	if strings.TrimSpace(localVendor) == "" {
		localVendor, _ = LookupVendor(norm)
	}
	res := VendorCrossCheck{
		MAC:         norm,
		Randomized:  randMAC,
		LocalVendor: strings.TrimSpace(localVendor),
		Matches:     make([]OnlineVendorMatch, 2),
		CheckedAt:   time.Now(),
	}
	if norm == "" || norm == "00:00:00:00:00:00" {
		res.Matches = nil
		return res
	}

	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		res.Matches[0] = queryMacLookup(ctx, norm)
	}()
	go func() {
		defer wg.Done()
		res.Matches[1] = queryMacVendors(ctx, norm)
	}()
	wg.Wait()

	localNorm := normalizeVendorKey(res.LocalVendor)
	localMissing := localNorm == "" || localNorm == "unknown" || strings.Contains(localNorm, "randomized")
	for _, m := range res.Matches {
		if !m.Found || strings.TrimSpace(m.Vendor) == "" {
			continue
		}
		if res.BestOnline == "" {
			res.BestOnline = m.Vendor
		}
		if localMissing || !sameVendorKey(res.LocalVendor, m.Vendor) {
			res.Different = true
		}
	}
	return res
}

func newOnlineClient(timeout time.Duration) (*http.Client, *http.Transport) {
	tr := &http.Transport{DisableKeepAlives: true}
	return &http.Client{Timeout: timeout, Transport: tr}, tr
}

func queryMacLookup(ctx context.Context, mac string) OnlineVendorMatch {
	out := OnlineVendorMatch{Source: "maclookup.app"}
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	client, tr := newOnlineClient(5 * time.Second)
	defer tr.CloseIdleConnections()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, macLookupBaseURL+url.PathEscape(mac), nil)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	req.Header.Set("User-Agent", "ProbeWire/1.3 (on-demand MAC lookup)")
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return out
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		out.Error = "rate limited (try again in a moment)"
		return out
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		out.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
		return out
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
	if err != nil {
		out.Error = err.Error()
		return out
	}
	var parsed macLookupResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		out.Error = "invalid JSON response"
		return out
	}
	out.IsPrivate = parsed.IsRand
	out.BlockType = strings.TrimSpace(parsed.Type)
	out.Country = strings.TrimSpace(parsed.Country)
	out.Updated = strings.TrimSpace(parsed.Updated)
	if parsed.Found && strings.TrimSpace(parsed.Company) != "" {
		out.Found = true
		out.Vendor = strings.TrimSpace(parsed.Company)
	}
	return out
}

func queryMacVendors(ctx context.Context, mac string) OnlineVendorMatch {
	out := OnlineVendorMatch{Source: "macvendors.com"}
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	client, tr := newOnlineClient(5 * time.Second)
	defer tr.CloseIdleConnections()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, macVendorsBaseURL+url.PathEscape(mac), nil)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	req.Header.Set("User-Agent", "ProbeWire/1.3 (on-demand MAC lookup)")

	resp, err := client.Do(req)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return out
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		out.Error = "rate limited (try again in a moment)"
		return out
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		out.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
		return out
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024))
	if err != nil {
		out.Error = err.Error()
		return out
	}
	text := strings.TrimSpace(string(body))
	if text != "" && !strings.HasPrefix(text, "{") {
		out.Found = true
		out.Vendor = text
	}
	return out
}

func normalizeVendorKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	b.Grow(len(s))
	lastSpace := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastSpace = false
		} else if !lastSpace {
			b.WriteByte(' ')
			lastSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}

func sameVendorKey(a, b string) bool {
	na := normalizeVendorKey(a)
	nb := normalizeVendorKey(b)
	return na != "" && na == nb
}
