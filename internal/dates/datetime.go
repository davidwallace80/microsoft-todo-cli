package dates

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	clockRe    = regexp.MustCompile(`^(\d{1,2})(?::(\d{2}))?\s*(am|pm)?$`)
	relTimeRe  = regexp.MustCompile(`^\+(\d+)(m|min|h|hr)$`)
	isoLocalRe = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})[ t](\d{1,2}:\d{2})$`)
)

// ParseDateTime turns a user date-time into an instant in now's location.
// Accepted forms:
//
//	9am, 14:30, 9:30pm        today at that time, or tomorrow if it has passed
//	tomorrow 9am, fri 14:30   a date (anything Parse accepts) and a time, either order
//	+30m, +2h                 relative to now
//	2026-12-21 09:00          ISO date and time (also 2026-12-21T09:00)
func ParseDateTime(s string, now time.Time) (time.Time, error) {
	in := strings.ToLower(strings.Join(strings.Fields(s), " "))
	bad := fmt.Errorf("unrecognised date-time %q (use 9am, 14:30, tomorrow 9am, fri 14:30, +2h or YYYY-MM-DD HH:MM)", s)
	if in == "" {
		return time.Time{}, bad
	}
	if m := relTimeRe.FindStringSubmatch(in); m != nil {
		n, _ := strconv.Atoi(m[1])
		unit := time.Minute
		if strings.HasPrefix(m[2], "h") {
			unit = time.Hour
		}
		return now.Add(time.Duration(n) * unit).Truncate(time.Minute), nil
	}
	if m := isoLocalRe.FindStringSubmatch(in); m != nil {
		day, err := Parse(m[1], now)
		if err != nil {
			return time.Time{}, bad
		}
		h, mi, ok := parseClock(m[2])
		if !ok {
			return time.Time{}, bad
		}
		return at(day, h, mi), nil
	}

	// A time alone, or a date and a time in either order. "9 am" is one time.
	in = regexp.MustCompile(`(\d)\s+(am|pm)\b`).ReplaceAllString(in, "$1$2")
	parts := strings.Fields(in)
	switch len(parts) {
	case 1:
		h, mi, ok := parseClock(parts[0])
		if !ok {
			return time.Time{}, bad
		}
		t := at(midnight(now), h, mi)
		if !t.After(now) {
			t = at(midnight(now).AddDate(0, 0, 1), h, mi)
		}
		return t, nil
	case 2:
		for _, order := range [][2]int{{0, 1}, {1, 0}} {
			day, err := Parse(parts[order[0]], now)
			if err != nil {
				continue
			}
			if h, mi, ok := parseClock(parts[order[1]]); ok {
				return at(day, h, mi), nil
			}
		}
	}
	return time.Time{}, bad
}

// parseClock reads 9, 9am, 9:30, 9:30pm, 14:30.
func parseClock(s string) (hour, min int, ok bool) {
	m := clockRe.FindStringSubmatch(s)
	if m == nil {
		return 0, 0, false
	}
	hour, _ = strconv.Atoi(m[1])
	if m[2] != "" {
		min, _ = strconv.Atoi(m[2])
	}
	switch m[3] {
	case "am", "pm":
		if hour < 1 || hour > 12 {
			return 0, 0, false
		}
		if hour == 12 {
			hour = 0
		}
		if m[3] == "pm" {
			hour += 12
		}
	case "":
		// A bare number is only a time with minutes ("14:30"), not "9".
		if m[2] == "" {
			return 0, 0, false
		}
	}
	if hour > 23 || min > 59 {
		return 0, 0, false
	}
	return hour, min, true
}

func at(day time.Time, hour, min int) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), hour, min, 0, 0, day.Location())
}

// GraphInstant formats an instant for Graph as a UTC dateTime. Reminders keep
// their exact time, so unlike due dates they need no zone name.
func GraphInstant(t time.Time) (dateTime, timeZone string) {
	return t.UTC().Format("2006-01-02T15:04:05"), "UTC"
}
