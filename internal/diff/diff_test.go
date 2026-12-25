package diff

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/probewire/probewire/internal/models"
)

func TestCompareSnapshots(t *testing.T) {
	oldHosts := []models.Host{
		{IP: "192.168.1.1", MAC: "AA:BB:CC:00:00:01", Vendor: "MikroTik", OpenPorts: []int{22, 80}},
		{IP: "192.168.1.20", MAC: "AA:BB:CC:00:00:02", Vendor: "Dell", OpenPorts: []int{445}},
		{IP: "192.168.1.30", MAC: "AA:BB:CC:00:00:03", Vendor: "HP", OpenPorts: []int{9100}},
		{IP: "192.168.1.40", MAC: "AA:BB:CC:00:00:04", Vendor: "Camera", OpenPorts: []int{80, 554}},
		// Duplicate MAC across two IPs must NOT collapse into IP_CHANGED.
		{IP: "192.168.1.64", MAC: "60:1D:9D:7A:2D:19", Vendor: "AI-Link"},
		{IP: "192.168.1.165", MAC: "60:1D:9D:7A:2D:19", Vendor: "AI-Link"},
	}
	newHosts := []models.Host{
		{IP: "192.168.1.1", MAC: "AA:BB:CC:00:00:01", Vendor: "MikroTik", OpenPorts: []int{22, 80, 443}}, // port opened
		{IP: "192.168.1.25", MAC: "AA:BB:CC:00:00:02", Vendor: "Dell", OpenPorts: []int{445}},        // IP changed
		// .30 removed
		{IP: "192.168.1.40", MAC: "AA:BB:CC:00:00:99", Vendor: "NewCam", OpenPorts: []int{80, 554}},  // MAC replaced
		{IP: "192.168.1.50", MAC: "AA:BB:CC:00:00:05", Vendor: "Synology", OpenPorts: []int{5001}},   // added
		{IP: "192.168.1.64", MAC: "60:1D:9D:7A:2D:19", Vendor: "AI-Link"},                            // unchanged dup
		{IP: "192.168.1.165", MAC: "60:1D:9D:7A:2D:19", Vendor: "AI-Link"},                           // unchanged dup
	}

	rep := Compare(oldHosts, newHosts, "old.json", "new.json")
	if rep.AddedCount != 1 || rep.RemovedCount != 1 || rep.ChangedCount != 3 || rep.UnchangedCount != 2 {
		t.Fatalf("unexpected counts: added=%d removed=%d changed=%d unchanged=%d items=%+v",
			rep.AddedCount, rep.RemovedCount, rep.ChangedCount, rep.UnchangedCount, rep.Items)
	}
	csvBytes, err := ToCSV(rep, false)
	if err != nil {
		t.Fatalf("ToCSV failed: %v", err)
	}
	if !strings.Contains(string(csvBytes), "ADDED") || !strings.Contains(string(csvBytes), "192.168.1.50") {
		t.Fatalf("unexpected CSV output:\n%s", csvBytes)
	}
}

func TestLoadHostsArrayAndSummary(t *testing.T) {
	dir := t.TempDir()
	arrFile := filepath.Join(dir, "arr.json")
	_ = os.WriteFile(arrFile, []byte(`[{"ip":"10.0.0.1","mac":"AA:BB:CC:DD:EE:01"}]`), 0o644)
	hosts, _, err := LoadHosts(arrFile)
	if err != nil || len(hosts) != 1 || hosts[0].IP != "10.0.0.1" {
		t.Fatalf("LoadHosts array failed: %+v %v", hosts, err)
	}

	sumFile := filepath.Join(dir, "sum.json")
	_ = os.WriteFile(sumFile, []byte(`{"hosts":[{"ip":"10.0.0.2","mac":"AA:BB:CC:DD:EE:02"}]}`), 0o644)
	hosts, _, err = LoadHosts(sumFile)
	if err != nil || len(hosts) != 1 || hosts[0].IP != "10.0.0.2" {
		t.Fatalf("LoadHosts summary failed: %+v %v", hosts, err)
	}
}
