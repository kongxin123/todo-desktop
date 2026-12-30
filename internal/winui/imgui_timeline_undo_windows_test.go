//go:build cgo && imguitest

package winui

import (
	"path/filepath"
	"runtime"
	"testing"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

func newTimelineUndoView(t *testing.T, from, to tasks.Day, list ...tasks.Task) *imguiView {
	t.Helper()
	store, err := tasks.Open(filepath.Join(t.TempDir(), tasks.DatabaseName), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	if err := store.Update(func(s *tasks.State) error {
		// PutTask treats a pre-set ID as an update to an existing task, so
		// append the fixtures directly.
		for _, task := range list {
			if task.ColorID == "" {
				task.ColorID = tasks.DefaultColorID
			}
			s.Tasks = append(s.Tasks, task)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return &imguiView{a: &app{store: store, state: store.Snapshot(), today: from}, mode: imguiTimeline,
		timelineStart: from, timelineEnd: to, timelinePeriod: timelineCustom, timelineAxisScale: timelineScaleDay}
}

// Drag a one-off task two days right, then use the footer undo to restore it.
func TestTimelineDragCommitOffersOneShotUndo(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const from, to = tasks.Day("2026-12-07"), tasks.Day("2026-12-13")
	v := newTimelineUndoView(t, from, to,
		tasks.Task{ID: "parent", Title: "Parent", Start: "2026-12-10", Deadline: "2026-12-12", Status: tasks.Pending})
	defer v.cancelClick()
	viewport := imguiBoardRect{48, 100, 1084, 608}
	draw := func() { v.drawBoardTimeline(viewport) }
	for frame := 0; frame < 3; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	}
	l := layoutTimeline(viewport)
	dayWidth := v.timelineRenderedDayWidth
	// Leading empty dates are trimmed: the task starts Dec 10, the first column.
	press := ui.Vec{X: l.body.x + 0.5*dayWidth, Y: l.body.y + timelineRowHeight*1.5}
	h.Frame(press, false, draw)
	h.Frame(press, true, draw)
	motion := ui.Vec{X: press.X + 2*dayWidth, Y: press.Y}
	h.Frame(motion, true, draw)
	h.Frame(motion, false, draw)
	if got := v.a.state.Tasks[0]; got.Start != "2026-12-12" || got.Deadline != "2026-12-14" {
		t.Fatalf("drag did not reschedule the task: %+v", got)
	}
	if u := v.timelineUndoEntry(); u == nil || u.oldStart != "2026-12-10" || u.oldDeadline != "2026-12-12" {
		t.Fatalf("drag commit did not record an undo entry: %+v", u)
	}
	// The undo link sits in the free space beside the footer actions on a wide
	// layout; click its center using the same width formula as drawTimelineUndo.
	var width float32
	h.Frame(ui.Vec{X: -100, Y: -100}, false, func() {
		width = min(float32(120), max(float32(56), ui.TextSize(tr("timeline.undo"), epFontSize).X+28))
	})
	mouse := ui.Vec{X: l.actions.x + l.actions.w - width/2, Y: l.actions.y + epControlHeight/2}
	for frame := 0; frame < 2; frame++ {
		h.Frame(mouse, false, draw)
	}
	h.Frame(mouse, true, draw)
	h.Frame(mouse, false, draw)
	if got := v.a.state.Tasks[0]; got.Start != "2026-12-10" || got.Deadline != "2026-12-12" {
		t.Fatalf("undo link did not restore the previous dates: %+v", got)
	}
	if v.timelineUndoEntry() != nil {
		t.Fatal("undo entry survived its one-shot use")
	}
	// The link disappears after use: another click must not reschedule again.
	h.Frame(mouse, false, draw)
	h.Frame(mouse, true, draw)
	h.Frame(mouse, false, draw)
	if got := v.a.state.Tasks[0]; got.Start != "2026-12-10" || got.Deadline != "2026-12-12" {
		t.Fatalf("reused undo link changed the restored dates: %+v", got)
	}
}

// Any later state change (here a status update) invalidates the one-shot undo,
// and the link is not drawn.
func TestTimelineUndoClearsAfterAnotherChange(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	const from, to = tasks.Day("2026-12-07"), tasks.Day("2026-12-13")
	v := newTimelineUndoView(t, from, to,
		tasks.Task{ID: "parent", Title: "Parent", Start: "2026-12-10", Deadline: "2026-12-12", Status: tasks.Pending})
	defer v.cancelClick()
	viewport := imguiBoardRect{48, 100, 1084, 608}
	draw := func() { v.drawBoardTimeline(viewport) }
	for frame := 0; frame < 3; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	}
	l := layoutTimeline(viewport)
	dayWidth := v.timelineRenderedDayWidth
	// Leading empty dates are trimmed: the task starts Dec 10, the first column.
	press := ui.Vec{X: l.body.x + 0.5*dayWidth, Y: l.body.y + timelineRowHeight*1.5}
	h.Frame(press, false, draw)
	h.Frame(press, true, draw)
	motion := ui.Vec{X: press.X + 2*dayWidth, Y: press.Y}
	h.Frame(motion, true, draw)
	h.Frame(motion, false, draw)
	if v.timelineUndoEntry() == nil {
		t.Fatal("fixture did not record an undo entry")
	}
	// Another update bumps the revision and invalidates the entry.
	if err := v.update(func(s *tasks.State) error {
		return s.SetStatus(tasks.Ref{TaskID: "parent", Day: "2026-12-12"}, tasks.Active)
	}); err != nil {
		t.Fatal(err)
	}
	h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	if v.timelineUndoEntry() != nil {
		t.Fatal("another state change did not clear the stale undo entry")
	}
	var width float32
	h.Frame(ui.Vec{X: -100, Y: -100}, false, func() {
		width = min(float32(120), max(float32(56), ui.TextSize(tr("timeline.undo"), epFontSize).X+28))
	})
	mouse := ui.Vec{X: l.actions.x + l.actions.w - width/2, Y: l.actions.y + epControlHeight/2}
	h.Frame(mouse, false, draw)
	h.Frame(mouse, true, draw)
	h.Frame(mouse, false, draw)
	if got := v.a.state.Tasks[0]; got.Start != "2026-12-12" || got.Deadline != "2026-12-14" {
		t.Fatalf("clicking where the stale link was changed the task: %+v", got)
	}
}

// Session-only title widths must not accumulate for deleted tasks or stale
// occurrence references.
func TestTimelineDisplayWidthsPruneDeletedAndStaleRefs(t *testing.T) {
	const from, to = tasks.Day("2026-12-07"), tasks.Day("2026-12-13")
	v := newTimelineUndoView(t, from, to,
		tasks.Task{ID: "keep", Title: "Keep", Start: "2026-12-10", Deadline: "2026-12-12", Status: tasks.Pending})
	live := tasks.Ref{TaskID: "keep", Day: "2026-12-10"}
	staleDay := tasks.Ref{TaskID: "keep", Day: "2026-12-11"}
	deleted := tasks.Ref{TaskID: "gone", Day: "2026-12-10"}
	v.timelineDisplayWidths = map[tasks.Ref]float32{live: 240, staleDay: 180, deleted: 200}
	v.pruneTimelineDisplayWidths()
	if v.timelineDisplayWidths[live] != 240 {
		t.Fatalf("live display width was pruned: %+v", v.timelineDisplayWidths)
	}
	if _, ok := v.timelineDisplayWidths[staleDay]; ok {
		t.Fatalf("stale occurrence width survived: %+v", v.timelineDisplayWidths)
	}
	if _, ok := v.timelineDisplayWidths[deleted]; ok {
		t.Fatalf("deleted task width survived: %+v", v.timelineDisplayWidths)
	}
}

// The checklist dialog must keep the "set time & reminder" link inside the
// dialog body even with a long wrapped schedule summary at 600px width.
func TestSubtaskChecklistKeepsScheduleLinkInsideDialog(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 900, Y: 600}})
	defer h.Close()
	s := tasks.DefaultState()
	s.Tasks = []tasks.Task{{
		ID: "parent", Title: "Parent", Start: "2026-12-10", Deadline: "2026-12-20", Status: tasks.Pending, ColorID: tasks.DefaultColorID,
		Subtasks: []tasks.Subtask{{
			ID: "child", Title: "Child",
			Reminder: tasks.ReminderOptions{Enabled: true, Delivery: tasks.ReminderDesktop, Anchor: tasks.ReminderAnchorTask, LeadMinutes: 15},
		}},
	}}
	v := &imguiView{a: &app{today: "2026-12-10", state: s}}
	v.subtaskChecklist(tasks.Ref{TaskID: "parent", Day: "2026-12-10"})
	draw := func() { v.drawModal() }
	for frame := 0; frame < 3; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
	}
	// The modal is centered in the 900x600 headless display at 600x470: x 150..750,
	// y 65..535. The link is a wrapped line followed by its own link row; find
	// the link by scanning the body rows and require the hit to lie inside the
	// modal's horizontal bounds.
	clicked := false
	for y := float32(240); y < 360 && !clicked; y += 4 {
		for x := float32(160); x < 744; x += 8 {
			h.Frame(ui.Vec{X: x, Y: y}, false, draw)
			h.Frame(ui.Vec{X: x, Y: y}, true, draw)
			h.Frame(ui.Vec{X: x, Y: y}, false, draw)
			if len(v.modals) > 1 {
				clicked = true
				break
			}
		}
	}
	if !clicked {
		t.Fatal("schedule link is not clickable inside the 600px checklist dialog")
	}
}
