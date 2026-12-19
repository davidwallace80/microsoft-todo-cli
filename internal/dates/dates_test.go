package dates

import (
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	syd, _ := time.LoadLocation("Australia/Sydney")
	now := time.Date(2026, 12, 19, 15, 30, 0, 0, syd) // a Saturday
	tests := map[string]string{
		"today":      "2026-12-19",
		"Tomorrow":   "2026-12-20",
		"yesterday":  "2026-12-18",
		"sat":        "2026-12-19", // today counts
		"sun":        "2026-12-20",
		"friday":     "2026-12-25",
		"+3d":        "2026-12-22",
		"+2w":        "2027-01-02",
		"2027-03-01": "2027-03-01",
	}
	for in, want := range tests {
		got, err := Parse(in, now)
		if err != nil {
			t.Errorf("%q: %v", in, err)
			continue
		}
		if got.Format(Layout) != want || got.Hour() != 0 || got.Location() != syd {
			t.Errorf("%q = %v, want %s local midnight", in, got, want)
		}
	}
	for _, bad := range []string{"", "soon", "2026-13-01", "+3m"} {
		if _, err := Parse(bad, now); err == nil {
			t.Errorf("%q: expected error", bad)
		}
	}
}

func TestDateFromGraph(t *testing.T) {
	syd, _ := time.LoadLocation("Australia/Sydney")
	tests := []struct{ dt, tz, want string }{
		{"2026-02-26T13:00:00.0000000", "UTC", "2026-02-27"}, // midnight AEDT stored as UTC
		{"2026-12-19T00:00:00.0000000", "UTC", "2026-12-19"},
		{"2026-12-20T00:00:00.0000000", "Australia/Sydney", "2026-12-20"},
		{"2026-12-20T00:00:00.0000000", "AUS Eastern Standard Time", "2026-12-20"}, // unknown → UTC
	}
	for _, tt := range tests {
		got, err := DateFromGraph(tt.dt, tt.tz, syd)
		if err != nil || got != tt.want {
			t.Errorf("%s %s = %q, %v; want %s", tt.dt, tt.tz, got, err, tt.want)
		}
	}
}

func TestHuman(t *testing.T) {
	syd, _ := time.LoadLocation("Australia/Sydney")
	now := time.Date(2026, 12, 19, 9, 0, 0, 0, syd)
	tests := map[string]string{
		"2026-12-19": "today",
		"2026-12-20": "tomorrow",
		"2026-12-18": "yesterday",
		"2026-12-25": "Fri 25 Dec",
		"2027-01-04": "Mon 4 Jan 2027",
	}
	for in, want := range tests {
		if got := Human(in, now); got != want {
			t.Errorf("%s = %q, want %q", in, got, want)
		}
	}
}

func TestHumanAcrossDST(t *testing.T) {
	syd, _ := time.LoadLocation("Australia/Sydney")
	// DST ends 2027-04-04 in Sydney: that day is 25 hours long.
	now := time.Date(2027, 4, 4, 0, 30, 0, 0, syd)
	if got := Human("2027-04-05", now); got != "tomorrow" {
		t.Errorf("got %q, want tomorrow", got)
	}
}

// zoneFromPath is used on Linux and macOS only, but is pure and testable anywhere.
func TestZoneFromPath(t *testing.T) {
	tests := map[string]string{
		"/usr/share/zoneinfo/Australia/Sydney":       "Australia/Sydney",
		"/usr/share/zoneinfo/posix/America/New_York": "America/New_York",
		"/var/db/timezone/zoneinfo/Europe/London":    "Europe/London",
		"/etc/localtime":                "",
		"/usr/share/zoneinfo/Not/AZone": "",
	}
	for in, want := range tests {
		if got := zoneFromPath(in); got != want {
			t.Errorf("%s = %q, want %q", in, got, want)
		}
	}
}

func TestLocalZoneNameFromTZ(t *testing.T) {
	t.Setenv("TZ", "Europe/Paris")
	if got := LocalZoneName(); got != "Europe/Paris" {
		t.Errorf("got %q", got)
	}
}

// Every supported OS should find a zone name without TZ set (CI runs this on
// Linux, macOS and Windows).
func TestLocalZoneNameFromOS(t *testing.T) {
	t.Setenv("TZ", "")
	if got := LocalZoneName(); got == "" {
		t.Error("could not determine the local time zone name")
	} else {
		t.Logf("local zone: %s", got)
	}
}
