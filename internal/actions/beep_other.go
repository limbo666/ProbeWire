//go:build !windows

package actions

import "fmt"

// PlaySound falls back to terminal bell on non-Windows platforms.
func PlaySound(_ string) error {
	fmt.Print("\a")
	return nil
}
