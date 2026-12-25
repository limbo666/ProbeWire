//go:build !windows

package autostart

import (
	"fmt"
	"strings"
)

func IsEnabled() bool { return false }

func CommandValue(exePath string) string {
	return fmt.Sprintf(`"%s" --tray`, strings.TrimSpace(exePath))
}

func Set(_ bool) error { return nil }
