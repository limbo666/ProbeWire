package conflict

import "testing"

func TestOSFamily(t *testing.T) {
	if OSFamily(64) != "linux_64" || OSFamily(58) != "linux_64" {
		t.Error("expected linux_64 for TTL <= 64")
	}
	if OSFamily(128) != "windows_128" || OSFamily(120) != "windows_128" {
		t.Error("expected windows_128 for TTL 65..128")
	}
	if OSFamily(255) != "net_255" {
		t.Error("expected net_255 for TTL > 128")
	}
}
