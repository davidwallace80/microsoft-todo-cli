//go:build !windows

package dates

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// platformZoneName reads the IANA zone name from /etc/localtime (Linux, macOS)
// or /etc/timezone (Debian).
func platformZoneName() string {
	for _, link := range []string{"/etc/localtime", "/var/db/timezone/localtime"} {
		if target, err := filepath.EvalSymlinks(link); err == nil {
			if name := zoneFromPath(target); name != "" {
				return name
			}
		}
	}
	if b, err := os.ReadFile("/etc/timezone"); err == nil {
		if name := strings.TrimSpace(string(b)); name != "" {
			if _, err := time.LoadLocation(name); err == nil {
				return name
			}
		}
	}
	return ""
}
