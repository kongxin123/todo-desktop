//go:build cgo && imguitest

package winui

import (
	"runtime"
	"slices"
	"testing"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

// Drive the actual shared filter popup and main pane, including when another
// view's projections are already cached. Input stays inside an isolated ImGui
// context and never touches the desktop pointer, focus or keyboard.
func TestCategoryFilterSelectionRefreshesCachedViews(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for _, tc := range []struct {
		name string
		mode imguiBoardMode
	}{
		{"checklist", imguiChecklist},
		{"calendar", imguiCalendar},
		{"schedule", imguiSchedule},
		{"repeating", imguiRepeating},
		{"timeline", imguiTimeline},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newCategoryFilterHarness(t, tc.mode)
			all := []string{"task-a", "task-b", "task-uncategorized"}
			h.assertRows("initial all", all)
			h.click(110, 93) // Open the category popup.
			for _, step := range []struct {
				name     string
				y        float32
				selected []string
				want     []string
			}{
				{"A", 201, []string{"a"}, []string{"task-a"}},
				{"A -> All", 137, nil, all},
				{"B", 233, []string{"b"}, []string{"task-b"}},
				{"B -> All", 137, nil, all},
				{"already All", 137, nil, all},
				{"empty category", 265, []string{"empty"}, nil},
			} {
				h.click(110, step.y)
				h.assertSelection(step.name, step.selected)
				h.assertRows(step.name, step.want)
			}
			h.click(980, 280) // Close and reopen between filter changes.
			h.click(110, 93)
			h.click(110, 137)
			h.assertRows("empty -> All after reopen", all)
			h.click(110, 169) // Uncategorized is one empty ID, not an empty filter.
			h.assertSelection("uncategorized", []string{""})
			h.assertRows("uncategorized", []string{"task-uncategorized"})
			h.click(110, 201) // Another checkbox adds to the existing selection.
			h.assertSelection("uncategorized and A", []string{"", "a"})
			h.assertRows("uncategorized and A", []string{"task-a", "task-uncategorized"})
			h.click(110, 137)
			h.assertSelection("multi-select -> All", nil)
			h.assertRows("multi-select -> All", all)
			h.click(110, 201)
			h.click(110, 201) // Clearing the last checkbox restores All too.
			h.assertSelection("last checkbox off", nil)
			h.assertRows("last checkbox off", all)
			h.assertStatuses("category changes preserve status selection", []tasks.Status{tasks.Done})
			h.click(980, 280) // Close and reopen the category popup.
			h.click(110, 93)
			h.click(110, 201) // Select A while status remains selected.
			h.assertStatuses("status selection survives category change", []tasks.Status{tasks.Done})
			h.assertRows("status selection survives category change", []string{"task-a"})
			h.click(110, 137)
			h.assertStatuses("status selection survives All", []tasks.Status{tasks.Done})
			h.assertRows("status selection survives All", all)
		})
	}
}

// Selecting the current All entry is also an explicit refresh action. A task
// snapshot may change while this view still has projections of the old snapshot.
func TestCategoryFilterSelectingCurrentAllRefreshesCachedViews(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := newCategoryFilterHarness(t, imguiTimeline)
	h.assertRows("warm current All", []string{"task-a", "task-b", "task-uncategorized"})
	h.v.a.state.Tasks = h.v.a.state.Tasks[:1]
	h.click(110, 93)
	h.click(110, 137) // All is already checked, but must still be actionable.
	h.assertSelection("current All", nil)
	h.assertStatuses("current All preserves status selection", []tasks.Status{tasks.Done})
	h.assertRows("current All refresh", []string{"task-a"})
}

const categoryFilterTestDay tasks.Day = "2026-12-23"

type categoryFilterHarness struct {
	t *testing.T
	v *imguiView
	h *ui.Headless
}

