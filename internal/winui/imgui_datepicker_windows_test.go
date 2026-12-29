package winui

import (
	"testing"
	"time"

	"todo-desktop/internal/tasks"
)

// Every row of the picker grid must line up with the Monday-first weekday
// header, and every day of the month must be present exactly once.
func TestDatePickerSolarGridAlignsWithWeekdays(t *testing.T) {
	cells := datePickerSolarCells(2026, time.December)
	// 2026-12-01 is a Tuesday (weekday index 1), so it sits in column 1.
	if cells[1].day != "2026-12-01" || !cells[1].inMonth {
		t.Fatalf("2026-12-01 is at %+v, want column 1", cells[1])
	}
	seen := map[tasks.Day]bool{}
	for i, cell := range cells {
		if cell.day == "" {
			continue
		}
		if seen[cell.day] {
			t.Fatalf("date %s appears twice", cell.day)
		}
		seen[cell.day] = true
		date := cell.day.CalendarTime()
		if got := tasks.WeekdayIndex(date); got != i%7 {
			t.Fatalf("%s is in column %d but is weekday index %d", cell.day, i%7, got)
		}
	}
	for day := 1; day <= 31; day++ {
		date := tasks.DayOf(time.Date(2026, time.December, day, 0, 0, 0, 0, time.UTC))
		if !seen[date] {
			t.Fatalf("December %d is missing from the grid", day)
		}
	}
}

func TestDatePickerStepsMonthsAndYears(t *testing.T) {
	st := &datePickerState{}
	st.showDay("2026-12-10")
	if st.solarYear != 2026 || st.solarMonth != time.December {
		t.Fatalf("showDay set %d/%d", st.solarYear, st.solarMonth)
	}
	if !st.stepSolar(1, 0) || st.solarYear != 2027 || st.solarMonth != time.January {
		t.Fatalf("next month = %d/%d", st.solarYear, st.solarMonth)
	}
	if !st.stepSolar(-1, -1) || st.solarYear != 2025 || st.solarMonth != time.December {
		t.Fatalf("previous year = %d/%d", st.solarYear, st.solarMonth)
	}
	st.solarYear, st.solarMonth = pickerFirstYear, time.January
	if st.solarCanStep(-1, 0) || st.solarCanStep(0, -1) {
		t.Fatal("solar picker stepped below 1900")
	}
	st.solarYear, st.solarMonth = pickerLastSolarYear, time.December
	if st.solarCanStep(1, 0) || st.solarCanStep(0, 1) {
		t.Fatal("solar picker stepped above 9999")
	}
}

func TestPickerWeekdayInWeekPicksRequestedColumn(t *testing.T) {
	// 2026-12-10 is a Thursday (index 3); Monday of that week is 12-07.
	if got := pickerWeekdayInWeek("2026-12-10", 0); got != "2026-12-07" {
		t.Fatalf("Monday = %s, want 2026-12-07", got)
	}
	if got := pickerWeekdayInWeek("2026-12-10", 6); got != "2026-12-13" {
		t.Fatalf("Sunday = %s, want 2026-12-13", got)
	}
	if got := pickerWeekdayInWeek("2026-12-10", 3); got != "2026-12-10" {
		t.Fatalf("Thursday = %s, want 2026-12-10", got)
	}
}

func TestDatePickerTitleNamesGregorianMonth(t *testing.T) {
	st := &datePickerState{}
	st.showDay("2026-12-18")
	if got := st.title(); got != "2026 年 12 月" {
		t.Fatalf("Gregorian title = %q, want 2026 年 12 月", got)
	}
}

func TestDatePickerViewStateAndYearPaging(t *testing.T) {
	st := &datePickerState{}
	st.showDay("2026-12-18")
	if st.view != datePickerDayView {
		t.Fatalf("default view = %d, want day", st.view)
	}
	st.setView(datePickerMonthView)
	if st.view != datePickerMonthView {
		t.Fatalf("setView month = %d", st.view)
	}
	st.setView(datePickerYearView)
	if st.view != datePickerYearView || st.yearPageStart() != 2020 {
		t.Fatalf("year view = %d page %d, want page 2020", st.view, st.yearPageStart())
	}
	if !st.stepYearPage(1) || st.solarYear != 2032 || st.yearPageStart() != 2032 {
		t.Fatalf("next year page = %d page %d", st.solarYear, st.yearPageStart())
	}
	if !st.stepYearPage(-1) || st.solarYear != 2020 {
		t.Fatalf("previous year page = %d", st.solarYear)
	}
	st.solarYear = pickerFirstYear
	if st.yearPageCanStep(-1) || st.yearPageStart() != 1900 {
		t.Fatalf("first year page = %d canPrev=%t", st.yearPageStart(), st.yearPageCanStep(-1))
	}
	st.solarYear = pickerLastSolarYear
	if st.yearPageCanStep(1) {
		t.Fatalf("last year page can step forward from %d", st.yearPageStart())
	}
	st.setView(datePickerView(9))
	if st.view != datePickerYearView {
		t.Fatalf("invalid view changed view to %d", st.view)
	}
}
