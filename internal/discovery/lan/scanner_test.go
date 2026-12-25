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

func TestExpandCIDR(t *testing.T) {
	ips, err := expandCIDR("192.168.1.0/24")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(ips) != 254 {
		t.Fatalf("expected 254 hosts in /24, got %d", len(ips))
	}
	if ips[0].String() != "192.168.1.1" || ips[253].String() != "192.168.1.254" {
		t.Fatalf("unexpected range: %s .. %s", ips[0], ips[253])
	}

	ips30, err := expandCIDR("10.0.0.0/30")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(ips30) != 2 {
		t.Fatalf("expected 2 hosts in /30, got %d", len(ips30))
	}
}

func TestIPLess(t *testing.T) {
	if !ipLess("192.168.1.2", "192.168.1.10") {
		t.Error("expected 192.168.1.2 < 192.168.1.10")
	}
	if ipLess("192.168.1.20", "192.168.1.3") {
		t.Error("expected 192.168.1.20 > 192.168.1.3")
	}
}
