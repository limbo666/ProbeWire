package netfp

import (
	"path/filepath"
	"testing"

	"github.com/probewire/probewire/internal/models"
)

func TestComputeIDDeterministicAndDistinct(t *testing.T) {
	a := ComputeID("192.168.1.0/24", "192.168.1.1", "74:24:9F:1D:16:D9", "Home")
	b := ComputeID("192.168.1.0/24", "192.168.1.1", "74:24:9F:1D:16:D9", "Home")
	c := ComputeID("192.168.1.0/24", "192.168.1.1", "AA:BB:CC:DD:EE:FF", "Office")
	if a != b {
		t.Fatalf("expected deterministic ID, got %s vs %s", a, b)
	}
	if a == c {
		t.Fatalf("expected distinct IDs for different gateways, both got %s", a)
	}
}

func TestSaveKeepClearUnkeptAndApplyAnnotations(t *testing.T) {
	m := &Manager{
		path: filepath.Join(t.TempDir(), "probewire-fingerprints.json"),
		data: diskFile{AutoMatch: true, Networks: make(map[string]*Record)},
	}
	detHome := Detected{ID: "fp-home", CIDR: "192.168.1.0/24", GatewayIP: "192.168.1.1", GatewayMAC: "74:24:9F:1D:16:D9"}
	detCafe := Detected{ID: "fp-cafe", CIDR: "192.168.1.0/24", GatewayIP: "192.168.1.1", GatewayMAC: "11:22:33:44:55:66"}

	if _, err := m.SaveNetwork(detHome, "Home Starlink", "Main house", true, []CustomCommand{{Label: "Web", Command: "http://{ip}"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SaveNetwork(detCafe, "Temp Cafe", "", false, nil); err != nil {
		t.Fatal(err)
	}
	if err := m.SaveDeviceAnnotation("fp-home", models.HostAnnotation{
		Key:   "mac:6C:3B:6B:E1:08:18",
		Alias: "Core MikroTik",
		Color: "blue",
	}); err != nil {
		t.Fatal(err)
	}

	h := models.Host{IP: "192.168.1.57", MAC: "6C:3B:6B:E1:08:18"}
	if !m.ApplyAnnotations("fp-home", &h) || h.Alias != "Core MikroTik" || h.Color != "blue" {
		t.Fatalf("expected fp-home annotation applied, got %+v", h)
	}

	removed, err := m.ClearUnkept()
	if err != nil || removed != 1 {
		t.Fatalf("expected 1 unkept removed, got (%d, %v)", removed, err)
	}
	list := m.List()
	if len(list) != 1 || list[0].ID != "fp-home" {
		t.Fatalf("expected only fp-home kept, got %+v", list)
	}
}
