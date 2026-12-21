package tasks_test

import (
	"path/filepath"
	"testing"
	"time"

	"todo-desktop/internal/tasks"
)

// A new one-off task can be created directly in any status. Done records a
// completion time so automatic cleanup measures it from creation.
func TestPutTaskCreatesNewOneOffTaskWithChosenStatus(t *testing.T) {
	store := openDB(t, filepath.Join(t.TempDir(), tasks.DatabaseName), "")
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	for _, status := range tasks.Statuses {
		before := len(store.Snapshot().Tasks)
		err := store.Update(func(s *tasks.State) error {
			return s.PutTaskAt(tasks.Task{
				Title:    "新建-" + string(status),
				Start:    "2026-12-21",
				ColorID:  tasks.DefaultColorID,
				Status:   status,
				Subtasks: []tasks.Subtask{{Title: "步骤一"}},
			}, now)
		})
		if err != nil {
			t.Fatalf("create new task with status %q: %v", status, err)
		}
		got := store.Snapshot().Tasks[before]
		if got.Status != status {
			t.Fatalf("new task status = %q, want %q", got.Status, status)
		}
		if status == tasks.Done {
			if got.CompletedAt != now.Unix() {
				t.Fatalf("new done task completedAt = %d, want %d", got.CompletedAt, now.Unix())
			}
		} else if got.CompletedAt != 0 {
			t.Fatalf("new %q task completedAt = %d, want 0", status, got.CompletedAt)
		}
		if got.PreviousStatus != "" {
			t.Fatalf("new %q task previousStatus = %q, want empty", status, got.PreviousStatus)
		}
	}
}
