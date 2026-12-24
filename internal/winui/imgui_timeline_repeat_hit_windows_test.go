//go:build cgo && imguitest

package winui

import (
	"runtime"
	"testing"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

func TestTimelineRepeatMarkClickSelectsOccurrenceDay(t *testing.T) {
	for _, tc := range []struct {
		name      string
		dayWidth  float32
		every     int
		dayOffset int
		wantDay   tasks.Day
	}{
		{"year_first", 3, 1, 0, "2026-01-01"},
		{"year_adjacent", 3, 1, 1, "2026-01-02"},
		{"year_middle", 3, 1, 182, "2026-07-02"},
		{"year_last", 3, 1, 364, "2026-12-31"},
		{"fractional_year_last", 3.25, 1, 364, "2026-12-31"},
		{"sparse_year", 3, 7, 7, "2026-01-08"},
		{"wide_daily", 24, 1, 1, "2026-01-02"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			selected := timelineRepeatMarkSelection(t, tc.dayWidth, tc.every, tc.dayOffset)
			if selected.TaskID != "repeat" || selected.Day != tc.wantDay {
				t.Fatalf("clicked occurrence %s at day width %g: selected %+v", tc.wantDay, tc.dayWidth, selected)
			}
		})
	}
}

func TestTimelineRepeatMarkDoesNotHitAdjacentEmptyDates(t *testing.T) {
	for _, tc := range []struct {
		name      string
		every     int
		dayOffset int
	}{
		{"sparse_day_after_occurrence", 7, 1},
		{"sparse_day_before_occurrence", 7, 6},
		{"before_range", 1, -1},
		{"after_range", 1, 365},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if selected := timelineRepeatMarkSelection(t, 3, tc.every, tc.dayOffset); selected != (tasks.Ref{}) {
				t.Fatalf("empty date center at offset %d selected %+v", tc.dayOffset, selected)
			}
		})
	}
}

func timelineRepeatMarkSelection(t *testing.T, dayWidth float32, every, dayOffset int) tasks.Ref {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1400, Y: 300}})
	defer h.Close()
	const from, to = tasks.Day("2026-01-01"), tasks.Day("2026-12-31")
	s := tasks.DefaultState()
	s.Tasks = append(s.Tasks, tasks.Task{
		ID: "repeat", Title: "Repeating task", Start: from, Status: tasks.Pending,
		Repeat: tasks.Repeat{Unit: tasks.Daily, Every: every},
	})
	items := s.Timeline(from, to, tasks.Filter{}, from.CalendarTime())
	if len(items) < 2 {
		t.Fatal("fixture must draw competing occurrences in the same row")
	}
	v := &imguiView{a: &app{today: from, state: s}, mode: imguiTimeline}
	row := imguiBoardRect{40, 80, 365 * dayWidth, timelineRowHeight}
	draw := func() {
		// Match drawTimelinePanes: submit every occurrence in chronological order
		// in the same task row, so an earlier overlapping target can steal a hit.
		for _, item := range items {
			v.drawTimelineItem(row, item, from, to, dayWidth)
		}
	}
	for frame := 0; frame < 2; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	}
	mouse := ui.Vec{X: row.x + (float32(dayOffset)+.5)*dayWidth, Y: row.y + row.h/2}
	h.Frame(mouse, false, draw)
	// Selection happens on press. Do not dispatch a release click, which would
	// invoke the desktop single-click timer instead of just testing hit routing.
	h.Frame(mouse, true, draw)
	if v.timelineDrag != nil {
		t.Fatal("a repeating occurrence must not start a schedule drag")
	}
	return v.selected
}
