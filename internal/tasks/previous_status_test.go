package tasks_test

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"todo-desktop/internal/tasks"
)

func TestFinishActionRestoresPreviousOneOffStatus(t *testing.T) {
	for _, before := range []tasks.Status{tasks.Pending, tasks.Active, tasks.Canceled} {
		t.Run(string(before), func(t *testing.T) {
			s := tasks.DefaultState()
			task := tasks.Task{Title: "提交报告", Start: "2026-12-10", ColorID: tasks.DefaultColorID}
			if err := s.PutTask(task); err != nil {
				t.Fatal(err)
			}
			ref := tasks.Ref{TaskID: s.Tasks[0].ID, Day: "2026-12-10"}
			if err := s.SetStatus(ref, before); err != nil {
				t.Fatal(err)
			}
			if err := s.SetStatus(ref, tasks.Done); err != nil {
				t.Fatal(err)
			}
			row, _ := s.Occurrence(ref, time.Time{})
			if row.Status != tasks.Done || row.FinishStatus() != before {
				t.Fatalf("done task finishes back to %q, want %q", row.FinishStatus(), before)
			}
			// Finishing a completed task again restores the recorded status.
			if err := s.SetStatus(ref, row.FinishStatus()); err != nil {
				t.Fatal(err)
			}
			row, _ = s.Occurrence(ref, time.Time{})
			if row.Status != before || s.Tasks[0].PreviousStatus != "" {
				t.Fatalf("after restore status=%q previous=%q, want %q and empty", row.Status, s.Tasks[0].PreviousStatus, before)
			}
			// Finishing again records the status again.
			if row.FinishStatus() != tasks.Done {
				t.Fatalf("open task should finish to Done, got %q", row.FinishStatus())
			}
		})
	}
}

func TestFinishActionRestoresPreviousRecurringOccurrenceStatus(t *testing.T) {
	s := tasks.DefaultState()
	if err := s.PutTask(tasks.Task{Title: "日报", Start: "2026-12-01", ColorID: "blue",
		Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}}); err != nil {
		t.Fatal(err)
	}
	id := s.Tasks[0].ID
	day1 := tasks.Ref{TaskID: id, Day: "2026-12-07"}
	day2 := tasks.Ref{TaskID: id, Day: "2026-12-08"}
	if err := s.SetStatus(day1, tasks.Active); err != nil {
		t.Fatal(err)
	}
	if err := s.SetStatus(day1, tasks.Done); err != nil {
		t.Fatal(err)
	}
	if err := s.SetStatus(day2, tasks.Done); err != nil {
		t.Fatal(err)
	}
	row1, _ := s.Occurrence(day1, time.Time{})
	row2, _ := s.Occurrence(day2, time.Time{})
	if row1.FinishStatus() != tasks.Active || row2.FinishStatus() != tasks.Pending {
		t.Fatalf("finish statuses = %q/%q, want active/pending", row1.FinishStatus(), row2.FinishStatus())
	}
	if err := s.SetStatus(day1, row1.FinishStatus()); err != nil {
		t.Fatal(err)
	}
	if got := s.Tasks[0].PreviousHistory; len(got) != 1 || got["2026-12-08"] != tasks.Pending {
		t.Fatalf("previous history = %v, want only the done occurrence without an active status", got)
	}
	row1, _ = s.Occurrence(day1, time.Time{})
	if row1.Status != tasks.Active {
		t.Fatalf("restored recurring occurrence status = %q, want active", row1.Status)
	}
}

func TestFinishActionOnLegacyCompletedTaskAndOverdueTask(t *testing.T) {
	// A task completed before previous statuses were stored falls back to Pending.
	s := tasks.DefaultState()
	legacy := tasks.Task{ID: "old", Title: "旧任务", Start: "2026-12-01", ColorID: "blue", Status: tasks.Done}
	s.Tasks = append(s.Tasks, legacy)
	row, ok := s.Occurrence(tasks.Ref{TaskID: "old", Day: "2026-12-01"}, time.Time{})
	if !ok || row.FinishStatus() != tasks.Pending {
		t.Fatalf("legacy done task finish status = %q", row.FinishStatus())
	}

	// An overdue task stores the open status underneath; restoring it shows
	// the derived overdue state again.
	s = tasks.DefaultState()
	task := deadlineTask(t, &s, tasks.Task{Title: "缴费", Start: "2026-12-09", Deadline: "2026-12-10"})
	ref := tasks.Ref{TaskID: task.ID, Day: task.Start}
	if err := s.SetStatus(ref, tasks.Active); err != nil {
		t.Fatal(err)
	}
	late := reminderDate(15, 12, 0)
	row, _ = s.Occurrence(ref, late)
	if row.Status != tasks.Overdue || row.FinishStatus() != tasks.Done {
		t.Fatalf("overdue row status=%q finish=%q", row.Status, row.FinishStatus())
	}
	if err := s.SetStatus(ref, row.FinishStatus()); err != nil {
		t.Fatal(err)
	}
	row, _ = s.Occurrence(ref, late)
	if row.FinishStatus() != tasks.Active || row.Status != tasks.Done {
		t.Fatalf("completed overdue task finish status = %q, want active", row.FinishStatus())
	}
	if err := s.SetStatus(ref, row.FinishStatus()); err != nil {
		t.Fatal(err)
	}
	if row, _ := s.Occurrence(ref, late); row.Status != tasks.Overdue || row.StoredStatus() != tasks.Active {
		t.Fatalf("restored overdue task status=%q stored=%q, want overdue/active", row.Status, row.StoredStatus())
	}
}

