package seed

import (
	"testing"
	"time"
)

func TestSeedLeaseDates(t *testing.T) {
	for _, today := range []time.Time{
		time.Date(2026, time.December, 12, 12, 0, 0, 0, time.UTC),
		time.Date(2028, time.February, 29, 12, 0, 0, 0, time.UTC),
	} {
		expired, expiring, active := 0, 0, 0
		for i := 0; i < 10; i++ {
			startText, endText := seedLeaseDates(today, i, 24)
			start, err := time.Parse(time.DateOnly, startText)
			if err != nil {
				t.Fatal(err)
			}
			end, err := time.Parse(time.DateOnly, endText)
			if err != nil {
				t.Fatal(err)
			}
			date := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
			if !start.Before(date) || !start.Before(end) {
				t.Fatalf("invalid lease dates: %s to %s", startText, endText)
			}
			days := int(end.Sub(date).Hours() / 24)
			switch {
			case days < 0:
				expired++
			case days <= 30:
				expiring++
			default:
				active++
			}
		}
		if expired != 2 || expiring != 2 || active != 6 {
			t.Fatalf("unexpected mix: expired=%d expiring=%d active=%d", expired, expiring, active)
		}
	}
}
