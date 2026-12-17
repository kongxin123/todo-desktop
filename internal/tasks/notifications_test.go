package tasks_test

import (
	"testing"
	"time"

	"todo-desktop/internal/tasks"
)

func TestNotificationOccurrenceFallsBackToTaskDate(t *testing.T) {
	s := tasks.DefaultState()
	if err := s.PutTask(tasks.Task{Title: "提交", Start: "2026-12-10", Deadline: "2026-12-12",
		ColorID: tasks.DefaultColorID}); err != nil {
		t.Fatal(err)
	}
	id := s.Tasks[0].ID
	// Deadline, overdue and advance entries can store the deadline date even
	// though the one-off task itself lives on its start date.
	for _, day := range []tasks.Day{"2026-12-12", "2026-12-15", ""} {
		n := tasks.Notification{TaskID: id, Day: day}
		row, ok := s.OccurrenceForNotification(n, "2026-12-17", time.Now())
		if !ok || row.Day != "2026-12-10" || row.Task.ID != id {
			t.Fatalf("occurrence for notification day %q = %+v, ok=%v; want task start 2026-12-10", day, row, ok)
		}
	}
	if _, ok := s.OccurrenceForNotification(tasks.Notification{TaskID: "missing"}, "2026-12-17", time.Now()); ok {
		t.Fatal("a notification for a deleted task must not resolve")
	}
}

func TestNotificationOccurrenceKeepsRecurringDateAndFallsBackWhenGone(t *testing.T) {
	s := tasks.DefaultState()
	if err := s.PutTask(tasks.Task{Title: "日报", Start: "2026-12-01", ColorID: tasks.DefaultColorID,
		Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 2}}); err != nil {
		t.Fatal(err)
	}
	id := s.Tasks[0].ID
	// 2026-12-03 is a valid odd-day occurrence and keeps its own date.
	n := tasks.Notification{TaskID: id, Day: "2026-12-03"}
	row, ok := s.OccurrenceForNotification(n, "2026-12-17", time.Now())
	if !ok || row.Day != "2026-12-03" {
		t.Fatalf("recurring occurrence = %+v, ok=%v; want 2026-12-03", row, ok)
	}
	// 2026-12-04 is not an occurrence of the every-2-days rule; fall back to
	// the series date on or after today.
	n.Day = "2026-12-04"
	row, ok = s.OccurrenceForNotification(n, "2026-12-17", time.Now())
	if !ok || row.Day != "2026-12-17" {
		t.Fatalf("stale recurring occurrence = %+v, ok=%v; want 2026-12-17", row, ok)
	}
}
