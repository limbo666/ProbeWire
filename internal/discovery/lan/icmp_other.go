//go:build !windows

package lan

import (
	"net"
	"time"
)

func PingOnce(_ net.IP, _ time.Duration) (bool, float64, int) {
	return false, 0, 0
}

func icmpPing(_ net.IP, _ time.Duration) (bool, float64, int) {
	return false, 0, 0
}

func PingWithTTL(_ net.IP, _ byte, _ time.Duration) (string, bool, bool, float64) {
	return "", false, false, 0
}
