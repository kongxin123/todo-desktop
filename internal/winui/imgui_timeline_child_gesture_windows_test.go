//go:build cgo && imguitest

package winui

import (
	"runtime"
	"strings"
	"testing"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

func TestTimelineChildGestureKeepsPressOccurrenceAndRejectsDrags(t *testing.T) {
	for _, name := range []string{
		"click", "neighbor within slop", "Monday to Tuesday", "drag and return",
		"long description drag", "leave and reenter", "scroll and return", "scroll cell out and return",
		"release while culled", "pointer canceled", "click canceled",
	} {
		t.Run(name, func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
			defer h.Close()
			const from, to = tasks.Day("2026-12-21"), tasks.Day("2026-12-27")
			child := tasks.Subtask{ID: "child", Title: strings.Repeat("Wrapped child description stays inside its parent.\n", 60)}
			parent := tasks.Task{ID: "parent", Title: "Daily parent", Start: from, Status: tasks.Pending,
				Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}, Subtasks: []tasks.Subtask{child}}
			s := tasks.DefaultState()
			s.Tasks = []tasks.Task{parent}
			if name == "scroll cell out and return" || name == "release while culled" {
				// Leave enough content below the pressed task to cull its entire
				// cell, rather than just scrolling inside its tall child band.
				s.Tasks = append(s.Tasks, tasks.Task{ID: "next", Title: "Following parent", Start: from.Add(1),
					Status: tasks.Pending, Subtasks: []tasks.Subtask{child}})
			}
			v := &imguiView{a: &app{today: from, state: s}, mode: imguiTimeline,
				timelineStart: from, timelineEnd: to, timelinePeriod: timelineWeek, timelineAxisScale: timelineScaleDay,
				selected: tasks.Ref{TaskID: "parent", Day: from.Add(1)}}
			defer v.cancelClick()
			viewport := imguiBoardRect{48, 100, 1084, 608}
			cancelPointer := false
			draw := func() {
				if cancelPointer {
					ui.MarkPointerCanceled()
					cancelPointer = false
				}
				v.drawBoardTimeline(viewport)
			}
			for frame := 0; frame < 3; frame++ {
				h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
			}
			board := v.boardTimeline(from, to)
			cell := timelineSubtasksTestCell(t, board, "parent")
			if len(board.rows[board.rowByID["parent"]].children[child.ID]) != 7 {
				t.Fatal("fixture must contain seven child occurrences in one band")
			}
			l := layoutTimeline(viewport)
			if cell.children[0].height <= l.body.h {
				t.Fatal("fixture must have a scrollable long-description band")
			}
			// Straddle Monday/Tuesday with only two pixels of movement. Even a
			// valid release over Tuesday must open Monday's captured occurrence.
			press := ui.Vec{X: l.body.x + v.timelineRenderedDayWidth - 1,
				Y: l.body.y + cell.top + cell.children[0].offset + 20}
			h.Frame(press, false, draw)
			h.Frame(press, true, draw)
			wantRef := tasks.Ref{TaskID: "parent", Day: from}
			if v.selected != wantRef || v.timelineChildGesture == nil || v.timelineChildGesture.ref != wantRef {
				t.Fatalf("press did not capture Monday: selected=%+v gesture=%+v", v.selected, v.timelineChildGesture)
			}
			release := press
			wantOpen := false
			switch name {
			case "click":
				wantOpen = true
			case "neighbor within slop":
				release.X += 2
				wantOpen = true
			case "Monday to Tuesday", "drag and return":
				release.X += v.timelineRenderedDayWidth
				h.Frame(release, true, draw)
				if name == "drag and return" {
					release = press
					h.Frame(release, true, draw)
				}
			case "long description drag":
				release.Y += 100
				h.Frame(release, true, draw)
			case "leave and reenter":
				h.Frame(ui.Vec{X: l.names.x + 10, Y: press.Y}, true, draw)
				h.Frame(press, true, draw)
			case "scroll and return":
				for _, offset := range []float32{100, 0} {
					v.timelineScrollY, v.timelineScrollReset = offset, true
					h.Frame(press, true, draw)
					h.Frame(press, true, draw)
					if v.timelineScrollY != offset {
						t.Fatalf("fixture did not scroll: got %g want %g", v.timelineScrollY, offset)
					}
				}
			case "scroll cell out and return", "release while culled":
				v.timelineScrollY, v.timelineScrollReset = cell.top+cell.height+10, true
				for frame := 0; frame < 2; frame++ {
					h.Frame(press, true, draw)
				}
				if v.timelineScrollY < cell.top+cell.height {
					t.Fatalf("fixture did not cull the pressed task: scroll=%g cell=%+v", v.timelineScrollY, cell)
				}
				if gesture := v.timelineChildGesture; gesture == nil || !gesture.canceled {
					t.Fatal("scrolling a child out of view did not cancel its gesture")
				}
				if name == "scroll cell out and return" {
					v.timelineScrollY, v.timelineScrollReset = 0, true
					h.Frame(press, true, draw)
					h.Frame(press, true, draw)
				}
			case "pointer canceled":
				cancelPointer = true
				h.Frame(press, true, draw)
			case "click canceled":
				v.cancelClick()
			}
			h.Frame(release, false, draw)
			wantModals := 0
			if wantOpen {
				wantModals = 1
			}
			if len(v.modals) != wantModals || v.selected != wantRef {
				t.Fatalf("release retargeted or activated a canceled gesture: modals=%d want=%d selected=%+v", len(v.modals), wantModals, v.selected)
			}
			if v.timelineChildGesture != nil {
				t.Fatal("child gesture survived mouse release")
			}
			if v.timelineDrag != nil || v.clickID != 0 || v.a.state.Tasks[0].Start != from || v.a.state.Tasks[0].Status != tasks.Pending {
				t.Fatal("child gesture started a parent action or changed its schedule/status")
			}
		})
	}
}
