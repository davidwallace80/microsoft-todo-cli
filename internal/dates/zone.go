package dates

import (
	"os"
	"strings"
	"time"

	// Embed the time zone database so IANA names resolve on systems without
	// one, notably Windows machines without Go installed.
	_ "time/tzdata"
)

// LocalZoneName returns the name of the local time zone to send to Graph, or ""
// if it can't be determined. Go's time.Local is always named "Local", so the
// name is recovered from TZ, then from the OS: an IANA name such as
// "Australia/Sydney" on Linux and macOS, or a Windows name such as "AUS Eastern
// Standard Time" on Windows. Graph accepts both kinds.
//
// Graph needs the real name: it keeps only the calendar date of a due
// dateTime in the zone given, so sending local midnight as UTC shifts the date.
func LocalZoneName() string {
	if tz := strings.TrimPrefix(os.Getenv("TZ"), ":"); tz != "" && !strings.HasPrefix(tz, "/") {
		if _, err := time.LoadLocation(tz); err == nil {
			return tz
		}
	}
	return platformZoneName()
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
