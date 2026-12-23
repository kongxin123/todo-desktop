//go:build cgo && imguitest

package winui

import (
	"testing"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

func TestTimelineDragModeOnlyResizesVisibleValidEndpoints(t *testing.T) {
	const from, to = tasks.Day("2026-12-10"), tasks.Day("2026-12-20")
	cases := []struct {
		name string
		task tasks.Task
		x    float32
		want timelineDragKind
	}{
		{
			name: "visible start endpoint",
			task: tasks.Task{Start: "2026-12-12", Deadline: "2026-12-18"},
			x:    102,
			want: timelineResizeStart,
		},
		{
			name: "visible deadline endpoint",
			task: tasks.Task{Start: "2026-12-12", Deadline: "2026-12-18"},
			x:    198,
			want: timelineResizeDeadline,
		},
		{
			name: "clipped start is not a resize handle",
			task: tasks.Task{Start: "2026-11-01", Deadline: "2026-12-18"},
			x:    102,
			want: timelineMove,
		},
		{
			name: "visible deadline after clipped start",
			task: tasks.Task{Start: "2026-11-01", Deadline: "2026-12-18"},
			x:    198,
			want: timelineResizeDeadline,
		},
		{
			name: "clipped deadline is not a resize handle",
			task: tasks.Task{Start: "2026-12-12", Deadline: "2027-01-18"},
			x:    198,
			want: timelineMove,
		},
		{
			name: "reversed legacy bounds are a point",
			task: tasks.Task{Start: "2026-12-14", Deadline: "2025-01-01"},
			x:    102,
			want: timelineMove,
		},
		{
			name: "same-day range left handle",
			task: tasks.Task{Start: "2026-12-14", Deadline: "2026-12-14"},
			x:    102,
			want: timelineResizeStart,
		},
		{
			name: "same-day range right handle",
			task: tasks.Task{Start: "2026-12-14", Deadline: "2026-12-14"},
			x:    198,
			want: timelineResizeDeadline,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := timelineDragMode(tc.task, tc.x, 100, 100, from, to); got != tc.want {
				t.Fatalf("drag mode = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestTimelineDragOffsetKeepsSubDayMovementAsClick(t *testing.T) {
	for _, tc := range []struct {
		pixels, width float32
		want          int
	}{
		{0, 76, 0},
		{10, 76, 0},
		{38, 76, 1},
		{-10, 76, 0},
		{-38, 76, -1},
		{20, 0, 0},
	} {
		if got := timelineDragOffset(tc.pixels, tc.width); got != tc.want {
			t.Errorf("timelineDragOffset(%v, %v) = %d, want %d", tc.pixels, tc.width, got, tc.want)
		}
	}
}

func TestTimelineRowStatusDoesNotHideMixedOccurrences(t *testing.T) {
	for _, tc := range []struct {
		name  string
		items []tasks.TimelineItem
		want  tasks.Status
		mixed bool
	}{
		{"empty", nil, tasks.Pending, false},
		{"uniform", []tasks.TimelineItem{{Occurrence: tasks.Occurrence{Status: tasks.Done}}, {Occurrence: tasks.Occurrence{Status: tasks.Done}}}, tasks.Done, false},
		{"mixed", []tasks.TimelineItem{{Occurrence: tasks.Occurrence{Status: tasks.Done}}, {Occurrence: tasks.Occurrence{Status: tasks.Pending}}}, tasks.Pending, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, mixed := timelineRowStatus(tc.items)
			if got != tc.want || mixed != tc.mixed {
				t.Fatalf("timeline row status = %q, mixed %t; want %q, mixed %t", got, mixed, tc.want, tc.mixed)
			}
		})
	}
}

func TestTimelineDragNormalizesAndMovesLegacyReversedBounds(t *testing.T) {
	h := ui.NewHeadless()
	defer h.Close()
	v := &imguiView{timelineDrag: &imguiTimelineDrag{
		kind: timelineMove, pressX: 100, dayWidth: 32,
		originalStart: "2026-12-14", originalDeadline: "2025-01-01",
		previewStart: "2026-12-14", previewDeadline: "2025-01-01",
	}}
	h.Frame(ui.Vec{X: 132}, true, func() { v.updateTimelineDrag() })
	if got := v.timelineDrag.previewStart; got != "2026-12-15" {
		t.Fatalf("moved legacy start = %q, want 2026-12-15", got)
	}
	if got := v.timelineDrag.previewDeadline; got != "2026-12-15" {
		t.Fatalf("moved legacy deadline = %q, want normalized same-day date", got)
	}
}

func TestTimelineTaskLookupUsesStableIDMapAndDoesNotReserveTaskIDs(t *testing.T) {
	board := &imguiBoardTimeline{
		rows:    []imguiTimelineTaskRow{{task: tasks.Task{ID: "category"}}},
		rowByID: map[string]int{"category": 0},
	}
	line := imguiTimelineLine{taskID: "category"}
	if line.isCategory || timelineTaskIndex(board, line.taskID) != 0 {
		t.Fatalf("valid task ID category misclassified: line=%+v index=%d", line, timelineTaskIndex(board, line.taskID))
	}
	category := imguiTimelineLine{isCategory: true}
	if !category.isCategory {
		t.Fatal("category header line must be represented independently of task IDs")
	}
}

func TestTimelineWeekRangeClampsAtLastSupportedDay(t *testing.T) {
	v := &imguiView{timelineStart: "9999-12-31", timelineZoom: timelineWeek}
	from, to := v.timelineRange()
	if !validTimelineDay(from) || to != "9999-12-31" {
		t.Fatalf("last week range = %q..%q, want valid start through 9999-12-31", from, to)
	}
	if from > "9999-12-31" || from.Add(1) == "" {
		t.Fatalf("last week has no usable dates: %q..%q", from, to)
	}
}

func TestTimelineScrollUpdateKeepsResetTargetUntilApplied(t *testing.T) {
	got, pending := timelineScrollUpdate(ui.Vec{X: 120, Y: 38}, ui.Vec{}, true)
	if got != (ui.Vec{}) || !pending {
		t.Fatalf("stale scroll = %+v, pending %t; want target zero and pending", got, pending)
	}
	got, pending = timelineScrollUpdate(ui.Vec{}, ui.Vec{}, true)
	if got != (ui.Vec{}) || pending {
		t.Fatalf("applied scroll = %+v, pending %t; want settled target", got, pending)
	}
	got, pending = timelineScrollUpdate(ui.Vec{X: 24, Y: 12}, ui.Vec{}, false)
	if got != (ui.Vec{X: 24, Y: 12}) || pending {
		t.Fatalf("ordinary scroll = %+v, pending %t; want observed position", got, pending)
	}
}

func TestTimelineScrollbarsAccountForCrossAxisGutters(t *testing.T) {
	cases := []struct {
		name                                  string
		chart, content, width, height, gutter float32
		vertical, horizontal                  bool
	}{
		{"none", 100, 100, 100, 100, 8, false, false},
		{"horizontal causes vertical", 101, 100, 100, 100, 8, true, true},
		{"vertical causes horizontal", 100, 101, 100, 100, 8, true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			vertical, horizontal := timelineScrollbars(tc.chart, tc.content, tc.width, tc.height, tc.gutter)
			if vertical != tc.vertical || horizontal != tc.horizontal {
				t.Fatalf("scrollbars = %t/%t, want %t/%t", vertical, horizontal, tc.vertical, tc.horizontal)
			}
		})
	}
}

func TestTimelineClippedMultiDayItemsRemainBars(t *testing.T) {
	if timelineItemIsPoint(tasks.TimelineItem{Start: "2026-12-08", End: "2026-12-08"}) == false {
		t.Fatal("same-day item must be a point")
	}
	if timelineItemIsPoint(tasks.TimelineItem{Start: "2026-12-01", End: "2026-12-08"}) {
		t.Fatal("multi-day item clipped to one visible day must remain a bar")
	}
}

func TestTimelineEditKeepsRecurringOccurrencePage(t *testing.T) {
	series := tasks.Task{Start: "2026-01-01", Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}}
	if page := timelinePageAfterSave(series, "2026-12-15", "2026-12-01", "2026-12-31"); page != "" {
		t.Fatalf("visible recurring occurrence requested page %q, want no page change", page)
	}
	if page := timelinePageAfterSave(series, "2027-01-01", "2026-12-01", "2026-12-31"); page != "2027-01-01" {
		t.Fatalf("new recurring occurrence page = %q, want 2027-01-01", page)
	}
}

func TestTimelineEditPageUsesOneOffIntervalOverlap(t *testing.T) {
	spanning := tasks.Task{Start: "2026-11-01", Deadline: "2027-01-31"}
	if page := timelinePageAfterSave(spanning, "2026-11-01", "2026-12-01", "2026-12-31"); page != "" {
		t.Fatalf("overlapping one-off requested page %q, want no page change", page)
	}
	outside := tasks.Task{Start: "2027-01-01", Deadline: "2027-01-03"}
	if page := timelinePageAfterSave(outside, "2027-01-01", "2026-12-01", "2026-12-31"); page != "2027-01-01" {
		t.Fatalf("outside one-off page = %q, want 2027-01-01", page)
	}
}

func TestTimelinePreviewEndpointsUsePreviewBounds(t *testing.T) {
	base := tasks.Task{Start: "2026-12-10", Deadline: "2026-12-20"}
	start, deadline := timelineEndpointVisibility(tasks.TimelineItem{
		Occurrence: tasks.Occurrence{Task: base}, Start: "2026-11-25", End: "2026-12-20",
	}, "2026-12-01", "2026-12-31")
	if start || !deadline {
		t.Fatalf("left-outside preview endpoints = %t/%t, want false/true", start, deadline)
	}
	start, deadline = timelineEndpointVisibility(tasks.TimelineItem{
		Occurrence: tasks.Occurrence{Task: base}, Start: "2026-12-10", End: "2027-01-05",
	}, "2026-12-01", "2026-12-31")
	if !start || deadline {
		t.Fatalf("right-outside preview endpoints = %t/%t, want true/false", start, deadline)
	}
	start, deadline = timelineEndpointVisibility(tasks.TimelineItem{
		Occurrence: tasks.Occurrence{Task: tasks.Task{Start: "2026-12-10", Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}}},
		Start:      "2026-12-10", End: "2026-12-10",
	}, "2026-12-01", "2026-12-31")
	if start || deadline {
		t.Fatalf("recurring point endpoints = %t/%t, want false/false", start, deadline)
	}
}
