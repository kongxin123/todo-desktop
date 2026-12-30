//go:build cgo && imguitest

package winui

import (
	"runtime"
	"strings"
	"testing"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
	"todo-desktop/internal/theme"
)

// Headless defaults its palette to all-zero paints until a theme is set, so
// paint assertions resolve the same light scheme the app uses by default.
func timelineChildBoundsTheme(h *ui.Headless) {
	h.SetTheme(theme.ClassicPreset(false).Scheme)
}

// A child's deadline may extend past the parent's deadline. The UI must draw the
// child across its full real date range instead of clipping it to the parent.
func TestTimelineChildDeadlineBeyondParentDeadlineIsNotClipped(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const from, to = tasks.Day("2026-12-01"), tasks.Day("2026-12-31")
	child := tasks.Subtask{ID: "child", Title: "Late child", Deadline: "2026-12-25"}
	parent := tasks.Task{ID: "parent", Title: "Parent", Start: "2026-12-10", Deadline: "2026-12-20",
		Status: tasks.Pending, Subtasks: []tasks.Subtask{child}}
	s := tasks.DefaultState()
	s.Tasks = []tasks.Task{parent}
	v := &imguiView{a: &app{today: from, state: s}, mode: imguiTimeline,
		timelineStart: from, timelineEnd: to, timelinePeriod: timelineCustom, timelineAxisScale: timelineScaleDay}
	viewport := imguiBoardRect{48, 100, 1084, 608}
	timelineChildBoundsTheme(h)
	draw := func() { v.drawBoardTimeline(viewport) }
	for frame := 0; frame < 3; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	}
	board := v.boardTimeline(from, to)
	cell := timelineSubtasksTestCell(t, board, "parent")
	dayWidth := v.timelineRenderedDayWidth
	// Leading empty dates are trimmed: the axis starts at the earliest visible
	// task (Dec 10). The parent fills Dec 10-20; the child's effective range is
	// Dec 10-25.
	displayFrom := timelineDisplayStart(board, from, to, timelineScaleDay, false)
	if displayFrom != "2026-12-10" {
		t.Fatalf("display start = %s, want earliest task start 2026-12-10", displayFrom)
	}
	parentBar, ok := timelineBarRect(imguiBoardRect{0, 0, 22 * dayWidth, timelineRowHeight},
		tasks.TimelineItem{Start: "2026-12-10", End: "2026-12-20"}, displayFrom, to, dayWidth)
	if !ok {
		t.Fatal("parent bar is not visible")
	}
	childBar, ok := timelineNestedChildRect(imguiBoardRect{0, 0, 22 * dayWidth, timelineRowHeight},
		board.rows[board.rowByID["parent"]], board.rows[board.rowByID["parent"]].children["child"][0],
		displayFrom, to, dayWidth)
	if !ok {
		t.Fatal("child beyond parent deadline was hidden")
	}
	if childBar.x != parentBar.x {
		t.Fatalf("child must start at its real start Dec 10: child=%+v parent=%+v", childBar, parentBar)
	}
	if wantRight := parentBar.x + 16*dayWidth; childBar.x+childBar.w < wantRight-1 {
		t.Fatalf("child was clipped to the parent deadline: child=%+v want right %.2f parent=%+v", childBar, wantRight, parentBar)
	}
	// Paint check: a point on Dec 24 (inside the child, beyond the parent) must
	// carry the child fill, not just the panel background. Dec 24 is offset 14
	// from the trimmed display start Dec 10.
	l := layoutTimeline(viewport)
	band := cell.children[0]
	point := ui.Vec{X: l.body.x + 14.5*dayWidth, Y: l.body.y + cell.top + band.offset + band.height/2}
	var childFill uint32
	h.Frame(ui.Vec{X: -100, Y: -100}, false, func() {
		panel := ui.ResolvePaint(ui.Panel)
		parentFill := s.Color(parent.ColorID).RGB
		childFill, _ = timelineChildOccurrencePaint(board.rows[0].children["child"][0], parentFill, panel)
		draw()
	})
	paints := h.SolidPaintsAt(point)
	if len(paints) == 0 || paints[len(paints)-1] != childFill {
		t.Fatalf("child block does not paint at Dec 24 beyond parent deadline: paints=%#v want %#x", paints, childFill)
	}
}

