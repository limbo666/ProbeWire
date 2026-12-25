package fingerprint

import "testing"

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

func TestLookupVendorAndGuessType(t *testing.T) {
	v, rand := LookupVendor("B8:27:EB:12:34:56")
	if v != "Raspberry Pi" || rand {
		t.Errorf("got (%q, %v), want (Raspberry Pi, false)", v, rand)
	}
	if dt := GuessDeviceType("Synology", "diskstation", []int{80, 445}, false); dt != "nas" {
		t.Errorf("expected nas, got %q", dt)
	}
	if dt := GuessDeviceType("Unknown", "my-box", nil, true); dt != "router" {
		t.Errorf("expected router for gateway, got %q", dt)
	}
}
