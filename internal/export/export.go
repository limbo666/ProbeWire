package export

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/probewire/probewire/internal/models"
)

// ToJSON encodes a ScanSummary as pretty-printed JSON.
func ToJSON(summary models.ScanSummary) ([]byte, error) {
	return json.MarshalIndent(summary, "", "  ")
}

// ToCSV encodes a list of hosts to RFC-4180 CSV bytes with full discovery details.
func ToCSV(hosts []models.Host) ([]byte, error) {
	var buf strings.Builder
	w := csv.NewWriter(&buf)

	header := []string{
		"IP",
		"Subnet",
		"MAC",
		"RandomizedMAC",
		"DuplicateMAC",
		"Vendor",
		"Alias",
		"Color",
		"Group",
		"Hostname",
		"NetBIOS",
		"MDNSHostname",
		"MDNSServices",
		"UPNPName",
		"UPNPModel",
		"HTTPTitle",
		"HTTPServer",
		"TLSSubject",
		"SSHBanner",
		"RTSPServer",
		"DeviceType",
		"TypeConfidence",
		"TypeReason",
		"OSHint",
		"TTL",
		"Online",
		"IsSelf",
		"IsGateway",
		"RTT_ms",
		"WatchSeen",
		"WatchTotal",
		"ReliabilityPct",
		"ReliabilityLabel",
		"OpenPorts",
		"DiscoveryModes",
		"Notes",
		"FirstSeen",
		"LastSeen",
	}
	if err := w.Write(header); err != nil {
		return nil, err
	}

	for _, h := range hosts {
		ports := make([]string, len(h.OpenPorts))
		for i, p := range h.OpenPorts {
			ports[i] = strconv.Itoa(p)
		}
		rtt := ""
		if h.RTTMs > 0 {
			rtt = fmt.Sprintf("%.1f", h.RTTMs)
		}
		row := []string{
			h.IP,
			h.Subnet,
			h.MAC,
			strconv.FormatBool(h.RandomizedMAC),
			strconv.FormatBool(h.DuplicateMAC),
			h.Vendor,
			h.Alias,
			h.Color,
			h.Group,
			h.Hostname,
			h.NetBIOSName,
			h.MDNSHostname,
			strings.Join(h.MDNSServices, " "),
			h.UPNPName,
			h.UPNPModel,
			h.HTTPTitle,
			h.HTTPServer,
			h.TLSSubject,
			h.SSHBanner,
			h.RTSPServer,
			h.DeviceType,
			strconv.Itoa(h.TypeConfidence),
			h.TypeReason,
			h.OSHint,
			strconv.Itoa(h.TTL),
			strconv.FormatBool(h.Online),
			strconv.FormatBool(h.IsSelf),
			strconv.FormatBool(h.IsGateway),
			rtt,
			strconv.Itoa(h.WatchSeen),
			strconv.Itoa(h.WatchTotal),
			func() string {
				if h.ReliabilityLabel == "" {
					return ""
				}
				return fmt.Sprintf("%.1f", h.ReliabilityPct)
			}(),
			h.ReliabilityLabel,
			strings.Join(ports, " "),
			strings.Join(h.DiscoveryModes, ","),
			h.Notes,
			h.FirstSeen.Format(time.RFC3339),
			h.LastSeen.Format(time.RFC3339),
		}
		if err := w.Write(row); err != nil {
			return nil, err
		}
	}

	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return []byte(buf.String()), nil
}

// WriteFile writes raw bytes to path with sensible permissions.
func WriteFile(path string, data []byte) error {
	return os.WriteFile(path, data, 0o644)
}

// EventsToCSV encodes change events to RFC-4180 CSV bytes.
func EventsToCSV(events []models.ChangeEvent) ([]byte, error) {
	var buf strings.Builder
	w := csv.NewWriter(&buf)
	if err := w.Write([]string{"ID", "Timestamp", "Cycle", "Severity", "Type", "IP", "MAC", "Name", "Vendor", "OldValue", "NewValue", "Details"}); err != nil {
		return nil, err
	}
	for _, e := range events {
		row := []string{
			strconv.FormatInt(e.ID, 10),
			e.Timestamp.Format(time.RFC3339),
			strconv.Itoa(e.Cycle),
			e.Severity,
			e.Type,
			e.IP,
			e.MAC,
			e.Name,
			e.Vendor,
			e.OldValue,
			e.NewValue,
			e.Details,
		}
		if err := w.Write(row); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return []byte(buf.String()), w.Error()
}

// EventsToJSON encodes change events as pretty-printed JSON.
func EventsToJSON(events []models.ChangeEvent) ([]byte, error) {
	return json.MarshalIndent(events, "", "  ")
}