// A child entirely outside its parent's interval must still render, including
// the case where the parent bar is not visible at all in the viewport.
func TestTimelineChildFullyOutsideParentIntervalStillRenders(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const from, to = tasks.Day("2026-12-01"), tasks.Day("2026-12-31")
	child := tasks.Subtask{ID: "child", Title: "Detached child", Start: "2026-12-10", Deadline: "2026-12-12"}
	parent := tasks.Task{ID: "parent", Title: "Parent", Start: "2026-12-01", Deadline: "2026-12-05",
		Status: tasks.Pending, Subtasks: []tasks.Subtask{child}}
	s := tasks.DefaultState()
	s.Tasks = []tasks.Task{parent}
	v := &imguiView{a: &app{today: from, state: s}, mode: imguiTimeline,
		timelineStart: from, timelineEnd: to, timelinePeriod: timelineCustom, timelineAxisScale: timelineScaleDay}
	viewport := imguiBoardRect{48, 100, 1084, 608}
	timelineChildBoundsTheme(h)
	draw := func() { v.drawBoardTimeline(viewport) }
	for frame := 0; frame < 3; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	}
	board := v.boardTimeline(from, to)
	row := board.rows[board.rowByID["parent"]]
	if len(row.children["child"]) != 1 {
		t.Fatalf("fixture must include the child outside the parent interval: %+v", row.children)
	}
	cell := timelineSubtasksTestCell(t, board, "parent")
	dayWidth := v.timelineRenderedDayWidth
	childBar, ok := timelineNestedChildRect(imguiBoardRect{0, 0, 31 * dayWidth, timelineRowHeight}, row, row.children["child"][0], from, to, dayWidth)
	if !ok || childBar.w < 3*dayWidth-1 {
		t.Fatalf("child outside parent interval was hidden or clipped: %+v ok=%t", childBar, ok)
	}
	l := layoutTimeline(viewport)
	band := cell.children[0]
	point := ui.Vec{X: l.body.x + 11.5*dayWidth, Y: l.body.y + cell.top + band.offset + band.height/2}
	var childFill uint32
	h.Frame(ui.Vec{X: -100, Y: -100}, false, func() {
		panel := ui.ResolvePaint(ui.Panel)
		parentFill := s.Color(parent.ColorID).RGB
		childFill, _ = timelineChildOccurrencePaint(row.children["child"][0], parentFill, panel)
		draw()
	})
	paints := h.SolidPaintsAt(point)
	if len(paints) == 0 || paints[len(paints)-1] != childFill {
		t.Fatalf("child outside the parent interval did not paint: paints=%#v want %#x", paints, childFill)
	}
}

// A one-day child in month view cannot show a wrapped title. Its row stays
// compact instead of reserving wrapped-title height; the title stays in the tip.
func TestTimelineMonthViewShortChildBlockStaysCompact(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const from, to = tasks.Day("2026-12-01"), tasks.Day("2026-12-31")
	long := strings.Repeat("A long child title that cannot fit inside a single day block. ", 8)
	s := tasks.DefaultState()
	s.Tasks = []tasks.Task{
		{ID: "parent", Title: "Parent", Start: from, Deadline: to, Status: tasks.Pending,
			Subtasks: []tasks.Subtask{{ID: "child", Title: long, Start: "2026-12-10", Deadline: "2026-12-10"}}},
		{ID: "next", Title: "Next", Start: from.Add(15), Status: tasks.Pending},
	}
	v := &imguiView{a: &app{today: from, state: s}, mode: imguiTimeline,
		timelineStart: from, timelineEnd: to, timelinePeriod: timelineMonth, timelineAxisScale: timelineScaleDay}
	viewport := imguiBoardRect{48, 100, 1084, 608}
	draw := func() { v.drawBoardTimeline(viewport) }
	for frame := 0; frame < 3; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	}
	board := v.boardTimeline(from, to)
	parent := timelineSubtasksTestCell(t, board, "parent")
	next := timelineSubtasksTestCell(t, board, "next")
	if len(parent.children) != 1 {
		t.Fatalf("missing child band: %+v", parent)
	}
	band := parent.children[0]
	if band.height != timelineChildCompactHeight {
		t.Fatalf("1-day child in month view reserved %gpx, want compact %gpx", band.height, timelineChildCompactHeight)
	}
	if parent.height != timelineRowHeight+band.height+4 {
		t.Fatalf("cell height %g does not match compact band: %+v", parent.height, parent)
	}
	if next.top != parent.top+parent.height {
		t.Fatalf("following cell did not follow compact height: parent=%+v next=%+v", parent, next)
	}
	item := board.rows[board.rowByID["parent"]].children["child"][0]
	if labelWidth := timelineChildLabelWidth(item, from, to, v.timelineRenderedDayWidth, board.cellTextWidth); labelWidth >= timelineChildMinLabelWidth {
		t.Fatalf("fixture label width %g must be below the readable threshold", labelWidth)
	}
	// The compact row must still draw its colored chip and hit target.
	dayWidth := v.timelineRenderedDayWidth
	childBar, ok := timelineNestedChildRect(imguiBoardRect{0, 0, 31 * dayWidth, timelineRowHeight}, board.rows[board.rowByID["parent"]], item, from, to, dayWidth)
	if !ok || childBar.w < dayWidth-1 {
		t.Fatalf("compressed child block geometry: %+v ok=%t", childBar, ok)
	}
	l := layoutTimeline(viewport)
	mouse := ui.Vec{X: l.body.x + 9.5*dayWidth, Y: l.body.y + parent.top + band.offset + band.height/2}
	h.Frame(mouse, false, draw)
	h.Frame(mouse, true, draw)
	if v.selected != (tasks.Ref{TaskID: "parent", Day: from}) {
		t.Fatalf("compact child block did not select its parent: %+v", v.selected)
	}
	h.Frame(mouse, false, draw)
	if len(v.modals) != 1 {
		t.Fatal("compact child block click did not open its checklist")
	}
}
