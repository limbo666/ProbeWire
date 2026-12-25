//go:build !windows

package winbounds

// FocusProcessWindow is a no-op on non-Windows platforms.
func FocusProcessWindow(title string) bool {
	return false
}
