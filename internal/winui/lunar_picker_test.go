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

func TestLunarPickerYearBounds(t *testing.T) {
	for _, year := range []int{pickerFirstYear, pickerLastLunarYear} {
		if len(tasks.LunarMonths(year)) < 12 {
			t.Fatalf("picker year %d has no usable lunar months", year)
		}
	}
	if tasks.LunarMonths(pickerFirstYear-1) != nil || tasks.LunarMonths(pickerLastLunarYear+1) != nil {
		t.Fatal("the picker's year range differs from the supported lunar years")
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
