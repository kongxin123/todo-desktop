package tasks_test

import (
	"testing"

	"todo-desktop/internal/tasks"
)

func TestLunarOfKnownFestivals(t *testing.T) {
	for _, test := range []struct {
		day   tasks.Day
		lunar tasks.LunarDate
	}{
		// Spring Festival falls on lunar 1/1; Mid-Autumn on 8/15.
		{"2024-02-10", tasks.LunarDate{Year: 2024, Month: 1, Day: 1}},
		{"2025-01-29", tasks.LunarDate{Year: 2025, Month: 1, Day: 1}},
		{"2026-02-17", tasks.LunarDate{Year: 2026, Month: 1, Day: 1}},
		{"2026-09-25", tasks.LunarDate{Year: 2026, Month: 8, Day: 15}},
		// 2025 has a leap sixth month.
		{"2025-07-25", tasks.LunarDate{Year: 2025, Month: -6, Day: 1}},
		{"2026-12-10", tasks.LunarDate{Year: 2026, Month: 11, Day: 2}},
	} {
		got, ok := tasks.LunarOf(test.day)
		if !ok || got != test.lunar {
			t.Errorf("LunarOf(%s) = %+v, %t, want %+v", test.day, got, ok, test.lunar)
		}
	}
}

func TestLunarDateConvertsBackToSolar(t *testing.T) {
	// The last supported lunar year continues into the Gregorian year 2101.
	for _, day := range []tasks.Day{"1900-01-31", "2024-02-10", "2025-07-25", "2026-12-10", "2027-02-06", "2101-01-01"} {
		lunar, ok := tasks.LunarOf(day)
		if !ok {
			t.Fatalf("LunarOf(%s) failed", day)
		}
		if got, ok := lunar.SolarDay(); !ok || got != day {
			t.Errorf("%s (%s) converted back to %s, %t", day, lunar, got, ok)
		}
	}
}

func TestLunarDateRejectsDaysThatDoNotExist(t *testing.T) {
	// 2025's twelfth month has 29 days, so day 30 does not exist.
	if _, ok := (tasks.LunarDate{Year: 2025, Month: 12, Day: 30}).SolarDay(); ok {
		t.Fatal("accepted day 30 of a 29-day lunar month")
	}
	for _, lunar := range []tasks.LunarDate{
		{Year: 1899, Month: 1, Day: 1},
		{Year: 2101, Month: 1, Day: 1},
		{Year: 2026, Month: 0, Day: 1},
		{Year: 2026, Month: 13, Day: 1},
		{Year: 2026, Month: 1, Day: 0},
		{Year: 2026, Month: 1, Day: 31},
		{Year: 2026, Month: -6, Day: 1}, // no leap sixth month in 2026
	} {
		if day, ok := lunar.SolarDay(); ok {
			t.Errorf("LunarDate(%+v) accepted as %s", lunar, day)
		}
	}
}

func TestLunarMonthsListLeapMonth(t *testing.T) {
	months := tasks.LunarMonths(2025)
	want := []int{1, 2, 3, 4, 5, 6, -6, 7, 8, 9, 10, 11, 12}
	if len(months) != len(want) {
		t.Fatalf("LunarMonths(2025) = %v", months)
	}
	for i := range want {
		if months[i] != want[i] {
			t.Fatalf("LunarMonths(2025) = %v, want %v", months, want)
		}
	}
	if months := tasks.LunarMonths(2026); len(months) != 12 {
		t.Fatalf("LunarMonths(2026) = %v, want twelve months without a leap month", months)
	}
	if tasks.LunarMonths(1899) != nil || tasks.LunarMonths(2101) != nil {
		t.Fatal("listed months outside the supported range")
	}
}

func TestLunarMonthDays(t *testing.T) {
	if days := tasks.LunarMonthDays(2025, 6); days != 30 {
		t.Fatalf("LunarMonthDays(2025, 6) = %d, want 30", days)
	}
	if days := tasks.LunarMonthDays(2025, -6); days != 29 {
		t.Fatalf("LunarMonthDays(2025, -6) = %d, want 29", days)
	}
	if days := tasks.LunarMonthDays(2025, 12); days != 29 {
		t.Fatalf("LunarMonthDays(2025, 12) = %d, want 29", days)
	}
	if days := tasks.LunarMonthDays(2026, -6); days != 0 {
		t.Fatalf("LunarMonthDays(2026, -6) = %d, want 0 for a missing leap month", days)
	}
}

func TestLunarNames(t *testing.T) {
	for _, test := range []struct {
		lunar tasks.LunarDate
		text  string
	}{
		{tasks.LunarDate{Year: 2026, Month: 1, Day: 1}, "正月初一"},
		{tasks.LunarDate{Year: 2026, Month: 11, Day: 2}, "冬月初二"},
		{tasks.LunarDate{Year: 2025, Month: -6, Day: 1}, "闰六月初一"},
		{tasks.LunarDate{Year: 2026, Month: 12, Day: 30}, "腊月三十"},
		{tasks.LunarDate{Year: 2026, Month: 10, Day: 21}, "十月廿一"},
	} {
		if got := test.lunar.String(); got != test.text {
			t.Errorf("%+v = %q, want %q", test.lunar, got, test.text)
		}
	}
	if tasks.LunarMonthName(0) != "" || tasks.LunarMonthName(13) != "" || tasks.LunarDayName(0) != "" || tasks.LunarDayName(31) != "" {
		t.Fatal("named an invalid lunar month or day")
	}
}

func TestLunarOfRejectsOutOfRangeDates(t *testing.T) {
	for _, day := range []tasks.Day{"", "1899-12-31", "1900-01-01", "2101-12-31", "2026-02-30"} {
		if lunar, ok := tasks.LunarOf(day); ok {
			t.Errorf("LunarOf(%s) = %+v", day, lunar)
		}
	}
}
