//go:build !windows

package actions

import (
	"strings"

	"github.com/probewire/probewire/internal/models"
)

// NormalizePopupCorner validates corner selection, defaulting to "bottom-right".
func NormalizePopupCorner(corner string) string {
	switch strings.ToLower(strings.TrimSpace(corner)) {
	case "top-left", "top-right", "bottom-left", "bottom-right":
		return strings.ToLower(strings.TrimSpace(corner))
	default:
		return "bottom-right"
	}
}

// SetPopupFocusHook is a no-op stub on non-Windows platforms.
func SetPopupFocusHook(_ func()) {}

// ShowPopup is a no-op stub on non-Windows platforms.
func ShowPopup(_ models.ChangeEvent, _ string, _ int, _ string) error {
	return nil
}
