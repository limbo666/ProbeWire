package lan

import (
	"testing"

	"github.com/probewire/probewire/internal/models"
)

func TestPickAdapterPrefersPhysicalWithGateway(t *testing.T) {
	adapters := []models.AdapterInfo{
		{Name: "VMnet1", Type: "virtual", IP: "192.168.144.1", CIDR: "192.168.144.0/24"},
		{Name: "WiFi", Type: "wifi", IsWireless: true, IP: "192.168.1.219", CIDR: "192.168.1.0/24", Gateway: "192.168.1.1"},
	}
	got := pickAdapter(adapters, "", "")
	if got == nil || got.Name != "WiFi" {
		t.Fatalf("expected WiFi, got %+v", got)
	}
}

func TestParseTargetsAndExclude(t *testing.T) {
	ips, err := ParseTargets("192.168.1.1-10, 192.168.1.20", "192.168.1.5-6")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(ips) != 9 {
		t.Fatalf("expected 9 IPs after exclude, got %d", len(ips))
	}
	if ips[0].String() != "192.168.1.1" || ips[len(ips)-1].String() != "192.168.1.20" {
		t.Fatalf("unexpected endpoints: %s .. %s", ips[0], ips[len(ips)-1])
	}
}

func TestParsePortList(t *testing.T) {
	ports, err := ParsePortList("443, 80, 8000-8002, 80")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(ports) != 5 || ports[0] != 80 || ports[4] != 8002 {
		t.Fatalf("unexpected ports: %v", ports)
	}
}

func TestExpandCIDR(t *testing.T) {
	ips, err := expandCIDR("192.168.1.0/24")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(ips) != 254 {
		t.Fatalf("expected 254 hosts in /24, got %d", len(ips))
	}
}

func TestIPLess(t *testing.T) {
	if !ipLess("192.168.1.2", "192.168.1.10") {
		t.Error("expected 192.168.1.2 < 192.168.1.10")
	}
}
