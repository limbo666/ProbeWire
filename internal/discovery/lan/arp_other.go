//go:build !windows

package lan

import "net"

func ProbeARP(_ net.IP) (string, bool) {
	return "", false
}

func sendARP(_ net.IP) (string, bool) {
	return "", false
}

func readARPTable() map[string]string {
	return map[string]string{}
}
