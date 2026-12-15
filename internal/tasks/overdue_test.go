package tasks_test

import (
	"testing"

	"todo-desktop/internal/tasks"
)

func TestOverdueStatusIsDerivedFromDeadlineAndStoredStatusIsUnchanged(t *testing.T) {
	s := tasks.DefaultState()
	task := deadlineTask(t, &s, tasks.Task{Title: "提交方案", Deadline: "2026-12-12"})
	ref := tasks.Ref{TaskID: task.ID, Day: task.Start}

	// Before the end of the deadline day the task is still pending.
	if row, ok := s.Occurrence(ref, reminderDate(12, 23, 59)); !ok || row.Status != tasks.Pending {
		t.Fatalf("before deadline: %+v", row)
	}
	// After the deadline the derived status is overdue, while the stored one stays pending.
	row, ok := s.Occurrence(ref, reminderDate(13, 0, 0))
	if !ok || row.Status != tasks.Overdue || row.StoredStatus() != tasks.Pending {
		t.Fatalf("after deadline: status=%q stored=%q ok=%v", row.Status, row.StoredStatus(), ok)
	}
	// The overdue state must not be stored or accepted as a manual status.
	if err := s.SetStatus(ref, tasks.Overdue); err == nil {
		t.Fatal("overdue must not be accepted as a stored status")
	}
	// Editing the task resets the stored status and never persists overdue.
	edited := task
	edited.Status = tasks.Overdue
	if err := s.PutTask(edited); err != nil {
		t.Fatal(err)
	}
	if saved := s.Tasks[0]; saved.Status != tasks.Pending {
		t.Fatalf("saving must not persist the derived overdue status, got %q", saved.Status)
	}
}

func TestOverdueStatusRespectsDeadlineClockAndClosedStatuses(t *testing.T) {
	s := tasks.DefaultState()
	timed := deadlineTask(t, &s, tasks.Task{Title: "带时间", Deadline: "2026-12-12", DeadlineClock: "18:00"})
	ref := tasks.Ref{TaskID: timed.ID, Day: timed.Start}
	if row, _ := s.Occurrence(ref, reminderDate(12, 18, 0)); row.Status != tasks.Pending {
		t.Fatalf("at the deadline time the task is not overdue yet: %q", row.Status)
	}
	if row, _ := s.Occurrence(ref, reminderDate(12, 18, 1)); row.Status != tasks.Overdue {
		t.Fatalf("after the deadline time the task is overdue: %q", row.Status)
	}
	for _, closed := range []tasks.Status{tasks.Done, tasks.Canceled} {
		if err := s.SetStatus(ref, closed); err != nil {
			t.Fatal(err)
		}
		if row, _ := s.Occurrence(ref, reminderDate(20, 0, 0)); row.Status != closed {
			t.Fatalf("closed task must stay %q, got %q", closed, row.Status)
		}
	}
	// Active tasks past the deadline are shown as overdue too.
	if err := s.SetStatus(ref, tasks.Active); err != nil {
		t.Fatal(err)
	}
	if row, _ := s.Occurrence(ref, reminderDate(20, 0, 0)); row.Status != tasks.Overdue || row.StoredStatus() != tasks.Active {
		t.Fatalf("active task past deadline: status=%q stored=%q", row.Status, row.StoredStatus())
	}
}

func TestOverdueStatusFiltersAndCalendarViews(t *testing.T) {
	s := tasks.DefaultState()
	overdue := deadlineTask(t, &s, tasks.Task{Title: "逾期", Start: "2026-12-09", Deadline: "2026-12-10"})
	future := deadlineTask(t, &s, tasks.Task{Title: "未到期", Start: "2026-12-09", Deadline: "2026-12-20"})
	done := deadlineTask(t, &s, tasks.Task{Title: "已完成", Start: "2026-12-09", Deadline: "2026-12-10"})
	if err := s.SetStatus(tasks.Ref{TaskID: done.ID, Day: done.Start}, tasks.Done); err != nil {
		t.Fatal(err)
	}
	now := reminderDate(15, 12, 0)
	ids := func(rows []tasks.Occurrence) []string {
		var out []string
		for _, row := range rows {
			out = append(out, row.Task.ID)
		}
		return out
	}
	got := ids(s.Checklist("2026-12-15", tasks.Filter{Statuses: []tasks.Status{tasks.Overdue}}, now))
	if len(got) != 1 || got[0] != overdue.ID {
		t.Fatalf("overdue checklist filter = %v, want only the overdue task", got)
	}
	pending := ids(s.Checklist("2026-12-15", tasks.Filter{Statuses: []tasks.Status{tasks.Pending}}, now))
	if len(pending) != 1 || pending[0] != future.ID {
		t.Fatalf("pending checklist filter = %v, want only the future task", pending)
	}
	// The same derived status drives the calendar, range and count queries.
	for _, day := range []tasks.Day{"2026-12-09"} {
		rows := s.OnDate(day, tasks.Filter{Statuses: []tasks.Status{tasks.Overdue}}, now)
		if got := ids(rows); len(got) != 1 || got[0] != overdue.ID {
			t.Fatalf("calendar day filter = %v, want only the overdue task", got)
		}
		byDay := s.OnDates(day, day, tasks.Filter{Statuses: []tasks.Status{tasks.Overdue}}, now)
		if got := ids(byDay[day]); len(got) != 1 || got[0] != overdue.ID {
			t.Fatalf("calendar range filter = %v, want only the overdue task", got)
		}
		if counts := s.DayCounts(day, day, tasks.Filter{Statuses: []tasks.Status{tasks.Overdue}}, now); counts[day] != 1 {
			t.Fatalf("calendar counts = %v, want one overdue task", counts)
		}
	}
	// An explicit filter still sees the closed task on its own status.
	if rows := s.OnDate("2026-12-09", tasks.Filter{Statuses: []tasks.Status{tasks.Done}}, now); len(rows) != 1 || rows[0].Task.ID != done.ID {
		t.Fatalf("done filter = %+v", rows)
	}
}

func TestNextOverdueAtFindsTheNextUnfinishedDeadline(t *testing.T) {
	s := tasks.DefaultState()
	deadlineTask(t, &s, tasks.Task{Title: "已逾期", Deadline: "2026-12-10"})
	later := deadlineTask(t, &s, tasks.Task{Title: "较晚", Deadline: "2026-12-20"})
	deadlineTask(t, &s, tasks.Task{Title: "较近", Deadline: "2026-12-15", DeadlineClock: "18:00"})
	closed := deadlineTask(t, &s, tasks.Task{Title: "已完成", Deadline: "2026-12-11"})
	if err := s.SetStatus(tasks.Ref{TaskID: closed.ID}, tasks.Done); err != nil {
		t.Fatal(err)
	}
	got := s.NextOverdueAt(reminderDate(15, 12, 0))
	if want := reminderDate(15, 18, 0); !got.Equal(want) {
		t.Fatalf("next overdue at %s, want %s (later task %s)", got, want, later.Deadline)
	}
	if got := s.NextOverdueAt(reminderDate(21, 0, 0)); !got.IsZero() {
		t.Fatalf("no future deadlines should give zero, got %s", got)
	}
}
