//go:build cgo && imguitest

package winui

import (
	"runtime"
	"strings"
	"testing"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

func TestTimelineKeepsOneTaskCellRegardlessOfChildCount(t *testing.T) {
	s := tasks.DefaultState()
	s.Tasks = []tasks.Task{{ID: "parent", Title: "Parent", Start: "2026-12-21", Subtasks: []tasks.Subtask{
		{ID: "first", Title: "First"}, {ID: "second", Title: "Second"}, {ID: "third", Title: "Third"},
	}}, {ID: "next", Title: "Next", Start: "2026-12-22"}}
	v := &imguiView{a: &app{state: s}}
	board := v.boardTimeline("2026-12-21", "2026-12-27")
	if len(board.lines) != 3 || !board.lines[0].isCategory || board.lines[1].taskID != "parent" || board.lines[2].taskID != "next" {
		t.Fatalf("children must not create additional task grid cells: %+v", board.lines)
	}
}

func TestTimelineNameColumnTreatsChildRowsAsPartOfTheParent(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const from, to = tasks.Day("2026-12-21"), tasks.Day("2026-12-27")
	s := tasks.DefaultState()
	s.Tasks = []tasks.Task{{ID: "parent", Title: "Parent", Start: from, Subtasks: []tasks.Subtask{
		{ID: "child", Title: "Child", Deadline: "2026-12-24"},
	}}}
	v := &imguiView{a: &app{today: from, state: s}, mode: imguiTimeline,
		timelineStart: from, timelineEnd: to, timelinePeriod: timelineWeek}
	viewport := imguiBoardRect{48, 100, 1084, 608}
	draw := func() { v.drawBoardTimeline(viewport) }
	for frame := 0; frame < 2; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	}
	l := layoutTimeline(viewport)
	// The first column is one measured parent cell, including its child
	// content, not a second entry that opens the child checklist.
	cell := timelineSubtasksTestCell(t, v.boardTimeline(from, to), "parent")
	child := cell.children[0]
	mouse := ui.Vec{X: l.names.x + 70, Y: l.names.y + cell.top + child.offset + child.height/2}
	defer v.cancelClick()
	h.Frame(mouse, true, draw)
	h.Frame(mouse, false, draw)
	if v.selected != (tasks.Ref{TaskID: "parent", Day: from}) {
		t.Fatalf("parent name cell did not select its task: %+v", v.selected)
	}
	if len(v.modals) != 0 {
		t.Fatal("the parent name cell still behaves as a separate child entry")
	}
}

// A one-day child in a year view has a ~3px block: it stays compact with only
// its marker/chip instead of reserving height for a title it can never draw.
// The title remains available through the tooltip.
func TestTimelineCompressedChildBlockStaysCompactWithoutClippedTitle(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const from, to = tasks.Day("2026-01-01"), tasks.Day("2026-12-31")
	s := tasks.DefaultState()
	s.Tasks = []tasks.Task{{ID: "parent", Title: "Parent", Start: from, Subtasks: []tasks.Subtask{
		{ID: "child", Start: "2026-01-01", Deadline: "2026-01-01"},
	}}}
	v := &imguiView{a: &app{today: from, state: s}, mode: imguiTimeline,
		timelineStart: from, timelineEnd: to, timelinePeriod: timelineYear, timelineAxisScale: timelineScaleDay}
	viewport := imguiBoardRect{48, 100, 1084, 608}
	draw := func() { v.drawBoardTimeline(viewport) }
	for frame := 0; frame < 2; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	}
	cell := timelineSubtasksTestCell(t, v.boardTimeline(from, to), "parent")
	if len(cell.children) != 1 || cell.children[0].height != timelineChildCompactHeight {
		t.Fatalf("compressed child block did not stay compact: %+v", cell.children)
	}
	labelWidth := timelineChildLabelWidth(v.boardTimeline(from, to).rows[0].children["child"][0], from, to, v.timelineRenderedDayWidth, 733)
	if labelWidth >= timelineChildMinLabelWidth {
		t.Fatalf("fixture must have an unreadable compressed label width, got %g", labelWidth)
	}
}

