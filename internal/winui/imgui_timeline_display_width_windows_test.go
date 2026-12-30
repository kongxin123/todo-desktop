//go:build cgo && imguitest

package winui

import (
	"encoding/json"
	"fmt"
	"math"
	"runtime"
	"testing"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

func TestTimelineRightEdgeExpandsDisplayWithoutSavingSchedule(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 400}})
	defer h.Close()
	const from, to = tasks.Day("2026-12-01"), tasks.Day("2026-12-07")
	task := tasks.Task{ID: "parent", Title: "A short task with a much longer complete title", Start: from, Deadline: from, Status: tasks.Pending,
		Subtasks: []tasks.Subtask{{ID: "child", Title: "Child", Start: from, Deadline: from}}}
	s := tasks.DefaultState()
	s.Tasks = []tasks.Task{task}
	v := &imguiView{a: &app{state: s}, mode: imguiTimeline}
	defer v.cancelClick()
	item := tasks.TimelineItem{Occurrence: tasks.Occurrence{Task: task, Day: from, Status: tasks.Pending}, Start: from, End: from}
	row := imguiBoardRect{40, 40, 700, timelineRowHeight}
	draw := func() { v.drawTimelineItem(row, item, from, to, 100); v.finishTimelineDrag() }
	press := ui.Vec{X: 138, Y: 58}
	for frame := 0; frame < 2; frame++ {
		h.Frame(press, false, draw)
	}
	before, _ := json.Marshal(v.a.state)
	h.Frame(press, true, draw)
	motion := ui.Vec{X: 158, Y: 58} // Less than half a day: this is a pixel-based display operation.
	h.Frame(motion, true, draw)
	if v.timelineDrag == nil || !v.timelineDrag.moved {
		t.Fatal("right-edge display resize did not respond until a date boundary was crossed")
	}
	if v.timelineDrag.previewStart != from || v.timelineDrag.previewDeadline != from {
		t.Fatal("display resizing changed the schedule preview")
	}
	h.Frame(motion, false, draw)
	after, _ := json.Marshal(v.a.state)
	if string(before) != string(after) || v.revision != 0 {
		t.Fatal("display resize changed task data or invoked a saved update")
	}
	if v.timelineDrag != nil || v.clickRef.TaskID != "" || len(v.modals) != 0 {
		t.Fatal("display resize left a drag or activated the task click action")
	}
	base, _ := timelineBarRect(row, item, from, to, 100)
	display := v.timelineDisplayRect(base, item)
	if display.x != base.x || display.w <= 100 || display.w != v.timelineDisplayWidths[item.Ref()] {
		t.Fatalf("expanded width was not retained at the original date anchor: %+v", display)
	}
	var label string
	h.Frame(motion, false, func() {
		label, _ = timelineTitleLabel(task.Title, display.w-16, display.h-8)
	})
	if label != task.Title {
		t.Fatalf("expanded block still truncates its title: %q", label)
	}
	// The new right edge must own the next resize, not the old date endpoint.
	newEdge := ui.Vec{X: display.x + display.w - 2, Y: press.Y}
	h.Frame(newEdge, false, draw)
	h.Frame(newEdge, true, draw)
	if v.timelineDrag == nil || v.timelineDrag.kind != timelineResizeDisplay {
		t.Fatal("expanded right edge could not be resized again")
	}
	h.Frame(ui.Vec{X: newEdge.X + 20, Y: newEdge.Y}, true, draw)
	h.Frame(ui.Vec{X: newEdge.X + 20, Y: newEdge.Y}, false, draw)
	if v.timelineDisplayWidths[item.Ref()] <= display.w {
		t.Fatal("second display resize did not retain the larger width")
	}
	after, _ = json.Marshal(v.a.state)
	if string(before) != string(after) {
		t.Fatal("second resize changed saved task data")
	}
}

