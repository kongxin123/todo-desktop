package tasks_test

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"todo-desktop/internal/tasks"
)

func assertSubtaskProgress(t *testing.T, state tasks.State, ref tasks.Ref, done, total int) tasks.Occurrence {
	t.Helper()
	row, ok := state.Occurrence(ref, time.Time{})
	if !ok {
		t.Fatalf("missing task occurrence %+v", ref)
	}
	if d, n := row.SubtaskProgress(); d != done || n != total {
		t.Fatalf("subtask progress on %q = %d/%d, want %d/%d", ref.Day, d, n, done, total)
	}
	return row
}

func updateTaskState(t *testing.T, store *tasks.Store, change func(*tasks.State) error) {
	t.Helper()
	if err := store.Update(change); err != nil {
		t.Fatal(err)
	}
}

func TestSubtasksSaveOnExistingSQLiteAndSurviveEdits(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	seedSQLiteV1(t, path)
	store := openDB(t, path, "")
	ref := tasks.Ref{TaskID: "single"}
	row := assertSubtaskProgress(t, store.Snapshot(), ref, 0, 0)
	next := row.Task
	next.Subtasks = []tasks.Subtask{{Title: " 配齐材料 "}, {Title: "提交订单"}}
	updateTaskState(t, store, func(s *tasks.State) error { return s.PutTask(next) })
	row = assertSubtaskProgress(t, store.Snapshot(), ref, 0, 2)
	first, second := row.Task.Subtasks[0], row.Task.Subtasks[1]
	if first.ID == "" || second.ID == "" || first.ID == second.ID || first.Title != "配齐材料" || row.Status != tasks.Done {
		t.Fatal("adding named subtasks did not preserve their order and the parent status")
	}
	updateTaskState(t, store, func(s *tasks.State) error { return s.SetStatus(ref, tasks.Pending) })
	updateTaskState(t, store, func(s *tasks.State) error { return s.SetSubtaskDone(ref, first.ID, true) })
	updateTaskState(t, store, func(s *tasks.State) error { return s.SetSubtaskDone(ref, second.ID, true) })
	row = assertSubtaskProgress(t, store.Snapshot(), ref, 2, 2)
	if row.Status != tasks.Pending {
		t.Fatal("checking all subtasks completed the parent")
	}
	before := store.Snapshot()
	if err := store.Update(func(s *tasks.State) error {
		if err := s.SetSubtaskDone(ref, first.ID, false); err != nil {
			return err
		}
		return errors.New("cancel test update")
	}); err == nil || !reflect.DeepEqual(before, store.Snapshot()) {
		t.Fatalf("abandoned subtask change leaked into the store (error: %v)", err)
	}

	// Rename and reschedule the one-off parent, keep one item and add a new one.
	next = row.Task
	next.Start = "2026-12-08"
	next.Subtasks = []tasks.Subtask{{ID: second.ID, Title: "确认订单"}, {Title: "归档"}}
	updateTaskState(t, store, func(s *tasks.State) error { return s.PutTask(next) })
	ref.Day = next.Start
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store = openDB(t, path, "")
	row = assertSubtaskProgress(t, store.Snapshot(), ref, 1, 2)
	kept := row.Task.Subtasks[0]
	if kept.ID != second.ID || kept.Title != "确认订单" || !row.SubtaskDone(kept) || row.SubtaskDone(row.Task.Subtasks[1]) {
		t.Fatal("renaming or reordering a subtask lost its identity or mixed up completion")
	}
	updateTaskState(t, store, func(s *tasks.State) error { return s.SetSubtaskDone(ref, kept.ID, false) })
	assertSubtaskProgress(t, openDB(t, path, "").Snapshot(), ref, 0, 2)
	updateTaskState(t, store, func(s *tasks.State) error { return s.DeleteTask(ref.TaskID) })
	if _, ok := openDB(t, path, "").Snapshot().Occurrence(ref, time.Time{}); ok {
		t.Fatal("deleted parent and subtasks were not removed")
	}
}

