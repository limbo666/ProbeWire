//go:build !windows

package lan

import "net"

// ReadARPTable returns an empty map on non-Windows platforms.
func ReadARPTable() map[string]string {
	return readARPTable()
}

func ProbeARP(_ net.IP) (string, bool) {
	return "", false
}

func sendARP(_ net.IP) (string, bool) {
	return "", false
}

func readARPTable() map[string]string {
	return map[string]string{}
}
