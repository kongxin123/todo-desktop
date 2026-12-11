package winui

import (
	"testing"

	"todo-desktop/internal/tasks"
)

func TestShiftDayKeepsDayNumberWhenPossible(t *testing.T) {
	for _, test := range []struct {
		from          tasks.Day
		months, years int
		want          tasks.Day
	}{
		{"2026-12-11", 1, 0, "2027-01-11"},
		{"2026-01-31", 1, 0, "2026-02-28"}, // short month clamps to its last day
		{"2024-01-31", 1, 0, "2024-02-29"}, // leap year keeps 29 February
		{"2026-03-31", -1, 0, "2026-02-28"},
		{"2026-12-11", 0, 1, "2027-12-11"},
		{"2024-02-29", 0, 1, "2025-02-28"}, // non-leap year clamps 29 February
		{"2026-12-11", -1, 0, "2026-11-11"},
		{"2026-12-11", 0, -1, "2025-12-11"},
	} {
		if got := shiftDay(test.from, test.months, test.years); got != test.want {
			t.Fatalf("shiftDay(%s, %d months, %d years) = %s, want %s",
				test.from, test.months, test.years, got, test.want)
		}
	}
}

func TestShiftDayKeepsEmptyDayEmpty(t *testing.T) {
	if got := shiftDay("", 1, 0); got != "" {
		t.Fatalf("shiftDay of an empty day = %q, want empty", got)
	}
}
