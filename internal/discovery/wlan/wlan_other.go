//go:build !windows

package wlan

import "time"

func Scan(_ bool) ScanReport {
	return ScanReport{
		Timestamp:    time.Now(),
		ErrorMessage: "Native WLAN Analyzer is only supported on Windows.",
	}
}
