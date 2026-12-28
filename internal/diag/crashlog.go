package diag

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"
)

// LogPanic writes a timestamped Go panic + full stack trace to probewire-crash.log inside dir
// so GUI builds (-H windowsgui) preserve crash diagnostics even without an attached console.
func LogPanic(dir, contextLabel string, recovered interface{}) {
	if recovered == nil {
		return
	}
	if dir == "" {
		if cfg, err := os.UserConfigDir(); err == nil {
			dir = filepath.Join(cfg, "probewire")
		} else {
			dir = "."
		}
	}
	_ = os.MkdirAll(dir, 0o755)
	logPath := filepath.Join(dir, "probewire-crash.log")
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintf(f, "\n=== PANIC %s [%s] ===\n%v\n%s\n",
		time.Now().Format(time.RFC3339), contextLabel, recovered, string(debug.Stack()))
}
