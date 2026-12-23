//go:build cgo && imguitest

package winui

import (
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

// Exercise the actual checklist widgets and SQLite, not just the move helper.
// Input goes directly to an isolated ImGui context, never the desktop.
func TestChecklistDragOrder(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for _, mode := range tasks.TaskSorts {
		for _, gesture := range []string{"down", "up", "tail", "quick-release", "cancel"} {
			t.Run(taskSortKey(mode)+"/"+gesture, func(t *testing.T) {
				v, path := newDragOrderView(t, mode)
				before := dragOrderTitles(v)
				want := []string{before[1], before[2], before[0]}
				headerY := float32(20 + checklistTitleHeight)
				sourceY := headerY + checklistRowHeight/2
				targetY := headerY + 3*checklistRowHeight - 8
				switch gesture {
				case "up":
					sourceY, targetY = headerY+2.5*checklistRowHeight, headerY+4
					want = []string{before[2], before[0], before[1]}
				case "tail":
					targetY = headerY + 3*checklistRowHeight + 30
				case "cancel":
					targetY, want = 500, before // Outside the board.
				}
				frame := dragOrderFrames(t, v)
				frame(80, sourceY, false)
				frame(80, sourceY, false) // Warm up layout/hover.
				frame(80, sourceY, true)
				frame(80, sourceY+10, true)
				if gesture != "quick-release" {
					frame(80, targetY, true)
				}
				frame(80, targetY, false)
				if got := dragOrderTitles(v); !reflect.DeepEqual(got, want) {
					t.Fatalf("drag: got %v, want %v (sort %q, drag %+v)", got, want, v.a.state.Settings.TaskSort, v.dragTask)
				}
				wantMode := tasks.TaskSortManual
				if gesture == "cancel" {
					wantMode = mode
				}
				if v.a.state.Settings.TaskSort != wantMode {
					t.Fatalf("sort mode = %q, want %q", v.a.state.Settings.TaskSort, wantMode)
				}
				if len(v.modals) != 0 || v.clickAction != nil {
					t.Fatal("drag unexpectedly opened or queued a task click action")
				}
				if err := v.a.store.Close(); err != nil {
					t.Fatal(err)
				}
				reopened, err := tasks.Open(path, "")
				if err != nil {
					t.Fatal(err)
				}
				defer reopened.Close()
				v.a.state = reopened.Snapshot()
				v.revision++
				if got := dragOrderTitles(v); !reflect.DeepEqual(got, want) || v.a.state.Settings.TaskSort != wantMode {
					t.Fatalf("restart lost dragged order: %v, mode %q", got, v.a.state.Settings.TaskSort)
				}
			})
		}
	}
}

func TestChecklistDragStillMovesBetweenCategories(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	v, _ := newDragOrderView(t, tasks.TaskSortDefault)
	if err := v.a.store.Update(func(s *tasks.State) error { return s.PutCategory("", "Work") }); err != nil {
		t.Fatal(err)
	}
	v.a.state = v.a.store.Snapshot()
	v.revision++
	rows := v.boardChecklist().rows
	ref := rows[0].Ref()
	frame := dragOrderFrames(t, v)
	// The new empty Work column is first; uncategorized tasks are second.
	y := float32(20 + checklistTitleHeight + checklistRowHeight/2)
	frame(400, y, false)
	frame(400, y, false)
	frame(400, y, true)
	frame(400, y+10, true)
	frame(80, y, true)
	frame(80, y, false)
	row, ok := v.a.state.Occurrence(ref, ref.Day.CalendarTime())
	if !ok || row.Task.CategoryID != v.a.state.Categories[0].ID {
		t.Fatalf("cross-column drop did not move task: %+v", row)
	}
	if v.a.state.Settings.TaskSort != tasks.TaskSortDefault {
		t.Fatal("moving between categories should not change sort mode")
	}
}

func newDragOrderView(t *testing.T, mode tasks.TaskSort) (*imguiView, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	store, err := tasks.Open(path, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	if err := store.Update(func(s *tasks.State) error {
		s.Settings.TaskSort = mode
		// Stored order intentionally differs from the displayed order.
		for _, task := range []tasks.Task{
			{Title: "C", Start: "2026-12-23", Clock: "12:00", ColorID: tasks.DefaultColorID},
			{Title: "A", Start: "2026-12-23", Clock: "08:00", ColorID: tasks.DefaultColorID},
			{Title: "B", Start: "2026-12-23", Clock: "10:00", ColorID: tasks.DefaultColorID},
		} {
			if err := s.PutTask(task); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return &imguiView{a: &app{store: store, state: store.Snapshot(), today: "2026-12-23"}}, path
}

func dragOrderFrames(t *testing.T, v *imguiView) func(x, y float32, down bool) {
	t.Helper()
	h := ui.NewHeadless()
	t.Cleanup(h.Close)
	return func(x, y float32, down bool) {
		h.Frame(ui.Vec{X: x, Y: y}, down, func() {
			if !ui.DragActive() {
				v.dragTask = tasks.Ref{}
			}
			v.drawBoardColumns(imguiBoardRect{20, 20, 600, 400}, v.boardChecklist().columns)
		})
		pending := v.after
		v.after = nil
		for _, action := range pending {
			action()
		}
	}
}

func dragOrderTitles(v *imguiView) []string {
	var titles []string
	for _, row := range v.boardChecklist().rows {
		titles = append(titles, row.Task.Title)
	}
	return titles
}
