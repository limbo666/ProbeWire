package topology

import (
	"strings"
	"testing"

	"github.com/probewire/probewire/internal/models"
)

func TestBuildHierarchyAndDupMAC(t *testing.T) {
	hosts := []models.Host{
		{IP: "192.168.10.1", MAC: "AA:00:00:00:00:01", Alias: "Core GW", DeviceType: "router", IsGateway: true, Online: true},
		{IP: "192.168.10.2", MAC: "AA:00:00:00:00:02", Alias: "Main Switch", DeviceType: "switch", Online: true},
		{IP: "192.168.10.10", MAC: "AA:00:00:00:00:10", Hostname: "nas-01", DeviceType: "nas", Online: true},
		{IP: "192.168.10.22", MAC: "AA:00:00:00:00:22", Hostname: "ws-dev", DeviceType: "pc", IsSelf: true, Online: true},
		{IP: "192.168.10.40", MAC: "CC:CC:CC:00:00:01", Hostname: "cam-1", DeviceType: "camera", Online: true},
		{IP: "192.168.10.41", MAC: "CC:CC:CC:00:00:01", Hostname: "cam-2", DeviceType: "camera", Online: false, MonitorState: "offline"},
	}

	g := Build(hosts, "192.168.10.1", "192.168.10.0/24", "Office Lab")
	if g.TotalHosts != 6 || g.OnlineHosts != 5 || g.InfraCount != 1 || g.DupMACCount != 2 {
		t.Fatalf("unexpected counts: %+v", g)
	}

	// Single switch should anchor LAN children logically.
	foundSwitchToNas := false
	foundDupEdge := false
	for _, e := range g.Edges {
		if e.From == "ip:192.168.10.2" && e.To == "ip:192.168.10.10" {
			foundSwitchToNas = true
		}
		if e.Kind == "dup-mac" && e.From == "ip:192.168.10.40" && e.To == "ip:192.168.10.41" {
			foundDupEdge = true
		}
	}
	if !foundSwitchToNas {
		t.Errorf("expected single switch to anchor nas-01, edges=%+v", g.Edges)
	}
	if !foundDupEdge {
		t.Errorf("expected dup-mac edge between cam-1 and cam-2, edges=%+v", g.Edges)
	}

	dot := g.ToDOT()
	if !strings.Contains(dot, "digraph ProbeWire") || !strings.Contains(dot, "DUP MAC") {
		t.Errorf("unexpected DOT output:\n%s", dot)
	}
	tree := g.ToASCII()
	if !strings.Contains(tree, "Core GW") || !strings.Contains(tree, "Main Switch") || !strings.Contains(tree, "OFFLINE") {
		t.Errorf("unexpected ASCII tree:\n%s", tree)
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
