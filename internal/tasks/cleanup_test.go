package tasks_test

import (
	_ "embed"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"todo-desktop/internal/tasks"
)

//go:embed schema_previous_status.sql
var sqliteV26Migration string

//go:embed schema_cleanup.sql
var sqliteV27Migration string

func TestCompletedCleanupNeverDeletesByDefault(t *testing.T) {
	s := tasks.DefaultState()
	if err := s.PutTaskAt(tasks.Task{Title: "已完成", Start: "2026-12-10", ColorID: tasks.DefaultColorID}, time.Now()); err != nil {
		t.Fatal(err)
	}
	ref := tasks.Ref{TaskID: s.Tasks[0].ID, Day: "2026-12-10"}
	done := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	if err := s.SetStatusAt(ref, tasks.Done, done); err != nil {
		t.Fatal(err)
	}
	if removed, changed := s.CleanCompleted(done.Add(365 * 24 * time.Hour)); removed != 0 || changed {
		t.Fatalf("cleanup with default settings removed %d changed=%v, want none", removed, changed)
	}
	if len(s.Tasks) != 1 || s.Tasks[0].Status != tasks.Done {
		t.Fatal("default settings must keep completed tasks")
	}
}

func TestCompletedCleanupRemovesOneOffAfterDelay(t *testing.T) {
	s := tasks.DefaultState()
	s.Settings.CompletedCleanupMinutes = 60
	if err := s.PutTask(tasks.Task{Title: "已完成", Start: "2026-12-10", ColorID: tasks.DefaultColorID}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutTask(tasks.Task{Title: "待办", Start: "2026-12-10", ColorID: tasks.DefaultColorID}); err != nil {
		t.Fatal(err)
	}
	doneAt := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	if err := s.SetStatusAt(tasks.Ref{TaskID: s.Tasks[0].ID, Day: "2026-12-10"}, tasks.Done, doneAt); err != nil {
		t.Fatal(err)
	}
	if removed, _ := s.CleanCompleted(doneAt.Add(59 * time.Minute)); removed != 0 || len(s.Tasks) != 2 {
		t.Fatalf("cleanup before the delay removed %d, tasks=%d", removed, len(s.Tasks))
	}
	if removed, changed := s.CleanCompleted(doneAt.Add(60 * time.Minute)); removed != 1 || !changed {
		t.Fatalf("cleanup at the delay removed %d changed=%v, want 1/true", removed, changed)
	}
	if len(s.Tasks) != 1 || s.Tasks[0].Title != "待办" {
		t.Fatalf("remaining tasks = %+v, want only the open task", s.Tasks)
	}
}

func TestCompletedCleanupKeepsRecentlyCompletedAndReopenedTasks(t *testing.T) {
	s := tasks.DefaultState()
	s.Settings.CompletedCleanupMinutes = 30
	for _, title := range []string{"旧完成", "新完成", "重新打开"} {
		if err := s.PutTask(tasks.Task{Title: title, Start: "2026-12-10", ColorID: tasks.DefaultColorID}); err != nil {
			t.Fatal(err)
		}
	}
	base := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	for _, i := range []int{0, 2} {
		if err := s.SetStatusAt(tasks.Ref{TaskID: s.Tasks[i].ID, Day: "2026-12-10"}, tasks.Done, base); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SetStatusAt(tasks.Ref{TaskID: s.Tasks[1].ID, Day: "2026-12-10"}, tasks.Done, base.Add(20*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := s.SetStatusAt(tasks.Ref{TaskID: s.Tasks[2].ID, Day: "2026-12-10"}, tasks.Pending, base); err != nil {
		t.Fatal(err)
	}
	removed, _ := s.CleanCompleted(base.Add(30 * time.Minute))
	if removed != 1 {
		t.Fatalf("removed %d tasks, want only the old completed one", removed)
	}
	var titles []string
	for _, task := range s.Tasks {
		titles = append(titles, task.Title)
	}
	if !reflect.DeepEqual(titles, []string{"新完成", "重新打开"}) {
		t.Fatalf("remaining = %v", titles)
	}
	if s.Tasks[0].CompletedAt == 0 {
		t.Fatal("the surviving completed task lost its completion time")
	}
	if s.Tasks[1].CompletedAt != 0 || s.Tasks[1].Status != tasks.Pending {
		t.Fatalf("reopened task status=%q completedAt=%d", s.Tasks[1].Status, s.Tasks[1].CompletedAt)
	}
}

func TestCompletedCleanupStampsLegacyCompletedTaskBeforeDeleting(t *testing.T) {
	s := tasks.DefaultState()
	s.Settings.CompletedCleanupMinutes = 10
	s.Tasks = append(s.Tasks, tasks.Task{ID: "old", Title: "旧任务", Start: "2026-12-01", ColorID: "blue", Status: tasks.Done})
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	if removed, changed := s.CleanCompleted(now); removed != 0 || !changed {
		t.Fatalf("legacy done task removed %d changed=%v, want stamp only", removed, changed)
	}
	if len(s.Tasks) != 1 || s.Tasks[0].CompletedAt != now.Unix() {
		t.Fatalf("legacy task = %+v, want completion time stamped at now", s.Tasks)
	}
	if removed, _ := s.CleanCompleted(now.Add(10 * time.Minute)); removed != 1 || len(s.Tasks) != 0 {
		t.Fatalf("stamped task removed %d tasks=%d, want deletion after a full delay", removed, len(s.Tasks))
	}
}

func TestCompletedCleanupRemovesRecurringOccurrenceOnly(t *testing.T) {
	s := tasks.DefaultState()
	s.Settings.CompletedCleanupMinutes = 24 * 60
	if err := s.PutTask(tasks.Task{Title: "日报", Start: "2026-12-01", ColorID: tasks.DefaultColorID,
		Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}, Subtasks: []tasks.Subtask{{ID: "a", Title: "写日报"}}}); err != nil {
		t.Fatal(err)
	}
	id := s.Tasks[0].ID
	day := tasks.Day("2026-12-02")
	ref := tasks.Ref{TaskID: id, Day: day}
	doneAt := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	if err := s.SetSubtaskDone(ref, "a", true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetStatusAt(ref, tasks.Done, doneAt); err != nil {
		t.Fatal(err)
	}
	if removed, _ := s.CleanCompleted(doneAt.Add(23 * time.Hour)); removed != 0 {
		t.Fatal("cleaned the occurrence before the delay")
	}
	removed, changed := s.CleanCompleted(doneAt.Add(24 * time.Hour))
	if removed != 1 || !changed {
		t.Fatalf("removed %d changed=%v, want one cleaned occurrence", removed, changed)
	}
	task := s.Tasks[0]
	if !task.CleanedOn(day) {
		t.Fatal("cleaned occurrence was not remembered")
	}
	if _, ok := task.History[day]; ok {
		t.Fatal("cleaned occurrence stayed in the status history")
	}
	if _, ok := task.PreviousHistory[day]; ok {
		t.Fatal("cleaned occurrence stayed in the previous history")
	}
	if len(task.Subtasks[0].Completed) != 0 {
		t.Fatalf("subtask completion for the cleaned date = %v", task.Subtasks[0].Completed)
	}
	// The cleaned date is hidden from every view and from direct lookups.
	if _, ok := s.Occurrence(ref, doneAt); ok {
		t.Fatal("cleaned occurrence still resolves")
	}
	if rows := s.OnDate(day, tasks.Filter{}, doneAt); len(rows) != 0 {
		t.Fatalf("cleaned occurrence still listed on its date: %+v", rows)
	}
	if rows := s.OnDates(day, day, tasks.Filter{}, doneAt)[day]; len(rows) != 0 {
		t.Fatalf("cleaned occurrence still listed in the range query: %+v", rows)
	}
	if counts := s.DayCounts(day, day, tasks.Filter{}, doneAt); counts[day] != 0 {
		t.Fatalf("cleaned occurrence still counted: %v", counts)
	}
	if rows := s.Checklist("2026-12-03", tasks.Filter{}, doneAt); len(rows) != 1 || rows[0].Day != "2026-12-03" {
		t.Fatalf("checklist after cleanup = %+v, want only the next pending date", rows)
	}
	if err := s.SetStatus(ref, tasks.Pending); err == nil {
		t.Fatal("a cleaned occurrence must not be reopened")
	}
}

func TestCleanedOccurrenceSurvivesEditsAndSQLiteRestart(t *testing.T) {
	path := t.TempDir() + "/" + tasks.DatabaseName
	store := openDB(t, path, "")
	updateTaskState(t, store, func(s *tasks.State) error {
		s.Settings.CompletedCleanupMinutes = 1
		if err := s.PutTask(tasks.Task{Title: "周期", Start: "2026-12-01", ColorID: tasks.DefaultColorID,
			Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}}); err != nil {
			return err
		}
		id := s.Tasks[0].ID
		doneAt := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
		if err := s.SetStatusAt(tasks.Ref{TaskID: id, Day: "2026-12-01"}, tasks.Done, doneAt); err != nil {
			return err
		}
		removed, _ := s.CleanCompleted(doneAt.Add(time.Minute))
		if removed != 1 {
			t.Fatalf("removed %d, want 1", removed)
		}
		return nil
	})
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openDB(t, path, "")
	got := reopened.Snapshot()
	if !got.Tasks[0].CleanedOn("2026-12-01") {
		t.Fatal("reopened database lost the cleaned occurrence marker")
	}
	if rows := got.OnDate("2026-12-01", tasks.Filter{}, time.Now()); len(rows) != 0 {
		t.Fatalf("cleaned date reappeared after reopening: %+v", rows)
	}
	// Editing the series keeps cleaned dates and removes only those that no
	// longer match the repeat rule.
	updateTaskState(t, reopened, func(s *tasks.State) error {
		edited := s.Tasks[0]
		edited.Title = "周期（改）"
		return s.PutTask(edited)
	})
	if !reopened.Snapshot().Tasks[0].CleanedOn("2026-12-01") {
		t.Fatal("editing the series lost the cleaned occurrence marker")
	}
	updateTaskState(t, reopened, func(s *tasks.State) error {
		edited := s.Tasks[0]
		edited.Repeat = tasks.Repeat{Unit: tasks.Weekly, Every: 1, Weekdays: 1 << 4}
		return s.PutTask(edited)
	})
	if reopened.Snapshot().Tasks[0].CleanedOn("2026-12-01") {
		t.Fatal("a date outside the new repeat rule kept its cleaned marker")
	}
}

func TestCompletedCleanupSettingIsValidatedAndPersisted(t *testing.T) {
	path := t.TempDir() + "/" + tasks.DatabaseName
	store := openDB(t, path, "")
	for _, invalid := range []int{-1, tasks.MaxCompletedCleanupMinutes + 1} {
		if err := store.Update(func(s *tasks.State) error {
			s.Settings.CompletedCleanupMinutes = invalid
			return nil
		}); err == nil {
			t.Fatalf("accepted cleanup delay %d", invalid)
		}
	}
	if err := store.Update(func(s *tasks.State) error {
		s.Settings.CompletedCleanupMinutes = 3 * 24 * 60
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if got := openDB(t, path, "").Snapshot().Settings.CompletedCleanupMinutes; got != 3*24*60 {
		t.Fatalf("reopened cleanup delay = %d, want %d", got, 3*24*60)
	}
}

func TestSQLiteUpgradesV26WithCleanupColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	want := seedSQLiteV1(t, path)
	execSQL(t, path, sqliteV2Migration+sqliteV3Migration+sqliteV4Migration+sqliteV5Migration+
		sqliteV6Migration+sqliteV7Migration+sqliteV8Migration+sqliteV9Migration+sqliteV10Migration+
		sqliteV11Migration+sqliteV12Migration+sqliteV13Migration+sqliteV14Migration+sqliteV15Migration+
		sqliteV16Migration+sqliteV17Migration+sqliteV18Migration+sqliteV19Migration+sqliteV20Migration+
		sqliteV21Migration+sqliteV22Migration+sqliteV23Migration+sqliteV24Migration+sqliteV25Migration+sqliteV26Migration)
	store := openDB(t, path, "")
	got := store.Snapshot()
	if !reflect.DeepEqual(got, want) {
		t.Fatal("v27 upgrade changed existing tasks, history or settings")
	}
	if got.Settings.CompletedCleanupMinutes != 0 {
		t.Fatalf("existing databases should keep cleanup disabled, got %d", got.Settings.CompletedCleanupMinutes)
	}
	if got.Tasks[1].Status != tasks.Done || got.Tasks[1].CompletedAt != 0 {
		t.Fatalf("legacy completed task = %+v, want Done without a completion time", got.Tasks[1])
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openDB(t, path, "")
	if rows := reopened.Snapshot().OnDate("2026-12-07", tasks.Filter{}, time.Now()); len(rows) == 0 {
		t.Fatal("upgraded database lost its recurring occurrence")
	}
}

func TestChecklistSkipsCleanedFallbackDate(t *testing.T) {
	s := tasks.DefaultState()
	s.Settings.CompletedCleanupMinutes = 1
	if err := s.PutTask(tasks.Task{Title: "日报", Start: "2026-12-01", ColorID: tasks.DefaultColorID,
		Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1, Until: "2026-12-03"}}); err != nil {
		t.Fatal(err)
	}
	id := s.Tasks[0].ID
	at := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	for _, day := range []tasks.Day{"2026-12-01", "2026-12-02", "2026-12-03"} {
		if err := s.SetStatusAt(tasks.Ref{TaskID: id, Day: day}, tasks.Done, at); err != nil {
			t.Fatal(err)
		}
	}
	if removed, _ := s.CleanCompleted(at.Add(time.Hour)); removed != 3 {
		t.Fatalf("removed %d, want all three completed dates", removed)
	}
	// After the series ended and every date was cleaned, no ghost row remains.
	rows := s.Checklist("2026-12-10", tasks.Filter{}, at)
	if len(rows) != 0 {
		t.Fatalf("checklist after cleaning every date = %+v, want none", rows)
	}
	// When only some dates were cleaned, the ended series points at a date
	// that still exists.
	partial := tasks.DefaultState()
	partial.Settings.CompletedCleanupMinutes = 1
	if err := partial.PutTask(tasks.Task{Title: "周报", Start: "2026-12-01", ColorID: tasks.DefaultColorID,
		Repeat: tasks.Repeat{Unit: tasks.Weekly, Every: 1, Until: "2026-12-15"}}); err != nil {
		t.Fatal(err)
	}
	pid := partial.Tasks[0].ID
	if err := partial.SetStatusAt(tasks.Ref{TaskID: pid, Day: "2026-12-08"}, tasks.Done, at); err != nil {
		t.Fatal(err)
	}
	if _, _ = partial.CleanCompleted(at.Add(time.Hour)); len(partial.Tasks[0].Cleaned) != 1 {
		t.Fatalf("cleaned = %v, want 2026-12-08", partial.Tasks[0].Cleaned)
	}
	for _, item := range partial.SeriesList("2026-12-20", tasks.Filter{}) {
		if item.Task.CleanedOn(item.Day) {
			t.Fatalf("ended series points at cleaned date %s", item.Day)
		}
	}
}

func TestCleanCompletedDropsReceiptsAndSubtaskProgressOfCleanedOccurrence(t *testing.T) {
	s := tasks.DefaultState()
	s.Settings.CompletedCleanupMinutes = 5
	if err := s.PutTask(tasks.Task{Title: "每日", Start: "2026-12-01", ColorID: tasks.DefaultColorID,
		Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}, Subtasks: []tasks.Subtask{{ID: "a", Title: "检查"}}}); err != nil {
		t.Fatal(err)
	}
	id := s.Tasks[0].ID
	day := tasks.Day("2026-12-01")
	ref := tasks.Ref{TaskID: id, Day: day}
	doneAt := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	if err := s.SetStatusAt(ref, tasks.Active, doneAt); err != nil {
		t.Fatal(err)
	}
	if err := s.SetStatusAt(ref, tasks.Done, doneAt); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSubtaskDone(ref, "a", true); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordReminder(tasks.ReminderKey{Ref: ref}, true, false, time.UTC); err == nil {
		t.Fatal("unexpectedly recorded a reminder for a disabled reminder")
	}
	if removed, _ := s.CleanCompleted(doneAt.Add(5 * time.Minute)); removed != 1 {
		t.Fatalf("removed %d, want 1", removed)
	}
	task := s.Tasks[0]
	if _, ok := task.PreviousHistory[day]; ok {
		t.Fatal("previous status survived cleanup")
	}
	if len(task.Subtasks[0].Completed) != 0 {
		t.Fatalf("subtask completion survived cleanup: %v", task.Subtasks[0].Completed)
	}
	if len(task.CompletedHistory) != 0 || len(task.History) != 0 {
		t.Fatalf("history maps not cleaned: %v %v", task.History, task.CompletedHistory)
	}
	if rows := s.OnDate(day, tasks.Filter{}, doneAt); len(rows) != 0 {
		t.Fatalf("cleaned date still visible: %+v", rows)
	}
	if _, ok := s.Occurrence(ref, doneAt); ok {
		t.Fatal("cleaned occurrence still resolves")
	}
	// The next pending date of the series still appears.
	if rows := s.OnDate("2026-12-02", tasks.Filter{}, doneAt); len(rows) != 1 || rows[0].Status != tasks.Pending {
		t.Fatalf("next date = %+v, want pending", rows)
	}
}

//go:embed schema_wheel_actions.sql
var sqliteV28Migration string

func TestSQLiteUpgradesV27WithWheelActionsDisabled(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	want := seedSQLiteV1(t, path)
	execSQL(t, path, sqliteV2Migration+sqliteV3Migration+sqliteV4Migration+sqliteV5Migration+
		sqliteV6Migration+sqliteV7Migration+sqliteV8Migration+sqliteV9Migration+sqliteV10Migration+
		sqliteV11Migration+sqliteV12Migration+sqliteV13Migration+sqliteV14Migration+sqliteV15Migration+
		sqliteV16Migration+sqliteV17Migration+sqliteV18Migration+sqliteV19Migration+sqliteV20Migration+
		sqliteV21Migration+sqliteV22Migration+sqliteV23Migration+sqliteV24Migration+sqliteV25Migration+sqliteV26Migration+
		sqliteV27Migration)
	store := openDB(t, path, "")
	got := store.Snapshot()
	if !reflect.DeepEqual(got, want) {
		t.Fatal("v28 upgrade changed existing tasks, history or settings")
	}
	if got.Settings.WheelClick != tasks.NoAction || got.Settings.WheelDoubleClick != tasks.NoAction {
		t.Fatalf("existing databases should keep wheel actions disabled, got %q/%q",
			got.Settings.WheelClick, got.Settings.WheelDoubleClick)
	}
	want.Settings.WheelClick, want.Settings.WheelDoubleClick = tasks.ViewTask, tasks.ToggleDone
	if err := store.Update(func(s *tasks.State) error {
		s.Settings.WheelClick, s.Settings.WheelDoubleClick = want.Settings.WheelClick, want.Settings.WheelDoubleClick
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if got := openDB(t, path, "").Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("reopening did not retain wheel actions with existing data")
	}
}

func TestWheelActionsAreValidated(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	store := openDB(t, path, "")
	defer store.Close()
	for _, action := range []tasks.Action{tasks.ViewTask, tasks.EditTask, tasks.FinishTask, tasks.ToggleDone, tasks.StartTask, tasks.NoAction} {
		if err := store.Update(func(s *tasks.State) error {
			s.Settings.WheelClick, s.Settings.WheelDoubleClick = action, tasks.NoAction
			return nil
		}); err != nil {
			t.Fatalf("valid wheel action %q was rejected: %v", action, err)
		}
	}
	for _, action := range []tasks.Action{tasks.BlankNewTask, tasks.ClearSelection, ""} {
		if err := store.Update(func(s *tasks.State) error {
			s.Settings.WheelDoubleClick = action
			return nil
		}); err == nil {
			t.Fatalf("invalid wheel action %q was accepted", action)
		}
	}
}