func TestTimelineWideChildStillShowsItsTitle(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const from, to = tasks.Day("2026-01-01"), tasks.Day("2026-12-31")
	s := tasks.DefaultState()
	s.Tasks = []tasks.Task{{ID: "parent", Title: "Parent", Start: from, Deadline: to, Subtasks: []tasks.Subtask{
		{ID: "child", Title: "Wide child"},
	}}}
	v := &imguiView{a: &app{today: from, state: s}, mode: imguiTimeline,
		timelineStart: from, timelineEnd: to, timelinePeriod: timelineYear}
	viewport := imguiBoardRect{48, 100, 1084, 608}
	draw := func() { v.drawBoardTimeline(viewport) }
	vertices := func(title string) int {
		v.a.state.Tasks[0].Subtasks[0].Title = title
		v.revision++
		for frame := 0; frame < 2; frame++ {
			h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
		}
		return h.VertexCount()
	}
	blank, titled := vertices(""), vertices("Wide child")
	if titled <= blank {
		t.Fatalf("wide child row has no visible title: %d vertices, blank %d", titled, blank)
	}
}

func TestTimelineShowsChildDeadlineWhenParentHasNoDates(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const from, to = tasks.Day("2026-12-21"), tasks.Day("2026-12-27")
	s := tasks.DefaultState()
	s.Tasks = []tasks.Task{{ID: "parent", Title: "Undated parent", Subtasks: []tasks.Subtask{
		{ID: "child", Title: "Child deadline", Deadline: "2026-12-24"},
	}}}
	v := &imguiView{a: &app{today: from, state: s}, mode: imguiTimeline,
		timelineStart: from, timelineEnd: to, timelinePeriod: timelineWeek}
	viewport := imguiBoardRect{48, 100, 1084, 608}
	draw := func() { v.drawBoardTimeline(viewport) }
	for frame := 0; frame < 2; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	}
	l := layoutTimeline(viewport)
	// Leading empty dates are trimmed: the axis starts at the child's earliest
	// visible block (Dec 24), so the child occupies the first column instead of
	// the fourth. It is still content within its measured parent cell, not a
	// fabricated parent date or today's column.
	board := v.boardTimeline(from, to)
	if displayFrom := timelineDisplayStart(board, from, to, timelineScaleDay, false); displayFrom != "2026-12-24" {
		t.Fatalf("display start = %s, want earliest child start 2026-12-24", displayFrom)
	}
	cell := timelineSubtasksTestCell(t, board, "parent")
	child := cell.children[0]
	mouse := ui.Vec{X: l.body.x + v.timelineRenderedDayWidth*0.5, Y: l.body.y + cell.top + child.offset + child.height/2}
	h.Frame(mouse, false, draw)
	h.Frame(mouse, true, draw)
	if v.selected != (tasks.Ref{TaskID: "parent"}) {
		t.Fatalf("child deadline did not select its real parent occurrence: %+v", v.selected)
	}
	h.Frame(ui.Vec{X: mouse.X + v.timelineRenderedDayWidth, Y: mouse.Y}, true, draw)
	if v.timelineDrag != nil || v.a.state.Tasks[0].Start != "" || v.a.state.Tasks[0].Deadline != "" {
		t.Fatal("dragging a child must not reschedule or invent dates on its parent")
	}
}

// Read geometry only after drawBoardTimeline has measured the actual font and
// available width. Tests must not recreate the former fixed child-row layout.
func timelineSubtasksTestCell(t *testing.T, board *imguiBoardTimeline, taskID string) timelineCell {
	t.Helper()
	for index, line := range board.lines {
		if !line.isCategory && line.taskID == taskID {
			if index >= len(board.cells) {
				t.Fatalf("task %q has no measured cell", taskID)
			}
			return board.cells[index]
		}
	}
	t.Fatalf("task %q has no timeline line", taskID)
	return timelineCell{}
}

