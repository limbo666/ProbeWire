package topology

import (
	"strings"
	"testing"

	"github.com/probewire/probewire/internal/models"
)

func TestHonestTopologyVerifiedPinnedAndLogical(t *testing.T) {
	hosts := []models.Host{
		{IP: "192.168.10.1", MAC: "AA:00:00:00:00:01", Alias: "Core GW", DeviceType: "router", IsGateway: true, Online: true},
		{IP: "192.168.10.2", MAC: "AA:00:00:00:00:02", Alias: "Main Switch", DeviceType: "switch", Online: true},
		{IP: "192.168.10.10", MAC: "AA:00:00:00:00:10", Hostname: "nas-01", DeviceType: "nas", Online: true},
		{IP: "192.168.10.22", MAC: "AA:00:00:00:00:22", Hostname: "ws-dev", DeviceType: "pc", IsSelf: true, Online: true},
		{IP: "192.168.10.40", MAC: "CC:CC:CC:00:00:01", Hostname: "cam-1", DeviceType: "camera", Online: true, UplinkParent: "192.168.10.2", UplinkPort: "Port 7"},
		{IP: "192.168.10.41", MAC: "CC:CC:CC:00:00:01", Hostname: "cam-2", DeviceType: "camera", Online: false, MonitorState: "offline"},
	}

	g := BuildWithOptions(hosts, BuildOptions{
		GatewayIP: "192.168.10.1",
		CIDR:      "192.168.10.0/24",
		Label:     "Office Lab",
		WiFi:      &WiFiLink{SSID: "Office-5G", BSSID: "74:83:C2:91:30:55", Band: "5 GHz", Channel: 36},
		VerifiedLinks: []VerifiedLink{
			{ParentIP: "192.168.10.2", ChildMAC: "AA:00:00:00:00:10", PortLabel: "ether4", Source: "snmp-fdb"},
		},
	})

	if g.PinnedLinks != 1 || g.VerifiedLinks != 2 {
		t.Fatalf("expected 1 pinned and 2 verified (SNMP + Wi-Fi BSSID), got %+v", g)
	}

	// nas-01 should attach directly to Main Switch via verified ether4.
	foundSNMP := false
	foundPinned := false
	foundWiFi := false
	foundSegmentToCam2 := false
	for _, e := range g.Edges {
		if e.From == "ip:192.168.10.2" && e.To == "ip:192.168.10.10" && e.Confidence == "verified" && e.Label == "ether4" {
			foundSNMP = true
		}
		if e.From == "ip:192.168.10.2" && e.To == "ip:192.168.10.40" && e.Confidence == "pinned" && e.Label == "Port 7" {
			foundPinned = true
		}
		if e.To == "ip:192.168.10.22" && e.Confidence == "verified" && strings.Contains(e.Label, "Ch 36") {
			foundWiFi = true
		}
		if e.From == "lan-segment" && e.To == "ip:192.168.10.41" && e.Confidence == "logical" {
			foundSegmentToCam2 = true
		}
	}
	if !foundSNMP || !foundPinned || !foundWiFi || !foundSegmentToCam2 {
		t.Errorf("missing expected edges: snmp=%v pinned=%v wifi=%v seg=%v\nedges=%+v", foundSNMP, foundPinned, foundWiFi, foundSegmentToCam2, g.Edges)
	}
}

func TestSyntheticGatewayWhenMissing(t *testing.T) {
	hosts := []models.Host{
		{IP: "10.0.0.5", MAC: "BB:00:00:00:00:05", DeviceType: "pc", Online: true},
	}
	g := Build(hosts, "10.0.0.1", "10.0.0.0/24", "")
	foundGW := false
	for _, n := range g.Nodes {
		if n.IsGateway && n.Synthetic && n.IP == "10.0.0.1" {
			foundGW = true
		}
	}
	if !foundGW {
		t.Fatalf("expected synthetic gateway for 10.0.0.1, got nodes=%+v", g.Nodes)
	}
}

func TestMultiSubnetTopologySegments(t *testing.T) {
	hosts := []models.Host{
		{IP: "192.168.0.1", Subnet: "192.168.0.0/24", DeviceType: "router", IsGateway: true, Online: true},
		{IP: "192.168.0.10", Subnet: "192.168.0.0/24", Hostname: "hq-pc", DeviceType: "pc", Online: true},
		{IP: "192.168.126.20", Subnet: "192.168.126.0/24", Hostname: "branch-nas", DeviceType: "nas", Online: true},
		{IP: "10.10.10.5", Subnet: "10.10.10.0/24", Hostname: "mgmt-sw", DeviceType: "switch", Online: false, MonitorState: "offline"},
	}
	g := Build(hosts, "192.168.0.1", "192.168.0.0/24, 192.168.126.0/24, 10.10.10.0/24", "Multi-Site")
	if len(g.Subnets) != 3 {
		t.Fatalf("expected 3 subnets, got %v", g.Subnets)
	}
	segCount := 0
	edgeOK := map[string]bool{}
	for _, n := range g.Nodes {
		if n.DeviceType == "segment" && strings.HasPrefix(n.ID, "seg:") {
			segCount++
		}
	}
	for _, e := range g.Edges {
		edgeOK[e.From+"->"+e.To] = true
	}
	if segCount != 3 {
		t.Fatalf("expected 3 segment nodes, got %d (nodes=%+v)", segCount, g.Nodes)
	}
	for _, want := range []string{
		"seg:192.168.0.0/24->ip:192.168.0.10",
		"seg:192.168.126.0/24->ip:192.168.126.20",
		"seg:10.10.10.0/24->ip:10.10.10.5",
	} {
		if !edgeOK[want] {
			t.Errorf("missing expected multi-subnet edge %s", want)
		}
	}
	if !strings.Contains(g.ToASCII(), "LAN 192.168.126.0/24") {
		t.Errorf("expected ASCII tree to show multi-subnet segment label")
	}
}
