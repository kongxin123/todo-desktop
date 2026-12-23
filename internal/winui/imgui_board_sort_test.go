//go:build cgo

package winui

import (
	"testing"

	"todo-desktop/internal/tasks"
)

func TestTaskSortKeyCoversEveryMode(t *testing.T) {
	want := map[tasks.TaskSort]string{
		tasks.TaskSortDefault: "default",
		tasks.TaskSortManual:  "manual",
		tasks.TaskSortTitle:   "title",
		tasks.TaskSortStatus:  "status",
	}
	for _, mode := range tasks.TaskSorts {
		if got := taskSortKey(mode); got != want[mode] {
			t.Errorf("taskSortKey(%q) = %q, want %q", mode, got, want[mode])
		}
	}
}

// boardChecklist must pick up sort and pin changes after the view revision
// advances, the same way it picks up task edits.
func TestBoardChecklistReflectsSortAndPinChanges(t *testing.T) {
	s := tasks.DefaultState()
	for _, title := range []string{"乙", "甲"} {
		if err := s.PutTask(tasks.Task{Title: title, Start: "2026-12-10", ColorID: tasks.DefaultColorID}); err != nil {
			t.Fatal(err)
		}
	}
	v := &imguiView{a: &app{state: s, today: "2026-12-10"}}
	first := v.boardChecklist()
	if len(first.rows) != 2 || first.rows[0].Task.Title != "乙" {
		t.Fatalf("default order = %v", first.rows)
	}
	// Switch to manual order and pin the second task; both need a new cache key.
	s.Settings.TaskSort = tasks.TaskSortManual
	if err := s.SetTaskPinned(s.Tasks[1].ID, true); err != nil {
		t.Fatal(err)
	}
	v.a.state = s
	v.revision++
	next := v.boardChecklist()
	if next == first {
		t.Fatal("checklist cache was not rebuilt after sort and pin changes")
	}
	if len(next.rows) != 2 || next.rows[0].Task.Title != "甲" || !next.rows[0].Task.Pinned {
		t.Fatalf("pinned manual order = %v", next.rows)
	}
	if next.key.date != tasks.Day("2026-12-10") {
		t.Fatalf("key date = %s", next.key.date)
	}
}
