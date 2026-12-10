package tasks_test

import (
	"testing"

	"todo-desktop/internal/tasks"
)

func TestDayMarkLunarAndWorkday(t *testing.T) {
	for _, test := range []struct {
		day      tasks.Day
		lunar    string
		festival string
		holiday  string
		workday  tasks.WorkdayKind
	}{
		// A plain Thursday: lunar date only, no arrangement.
		{"2026-12-10", "冬月初二", "", "", tasks.WorkdayNone},
		// Spring Festival 2026: 初一 is a holiday, and the day is a rest day.
		{"2026-02-17", "正月初一", "春节", "春节", tasks.WorkdayRest},
		// The adjusted Saturday before the festival is a workday; it is also
		// Valentine's Day on the solar calendar.
		{"2026-02-14", "腊月廿七", "情人节", "春节", tasks.WorkdayShift},
		// A plain weekend without a holiday is a rest day but has no name.
		{"2026-12-12", "冬月初四", "", "", tasks.WorkdayRest},
		// Solar terms come from the lunar library.
		{"2026-12-22", "冬月十四", "冬至", "", tasks.WorkdayNone},
	} {
		mark := test.day.Mark()
		if mark.Lunar != test.lunar || mark.Festival != test.festival || mark.Holiday != test.holiday || mark.Workday != test.workday {
			t.Fatalf("%s mark = %+v, want lunar=%q festival=%q holiday=%q workday=%d",
				test.day, mark, test.lunar, test.festival, test.holiday, test.workday)
		}
	}
}

func TestDayMarkLunarLabel(t *testing.T) {
	for _, test := range []struct {
		day   tasks.Day
		label string
	}{
		{"2026-02-17", "正月"}, // first day of a lunar month
		{"2026-12-10", "初二"}, // ordinary lunar day
		{"2026-12-22", "十四"},
	} {
		if got := test.day.Mark().LunarLabel(); got != test.label {
			t.Fatalf("%s lunar label = %q, want %q", test.day, got, test.label)
		}
	}
	if got := tasks.Day("").Mark(); got != (tasks.DayMark{}) {
		t.Fatalf("empty day mark = %+v", got)
	}
}
