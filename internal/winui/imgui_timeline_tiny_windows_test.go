//go:build cgo && imguitest

package winui

import (
	"runtime"
	"testing"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

// A body shorter than one task row previously showed only the category header,
// leaving every click outside the single visible row. The leading header space
// collapses so the first task is reachable in the remaining pixels.
func TestTimelineTinyBodyStillSelectsFirstTask(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const from, to = tasks.Day("2026-12-21"), tasks.Day("2026-12-27")
	v := newTimelineUndoView(t, from, to,
		tasks.Task{ID: "parent", Title: "Parent", Start: from, Deadline: to, Status: tasks.Pending})
	defer v.cancelClick()
	// viewport height 160 -> body height 28 (< timelineRowHeight 38).
	viewport := imguiBoardRect{48, 100, 1084, 160}
	draw := func() { v.drawBoardTimeline(viewport) }
	for frame := 0; frame < 3; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	}
	l := layoutTimeline(viewport)
	if l.body.h <= 0 || l.body.h >= timelineRowHeight {
		t.Fatalf("fixture must have a body shorter than one row: %+v", l.body)
	}
	board := v.boardTimeline(from, to)
	cell := timelineSubtasksTestCell(t, board, "parent")
	if shift := board.shortBodyShift(l.body.h); shift <= 0 {
		t.Fatalf("tiny body did not collapse the category header: body=%+v cell=%+v", l.body, cell)
	}
	// Press in the names pane at the visible top row and in the body pane.
	for _, pt := range []ui.Vec{
		{X: l.names.x + 70, Y: l.names.y + l.body.h/2},
		{X: l.body.x + 30, Y: l.body.y + l.body.h/2},
	} {
		v.selected = tasks.Ref{}
		h.Frame(pt, false, draw)
		h.Frame(pt, true, draw)
		if v.selected.TaskID != "parent" {
			t.Fatalf("tiny body click at %+v did not select the first task: selected=%+v", pt, v.selected)
		}
		h.Frame(pt, false, draw)
	}
}

// A normal-height body keeps the category header and does not shift rows.
func TestTimelineNormalBodyKeepsCategoryHeader(t *testing.T) {
	board := &imguiBoardTimeline{
		lines: []imguiTimelineLine{
			{isCategory: true, category: "Work"},
			{taskID: "parent"},
		},
		cells: []timelineCell{{top: 0, height: timelineRowHeight}, {top: timelineRowHeight, height: timelineRowHeight}},
	}
	if shift := board.shortBodyShift(2 * timelineRowHeight); shift != 0 {
		t.Fatalf("normal body collapsed the category header: shift=%g", shift)
	}
	if shift := board.shortBodyShift(timelineRowHeight - 10); shift != timelineRowHeight {
		t.Fatalf("tiny body shift = %g, want header height %g", shift, timelineRowHeight)
	}
}
