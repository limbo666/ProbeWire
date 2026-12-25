//go:build !windows

package winbounds

// IsVisibleOnAnyMonitor checks basic validity on non-Windows platforms.
func IsVisibleOnAnyMonitor(x, y, w, h int) bool {
	return w >= 200 && h >= 150 && x > -30000 && y > -30000
}