func TestTimelineRightEdgeStationaryClickKeepsTaskAction(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadless()
	defer h.Close()
	const day = tasks.Day("2026-12-01")
	task := tasks.Task{ID: "parent", Title: "Task", Start: day, Deadline: day, Status: tasks.Pending}
	s := tasks.DefaultState()
	s.Tasks = []tasks.Task{task}
	v := &imguiView{a: &app{state: s}, mode: imguiTimeline}
	defer v.cancelClick()
	item := tasks.TimelineItem{Occurrence: tasks.Occurrence{Task: task, Day: day}, Start: day, End: day}
	draw := func() {
		v.drawTimelineItem(imguiBoardRect{40, 40, 700, timelineRowHeight}, item, day, day, 100)
		v.finishTimelineDrag()
	}
	mouse := ui.Vec{X: 138, Y: 58}
	for frame := 0; frame < 2; frame++ {
		h.Frame(mouse, false, draw)
	}
	h.Frame(mouse, true, draw)
	h.Frame(mouse, false, draw)
	if v.clickRef != item.Ref() {
		t.Fatal("stationary right-edge click did not queue the normal task action")
	}
	if len(v.timelineDisplayWidths) != 0 || v.revision != 0 {
		t.Fatal("stationary click changed display width or schedule")
	}
}

func TestTimelineDisplayResizeAtScrollLimitDoesNotCancelItself(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const from, to = tasks.Day("2026-12-01"), tasks.Day("2026-12-07")
	s := tasks.DefaultState()
	s.Tasks = []tasks.Task{
		// Anchor the trimmed axis at the range start so the parent stays on the
		// last day and its expanded caption reaches the scroll limit.
		{ID: "anchor", Title: "Anchor", Start: from, Deadline: from, Status: tasks.Pending},
		{ID: "parent", Title: "Task", Start: to, Deadline: to, Status: tasks.Pending},
	}
	v := &imguiView{a: &app{today: from, state: s}, mode: imguiTimeline,
		timelineStart: from, timelineEnd: to, timelinePeriod: timelineWeek, timelineAxisScale: timelineScaleDay}
	defer v.cancelClick()
	viewport := imguiBoardRect{48, 100, 1084, 608}
	draw := func() { v.drawBoardTimeline(viewport) }
	ref := tasks.Ref{TaskID: "parent", Day: to}
	v.timelineDisplayWidths = map[tasks.Ref]float32{ref: 400}
	v.timelineScrollX, v.timelineScrollReset = 100000, true
	for frame := 0; frame < 4; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	}
	if v.timelineScrollX <= 0 {
		t.Fatal("expanded title did not create scrollable overflow")
	}
	l := layoutTimeline(viewport)
	// Category header, then the anchor task, then the expanded parent task.
	mouse := ui.Vec{X: l.body.x + 6*v.timelineRenderedDayWidth - v.timelineScrollX + 398, Y: l.body.y + timelineRowHeight*2.5}
	h.Frame(mouse, false, draw)
	h.Frame(mouse, true, draw)
	if v.timelineDrag == nil || v.timelineDrag.kind != timelineResizeDisplay {
		t.Fatalf("right edge at horizontal scroll limit could not start resizing: mouse=%+v body=%+v scroll=%g dayWidth=%g selected=%+v drag=%+v", mouse, l.body, v.timelineScrollX, v.timelineRenderedDayWidth, v.selected, v.timelineDrag)
	}
	mouse.X -= 80
	for frame := 0; frame < 5; frame++ {
		h.Frame(mouse, true, draw)
		if v.timelineDrag == nil {
			t.Fatal("shrinking the title canceled its own resize through automatic scroll clamping")
		}
	}
	h.Frame(mouse, false, draw)
	if v.timelineDisplayWidths[ref] != 320 {
		t.Fatalf("display shrink was not committed: got %g, want 320", v.timelineDisplayWidths[ref])
	}
	if v.a.state.Tasks[1].Start != to || v.a.state.Tasks[1].Deadline != to || v.revision != 0 {
		t.Fatal("display shrink changed the task schedule")
	}
}

