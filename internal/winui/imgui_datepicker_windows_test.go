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

func TestDatePickerLunarGridUsesSolarWeekdays(t *testing.T) {
	// Lunar 2025 month 6 starts on 2025-06-25, a Wednesday (index 2).
	cells := datePickerLunarCells(2025, 6)
	offset := -1
	for i, cell := range cells {
		if cell.day != "" {
			offset = i
			break
		}
	}
	if offset != 2 {
		t.Fatalf("first lunar day is in column %d, want 2", offset)
	}
	if cells[2].day != "2025-06-25" || cells[2].lunarDay != 1 {
		t.Fatalf("first cell = %+v, want lunar 1 on 2025-06-25", cells[2])
	}
	for i, cell := range cells {
		if cell.day == "" {
			continue
		}
		if got := tasks.WeekdayIndex(cell.day.CalendarTime()); got != i%7 {
			t.Fatalf("lunar day %d (%s) is in column %d but is weekday index %d", cell.lunarDay, cell.day, i%7, got)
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

	lunar := &datePickerState{}
	lunar.showDay("2025-07-25") // Lunar leap sixth month, 2025.
	if lunar.lunarYear != 2025 || lunar.lunarMonth != -6 {
		t.Fatalf("lunar showDay set %d/%d", lunar.lunarYear, lunar.lunarMonth)
	}
	if !lunar.stepLunar(1, 0) || lunar.lunarYear != 2025 || lunar.lunarMonth != 7 {
		t.Fatalf("lunar next month = %d/%d", lunar.lunarYear, lunar.lunarMonth)
	}
	if !lunar.stepLunar(-1, 0) || lunar.lunarMonth != -6 {
		t.Fatalf("lunar previous month = %d/%d", lunar.lunarYear, lunar.lunarMonth)
	}
	// Stepping a year keeps the month number when the target year lacks the leap month.
	if !lunar.stepLunar(0, 1) || lunar.lunarYear != 2026 || lunar.lunarMonth != 6 {
		t.Fatalf("lunar next year = %d/%d", lunar.lunarYear, lunar.lunarMonth)
	}
	lunar.lunarYear, lunar.lunarMonth = pickerLastLunarYear, 12
	if lunar.lunarCanStep(1, 0) || lunar.lunarCanStep(0, 1) {
		t.Fatal("lunar picker stepped above 2100")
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

func TestDatePickerTitleNamesYearAndMonthOnce(t *testing.T) {
	st := &datePickerState{}
	st.showDay("2026-12-18")
	if got := st.title(); got != "2026 年 12 月" {
		t.Fatalf("solar title = %q, want 2026 年 12 月", got)
	}
	st.useLunar = true
	if got := st.title(); got != "农历 2026 年 · 冬月" {
		t.Fatalf("lunar title = %q, want 农历 2026 年 · 冬月", got)
	}
}