func TestPreviousStatusSurvivesEditsAndSQLiteRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	store := openDB(t, path, "")
	updateTaskState(t, store, func(s *tasks.State) error {
		if err := s.PutTask(tasks.Task{Title: "单次", Start: "2026-12-10", ColorID: tasks.DefaultColorID}); err != nil {
			return err
		}
		if err := s.PutTask(tasks.Task{Title: "每日", Start: "2026-12-10", ColorID: tasks.DefaultColorID,
			Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}}); err != nil {
			return err
		}
		single := tasks.Ref{TaskID: s.Tasks[0].ID, Day: "2026-12-10"}
		daily := tasks.Ref{TaskID: s.Tasks[1].ID, Day: "2026-12-10"}
		for _, ref := range []tasks.Ref{single, daily} {
			if err := s.SetStatus(ref, tasks.Active); err != nil {
				return err
			}
			if err := s.SetStatus(ref, tasks.Done); err != nil {
				return err
			}
		}
		return nil
	})
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openDB(t, path, "")
	got := reopened.Snapshot()
	if got.Tasks[0].PreviousStatus != tasks.Active || got.Tasks[1].PreviousHistory["2026-12-10"] != tasks.Active {
		t.Fatalf("reopened previous statuses = %q, %v", got.Tasks[0].PreviousStatus, got.Tasks[1].PreviousHistory)
	}
	// Editing the task keeps the recorded status while the occurrence survives.
	updateTaskState(t, reopened, func(s *tasks.State) error {
		edited := s.Tasks[0]
		edited.Title = "单次（改）"
		return s.PutTask(edited)
	})
	if got := reopened.Snapshot().Tasks[0]; got.Status != tasks.Done || got.PreviousStatus != tasks.Active {
		t.Fatalf("edited done task status=%q previous=%q", got.Status, got.PreviousStatus)
	}
	// Switching a one-off done task to a repeating rule carries the previous status.
	updateTaskState(t, reopened, func(s *tasks.State) error {
		edited := s.Tasks[0]
		edited.Repeat = tasks.Repeat{Unit: tasks.Daily, Every: 1}
		return s.PutTask(edited)
	})
	if got := reopened.Snapshot().Tasks[0].PreviousHistory["2026-12-10"]; got != tasks.Active {
		t.Fatalf("previous status after turning into a series = %q, want active", got)
	}
	// Switching back to a one-off task carries it back.
	updateTaskState(t, reopened, func(s *tasks.State) error {
		edited := s.Tasks[0]
		edited.Repeat = tasks.Repeat{}
		return s.PutTask(edited)
	})
	if got := reopened.Snapshot().Tasks[0]; got.Status != tasks.Done || got.PreviousStatus != tasks.Active {
		t.Fatalf("previous status after turning back into a one-off = %q/%q", got.Status, got.PreviousStatus)
	}
	// Changing the status away from Done clears the recorded status.
	ref := tasks.Ref{TaskID: reopened.Snapshot().Tasks[0].ID, Day: "2026-12-10"}
	updateTaskState(t, reopened, func(s *tasks.State) error { return s.SetStatus(ref, tasks.Canceled) })
	if got := reopened.Snapshot().Tasks[0]; got.Status != tasks.Canceled || got.PreviousStatus != "" {
		t.Fatalf("cleared task previous status = %q with status %q", got.PreviousStatus, got.Status)
	}
}

func TestPreviousStatusIsValidatedOnSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	store := openDB(t, path, "")
	updateTaskState(t, store, func(s *tasks.State) error {
		return s.PutTask(tasks.Task{Title: "校验", Start: "2026-12-10", ColorID: tasks.DefaultColorID})
	})
	before := store.Snapshot()
	for _, tc := range []struct {
		name     string
		status   tasks.Status
		previous tasks.Status
	}{
		{"previous on open task", tasks.Pending, tasks.Active},
		{"previous done", tasks.Done, tasks.Done},
		{"previous overdue", tasks.Done, tasks.Overdue},
	} {
		err := store.Update(func(s *tasks.State) error {
			s.Tasks[0].Status, s.Tasks[0].PreviousStatus = tc.status, tc.previous
			return nil
		})
		if err == nil {
			t.Fatalf("%s was accepted", tc.name)
		}
		if !reflect.DeepEqual(store.Snapshot(), before) {
			t.Fatalf("invalid %s changed the saved state", tc.name)
		}
	}
	updateTaskState(t, store, func(s *tasks.State) error {
		return s.PutTask(tasks.Task{Title: "校验周期", Start: "2026-12-10", ColorID: tasks.DefaultColorID,
			Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}})
	})
	err := store.Update(func(s *tasks.State) error {
		s.Tasks[1].PreviousHistory = map[tasks.Day]tasks.Status{"2026-12-10": tasks.Active}
		return nil
	})
	if err == nil {
		t.Fatal("previous status on a pending occurrence was accepted")
	}
}

