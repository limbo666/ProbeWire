//go:build !windows

package lan

import (
	"net"
	"time"
)

func icmpPing(_ net.IP, _ time.Duration) (bool, float64) {
	return false, 0
}
