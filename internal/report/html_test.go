package report

import (
	"strings"
	"testing"

	"github.com/probewire/probewire/internal/models"
	"github.com/probewire/probewire/internal/security"
)

func TestBuildHTMLMultiSubnetAndEscaping(t *testing.T) {
	hosts := []models.Host{
		{IP: "192.168.0.1", Subnet: "192.168.0.0/24", Online: true, IsGateway: true, Hostname: "<script>alert(1)</script>"},
		{IP: "10.10.10.5", Subnet: "10.10.10.0/24", Online: true, OpenPorts: []int{23}},
	}
	sec := security.AuditHosts(hosts, security.UPnPReport{})
	out, err := BuildHTML(Data{
		Title:    "Lab Audit",
		Version:  "1.3.0",
		CIDR:     "192.168.0.0/24, 10.10.10.0/24",
		Hosts:    hosts,
		Security: &sec,
	})
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if strings.Contains(s, "<script>alert(1)</script>") {
		t.Fatal("expected HTML escaping of hostname")
	}
	if !strings.Contains(s, "Subnets Summary (2)") || !strings.Contains(s, "Telnet (TCP/23)") {
		t.Fatalf("missing multi-subnet or security section in HTML report")
	}
}