func TestTimelineExpandedTitleTailCannotMoveSchedule(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadless()
	defer h.Close()
	const from, to = tasks.Day("2026-12-01"), tasks.Day("2026-12-07")
	task := tasks.Task{ID: "parent", Title: "Task with an expanded caption", Start: from, Deadline: from, Status: tasks.Pending,
		Subtasks: []tasks.Subtask{{ID: "child", Title: "Child", Start: from, Deadline: from}}}
	s := tasks.DefaultState()
	s.Tasks = []tasks.Task{task}
	v := &imguiView{a: &app{state: s}, mode: imguiTimeline}
	defer v.cancelClick()
	item := tasks.TimelineItem{Occurrence: tasks.Occurrence{Task: task, Day: from}, Start: from, End: from}
	v.timelineDisplayWidths = map[tasks.Ref]float32{item.Ref(): 500}
	draw := func() {
		v.drawTimelineItem(imguiBoardRect{40, 40, 700, timelineRowHeight}, item, from, to, 100)
		v.finishTimelineDrag()
	}
	mouse := ui.Vec{X: 260, Y: 58} // In the caption extension, not in the true one-day schedule.
	for frame := 0; frame < 2; frame++ {
		h.Frame(mouse, false, draw)
	}
	before, _ := json.Marshal(v.a.state)
	h.Frame(mouse, true, draw)
	mouse.X += 100
	h.Frame(mouse, true, draw)
	if drag := v.timelineDrag; drag != nil && (drag.previewStart != from || drag.previewDeadline != from) {
		t.Fatal("dragging display-only title space changed the schedule preview")
	}
	h.Frame(mouse, false, draw)
	after, _ := json.Marshal(v.a.state)
	if string(before) != string(after) || v.revision != 0 || v.timelineDisplayWidths[item.Ref()] != 500 {
		t.Fatal("dragging display-only title space changed saved data or committed width")
	}
}

func TestTimelineTitleOverflowReservesBothScrollbarsWithoutChangingDates(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 1100}, Scale: 1.25})
	defer h.Close()
	const from, to = tasks.Day("2026-12-21"), tasks.Day("2026-12-27")
	s := tasks.DefaultState()
	for i := 0; i < 18; i++ {
		day := to
		if i == 0 {
			// Anchor the trimmed axis at the range start so the 7-day week is kept.
			day = from
		}
		s.Tasks = append(s.Tasks, tasks.Task{ID: fmt.Sprintf("task-%02d", i), Title: "Task", Start: day, Deadline: day, Status: tasks.Pending})
	}
	v := &imguiView{a: &app{today: from, state: s}, mode: imguiTimeline,
		timelineStart: from, timelineEnd: to, timelinePeriod: timelineWeek, timelineAxisScale: timelineScaleDay}
	defer v.cancelClick()
	viewport := imguiBoardRect{48, 100, 1084, 881.6} // Content fits until the title adds a horizontal scrollbar.
	ref := tasks.Ref{TaskID: "task-17", Day: to}
	v.timelineDisplayWidths = map[tasks.Ref]float32{ref: 400}
	draw := func() { v.drawBoardTimeline(viewport) }
	before, _ := json.Marshal(v.a.state)
	for frame := 0; frame < 4; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	}
	l := layoutTimeline(viewport)
	var scrollbar float32
	h.Frame(ui.Vec{X: -100, Y: -100}, false, func() { scrollbar = ui.ScrollbarSize(); draw() })
	chartWidth := float32(7) * v.timelineRenderedDayWidth
	if math.Abs(float64(chartWidth-(l.body.w-scrollbar))) > 1 {
		t.Fatalf("title overflow did not reserve the vertical scrollbar: chart=%g body=%g scrollbar=%g", chartWidth, l.body.w, scrollbar)
	}
	v.timelineDisplayWidths = nil
	for frame := 0; frame < 3; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	}
	if chartWidth = float32(7) * v.timelineRenderedDayWidth; chartWidth < l.body.w-1 {
		t.Fatalf("removing display overflow left an unnecessary scrollbar reservation: chart=%g body=%g scrollbar=%g dayWidth=%g", chartWidth, l.body.w, scrollbar, v.timelineRenderedDayWidth)
	}
	after, _ := json.Marshal(v.a.state)
	if string(before) != string(after) || v.revision != 0 {
		t.Fatal("scrollbar fitting changed schedule data")
	}
}

func TestTimelineDisplayResizeCancelKeepsCommittedWidth(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadless()
	defer h.Close()
	ref := tasks.Ref{TaskID: "parent", Day: "2026-12-01"}
	v := &imguiView{timelineDisplayWidths: map[tasks.Ref]float32{ref: 200}, timelineDrag: &imguiTimelineDrag{
		ref: ref, kind: timelineResizeDisplay, originalWidth: 200, previewWidth: 300, minimumWidth: 32, moved: true,
	}}
	h.Frame(ui.Vec{}, false, func() { ui.MarkPointerCanceled(); v.updateTimelineDrag(); v.finishTimelineDrag() })
	if v.timelineDrag != nil || v.timelineDisplayWidths[ref] != 200 {
		t.Fatal("canceled display resize committed its preview")
	}
}