func TestTimelineWrappedChildTextGrowsOneCellAndMovesFollowingTaskHits(t *testing.T) {
	for _, tc := range []struct{ name, title string }{
		{"Chinese", strings.Repeat("这是需要完整显示并自动换行的中文子任务说明。", 18)},
		{"English", strings.Repeat("A child description must wrap without becoming another task row. ", 12)},
		{"Newlines", "First line\nSecond line\nThird line\nFourth line\nFifth line\nSixth line"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
			defer h.Close()
			const from, to = tasks.Day("2026-12-21"), tasks.Day("2026-12-27")
			s := tasks.DefaultState()
			s.Tasks = []tasks.Task{
				{ID: "parent", Title: "Parent", Start: from, Status: tasks.Pending, Subtasks: []tasks.Subtask{{ID: "child", Title: "Short child", Start: from, Deadline: to}}},
				{ID: "next", Title: "Following task", Start: from.Add(1), Deadline: to, Status: tasks.Pending},
			}
			v := &imguiView{a: &app{today: from, state: s}, mode: imguiTimeline,
				timelineStart: from, timelineEnd: to, timelinePeriod: timelineWeek, timelineAxisScale: timelineScaleDay}
			defer v.cancelClick()
			viewport := imguiBoardRect{48, 100, 1084, 608}
			draw := func() { v.drawBoardTimeline(viewport) }
			settle := func() {
				for frame := 0; frame < 3; frame++ {
					h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
				}
			}
			settle()
			short := timelineSubtasksTestCell(t, v.boardTimeline(from, to), "parent")
			oldNext := timelineSubtasksTestCell(t, v.boardTimeline(from, to), "next")
			shortVertices := h.VertexCount()
			v.a.state.Tasks[0].Subtasks[0].Title = tc.title
			v.revision++
			settle()
			board := v.boardTimeline(from, to)
			parent := timelineSubtasksTestCell(t, board, "parent")
			next := timelineSubtasksTestCell(t, board, "next")
			if len(board.lines) != 3 || len(board.cells) != 3 || len(parent.children) != 1 {
				t.Fatalf("wrapped child created extra task cells: lines=%+v cells=%+v", board.lines, board.cells)
			}
			if parent.height <= short.height || parent.children[0].height <= short.children[0].height {
				t.Fatalf("wrapped child did not grow its one parent cell: short=%+v wrapped=%+v", short, parent)
			}
			if next.top != parent.top+parent.height || next.top-oldNext.top != parent.height-short.height {
				t.Fatalf("following task did not move with the grown cell: parent=%+v next=%+v oldNext=%+v", parent, next, oldNext)
			}
			if h.VertexCount() <= shortVertices {
				t.Fatalf("wrapped child text was not drawn: short=%d wrapped=%d vertices", shortVertices, h.VertexCount())
			}
			l := layoutTimeline(viewport)
			band := parent.children[0]
			// Hit a continuation line, below the former short-child boundary.
			mouse := ui.Vec{X: l.body.x + 60, Y: l.body.y + parent.top + band.offset + band.height - 8}
			h.Frame(mouse, false, draw)
			h.Frame(mouse, true, draw)
			if v.selected != (tasks.Ref{TaskID: "parent", Day: from}) || v.timelineDrag != nil {
				t.Fatalf("wrapped child continuation did not select only its parent: selected=%+v drag=%+v", v.selected, v.timelineDrag)
			}
			h.Frame(mouse, false, draw)
			if len(v.modals) != 1 {
				t.Fatal("wrapped child click did not open its checklist")
			}
			v.modals = nil
			// Both panes must use the shifted task position, not a row index.
			for _, x := range []float32{l.names.x + 70, l.body.x + v.timelineRenderedDayWidth*4.5} {
				v.selected = tasks.Ref{}
				mouse = ui.Vec{X: x, Y: l.body.y + next.top + timelineRowHeight/2}
				h.Frame(mouse, false, draw)
				h.Frame(mouse, true, draw)
				if v.selected != (tasks.Ref{TaskID: "next", Day: from.Add(1)}) {
					t.Fatalf("following task hit at x=%g used stale fixed rows: selected=%+v next=%+v", x, v.selected, next)
				}
				h.Frame(mouse, false, draw)
				v.cancelClick()
			}
			if v.a.state.Tasks[0].Start != from || v.a.state.Tasks[1].Start != from.Add(1) || v.a.state.Tasks[1].Deadline != to || v.a.state.Tasks[0].Status != tasks.Pending || v.a.state.Tasks[1].Status != tasks.Pending {
				t.Fatal("child or following-task selection changed task dates/status")
			}
		})
	}
}

