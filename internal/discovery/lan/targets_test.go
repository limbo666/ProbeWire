package lan

import "testing"

func TestMatchSubnetMultiAndSupernet(t *testing.T) {
	spec := "192.168.0.0/23, 192.168.126.0/24, 10.10.10.0/24"
	cases := map[string]string{
		"192.168.0.5":    "192.168.0.0/23",
		"192.168.1.200":  "192.168.0.0/23",
		"192.168.126.14": "192.168.126.0/24",
		"10.10.10.99":    "10.10.10.0/24",
		"172.16.4.8":     "172.16.4.0/24",
	}
	for ip, want := range cases {
		if got := MatchSubnet(ip, spec); got != want {
			t.Errorf("MatchSubnet(%q) = %q, want %q", ip, got, want)
		}
	}
}
