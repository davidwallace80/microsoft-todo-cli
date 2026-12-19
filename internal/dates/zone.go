package dates

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// LocalZoneName returns the IANA name of the local time zone (e.g.
// "Australia/Sydney"), or "" if it can't be determined. Go's time.Local is
// always named "Local", so the name is recovered from TZ or /etc/localtime.
//
// Graph needs the real name: it keeps only the calendar date of a due
// dateTime in the zone given, so sending local midnight as UTC shifts the date.
func LocalZoneName() string {
	if tz := strings.TrimPrefix(os.Getenv("TZ"), ":"); tz != "" && !strings.HasPrefix(tz, "/") {
		if _, err := time.LoadLocation(tz); err == nil {
			return tz
		}
	}
	for _, link := range []string{"/etc/localtime", "/var/db/timezone/localtime"} {
		if target, err := filepath.EvalSymlinks(link); err == nil {
			if name := zoneFromPath(target); name != "" {
				return name
			}
		}
	}
	if b, err := os.ReadFile("/etc/timezone"); err == nil { // Debian
		if name := strings.TrimSpace(string(b)); name != "" {
			if _, err := time.LoadLocation(name); err == nil {
				return name
			}
		}
	}
	return ""
}

func zoneFromPath(p string) string {
	i := strings.Index(p, "zoneinfo/")
	if i < 0 {
		return ""
	}
	name := p[i+len("zoneinfo/"):]
	name = strings.TrimPrefix(name, "posix/")
	if _, err := time.LoadLocation(name); err != nil {
		return ""
	}
	return name
}

// GraphDue is the dateTime/timeZone pair to send for a due date: local midnight
// of the date, labelled with the local zone. With no known zone it falls back
// to the date in UTC, which is only right for zones at or east of UTC.
func GraphDue(day time.Time, zone string) (dateTime, timeZone string) {
	if zone == "" {
		zone = "UTC"
	}
	return day.Format("2006-01-02") + "T00:00:00", zone
}