func TestRecurringSubtaskChecksAreIndependentAndFollowValidDates(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	store := openDB(t, path, "")
	draft := tasks.Task{Title: "每日检查", ColorID: tasks.DefaultColorID, Start: "2026-12-07",
		Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}, Subtasks: []tasks.Subtask{{Title: "整理"}, {Title: "核对"}}}
	updateTaskState(t, store, func(s *tasks.State) error { return s.PutTask(draft) })
	task := store.Snapshot().Tasks[0]
	first := tasks.Ref{TaskID: task.ID, Day: "2026-12-07"}
	second := tasks.Ref{TaskID: task.ID, Day: "2026-12-08"}
	item := task.Subtasks[0].ID
	updateTaskState(t, store, func(s *tasks.State) error { return s.SetSubtaskDone(first, item, true) })
	assertSubtaskProgress(t, store.Snapshot(), first, 1, 2)
	assertSubtaskProgress(t, store.Snapshot(), second, 0, 2)
	updateTaskState(t, store, func(s *tasks.State) error { return s.SetStatus(second, tasks.Done) })
	if row := assertSubtaskProgress(t, store.Snapshot(), second, 0, 2); row.Status != tasks.Done {
		t.Fatal("finishing a parent did not retain independent subtask progress")
	}
	updateTaskState(t, store, func(s *tasks.State) error { return s.SetSubtaskDone(second, item, true) })
	assertSubtaskProgress(t, openDB(t, path, "").Snapshot(), second, 1, 2)

	// Skip the second date, then restore the daily rule. The skipped date's
	// old check must not reappear, but the still-valid first date keeps its check.
	next := store.Snapshot().Tasks[0]
	next.Repeat.Every = 2
	updateTaskState(t, store, func(s *tasks.State) error { return s.PutTask(next) })
	if err := store.Update(func(s *tasks.State) error { return s.SetSubtaskDone(second, item, true) }); err == nil {
		t.Fatal("accepted a check on a date that no longer occurs")
	}
	next.Repeat.Every = 1
	updateTaskState(t, store, func(s *tasks.State) error { return s.PutTask(next) })
	saved := openDB(t, path, "").Snapshot()
	assertSubtaskProgress(t, saved, first, 1, 2)
	assertSubtaskProgress(t, saved, second, 0, 2)
}

func TestBlankSubtaskCannotBeSaved(t *testing.T) {
	store := openDB(t, filepath.Join(t.TempDir(), tasks.DatabaseName), "")
	err := store.Update(func(s *tasks.State) error {
		return s.PutTask(tasks.Task{Title: "验证", ColorID: tasks.DefaultColorID, Subtasks: []tasks.Subtask{{Title: "  "}}})
	})
	if err == nil || len(store.Snapshot().Tasks) != 0 {
		t.Fatalf("invalid subtask partially saved its parent (error: %v)", err)
	}
}

func TestEnsureSubtaskIDsAssignsMissingIDsOnly(t *testing.T) {
	task := tasks.Task{Subtasks: []tasks.Subtask{{Title: "新增一"}, {ID: "keep", Title: "保留"}}}
	if err := task.EnsureSubtaskIDs(); err != nil {
		t.Fatal(err)
	}
	if task.Subtasks[0].ID == "" || task.Subtasks[1].ID != "keep" {
		t.Fatalf("subtask IDs = %q/%q, want a generated ID and the existing ID", task.Subtasks[0].ID, task.Subtasks[1].ID)
	}
	first := task.Subtasks[0].ID
	if err := task.EnsureSubtaskIDs(); err != nil {
		t.Fatal(err)
	}
	if task.Subtasks[0].ID != first {
		t.Fatalf("second EnsureSubtaskIDs changed ID %q to %q", first, task.Subtasks[0].ID)
	}
}