func TestSQLiteUpgradesV25WithPreviousStatusColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	want := seedSQLiteV1(t, path)
	execSQL(t, path, sqliteV2Migration+sqliteV3Migration+sqliteV4Migration+sqliteV5Migration+
		sqliteV6Migration+sqliteV7Migration+sqliteV8Migration+sqliteV9Migration+sqliteV10Migration+
		sqliteV11Migration+sqliteV12Migration+sqliteV13Migration+sqliteV14Migration+sqliteV15Migration+
		sqliteV16Migration+sqliteV17Migration+sqliteV18Migration+sqliteV19Migration+sqliteV20Migration+
		sqliteV21Migration+sqliteV22Migration+sqliteV23Migration+sqliteV24Migration+sqliteV25Migration)
	store := openDB(t, path, "")
	if got := store.Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("v26 upgrade changed existing tasks, history or settings")
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	// Completed occurrences upgraded from v25 restore to Pending until finished again.
	reopened := openDB(t, path, "")
	row, ok := reopened.Snapshot().Occurrence(tasks.Ref{TaskID: "single"}, time.Time{})
	if !ok || row.Status != tasks.Done || row.FinishStatus() != tasks.Pending {
		t.Fatalf("upgraded completed task finish status = %q, want pending", row.FinishStatus())
	}
}

func TestPutTaskChangesOneOffStatusAndKeepsPreviousRestore(t *testing.T) {
	s := tasks.DefaultState()
	if err := s.PutTask(tasks.Task{Title: "编辑状态", Start: "2026-12-10", ColorID: tasks.DefaultColorID}); err != nil {
		t.Fatal(err)
	}
	ref := tasks.Ref{TaskID: s.Tasks[0].ID, Day: "2026-12-10"}
	// A draft that leaves Status empty keeps the stored status.
	edited := s.Tasks[0]
	edited.Title = "编辑状态（改）"
	if err := s.PutTask(edited); err != nil {
		t.Fatal(err)
	}
	if s.Tasks[0].Status != tasks.Pending || s.Tasks[0].Title != "编辑状态（改）" {
		t.Fatalf("empty draft status changed the task: %+v", s.Tasks[0])
	}
	// The editor can set any stored status directly.
	for _, status := range []tasks.Status{tasks.Active, tasks.Canceled, tasks.Pending, tasks.Done} {
		edited = s.Tasks[0]
		edited.Status = status
		if err := s.PutTask(edited); err != nil {
			t.Fatal(err)
		}
		if s.Tasks[0].Status != status {
			t.Fatalf("status after edit = %q, want %q", s.Tasks[0].Status, status)
		}
	}
	// Active -> Done keeps Active as the restore target even when the draft
	// was built from a stale active copy.
	edited = s.Tasks[0]
	edited.Status = tasks.Active
	if err := s.PutTask(edited); err != nil {
		t.Fatal(err)
	}
	row, _ := s.Occurrence(ref, time.Time{})
	if err := s.SetStatus(ref, tasks.Done); err != nil {
		t.Fatal(err)
	}
	// Editing a completed task without changing its status keeps the memory.
	edited = s.Tasks[0]
	edited.Notes = "备注"
	if err := s.PutTask(edited); err != nil {
		t.Fatal(err)
	}
	row, _ = s.Occurrence(ref, time.Time{})
	if row.Status != tasks.Done || row.FinishStatus() != tasks.Active {
		t.Fatalf("done task after unrelated edit status=%q finish=%q", row.Status, row.FinishStatus())
	}
	// Changing a completed task away from Done clears the memory.
	edited = s.Tasks[0]
	edited.Status = tasks.Pending
	if err := s.PutTask(edited); err != nil {
		t.Fatal(err)
	}
	if got := s.Tasks[0]; got.Status != tasks.Pending || got.PreviousStatus != "" {
		t.Fatalf("edited away from Done status=%q previous=%q", got.Status, got.PreviousStatus)
	}
}

func TestRepeatedSetStatusDoneKeepsOriginalPreviousStatus(t *testing.T) {
	s := tasks.DefaultState()
	if err := s.PutTask(tasks.Task{Title: "重复完成", Start: "2026-12-10", ColorID: tasks.DefaultColorID}); err != nil {
		t.Fatal(err)
	}
	ref := tasks.Ref{TaskID: s.Tasks[0].ID, Day: "2026-12-10"}
	if err := s.SetStatus(ref, tasks.Active); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := s.SetStatus(ref, tasks.Done); err != nil {
			t.Fatal(err)
		}
	}
	row, _ := s.Occurrence(ref, time.Time{})
	if row.Status != tasks.Done || row.FinishStatus() != tasks.Active {
		t.Fatalf("setting Done twice changed the restore target: status=%q finish=%q", row.Status, row.FinishStatus())
	}
}