func newCategoryFilterHarness(t *testing.T, mode imguiBoardMode) *categoryFilterHarness {
	t.Helper()
	s := tasks.DefaultState()
	s.Categories = []tasks.Category{{ID: "a", Name: "A"}, {ID: "b", Name: "B"}, {ID: "empty", Name: "Empty"}}
	s.Settings.ScheduleDays = 1
	rule := tasks.Repeat{Unit: tasks.Daily, Every: 1, Until: categoryFilterTestDay}
	s.Tasks = []tasks.Task{
		{ID: "task-a", Title: "Task A", CategoryID: "a", Start: categoryFilterTestDay, Clock: "09:00", Repeat: rule, History: map[tasks.Day]tasks.Status{categoryFilterTestDay: tasks.Done}},
		{ID: "task-b", Title: "Task B", CategoryID: "b", Start: categoryFilterTestDay, Clock: "10:00", Repeat: rule, History: map[tasks.Day]tasks.Status{categoryFilterTestDay: tasks.Done}},
		{ID: "task-uncategorized", Title: "Uncategorized", Start: categoryFilterTestDay, Clock: "11:00", Repeat: rule, History: map[tasks.Day]tasks.Status{categoryFilterTestDay: tasks.Done}},
	}
	v := &imguiView{
		a: &app{state: s, today: categoryFilterTestDay, day: categoryFilterTestDay}, mode: mode,
		filter:        tasks.Filter{Statuses: []tasks.Status{tasks.Done}},
		scheduleStart: categoryFilterTestDay, calendarView: calendarMonthView,
		timelineStart: categoryFilterTestDay, timelinePeriod: timelineMonth,
	}
	h := ui.NewHeadless()
	t.Cleanup(h.Close)
	return &categoryFilterHarness{t, v, h}
}

func (h *categoryFilterHarness) click(x, y float32) {
	h.t.Helper()
	point := ui.Vec{X: x, Y: y}
	frame := func(down bool) {
		h.h.Frame(point, down, func() {
			ui.Place(ui.Vec{X: 20, Y: 20})
			h.v.drawMain()
		})
	}
	frame(false)
	frame(false) // Warm layout and popup hover, without desktop input.
	frame(true)
	frame(false)
}

func (h *categoryFilterHarness) assertSelection(label string, want []string) {
	h.t.Helper()
	if !slices.Equal(h.v.filter.CategoryIDs, want) {
		h.t.Fatalf("%s: category selection = %q, want %q", label, h.v.filter.CategoryIDs, want)
	}
}

func (h *categoryFilterHarness) assertStatuses(label string, want []tasks.Status) {
	h.t.Helper()
	if !slices.Equal(h.v.filter.Statuses, want) {
		h.t.Fatalf("%s: status selection = %q, want %q", label, h.v.filter.Statuses, want)
	}
}

func (h *categoryFilterHarness) assertRows(label string, want []string) {
	h.t.Helper()
	v, day := h.v, categoryFilterTestDay
	assertIDs := func(view string, got []string) {
		h.t.Helper()
		slices.Sort(got)
		if !slices.Equal(got, want) {
			h.t.Fatalf("%s: %s = %v, want %v (selected categories %v)", label, view, got, want, v.filter.CategoryIDs)
		}
	}
	assertOccurrences := func(view string, rows []tasks.Occurrence) {
		h.t.Helper()
		var ids []string
		for _, row := range rows {
			ids = append(ids, row.Task.ID)
		}
		assertIDs(view, ids)
	}
	assertOccurrences("checklist", v.boardChecklist().rows)
	assertOccurrences("calendar day", v.boardMonth(imguiBoardMonthStart(day)).byDay[day])
	assertOccurrences("calendar month list", v.boardCalendarPeriod().rows)
	assertOccurrences("calendar month cell", v.boardCalendarCells(calendarMonthView, day.CalendarTime()).cells[12])
	assertOccurrences("schedule", v.boardSchedule().rows)
	var series, timeline []string
	for _, item := range v.boardSeries().items {
		series = append(series, item.Task.ID)
	}
	for _, row := range v.boardTimeline(day, day).rows {
		timeline = append(timeline, row.task.ID)
	}
	assertIDs("repeating tasks", series)
	assertIDs("timeline", timeline)
	if got := v.yearMonthCounts(2026)[11]; got != len(want) {
		h.t.Fatalf("%s: calendar year count = %d, want %d", label, got, len(want))
	}
}
