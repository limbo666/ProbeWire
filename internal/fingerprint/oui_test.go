package fingerprint

import (
	"testing"

	"github.com/probewire/probewire/internal/models"
)

func TestNormalizeMAC(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"aa-bb-cc-dd-ee-ff", "AA:BB:CC:DD:EE:FF"},
		{"aabb.ccdd.eeff", "AA:BB:CC:DD:EE:FF"},
		{"00:11:32:aa:bb:cc", "00:11:32:AA:BB:CC"},
	}
	for _, tc := range tests {
		if got := NormalizeMAC(tc.in); got != tc.want {
			t.Errorf("NormalizeMAC(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestIsRandomizedMAC(t *testing.T) {
	if !IsRandomizedMAC("DA:A1:19:00:11:22") {
		t.Error("expected DA:A1:19:00:11:22 to be randomized")
	}
	if !IsRandomizedMAC("02:11:22:33:44:55") {
		t.Error("expected 02:11:22:33:44:55 to be randomized")
	}
	if IsRandomizedMAC("00:11:32:AA:BB:CC") {
		t.Error("expected 00:11:32:AA:BB:CC not to be randomized")
	}
	if IsRandomizedMAC("FF:FF:FF:FF:FF:FF") {
		t.Error("expected broadcast MAC not to be randomized")
	}
}

func TestEmbeddedOUIDatabase(t *testing.T) {
	if n := OUICount(); n < 30000 {
		t.Fatalf("expected >30000 embedded OUI entries, got %d", n)
	}
	cases := map[string]string{
		"6C:3B:6B:E1:08:18": "Routerboard.com",
		"14:5A:FC:17:9E:17": "Liteon Technology Corporation",
		"B8:27:EB:12:34:56": "Raspberry Pi Foundation",
	}
	for mac, want := range cases {
		got, rand := LookupVendor(mac)
		if got != want || rand {
			t.Errorf("LookupVendor(%s) = (%q, %v), want (%q, false)", mac, got, rand, want)
		}
	}
}

func TestClassifyHostSignals(t *testing.T) {
	h := &models.Host{Vendor: "Routerboard.com", OpenPorts: []int{22, 80, 8291}, SSHBanner: "SSH-2.0-ROSSSH"}
	dt, conf, _ := ClassifyHost(h)
	if dt != "router" || conf < 90 {
		t.Errorf("expected router>=90, got %s (%d)", dt, conf)
	}

	cam := &models.Host{OpenPorts: []int{80, 443, 554}, RTSPServer: "LIVE555"}
	dt, conf, _ = ClassifyHost(cam)
	if dt != "camera" || conf < 85 {
		t.Errorf("expected camera>=85, got %s (%d)", dt, conf)
	}
}
