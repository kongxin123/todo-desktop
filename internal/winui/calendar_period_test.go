//go:build cgo

package winui

import (
	"testing"

	"todo-desktop/internal/tasks"
)

func calendarPeriodTestState(t *testing.T) tasks.State {
	t.Helper()
	s := tasks.DefaultState()
	for _, task := range []tasks.Task{
		{Title: "一月单次", Start: "2026-01-05", ColorID: tasks.DefaultColorID},
		{Title: "三月任务", Start: "2026-03-10", Clock: "09:00", ColorID: tasks.DefaultColorID},
		{Title: "跨年每日", Start: "2025-12-30", ColorID: tasks.DefaultColorID,
			Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1, Until: "2027-01-02"}},
	} {
		if err := s.PutTask(task); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func calendarPeriodTitles(rows []tasks.Occurrence) map[string]bool {
	seen := map[string]bool{}
	for _, row := range rows {
		seen[row.Task.Title] = true
	}
	return seen
}

func TestCalendarPeriodListShowsTasksInYearAndMonthViews(t *testing.T) {
	v := &imguiView{a: &app{state: calendarPeriodTestState(t), today: "2026-12-23", day: "2026-03-10"}}

	v.calendarView = calendarDayView
	if p := v.boardCalendarPeriod(); p != nil {
		t.Fatal("day view must keep the selected-day list")
	}

	// Month view shows only the selected month, grouped by date.
	v.calendarView = calendarMonthView
	p := v.boardCalendarPeriod()
	if p == nil || p.view != calendarMonthView {
		t.Fatal("month view has no grouped task list")
	}
	if len(p.rows) == 0 {
		t.Fatal("month view list is empty")
	}
	for _, row := range p.rows {
		if row.Day < "2026-03-01" || row.Day > "2026-03-31" {
			t.Fatalf("month view included a task outside March: %s %s", row.Task.Title, row.Day)
		}
	}
	if len(p.rows) != 32 || !calendarPeriodTitles(p.rows)["三月任务"] || calendarPeriodTitles(p.rows)["一月单次"] {
		t.Fatalf("March must contain its 31 daily tasks and one single task, got %d rows", len(p.rows))
	}
	if len(p.groups) != 31 || p.groups[0].label != "2026-03-01" || len(p.groups[9].rows) != 2 {
		t.Fatalf("March must group its tasks by date, got %d groups", len(p.groups))
	}

	// Year view shows only the selected year, grouped by month.
	v.calendarView = calendarYearView
	years := v.boardCalendarPeriod()
	if years == nil || years.view != calendarYearView {
		t.Fatal("year view has no grouped task list")
	}
	for _, row := range years.rows {
		if row.Day.CalendarTime().Year() != 2026 {
			t.Fatalf("year view included a task outside 2026: %s %s", row.Task.Title, row.Day)
		}
	}
	for _, title := range []string{"一月单次", "三月任务", "跨年每日"} {
		if !calendarPeriodTitles(years.rows)[title] {
			t.Errorf("year view list is missing %q", title)
		}
	}
	if len(years.rows) != 367 || len(years.groups) != 12 || years.groups[0].label != tr("month.1") || len(years.groups[1].rows) != 28 {
		t.Fatalf("2026 must contain 367 tasks grouped into 12 months, got %d rows, %d groups", len(years.rows), len(years.groups))
	}
}

func TestCalendarPeriodCellsContainOnlyTheirYearOrMonth(t *testing.T) {
	v := &imguiView{a: &app{state: calendarPeriodTestState(t), today: "2026-12-23", day: "2026-03-10"}}
	date := v.a.day.CalendarTime()
	yearRows := v.calendarPeriodCellRows(calendarYearView, date, 2026)
	if len(yearRows) != 367 {
		t.Fatalf("2026 year cell has %d rows, want 367", len(yearRows))
	}
	for _, row := range yearRows {
		if row.Day.CalendarTime().Year() != 2026 {
			t.Fatalf("year cell contains %s from %s", row.Task.Title, row.Day)
		}
	}
	monthRows := v.calendarPeriodCellRows(calendarMonthView, date, 3)
	if len(monthRows) != 32 {
		t.Fatalf("March month cell has %d rows, want 32", len(monthRows))
	}
	for _, row := range monthRows {
		if row.Day < "2026-03-01" || row.Day > "2026-03-31" {
			t.Fatalf("month cell contains %s from %s", row.Task.Title, row.Day)
		}
	}
}

func TestCalendarPeriodCellSelectionKeepsOverviewAndClampsDates(t *testing.T) {
	for _, test := range []struct {
		name     string
		view     calendarView
		selected tasks.Day
		cell     int
		want     tasks.Day
	}{
		{"year overview", calendarYearView, "2026-03-31", 2024, "2024-03-31"},
		{"month overview", calendarMonthView, "2026-03-31", 2, "2026-02-28"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := calendarPeriodCellDay(test.view, test.selected, test.cell); got != test.want {
				t.Fatalf("calendarPeriodCellDay(%v, %s, %d) = %s, want %s", test.view, test.selected, test.cell, got, test.want)
			}
		})
	}
}

func TestCalendarPeriodListFollowsFilterAndCacheRevision(t *testing.T) {
	s := calendarPeriodTestState(t)
	v := &imguiView{a: &app{state: s, today: "2026-12-23", day: "2026-03-10"}, calendarView: calendarMonthView}
	all := v.boardCalendarPeriod()
	v.filter = tasks.Filter{Statuses: []tasks.Status{tasks.Done}}
	v.revision++
	done := v.boardCalendarPeriod()
	if done == all {
		t.Fatal("filter change did not rebuild the calendar list")
	}
	if len(done.rows) != 0 {
		t.Fatalf("done filter should find no pending tasks, got %d", len(done.rows))
	}
}
