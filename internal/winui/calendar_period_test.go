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

	// Month view: every matching task of the selected year, grouped by month.
	v.calendarView = calendarMonthView
	p := v.boardCalendarPeriod()
	if p == nil || p.view != calendarMonthView {
		t.Fatal("month view has no grouped task list")
	}
	if len(p.rows) == 0 {
		t.Fatal("month view list is empty")
	}
	for _, row := range p.rows {
		if row.Day.CalendarTime().Year() != 2026 {
			t.Fatalf("month view included a task outside 2026: %s %s", row.Task.Title, row.Day)
		}
	}
	for _, title := range []string{"一月单次", "三月任务", "跨年每日"} {
		if !calendarPeriodTitles(p.rows)[title] {
			t.Errorf("month view list is missing %q", title)
		}
	}
	if len(p.groups) != 12 {
		t.Fatalf("month view groups = %d, want 12", len(p.groups))
	}
	if p.groups[0].label != tr("month.1") || len(p.groups[0].rows) == 0 {
		t.Fatalf("first month group = %q with %d rows", p.groups[0].label, len(p.groups[0].rows))
	}
	// The daily task fills every day of February (28 days in 2026).
	if len(p.groups[1].rows) != 28 {
		t.Fatalf("February should have 28 daily rows, got %d", len(p.groups[1].rows))
	}
	if p.groups[2].label != tr("month.3") || len(p.groups[2].rows) == 0 {
		t.Fatalf("March group = %q with %d rows", p.groups[2].label, len(p.groups[2].rows))
	}

	// Year view: every matching task of the decade page, grouped by year.
	v.calendarView = calendarYearView
	years := v.boardCalendarPeriod()
	if years == nil || years.view != calendarYearView {
		t.Fatal("year view has no grouped task list")
	}
	first := calendarFirstYear(2026)
	for _, row := range years.rows {
		year := row.Day.CalendarTime().Year()
		if year < first || year > first+calendarYearsPerPage-1 {
			t.Fatalf("year view included a task outside the decade: %s %s", row.Task.Title, row.Day)
		}
	}
	for _, title := range []string{"一月单次", "三月任务", "跨年每日"} {
		if !calendarPeriodTitles(years.rows)[title] {
			t.Errorf("year view list is missing %q", title)
		}
	}
	// Empty years are skipped, so the first group is the first year with tasks.
	if len(years.groups) != 3 || years.groups[0].label != tr("calendar.yearHeading", 2025) ||
		years.groups[1].label != tr("calendar.yearHeading", 2026) ||
		years.groups[2].label != tr("calendar.yearHeading", 2027) {
		t.Fatalf("year view groups = %+v", years.groups)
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
