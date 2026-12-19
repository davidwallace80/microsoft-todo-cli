//go:build windows

package dates

import (
	"strings"

	"golang.org/x/sys/windows/registry"
)

// platformZoneName reads the Windows time zone name (e.g. "AUS Eastern Standard
// Time") from the registry. Graph accepts Windows zone names directly.
func platformZoneName() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE,
		`SYSTEM\CurrentControlSet\Control\TimeZoneInformation`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	name, _, err := k.GetStringValue("TimeZoneKeyName")
	if err != nil {
		return ""
	}
	// Some Windows versions leave junk after a NUL in this value.
	if i := strings.IndexByte(name, 0); i >= 0 {
		name = name[:i]
	}
	return strings.TrimSpace(name)
}