func TestSubtaskStatusesPersistAndStayIndependentPerOccurrence(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	store := openDB(t, path, "")
	updateTaskState(t, store, func(s *tasks.State) error {
		return s.PutTask(tasks.Task{Title: "每日检查", ColorID: tasks.DefaultColorID, Start: "2026-12-07",
			Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}, Subtasks: []tasks.Subtask{{Title: "整理"}, {Title: "核对"}}})
	})
	task := store.Snapshot().Tasks[0]
	first := tasks.Ref{TaskID: task.ID, Day: "2026-12-07"}
	second := tasks.Ref{TaskID: task.ID, Day: "2026-12-08"}
	firstItem, secondItem := task.Subtasks[0].ID, task.Subtasks[1].ID
	for _, status := range []tasks.Status{tasks.Active, tasks.Canceled, tasks.Done, tasks.Pending} {
		updateTaskState(t, store, func(s *tasks.State) error { return s.SetSubtaskStatus(first, firstItem, status) })
		row, _ := store.Snapshot().Occurrence(first, time.Time{})
		if got := row.SubtaskStatus(row.Task.Subtasks[0]); got != status {
			t.Fatalf("subtask status = %q, want %q", got, status)
		}
		if other, _ := store.Snapshot().Occurrence(second, time.Time{}); other.SubtaskStatus(other.Task.Subtasks[0]) != tasks.Pending {
			t.Fatalf("status on %s spilled to %s", first.Day, second.Day)
		}
		if row.SubtaskDone(row.Task.Subtasks[0]) != (status == tasks.Done) {
			t.Fatalf("done checkbox disagrees with status %q", status)
		}
	}
	updateTaskState(t, store, func(s *tasks.State) error { return s.SetSubtaskStatus(first, secondItem, tasks.Active) })
	if err := store.Update(func(s *tasks.State) error { return s.SetSubtaskStatus(first, firstItem, tasks.Overdue) }); err == nil {
		t.Fatal("accepted a derived overdue subtask status")
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openDB(t, path, "")
	row, _ := reopened.Snapshot().Occurrence(first, time.Time{})
	if row.SubtaskStatus(row.Task.Subtasks[0]) != tasks.Pending || row.SubtaskStatus(row.Task.Subtasks[1]) != tasks.Active {
		t.Fatalf("reopened subtask statuses = %q/%q", row.SubtaskStatus(row.Task.Subtasks[0]), row.SubtaskStatus(row.Task.Subtasks[1]))
	}
}

func TestSubtaskStatusUpgradesLegacyCompletedJSONAndKeepsStatusesOnEdit(t *testing.T) {
	var task tasks.Task
	legacy := `{"id":"t","title":"旧任务","subtasks":[{"id":"a","title":"准备","completed":{"":{}}},{"id":"b","title":"核对","completed":{"2026-12-07":{}}}]}`
	if err := json.Unmarshal([]byte(legacy), &task); err != nil {
		t.Fatal(err)
	}
	if task.Subtasks[0].Statuses[""] != tasks.Done || task.Subtasks[1].Statuses["2026-12-07"] != tasks.Done {
		t.Fatalf("legacy completed subtasks did not become Done: %+v", task.Subtasks)
	}
	store := openDB(t, filepath.Join(t.TempDir(), tasks.DatabaseName), "")
	updateTaskState(t, store, func(s *tasks.State) error {
		return s.PutTask(tasks.Task{Title: "整理", ColorID: tasks.DefaultColorID, Start: "2026-12-07",
			Subtasks: []tasks.Subtask{{ID: "a", Title: "准备"}, {ID: "b", Title: "核对"}}})
	})
	ref := tasks.Ref{TaskID: store.Snapshot().Tasks[0].ID, Day: "2026-12-07"}
	updateTaskState(t, store, func(s *tasks.State) error { return s.SetSubtaskStatus(ref, "a", tasks.Active) })
	updateTaskState(t, store, func(s *tasks.State) error { return s.SetSubtaskStatus(ref, "b", tasks.Canceled) })
	next := store.Snapshot().Tasks[0]
	next.Title = "整理（改）"
	updateTaskState(t, store, func(s *tasks.State) error { return s.PutTask(next) })
	row, _ := store.Snapshot().Occurrence(ref, time.Time{})
	if row.SubtaskStatus(row.Task.Subtasks[0]) != tasks.Active || row.SubtaskStatus(row.Task.Subtasks[1]) != tasks.Canceled {
		t.Fatalf("editing the task lost subtask statuses: %+v", row.Task.Subtasks)
	}
}
