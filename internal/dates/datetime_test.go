package dates

import (
	"testing"
	"time"
)

func TestParseDateTime(t *testing.T) {
	syd, _ := time.LoadLocation("Australia/Sydney")
	now := time.Date(2026, 12, 19, 15, 30, 0, 0, syd) // Saturday 3:30pm
	tests := map[string]string{
		"9am":              "2026-12-20 09:00", // passed today, so tomorrow
		"5pm":              "2026-12-19 17:00",
		"17:45":            "2026-12-19 17:45",
		"9:30 PM":          "2026-12-19 21:30",
		"12am":             "2026-12-20 00:00",
		"12pm":             "2026-12-20 12:00",
		"tomorrow 9am":     "2026-12-20 09:00",
		"9am tomorrow":     "2026-12-20 09:00",
		"tomorrow 9 am":    "2026-12-20 09:00",
		"fri 14:30":        "2026-12-25 14:30",
		"today 8am":        "2026-12-19 08:00", // explicit date: kept even if past
		"+30m":             "2026-12-19 16:00",
		"+2h":              "2026-12-19 17:30",
		"2026-12-21 09:00": "2026-12-21 09:00",
		"2026-12-21T9:05":  "2026-12-21 09:05",
		"+1d 7am":          "2026-12-20 07:00",
	}
	for in, want := range tests {
		got, err := ParseDateTime(in, now)
		if err != nil {
			t.Errorf("%q: %v", in, err)
			continue
		}
		if got.Format("2006-01-02 15:04") != want {
			t.Errorf("%q = %s, want %s", in, got.Format("2006-01-02 15:04"), want)
		}
	}
	for _, bad := range []string{"", "9", "tomorrow", "25:00", "13pm", "soon 9am", "9am 10am", "+3d"} {
		if got, err := ParseDateTime(bad, now); err == nil {
			t.Errorf("%q: expected error, got %v", bad, got)
		}
	}
}

func TestGraphInstant(t *testing.T) {
	syd, _ := time.LoadLocation("Australia/Sydney")
	dt, tz := GraphInstant(time.Date(2026, 12, 21, 9, 0, 0, 0, syd))
	if dt != "2026-12-20T22:00:00" || tz != "UTC" {
		t.Errorf("got %s %s", dt, tz)
	}
}