func TestTimelineTallCellScrolledIntoMiddleStillDrawsAndSelectsChild(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const from, to = tasks.Day("2026-12-21"), tasks.Day("2026-12-27")
	title := strings.Repeat("Visible child text in a tall task cell\n", 80) + "Final child line"
	s := tasks.DefaultState()
	s.Tasks = []tasks.Task{
		{ID: "parent", Title: "Tall parent", Start: from, Status: tasks.Pending, Subtasks: []tasks.Subtask{{ID: "child", Title: title, Start: from, Deadline: to}}},
		{ID: "next", Title: "Following task", Start: from.Add(1)},
	}
	v := &imguiView{a: &app{today: from, state: s}, mode: imguiTimeline,
		timelineStart: from, timelineEnd: to, timelinePeriod: timelineWeek}
	defer v.cancelClick()
	viewport := imguiBoardRect{48, 100, 1084, 608}
	draw := func() { v.drawBoardTimeline(viewport) }
	settle := func() {
		for frame := 0; frame < 3; frame++ {
			h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
		}
	}
	settle()
	cell := timelineSubtasksTestCell(t, v.boardTimeline(from, to), "parent")
	l := layoutTimeline(viewport)
	if len(cell.children) != 1 || cell.children[0].height <= 2*l.body.h {
		t.Fatalf("fixture must have one child taller than two viewports: %+v body=%+v", cell, l.body)
	}
	wantedScroll := float32(int(cell.top + cell.children[0].offset + cell.children[0].height/2))
	scrollToMiddle := func() {
		v.timelineScrollY, v.timelineScrollReset = wantedScroll, true
		settle()
	}
	scrollToMiddle()
	if v.timelineScrollY <= cell.top+timelineRowHeight || v.timelineScrollY+l.body.h >= cell.top+cell.height {
		t.Fatalf("fixture did not scroll strictly inside the tall task cell: scroll=%g cell=%+v body=%+v", v.timelineScrollY, cell, l.body)
	}
	titledVertices := h.VertexCount()
	// Keep the identical line/space geometry while removing visible glyphs.
	// A vertex difference now proves text is drawn with its owning cell's top
	// offscreen, rather than merely proving that an invisible hit target exists.
	// The word count stays the same because wrapped height depends on it.
	v.a.state.Tasks[0].Subtasks[0].Title = timelineChildBlanked(title)
	v.revision++
	scrollToMiddle()
	blankCell := timelineSubtasksTestCell(t, v.boardTimeline(from, to), "parent")
	if blankCell.height != cell.height || v.timelineScrollY != wantedScroll {
		t.Fatalf("blank-text control changed viewport geometry: original=%+v blank=%+v scroll=%g want=%g", cell, blankCell, v.timelineScrollY, wantedScroll)
	}
	if blankVertices := h.VertexCount(); titledVertices <= blankVertices {
		t.Fatalf("middle of an offscreen-top cell omitted child text: titled=%d blank=%d vertices", titledVertices, blankVertices)
	}
	v.a.state.Tasks[0].Subtasks[0].Title = title
	v.revision++
	scrollToMiddle()
	mouse := ui.Vec{X: l.body.x + 80, Y: l.body.y + l.body.h/2}
	h.Frame(mouse, false, draw)
	h.Frame(mouse, true, draw)
	if v.selected != (tasks.Ref{TaskID: "parent", Day: from}) || v.timelineDrag != nil {
		t.Fatalf("visible middle of child did not select its offscreen-top parent: selected=%+v drag=%+v", v.selected, v.timelineDrag)
	}
	h.Frame(mouse, false, draw)
	if len(v.modals) != 1 {
		t.Fatal("visible middle of tall child did not open its checklist")
	}
	v.modals = nil
	v.selected = tasks.Ref{}
	mouse.X = l.names.x + 70
	h.Frame(mouse, false, draw)
	h.Frame(mouse, true, draw)
	if v.selected != (tasks.Ref{TaskID: "parent", Day: from}) {
		t.Fatalf("name pane culled the still-visible tall cell: selected=%+v", v.selected)
	}
	if v.a.state.Tasks[0].Start != from || v.a.state.Tasks[0].Status != tasks.Pending || v.timelineDrag != nil {
		t.Fatal("selecting a scrolled child changed its parent or started a schedule drag")
	}
}

