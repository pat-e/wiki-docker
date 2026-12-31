package backup

import (
	"testing"
	"time"
)

func TestDuePeriods(t *testing.T) {
	// Friday January 1st still belongs to the previous ISO year.
	now := time.Date(2027, 1, 1, 3, 10, 0, 0, time.FixedZone("CET", 3600))
	for schedule, want := range map[string]string{"off": "", "daily": "2027-01-01", "weekly": "2026-W53", "monthly": "2027-01"} {
		t.Run(schedule, func(t *testing.T) {
			b := BackupSettings{Schedule: schedule, Time: "03:10", Weekday: 5, Monthday: 1}
			if got := b.due(now, ""); got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
			if b.due(now.Add(-time.Second), "") != "" || b.due(now.Add(time.Hour), want) != "" {
				t.Fatal("early or duplicate run")
			}
			if schedule != "daily" && b.due(now.AddDate(0, 0, 1), "") != "" {
				t.Fatal("wrong day")
			}
		})
	}
}
