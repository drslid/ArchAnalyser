package store

import (
	"testing"
	"time"
)

func TestNextRun(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	cases := []struct {
		freq    string
		weekday int
		hour    int
		tz      string
		after   string
		want    string
	}{
		{"daily", 0, 6, "UTC", "2026-11-27T05:59:00Z", "2026-11-27T06:00:00Z"},
		{"daily", 0, 6, "UTC", "2026-11-27T06:00:00Z", "2026-11-28T06:00:00Z"},  // strictly after
		{"weekly", 1, 6, "UTC", "2026-11-27T10:00:00Z", "2026-11-30T06:00:00Z"}, // Friday -> Monday
		{"weekly", 5, 6, "UTC", "2026-11-27T10:00:00Z", "2026-12-04T06:00:00Z"}, // same weekday, hour passed
		{"daily", 0, 6, "Europe/Paris", "2026-11-27T04:00:00Z", "2026-11-27T05:00:00Z"},
		{"daily", 0, 6, "Europe/Paris", "2026-07-01T03:00:00Z", "2026-07-01T04:00:00Z"}, // summer time
		{"daily", 0, 2, "Europe/Paris", "2026-03-28T12:00:00Z", "2026-03-29T01:00:00Z"}, // 02:00 skipped: 03:00 CEST
		{"daily", 0, 6, "Not/AZone", "2026-11-27T05:00:00Z", "2026-11-27T06:00:00Z"},    // unknown: UTC
	}
	for _, c := range cases {
		got := NextRun(c.freq, c.weekday, c.hour, c.tz, at(c.after))
		if !got.Equal(at(c.want)) {
			t.Errorf("%s %d %02d:00 %s after %s: %s, want %s", c.freq, c.weekday, c.hour, c.tz, c.after, got.Format(time.RFC3339), c.want)
		}
	}
}