func TestTimelineChildCellHeightReflowsAfterWidthAndRevisionChanges(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const from, to = tasks.Day("2026-12-21"), tasks.Day("2026-12-27")
	longTitle := strings.Repeat("A long child description reflows when the timeline width changes. ", 12)
	s := tasks.DefaultState()
	s.Tasks = []tasks.Task{
		{ID: "parent", Title: "Parent", Start: from, Status: tasks.Pending, Subtasks: []tasks.Subtask{{ID: "child", Title: longTitle}}},
		{ID: "next", Title: "Following task", Start: from.Add(1), Status: tasks.Pending},
	}
	v := &imguiView{a: &app{today: from, state: s}, mode: imguiTimeline,
		timelineStart: from, timelineEnd: to, timelinePeriod: timelineWeek}
	viewport := imguiBoardRect{48, 100, 1084, 608}
	draw := func() { v.drawBoardTimeline(viewport) }
	measure := func() (timelineCell, timelineCell) {
		for frame := 0; frame < 3; frame++ {
			h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
		}
		board := v.boardTimeline(from, to)
		if len(board.lines) != 3 || len(board.cells) != 3 {
			t.Fatalf("reflow changed the number of task cells: lines=%+v cells=%+v", board.lines, board.cells)
		}
		parent := timelineSubtasksTestCell(t, board, "parent")
		next := timelineSubtasksTestCell(t, board, "next")
		if next.top != parent.top+parent.height {
			t.Fatalf("following cell has a gap/overlap after reflow: parent=%+v next=%+v", parent, next)
		}
		return parent, next
	}
	wide, wideNext := measure()
	viewport.w = 620
	narrow, narrowNext := measure()
	if narrow.height <= wide.height || narrowNext.top <= wideNext.top || v.revision != 0 {
		t.Fatalf("width-only change did not grow cached cell: wide=%+v narrow=%+v revision=%d", wide, narrow, v.revision)
	}
	viewport.w = 1084
	wideAgain, wideNextAgain := measure()
	if wideAgain.height != wide.height || wideNextAgain.top != wideNext.top {
		t.Fatalf("widening did not shrink back to the original geometry: original=%+v restored=%+v", wide, wideAgain)
	}
	v.a.state.Tasks[0].Subtasks[0].Title = "Short child"
	v.revision++
	short, shortNext := measure()
	if short.height >= wide.height || shortNext.top >= wideNext.top {
		t.Fatalf("text revision did not shrink cell at unchanged width: long=%+v short=%+v", wide, short)
	}
	v.a.state.Tasks[0].Subtasks[0].Title = longTitle
	v.revision++
	longAgain, longNext := measure()
	if longAgain.height != wide.height || longNext.top != wideNext.top {
		t.Fatalf("text revision did not regrow cell at unchanged width: original=%+v restored=%+v", wide, longAgain)
	}
}
