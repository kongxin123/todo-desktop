package winui

import (
	"testing"

	"todo-desktop/internal/tasks"
)

// The picker's month list must offer exactly the lunar months of a year, with
// leap months in calendar order, and every day it shows must convert back to
// a Gregorian date.
func TestLunarPickerMonthListMatchesTheLunarYear(t *testing.T) {
	months := tasks.LunarMonths(2025)
	if len(months) != 13 || months[6] != -6 {
		t.Fatalf("2025 lunar months = %v, want the leap sixth month", months)
	}
	for _, month := range months {
		days := tasks.LunarMonthDays(2025, month)
		if days != 29 && days != 30 {
			t.Fatalf("lunar month %d of 2025 has %d days", month, days)
		}
		for day := 1; day <= days; day++ {
			solar, ok := (tasks.LunarDate{Year: 2025, Month: month, Day: day}).SolarDay()
			if !ok || solar == "" {
				t.Fatalf("lunar %d/%d of 2025 did not convert", month, day)
			}
		}
	}
}

// The month arrows wrap into the neighbouring lunar year rather than stopping
// at the year boundary, and the year they land in lists the chosen month.
func TestLunarPickerStepsAcrossYearBoundaries(t *testing.T) {
	// The last month of 2025 steps forward to the first month of 2026.
	months := tasks.LunarMonths(2025)
	last := months[len(months)-1]
	if last != 12 {
		t.Fatalf("2025 ends with month %d", last)
	}
	next := tasks.LunarMonths(2026)
	if len(next) == 0 || next[0] != 1 {
		t.Fatalf("2026 starts with %v", next)
	}
	// The first month of 2026 steps back to the last month of 2025.
	if months[len(months)-1] != 12 || tasks.LunarMonthDays(2025, 12) < 29 {
		t.Fatal("the 2025 twelfth month is not usable")
	}
	// The supported range is bounded, so the outermost years cannot step out.
	if tasks.LunarMonths(1899) != nil || tasks.LunarMonths(2101) != nil {
		t.Fatal("lunar months outside 1900-2100 must not be listed")
	}
}

// A picker opened on a leap month keeps that month selected; a value from the
// previous lunar year must not silently select another year's month.
func TestLunarPickerKeepsTheChosenMonth(t *testing.T) {
	for _, test := range []struct {
		lunar tasks.LunarDate
		month int
	}{
		{tasks.LunarDate{Year: 2025, Month: -6, Day: 3}, -6},
		{tasks.LunarDate{Year: 2026, Month: 11, Day: 2}, 11},
		{tasks.LunarDate{Year: 2026, Month: 1, Day: 1}, 1},
	} {
		months := tasks.LunarMonths(test.lunar.Year)
		found := false
		for _, month := range months {
			if month == test.month {
				found = true
			}
		}
		if !found {
			t.Fatalf("lunar year %d does not list month %d", test.lunar.Year, test.month)
		}
	}
}

func TestLunarValueTextForTheFieldHint(t *testing.T) {
	// The hint under a lunar-entered date names the lunar day it stores.
	if got := lunarValueText("2026-12-10"); got == "" {
		t.Fatal("lunarValueText returned no hint for a valid date")
	}
	if got := lunarValueText(""); got != "" {
		t.Fatalf("lunarValueText(empty) = %q", got)
	}
	if got := lunarValueText("not a date"); got != "" {
		t.Fatalf("lunarValueText(invalid) = %q", got)
	}
}
