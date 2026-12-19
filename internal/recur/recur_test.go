package recur

import (
	"testing"
	"time"
)

func TestParseAndDescribe(t *testing.T) {
	due := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC) // a Monday
	tests := map[string]string{
		"daily":             "daily",
		"Every day":         "daily",
		"weekdays":          "weekdays",
		"weekly":            "weekly on Mon",
		"fortnightly":       "fortnightly on Mon",
		"monthly":           "monthly on day 21",
		"yearly":            "yearly on 21 Dec",
		"every 3 days":      "every 3 days",
		"every 2 weeks":     "fortnightly on Mon",
		"every 3 weeks":     "every 3 weeks on Mon",
		"every 6 months":    "every 6 months on day 21",
		"mon,thu":           "weekly on Mon, Thu",
		"every tue and fri": "weekly on Tue, Fri",
		"sat sun":           "weekly on Sat, Sun",
		"mon, mon, wed":     "weekly on Mon, Wed",
	}
	for in, want := range tests {
		s, err := Parse(in)
		if err != nil {
			t.Errorf("%q: %v", in, err)
			continue
		}
		if got := Describe(s.Recurrence(s.FirstDue(due))); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
	for _, bad := range []string{"", "sometimes", "every 0 days", "every 100 days", "mon,someday", "every"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("%q: expected error", bad)
		}
	}
}

func TestRecurrenceShape(t *testing.T) {
	due := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	s, _ := Parse("yearly")
	r := s.Recurrence(due)
	if r.Pattern.Type != "absoluteYearly" || r.Pattern.Month != 12 || r.Pattern.DayOfMonth != 21 ||
		r.Range.Type != "noEnd" || r.Range.StartDate != "2026-12-21" {
		t.Errorf("got %+v", r)
	}
}

func TestFirstDue(t *testing.T) {
	sat := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	s, _ := Parse("weekdays")
	if got := s.FirstDue(sat); got.Weekday() != time.Monday || got.Day() != 21 {
		t.Errorf("weekdays from Saturday = %v", got)
	}
	s, _ = Parse("daily")
	if got := s.FirstDue(sat); !got.Equal(sat) {
		t.Errorf("daily = %v", got)
	}
}
