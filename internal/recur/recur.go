// Package recur turns --repeat specs like "weekly" or "every 2 days" into
// Graph recurrence patterns, and describes patterns in words.
package recur

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/davidwallace80/microsoft-todo-cli/internal/graph"
)

var everyRe = regexp.MustCompile(`^every\s+(\d+\s+)?(day|week|month|year)s?$`)

var dayNames = map[string]time.Weekday{
	"sun": time.Sunday, "sunday": time.Sunday,
	"mon": time.Monday, "monday": time.Monday,
	"tue": time.Tuesday, "tues": time.Tuesday, "tuesday": time.Tuesday,
	"wed": time.Wednesday, "wednesday": time.Wednesday,
	"thu": time.Thursday, "thur": time.Thursday, "thurs": time.Thursday, "thursday": time.Thursday,
	"fri": time.Friday, "friday": time.Friday,
	"sat": time.Saturday, "saturday": time.Saturday,
}

// Spec is a parsed --repeat value, before it is anchored to a due date.
type Spec struct {
	Unit     string         // day | week | month | year
	Interval int            // every N units
	Days     []time.Weekday // for weekly: specific days (empty = the due date's weekday)
}

// Help lists the accepted forms, for flag help and errors.
const Help = "daily, weekdays, weekly, fortnightly, monthly, yearly, every N days/weeks/months/years, or days like mon,thu"

// Parse reads a --repeat value.
func Parse(s string) (Spec, error) {
	in := strings.ToLower(strings.Join(strings.Fields(s), " "))
	switch in {
	case "daily", "every day":
		return Spec{Unit: "day", Interval: 1}, nil
	case "weekdays", "every weekday":
		return Spec{Unit: "week", Interval: 1, Days: []time.Weekday{1, 2, 3, 4, 5}}, nil
	case "weekly", "every week":
		return Spec{Unit: "week", Interval: 1}, nil
	case "fortnightly", "biweekly":
		return Spec{Unit: "week", Interval: 2}, nil
	case "monthly", "every month":
		return Spec{Unit: "month", Interval: 1}, nil
	case "yearly", "annually", "every year":
		return Spec{Unit: "year", Interval: 1}, nil
	}
	if m := everyRe.FindStringSubmatch(in); m != nil {
		n := 1
		if m[1] != "" {
			n, _ = strconv.Atoi(strings.TrimSpace(m[1]))
		}
		if n < 1 || n > 99 {
			return Spec{}, fmt.Errorf("repeat interval must be 1-99")
		}
		return Spec{Unit: m[2], Interval: n}, nil
	}
	// A set of weekdays: "mon,thu", "every mon and thu", "tue wed".
	words := strings.FieldsFunc(strings.TrimPrefix(in, "every "), func(r rune) bool { return r == ',' || r == ' ' })
	var days []time.Weekday
	seen := map[time.Weekday]bool{}
	for _, w := range words {
		if w == "and" {
			continue
		}
		d, ok := dayNames[w]
		if !ok {
			return Spec{}, fmt.Errorf("unrecognised repeat %q (use %s)", s, Help)
		}
		if !seen[d] {
			seen[d] = true
			days = append(days, d)
		}
	}
	if len(days) == 0 {
		return Spec{}, fmt.Errorf("unrecognised repeat %q (use %s)", s, Help)
	}
	return Spec{Unit: "week", Interval: 1, Days: days}, nil
}

// FirstDue returns the first due date on or after from that fits the spec:
// for specific weekdays, the next such day; otherwise from itself.
func (s Spec) FirstDue(from time.Time) time.Time {
	if s.Unit != "week" || len(s.Days) == 0 {
		return from
	}
	for i := 0; i < 7; i++ {
		d := from.AddDate(0, 0, i)
		for _, wd := range s.Days {
			if d.Weekday() == wd {
				return d
			}
		}
	}
	return from
}

// Recurrence anchors the spec to a due date and builds the Graph pattern.
func (s Spec) Recurrence(due time.Time) *graph.Recurrence {
	p := graph.RecurrencePattern{Interval: s.Interval}
	switch s.Unit {
	case "day":
		p.Type = "daily"
	case "week":
		p.Type = "weekly"
		p.FirstDayOfWeek = "sunday"
		days := s.Days
		if len(days) == 0 {
			days = []time.Weekday{due.Weekday()}
		}
		for _, d := range days {
			p.DaysOfWeek = append(p.DaysOfWeek, strings.ToLower(d.String()))
		}
	case "month":
		p.Type = "absoluteMonthly"
		p.DayOfMonth = due.Day()
	case "year":
		p.Type = "absoluteYearly"
		p.DayOfMonth = due.Day()
		p.Month = int(due.Month())
	}
	return &graph.Recurrence{
		Pattern: p,
		Range:   graph.RecurrenceRange{Type: "noEnd", StartDate: due.Format("2006-01-02")},
	}
}

// Describe puts a Graph recurrence into words: "weekly on Mon, Thu",
// "every 2 days", "monthly on day 21", "yearly on 21 Dec".
func Describe(r *graph.Recurrence) string {
	if r == nil {
		return ""
	}
	p := r.Pattern
	n := p.Interval
	if n < 1 {
		n = 1
	}
	every := func(unit, single string) string {
		if n == 1 {
			return single
		}
		return fmt.Sprintf("every %d %ss", n, unit)
	}
	switch p.Type {
	case "daily":
		return every("day", "daily")
	case "weekly":
		if n == 1 && isWeekdays(p.DaysOfWeek) {
			return "weekdays"
		}
		base := every("week", "weekly")
		if n == 2 {
			base = "fortnightly"
		}
		if len(p.DaysOfWeek) == 0 {
			return base
		}
		short := make([]string, len(p.DaysOfWeek))
		for i, d := range p.DaysOfWeek {
			if len(d) >= 3 {
				short[i] = strings.ToUpper(d[:1]) + d[1:3]
			}
		}
		return base + " on " + strings.Join(short, ", ")
	case "absoluteMonthly":
		return every("month", "monthly") + fmt.Sprintf(" on day %d", p.DayOfMonth)
	case "absoluteYearly":
		if p.Month >= 1 && p.Month <= 12 {
			return every("year", "yearly") + fmt.Sprintf(" on %d %s", p.DayOfMonth, time.Month(p.Month).String()[:3])
		}
		return every("year", "yearly")
	case "relativeMonthly":
		return every("month", "monthly") + fmt.Sprintf(" on the %s %s", p.Index, strings.Join(p.DaysOfWeek, "/"))
	case "relativeYearly":
		return every("year", "yearly")
	}
	return p.Type
}

func isWeekdays(days []string) bool {
	if len(days) != 5 {
		return false
	}
	want := map[string]bool{"monday": true, "tuesday": true, "wednesday": true, "thursday": true, "friday": true}
	for _, d := range days {
		if !want[d] {
			return false
		}
	}
	return true
}
