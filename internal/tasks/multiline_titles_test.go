package tasks_test

import (
	"path/filepath"
	"testing"

	"todo-desktop/internal/tasks"
)

func TestTaskAndSubtaskTitlesKeepLineBreaks(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	store := openDB(t, path, "")
	updateTaskState(t, store, func(s *tasks.State) error {
		return s.PutTask(tasks.Task{
			Title: "  第一行\r\n第二行\n", Start: "2026-12-10", ColorID: tasks.DefaultColorID,
			Subtasks: []tasks.Subtask{{Title: " 检查清单\r\n勾选完成 "}},
		})
	})
	task := store.Snapshot().Tasks[0]
	if want := "第一行\n第二行"; task.Title != want {
		t.Fatalf("title = %q, want %q", task.Title, want)
	}
	if len(task.Subtasks) != 1 || task.Subtasks[0].Title != "检查清单\n勾选完成" {
		t.Fatalf("subtask title not preserved: %+v", task.Subtasks)
	}
	// A title that only wraps blank space is still rejected as empty.
	if err := store.Update(func(s *tasks.State) error {
		return s.PutTask(tasks.Task{Title: "\n \r\n", Start: "2026-12-10", ColorID: tasks.DefaultColorID})
	}); err == nil {
		t.Fatal("accepted a title made only of line breaks")
	}
}

func TestMultilineTitleValidationCountsCharactersNotLines(t *testing.T) {
	state := tasks.DefaultState()
	long := ""
	for range 11 {
		// Newlines do not count toward the 120-character title limit.
		long += "一二三四五六七八九十\n"
	}
	if err := state.PutTask(tasks.Task{Title: long, Start: "2026-12-10", ColorID: tasks.DefaultColorID}); err != nil {
		t.Fatalf("a multi-line title within the character limit was rejected: %v", err)
	}
}
