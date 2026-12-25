//go:build windows

package autostart

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/probewire/probewire/internal/executil"
)

const (
	runKeyPath = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
	valueName  = "ProbeWire"
)

// IsEnabled checks whether ProbeWire has a per-user Windows login Run entry (no admin required).
func IsEnabled() bool {
	cmd := executil.HideWindow(exec.Command("reg", "query", runKeyPath, "/v", valueName))
	return cmd.Run() == nil
}

// CommandValue formats the exact registry command line used to launch ProbeWire quietly in tray.
func CommandValue(exePath string) string {
	return fmt.Sprintf(`"%s" --tray`, strings.TrimSpace(exePath))
}

// Set enables or disables launching ProbeWire silently to the System Tray at Windows sign-in.
func Set(enabled bool) error {
	if !enabled {
		cmd := executil.HideWindow(exec.Command("reg", "delete", runKeyPath, "/v", valueName, "/f"))
		if err := cmd.Run(); err != nil && IsEnabled() {
			return fmt.Errorf("failed to remove autostart entry: %w", err)
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	val := CommandValue(exe)
	cmd := executil.HideWindow(exec.Command("reg", "add", runKeyPath, "/v", valueName, "/t", "REG_SZ", "/d", val, "/f"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to enable autostart: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}
