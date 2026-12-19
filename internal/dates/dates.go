// Package dates parses user-friendly due dates and converts Graph dateTimeTimeZone
// values to calendar dates.
//
// Microsoft To Do stores a due date as local midnight converted to UTC (a task due
// on the 20th in Sydney comes back as 2026-12-19T13:00:00 UTC), so dates must be
// converted to the local zone before the calendar date is taken.
package dates

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Layout is the calendar date format used everywhere in todo's output.
const Layout = "2006-01-02"

// graphLayout parses Graph's dateTime strings (7 fractional digits, no offset).
const graphLayout = "2006-01-02T15:04:05.9999999"

var relRe = regexp.MustCompile(`^\+(\d+)([dw])$`)

var weekdays = map[string]time.Weekday{
	"sun": time.Sunday, "sunday": time.Sunday,
	"mon": time.Monday, "monday": time.Monday,
	"tue": time.Tuesday, "tues": time.Tuesday, "tuesday": time.Tuesday,
	"wed": time.Wednesday, "wednesday": time.Wednesday,
	"thu": time.Thursday, "thur": time.Thursday, "thurs": time.Thursday, "thursday": time.Thursday,
	"fri": time.Friday, "friday": time.Friday,
	"sat": time.Saturday, "saturday": time.Saturday,
}

// Parse turns a user date into local midnight of that day. Accepted forms:
// today, tomorrow, yesterday, weekday names (the next such day, today included),
// +Nd / +Nw, and YYYY-MM-DD.
func Parse(s string, now time.Time) (time.Time, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	today := midnight(now)
	switch s {
	case "today":
		return today, nil
	case "tomorrow", "tmr", "tom":
		return today.AddDate(0, 0, 1), nil
	case "yesterday":
		return today.AddDate(0, 0, -1), nil
	}
	if wd, ok := weekdays[s]; ok {
		return today.AddDate(0, 0, (int(wd)-int(today.Weekday())+7)%7), nil
	}
	if m := relRe.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[1])
		if m[2] == "w" {
			n *= 7
		}
		return today.AddDate(0, 0, n), nil
	}
	if t, err := time.ParseInLocation(Layout, s, now.Location()); err == nil {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("unrecognised date %q (use today, tomorrow, mon..sun, +3d, +2w or YYYY-MM-DD)", s)
}

// Midnight returns the start of t's day in t's location.
func Midnight(t time.Time) time.Time { return midnight(t) }

func midnight(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// FromGraph converts a Graph dateTime/timeZone pair to an instant. Unknown zone
// names (Graph sometimes uses Windows names) are treated as UTC.
func FromGraph(dateTime, timeZone string) (time.Time, error) {
	loc := time.UTC
	if timeZone != "" && !strings.EqualFold(timeZone, "UTC") {
		if l, err := time.LoadLocation(timeZone); err == nil {
			loc = l
		}
	}
	return time.ParseInLocation(graphLayout, dateTime, loc)
}

// DateFromGraph returns the calendar date (YYYY-MM-DD) of a Graph dateTime as seen in loc.
func DateFromGraph(dateTime, timeZone string, loc *time.Location) (string, error) {
	t, err := FromGraph(dateTime, timeZone)
	if err != nil {
		return "", err
	}
	return t.In(loc).Format(Layout), nil
}

// Human formats a YYYY-MM-DD date relative to now: "today", "tomorrow",
// "Fri 26 Dec", or "Fri 26 Dec 2027" when not in the current year.
func Human(date string, now time.Time) string {
	t, err := time.ParseInLocation(Layout, date, now.Location())
	if err != nil {
		return date
	}
	today := midnight(now)
	switch DaysBetween(today, t) {
	case 0:
		return "today"
	case 1:
		return "tomorrow"
	case -1:
		return "yesterday"
	}
	if t.Year() != today.Year() {
		return t.Format("Mon 2 Jan 2006")
	}
	return t.Format("Mon 2 Jan")
}

// DaysBetween counts calendar days from a to b, ignoring time of day and DST.
func DaysBetween(a, b time.Time) int {
	ua := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, time.UTC)
	ub := time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.UTC)
	return int(ub.Sub(ua).Hours() / 24)
}
