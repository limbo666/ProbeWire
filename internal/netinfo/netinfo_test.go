package netinfo

import (
	"net"
	"testing"
)

func TestSubnetBoundsSupernet23(t *testing.T) {
	ip := net.ParseIP("192.168.0.1").To4()
	mask := net.IPMask(net.ParseIP("255.255.254.0").To4())
	cidr, first, last, count := SubnetBounds(ip, mask)
	if cidr != "192.168.0.0/23" {
		t.Fatalf("expected 192.168.0.0/23, got %q", cidr)
	}
	if first != "192.168.0.1" || last != "192.168.1.254" || count != 510 {
		t.Fatalf("unexpected range: %s - %s (%d hosts)", first, last, count)
	}

	_, ipNet, _ := net.ParseCIDR(cidr)
	if gw := pickGatewayForSubnet(ipNet, []string{"10.0.0.1", "192.168.1.1"}); gw != "192.168.1.1" {
		t.Fatalf("expected gateway 192.168.1.1 inside /23, got %q", gw)
	}
}

func TestSplitAdapterRef(t *testing.T) {
	name, ip := SplitAdapterRef("Ethernet 2|192.168.0.1")
	if name != "Ethernet 2" || ip != "192.168.0.1" {
		t.Fatalf("unexpected split: name=%q ip=%q", name, ip)
	}
	name, ip = SplitAdapterRef("Wi-Fi")
	if name != "Wi-Fi" || ip != "" {
		t.Fatalf("unexpected plain split: name=%q ip=%q", name, ip)
	}
}
