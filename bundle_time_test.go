package main

import (
	"testing"
	"time"
)

// A date alone means the end of that day by the calendar, also on the days
// the clock changes (25 hours in October, 23 in March).
func TestParseLocalTimeEndOfDayDST(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Belgrade")
	if err != nil {
		t.Skip("no time zone data")
	}
	old := time.Local
	time.Local = loc
	defer func() { time.Local = old }()
	for _, in := range []string{"2026-10-25", "2027-03-28", "2026-11-17", "25.10.2026."} {
		got, ok := parseLocalTime(in)
		if !ok {
			t.Fatalf("%s: not parsed", in)
		}
		if got.Hour() != 23 || got.Minute() != 59 || got.Second() != 59 {
			t.Errorf("%s: end of day is %s, want 23:59:59", in, got.Format("2006-01-02 15:04:05 MST"))
		}
	}
}
