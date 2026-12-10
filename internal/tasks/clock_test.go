package tasks_test

import (
	"testing"

	"todo-desktop/internal/tasks"
)

func TestParseClockAcceptsOnlyCanonical24HourTimes(t *testing.T) {
	for _, want := range []string{"00:00", "09:05", "16:30", "23:59"} {
		if got, ok := tasks.ParseClock(want); !ok || got != want {
			t.Errorf("ParseClock(%q) = %q, %v; want the same value", want, got, ok)
		}
	}
	for _, bad := range []string{"", "9:05", "24:00", "23:60", "16:3", "16:30:00", " 16:30", "16：30", "16.30", "abc"} {
		if got, ok := tasks.ParseClock(bad); ok || got != "" {
			t.Errorf("ParseClock(%q) accepted an invalid time as %q", bad, got)
		}
	}
}
