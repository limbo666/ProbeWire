//go:build !windows

package bgwatch

// watchOSNetChange is a no-op stub on non-Windows platforms.
func watchOSNetChange(_ func()) func() {
	return func() {}
}
