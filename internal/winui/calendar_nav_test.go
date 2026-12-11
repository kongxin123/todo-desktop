package winui

import (
	"testing"
	"time"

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

func TestCalendarHeaderDatePartsUseTheSelectedDate(t *testing.T) {
	date := tasks.Day("2024-02-29").CalendarTime()
	parts := calendarHeaderDateParts(date)
	for i, want := range []struct {
		label string
		view  calendarView
	}{
		{"2024年", calendarYearView},
		{"2 月", calendarMonthView},
		{"29日", calendarDayView},
	} {
		if part := parts[i]; part.label != want.label || part.view != want.view {
			t.Errorf("header part %d = (%q, %v), want (%q, %v)", i, part.label, part.view, want.label, want.view)
		}
	}
}

func TestCalendarTodayReturnsToDayGrid(t *testing.T) {
	const today tasks.Day = "2026-12-11"
	for _, view := range []calendarView{calendarDayView, calendarMonthView, calendarYearView} {
		t.Run(view.labelKey(), func(t *testing.T) {
			v := &imguiView{a: &app{today: today, day: "2024-02-29"}, calendarView: view, wheelAccum: 0.5}
			v.goToCalendarToday()
			if v.calendarView != calendarDayView || v.a.day != today {
				t.Fatalf("Today left view=%v, day=%s; want the day grid with %s selected", v.calendarView, v.a.day, today)
			}
			if v.wheelAccum != 0 {
				t.Fatal("Today carried a partial wheel notch into the day grid")
			}
		})
	}
}

func TestCalendarDrillsDownFromYearToMonthToDayGrid(t *testing.T) {
	v := &imguiView{a: &app{day: "2026-01-31"}}
	v.showCalendarView(calendarYearView, v.a.day)
	v.chooseCalendarYear(2024)
	if v.calendarView != calendarMonthView || v.a.day != "2024-01-31" {
		t.Fatalf("selecting 2024 left view=%v, day=%s; want the months of 2024", v.calendarView, v.a.day)
	}
	v.chooseCalendarMonth(time.February)
	if v.calendarView != calendarDayView || v.a.day != "2024-02-29" {
		t.Fatalf("selecting February left view=%v, day=%s; want the last day of February 2024 in the day grid", v.calendarView, v.a.day)
	}
}

func TestCalendarPagingMatchesCurrentView(t *testing.T) {
	for _, test := range []struct {
		view calendarView
		from tasks.Day
		dir  int
		want tasks.Day
	}{
		{calendarDayView, "2026-12-11", 1, "2027-01-11"},
		{calendarMonthView, "2026-12-11", 1, "2027-12-11"},
		{calendarYearView, "2026-12-11", 1, "2036-12-11"},
		{calendarYearView, "2026-12-11", -1, "2016-12-11"},
		{calendarYearView, "1906-12-11", -1, ""},
		{calendarYearView, "9996-12-11", 1, ""},
	} {
		if got := test.view.adjacentPage(test.from, test.dir); got != test.want {
			t.Errorf("%s: paging from %s in direction %d reached %q, want %q", test.view.labelKey(), test.from, test.dir, got, test.want)
		}
	}
}

func TestShiftDayKeepsEmptyDayEmpty(t *testing.T) {
	if got := shiftDay("", 1, 0); got != "" {
		t.Fatalf("shiftDay of an empty day = %q, want empty", got)
	}
}
