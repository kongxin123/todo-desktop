package tasks_test

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"todo-desktop/internal/tasks"
)

func TestSubtaskTimingInheritsStartAndDeadlineIndependently(t *testing.T) {
	s := tasks.DefaultState()
	task := tasks.Task{Title: "Parent", Start: "2026-12-10", Clock: "09:00", Deadline: "2026-12-20", DeadlineClock: "18:00", ColorID: tasks.DefaultColorID,
		Subtasks: []tasks.Subtask{{ID: "child", Title: "Child"}, {ID: "custom", Title: "Custom"}}}
	if err := s.PutTask(task); err != nil {
		t.Fatal(err)
	}
	parent := s.Tasks[0]
	inherited := parent.EffectiveSubtaskSchedule(parent.Subtasks[0])
	if inherited.Start != parent.Start || inherited.Clock != parent.Clock || inherited.Deadline != parent.Deadline || inherited.DeadlineClock != parent.DeadlineClock {
		t.Fatalf("inherited schedule = %+v", inherited)
	}
	if err := s.SetSubtaskTiming(parent.ID, "custom", "2026-12-12", "", "2026-12-22", "", tasks.ReminderOptions{}); err != nil {
		t.Fatal(err)
	}
	custom := s.Tasks[0].EffectiveSubtaskSchedule(s.Tasks[0].Subtasks[1])
	if custom.Start != "2026-12-12" || custom.Clock != "" || custom.Deadline != "2026-12-22" || custom.DeadlineClock != "" {
		t.Fatalf("date-only overrides inherited clocks: %+v", custom)
	}
	// An empty override follows future parent edits without copying parent values.
	next := s.Tasks[0]
	next.Start, next.Clock, next.Deadline, next.DeadlineClock = "2026-12-11", "10:30", "2026-12-24", "17:15"
	if err := s.PutTask(next); err != nil {
		t.Fatal(err)
	}
	parent = s.Tasks[0]
	inherited = parent.EffectiveSubtaskSchedule(parent.Subtasks[0])
	if inherited.Start != next.Start || inherited.Clock != next.Clock || inherited.Deadline != next.Deadline || inherited.DeadlineClock != next.DeadlineClock {
		t.Fatalf("inherited schedule did not follow parent edit: %+v", inherited)
	}
	if parent.Subtasks[0].Start != "" || parent.Subtasks[0].Deadline != "" {
		t.Fatalf("inheritance was materialized in stored child: %+v", parent.Subtasks[0])
	}
}

func TestSubtaskTimingPersistsAndRecurringUsesOccurrenceSchedule(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	store := openDB(t, path, "")
	defer store.Close()
	if err := store.Update(func(s *tasks.State) error {
		task := addSubtaskTask(t, s, tasks.Task{Title: "Parent", Start: "2026-12-10", Clock: "09:00", Deadline: "2026-12-20", DeadlineClock: "18:00", ColorID: tasks.DefaultColorID,
			Subtasks: []tasks.Subtask{{ID: "child", Title: "Child"}}})
		return s.SetSubtaskTiming(task.ID, "child", "2026-12-12", "11:00", "2026-12-22", "19:00", tasks.ReminderOptions{})
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openDB(t, path, "")
	defer reopened.Close()
	task := reopened.Snapshot().Tasks[0]
	child := task.Subtasks[0]
	if child.Start != "2026-12-12" || child.Clock != "11:00" || child.Deadline != "2026-12-22" || child.DeadlineClock != "19:00" {
		t.Fatalf("persisted subtask schedule = %+v", child)
	}

	repeating := tasks.Task{ID: "series", Title: "Series", Start: "2026-12-10", Clock: "09:00", ColorID: tasks.DefaultColorID,
		Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}, Subtasks: []tasks.Subtask{{ID: "repeat-child", Title: "Child", Clock: "10:15"}}}
	repeatSchedule := (tasks.Occurrence{Task: repeating, Day: "2026-12-14"}).EffectiveSubtaskSchedule(repeating.Subtasks[0])
	if repeatSchedule.Start != "2026-12-14" || repeatSchedule.Clock != "10:15" || repeatSchedule.Deadline != "" {
		t.Fatalf("recurring occurrence schedule = %+v", repeatSchedule)
	}
}

func TestSubtaskTimingRejectsInvalidClockWithoutMutatingState(t *testing.T) {
	s := tasks.DefaultState()
	task := addSubtaskTask(t, &s, tasks.Task{Title: "Parent", Start: "2026-12-10", Clock: "09:00", ColorID: tasks.DefaultColorID,
		Subtasks: []tasks.Subtask{{ID: "child", Title: "Child"}}})
	before := s.Tasks[0].Subtasks[0]
	if err := s.SetSubtaskTiming(task.ID, "child", "", "10:00", "", "", tasks.ReminderOptions{}); err == nil {
		t.Fatal("accepted a clock override without an explicit one-off start date")
	}
	if got := s.Tasks[0].Subtasks[0]; !reflect.DeepEqual(got, before) {
		t.Fatalf("failed timing edit mutated subtask: before %+v, after %+v", before, got)
	}
}

func TestSubtaskStartCannotPrecedeParent(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		parentStart, childStart tasks.Day
		parentClock, childClock string
		repeating, wantErr      bool
	}{
		{name: "earlier date", parentStart: "2026-12-10", childStart: "2026-12-09", wantErr: true},
		{name: "earlier date with later clock", parentStart: "2026-12-10", parentClock: "09:00", childStart: "2026-12-09", childClock: "23:59", wantErr: true},
		{name: "same day earlier clock", parentStart: "2026-12-10", parentClock: "09:00", childStart: "2026-12-10", childClock: "08:59", wantErr: true},
		{name: "same day equal clock", parentStart: "2026-12-10", parentClock: "09:00", childStart: "2026-12-10", childClock: "09:00"},
		{name: "same day later clock", parentStart: "2026-12-10", parentClock: "09:00", childStart: "2026-12-10", childClock: "09:01"},
		{name: "later date earlier clock", parentStart: "2026-12-10", parentClock: "09:00", childStart: "2026-12-11", childClock: "00:00"},
		{name: "date-only parent earlier date", parentStart: "2026-12-10", childStart: "2026-12-09", childClock: "23:59", wantErr: true},
		{name: "date-only parent same day", parentStart: "2026-12-10", childStart: "2026-12-10", childClock: "00:00"},
		{name: "date-only child same day", parentStart: "2026-12-10", parentClock: "09:00", childStart: "2026-12-10"},
		{name: "both date-only same day", parentStart: "2026-12-10", childStart: "2026-12-10"},
		{name: "both date-only later day", parentStart: "2026-12-10", childStart: "2026-12-11"},
		{name: "inherited timed start", parentStart: "2026-12-10", parentClock: "09:00"},
		{name: "inherited date-only start", parentStart: "2026-12-10"},
		{name: "undated parent explicit date", childStart: "2026-12-09"},
		{name: "undated parent explicit time", childStart: "2026-12-09", childClock: "08:00"},
		{name: "both undated"},
		{name: "recurring earlier clock", parentStart: "2026-12-10", parentClock: "09:00", childClock: "08:59", repeating: true, wantErr: true},
		{name: "recurring equal clock", parentStart: "2026-12-10", parentClock: "09:00", childClock: "09:00", repeating: true},
		{name: "recurring later clock", parentStart: "2026-12-10", parentClock: "09:00", childClock: "09:01", repeating: true},
		{name: "recurring inherited clock", parentStart: "2026-12-10", parentClock: "09:00", repeating: true},
		{name: "recurring date-only parent", parentStart: "2026-12-10", childClock: "00:00", repeating: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parent := tasks.Task{Title: "Parent", Start: tc.parentStart, Clock: tc.parentClock, ColorID: tasks.DefaultColorID}
			if tc.repeating {
				parent.Repeat = tasks.Repeat{Unit: tasks.Daily, Every: 1}
			}
			child := tasks.Subtask{ID: "child", Title: "Child", Start: tc.childStart, Clock: tc.childClock}
			if err := parent.ValidateSubtaskSchedule(child); (err != nil) != tc.wantErr {
				t.Fatalf("ValidateSubtaskSchedule() = %v, want error %v", err, tc.wantErr)
			}

			// Whole-task saves and inline timing edits share the same rule.
			s := tasks.DefaultState()
			parent.Subtasks = []tasks.Subtask{child}
			before := timelineStateJSON(t, s)
			if err := s.PutTask(parent); (err != nil) != tc.wantErr {
				t.Fatalf("PutTask() = %v, want error %v", err, tc.wantErr)
			}
			if tc.wantErr && timelineStateJSON(t, s) != before {
				t.Fatal("rejected new task mutated state")
			}

			s = tasks.DefaultState()
			parent.Subtasks = []tasks.Subtask{{ID: "child", Title: "Child"}}
			parent = addSubtaskTask(t, &s, parent)
			ref := tasks.Ref{TaskID: parent.ID, Day: parent.Start}
			if err := s.SetSubtaskStatus(ref, child.ID, tasks.Done); err != nil {
				t.Fatal(err)
			}
			before = timelineStateJSON(t, s)
			err := s.SetSubtaskTiming(parent.ID, child.ID, child.Start, child.Clock, "", "", tasks.ReminderOptions{})
			if (err != nil) != tc.wantErr {
				t.Fatalf("SetSubtaskTiming() = %v, want error %v", err, tc.wantErr)
			}
			if tc.wantErr && timelineStateJSON(t, s) != before {
				t.Fatal("rejected timing edit mutated state")
			}
			if !tc.wantErr {
				got := s.Tasks[0].Subtasks[0]
				if got.Start != child.Start || got.Clock != child.Clock {
					t.Fatalf("accepted edit rewrote the start override: %+v", got)
				}
			}
		})
	}
}

func TestParentStartChangesRevalidateSubtasksWithoutMutation(t *testing.T) {
	for _, tc := range []struct {
		name           string
		start          tasks.Day
		clock          string
		reschedule     bool
		wantErr        bool
		wantChildStart tasks.Day
	}{
		{name: "parent date after child", start: "2026-12-12", clock: "09:00", wantErr: true},
		{name: "parent same day later clock", start: "2026-12-11", clock: "10:01", wantErr: true},
		{name: "parent equal start", start: "2026-12-11", clock: "10:00"},
		{name: "parent same day earlier clock", start: "2026-12-11", clock: "09:59"},
		{name: "parent date-only same day", start: "2026-12-11"},
		// A timeline drag normalizes children like its preview instead of
		// rejecting the move; direct PutTask edits still reject.
		{name: "reschedule parent after child", start: "2026-12-12", reschedule: true, wantChildStart: "2026-12-12"},
		{name: "reschedule parent before child", start: "2026-12-11", reschedule: true, wantChildStart: "2026-12-11"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := tasks.DefaultState()
			parent := addSubtaskTask(t, &s, tasks.Task{Title: "Parent", Start: "2026-12-10", Clock: "09:00", ColorID: tasks.DefaultColorID,
				Subtasks: []tasks.Subtask{
					{ID: "inherited", Title: "Inherited"},
					{ID: "explicit", Title: "Explicit", Start: "2026-12-11", Clock: "10:00"},
				}})
			if err := s.SetSubtaskSchedule(parent.ID, "explicit", "", "", tasks.ReminderOptions{Enabled: true, LeadMinutes: 15}); err != nil {
				t.Fatal(err)
			}
			reminders := s.DueNotifications(reminderDate(11, 9, 45))
			if len(reminders) != 1 {
				t.Fatalf("expected explicit child's reminder, got %+v", reminders)
			}
			if err := s.RecordReminder(reminders[0].Key, true, false, reminderZone); err != nil {
				t.Fatal(err)
			}
			before := timelineStateJSON(t, s)
			var err error
			if tc.reschedule {
				err = s.RescheduleTask(parent.ID, tc.start, "")
			} else {
				edited := s.Tasks[0]
				edited.Start, edited.Clock = tc.start, tc.clock
				err = s.PutTask(edited)
			}
			if (err != nil) != tc.wantErr {
				t.Fatalf("parent edit = %v, want error %v", err, tc.wantErr)
			}
			if tc.wantErr {
				if timelineStateJSON(t, s) != before {
					t.Fatal("rejected parent edit changed task, child or reminder receipts")
				}
				return
			}
			got := s.Tasks[0]
			if got.Subtasks[0].Start != "" || got.Subtasks[0].Clock != "" {
				t.Fatal("parent edit materialized inherited start")
			}
			if inherited := got.EffectiveSubtaskSchedule(got.Subtasks[0]); inherited.Start != got.Start || inherited.Clock != got.Clock {
				t.Fatalf("inherited child did not follow parent: %+v", inherited)
			}
			wantChildStart := tc.wantChildStart
			if wantChildStart == "" {
				wantChildStart = "2026-12-11"
			}
			if got.Subtasks[1].Start != wantChildStart || got.Subtasks[1].Clock != "10:00" {
				t.Fatalf("explicit child start = %s clock %s, want %s clock 10:00", got.Subtasks[1].Start, got.Subtasks[1].Clock, wantChildStart)
			}
			if tc.reschedule && tc.wantChildStart == "2026-12-12" {
				// Clamping the child to the new parent start moves its trigger.
				if due := s.DueNotifications(reminderDate(12, 9, 45)); len(due) != 1 || due[0].Key.SubtaskID != "explicit" {
					t.Fatalf("moved child reminder did not re-arm: %+v", due)
				}
			}
		})
	}
}

func TestStoreRejectsSubtaskStartBeforeParentWithoutPublishingOrPersisting(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	store := openDB(t, path, "")
	defer store.Close()
	if err := store.Update(func(s *tasks.State) error {
		return s.PutTask(tasks.Task{Title: "Parent", Start: "2026-12-10", Clock: "09:00", ColorID: tasks.DefaultColorID,
			Subtasks: []tasks.Subtask{{ID: "child", Title: "Child", Start: "2026-12-10", Clock: "10:00"}}})
	}); err != nil {
		t.Fatal(err)
	}
	before := timelineStateJSON(t, store.Snapshot())
	for _, change := range []struct {
		name string
		edit func(*tasks.State)
	}{
		{"child earlier date", func(s *tasks.State) { s.Tasks[0].Subtasks[0].Start = "2026-12-09" }},
		{"child earlier time", func(s *tasks.State) { s.Tasks[0].Subtasks[0].Clock = "08:59" }},
		{"parent later date", func(s *tasks.State) { s.Tasks[0].Start = "2026-12-11" }},
		{"parent later time", func(s *tasks.State) { s.Tasks[0].Clock = "10:01" }},
	} {
		t.Run(change.name, func(t *testing.T) {
			// Even callers bypassing the editing APIs cannot persist an invalid start.
			if err := store.Update(func(s *tasks.State) error { change.edit(s); return nil }); err == nil {
				t.Fatal("Store.Update accepted a child start before its parent")
			}
			if timelineStateJSON(t, store.Snapshot()) != before {
				t.Fatal("rejected update published invalid state")
			}
		})
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openDB(t, path, "")
	defer reopened.Close()
	if timelineStateJSON(t, reopened.Snapshot()) != before {
		t.Fatal("rejected update changed persisted state")
	}
}

func TestLegacySubtaskStartViolationLoadsAndUnrelatedUpdatesStillWork(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	store := openDB(t, path, "")
	if err := store.Update(func(s *tasks.State) error {
		// Seed a valid task with stable fixture IDs before introducing the legacy
		// violation directly in SQLite. PutTask only accepts an ID for edits.
		s.Tasks = append(s.Tasks, tasks.Task{ID: "legacy-parent", Title: "Legacy parent", Start: "2026-12-08", Clock: "09:00", ColorID: tasks.DefaultColorID, Status: tasks.Pending,
			Subtasks: []tasks.Subtask{
				{ID: "legacy-child", Title: "Legacy child", Start: "2026-12-09", Clock: "08:00", Reminder: tasks.ReminderOptions{Enabled: true, LeadMinutes: 15}},
				{ID: "sibling", Title: "Sibling"},
			}})
		due := s.DueNotifications(reminderDate(9, 7, 45))
		if len(due) != 1 {
			t.Fatalf("expected legacy fixture reminder, got %+v", due)
		}
		return s.RecordReminder(due[0].Key, true, false, reminderZone)
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	// Moving only the parent date keeps the child's acknowledged trigger intact.
	execSQL(t, path, `UPDATE tasks SET start_day = '2026-12-10' WHERE id = 'legacy-parent';`)

	store = openDB(t, path, "")
	defer store.Close()
	legacy := store.Snapshot().Tasks[0]
	if legacy.Subtasks[0].Start != "2026-12-09" {
		t.Fatalf("legacy child start was rewritten while loading: %+v", legacy.Subtasks[0])
	}
	if err := store.Update(func(s *tasks.State) error {
		return s.PutTask(tasks.Task{Title: "Unrelated task", Start: "2026-12-20", ColorID: tasks.DefaultColorID})
	}); err != nil {
		t.Fatalf("unrelated update rejected legacy schedule: %v", err)
	}
	edited := store.Snapshot().Tasks[0]
	edited.Title = "Changed legacy parent title"
	edited.Subtasks[0].Title = "Changed legacy child title"
	if err := store.Update(func(s *tasks.State) error { return s.PutTask(edited) }); err != nil {
		t.Fatalf("title-only edit rejected legacy schedule: %v", err)
	}
	if got := store.Snapshot().Tasks[0]; !reflect.DeepEqual(got.Subtasks[0], edited.Subtasks[0]) {
		t.Fatalf("title-only edit changed legacy timing, status or receipt: %+v", got.Subtasks[0])
	}
	// Editing another child must not revalidate the unchanged legacy sibling.
	if err := store.Update(func(s *tasks.State) error {
		return s.SetSubtaskTiming(legacy.ID, "sibling", "2026-12-11", "10:00", "", "", tasks.ReminderOptions{})
	}); err != nil {
		t.Fatalf("sibling schedule edit rejected unchanged legacy child: %v", err)
	}
	edited = store.Snapshot().Tasks[0]
	edited.Subtasks = append(edited.Subtasks[:1], tasks.Subtask{ID: "new-sibling", Title: "New sibling", Start: "2026-12-12"})
	if err := store.Update(func(s *tasks.State) error { return s.PutTask(edited) }); err != nil {
		t.Fatalf("replacing a sibling rejected unchanged legacy child: %v", err)
	}
	before := timelineStateJSON(t, store.Snapshot())
	for _, change := range []struct {
		name string
		edit func(*tasks.State) error
	}{
		{"parent start via store", func(s *tasks.State) error { s.Tasks[0].Start = "2026-12-11"; return nil }},
		{"parent start via PutTask", func(s *tasks.State) error {
			task := s.Tasks[0]
			task.Start = "2026-12-11"
			return s.PutTask(task)
		}},
		{"child deadline via store", func(s *tasks.State) error { s.Tasks[0].Subtasks[0].Deadline = "2026-12-12"; return nil }},
		{"child reminder via PutTask", func(s *tasks.State) error {
			task := s.Tasks[0]
			// Copy the definitions so preparing the draft cannot mutate state.
			task.Subtasks = append([]tasks.Subtask(nil), task.Subtasks...)
			task.Subtasks[0].Reminder.LeadMinutes = 30
			return s.PutTask(task)
		}},
	} {
		t.Run(change.name, func(t *testing.T) {
			if err := store.Update(change.edit); err == nil {
				t.Fatal("related schedule edit accepted legacy start violation")
			}
			if timelineStateJSON(t, store.Snapshot()) != before {
				t.Fatal("rejected edit changed task, child or reminder receipts")
			}
		})
	}
}

func TestSubtaskRemindersUseInheritedDeadlineAndExplicitStart(t *testing.T) {
	s := tasks.DefaultState()
	parent := addSubtaskTask(t, &s, tasks.Task{Title: "Parent", Start: "2026-12-10", Clock: "18:00", Deadline: "2026-12-12", DeadlineClock: "12:00", ColorID: tasks.DefaultColorID,
		Subtasks: []tasks.Subtask{{ID: "inherited-due", Title: "Inherited due"}, {ID: "own-start", Title: "Own start"}}})
	if err := s.SetSubtaskTiming(parent.ID, "inherited-due", "", "", "", "", tasks.ReminderOptions{Enabled: true, Anchor: tasks.ReminderAnchorDeadline, LeadMinutes: 60}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSubtaskTiming(parent.ID, "own-start", "2026-12-11", "09:30", "", "", tasks.ReminderOptions{Enabled: true, LeadMinutes: 15}); err != nil {
		t.Fatal(err)
	}
	deadline := s.DueNotifications(reminderDate(12, 11, 0))
	foundDue := false
	for _, rem := range deadline {
		if rem.Key.SubtaskID == "inherited-due" {
			foundDue = true
		}
	}
	if !foundDue {
		t.Fatalf("inherited parent deadline reminder missing: %+v", deadline)
	}
	start := s.DueNotifications(reminderDate(11, 9, 15))
	foundStart := false
	for _, rem := range start {
		if rem.Key.SubtaskID == "own-start" {
			foundStart = true
			if rem.Key.Day != parent.Start {
				t.Errorf("explicit-start reminder key day = %s, want parent occurrence %s", rem.Key.Day, parent.Start)
			}
		}
	}
	if !foundStart {
		t.Fatalf("explicit subtask start reminder missing: %+v", start)
	}

	undated := addSubtaskTask(t, &s, tasks.Task{Title: "Undated parent", ColorID: tasks.DefaultColorID,
		Subtasks: []tasks.Subtask{{ID: "fixed-start", Title: "Fixed start"}}})
	if err := s.SetSubtaskTiming(undated.ID, "fixed-start", "2026-12-13", "", "", "", tasks.ReminderOptions{Enabled: true, Clock: "10:00"}); err != nil {
		t.Fatal(err)
	}
	fixed := s.DueNotifications(reminderDate(13, 10, 0))
	foundFixed := false
	for _, rem := range fixed {
		if rem.Key.SubtaskID == "fixed-start" {
			foundFixed = true
			if rem.Key.Day != "" {
				t.Errorf("undated parent fixed reminder key day = %s, want empty parent occurrence", rem.Key.Day)
			}
		}
	}
	if !foundFixed {
		t.Fatalf("fixed reminder on explicit child start missing: %+v", fixed)
	}
}

// ackSubtaskReminder records an acknowledgement for the subtask reminder due at
// now and returns the receipt stored under the one-off day key.
func ackSubtaskReminder(t *testing.T, s *tasks.State, now time.Time) tasks.ReminderReceipt {
	t.Helper()
	due := s.DueNotifications(now)
	if len(due) != 1 {
		t.Fatalf("at %s expected one subtask reminder, got %+v", now, due)
	}
	if err := s.RecordReminder(due[0].Key, true, false, reminderZone); err != nil {
		t.Fatal(err)
	}
	receipts := s.Tasks[0].Subtasks[0].Receipts
	if len(receipts) != 1 || !receipts[""].Acknowledged {
		t.Fatalf("receipts after ack = %+v", receipts)
	}
	return receipts[""]
}

func TestSubtaskReminderReceiptKeepsTimezoneAndSurvivesUnrelatedEdits(t *testing.T) {
	for _, tc := range []struct {
		name  string
		child tasks.Subtask
		due   time.Time
		edit  func(*tasks.Task)
	}{
		{
			name:  "delivery change",
			child: tasks.Subtask{ID: "sub", Title: "Child", Reminder: tasks.ReminderOptions{Enabled: true, Clock: "09:00", Delivery: tasks.ReminderDesktop}},
			due:   reminderDate(10, 9, 0),
			edit: func(task *tasks.Task) {
				task.Subtasks[0].Reminder.Delivery = tasks.ReminderBoth
			},
		},
		{
			name:  "parent clock change with fixed child reminder",
			child: tasks.Subtask{ID: "sub", Title: "Child", Start: "2026-12-11", Clock: "09:00", Reminder: tasks.ReminderOptions{Enabled: true}},
			due:   reminderDate(11, 9, 0),
			edit: func(task *tasks.Task) {
				task.Clock = "09:30"
			},
		},
		{
			name:  "unrelated parent deadline change",
			child: tasks.Subtask{ID: "sub", Title: "Child", Start: "2026-12-11", Clock: "09:00", Reminder: tasks.ReminderOptions{Enabled: true}},
			due:   reminderDate(11, 9, 0),
			edit: func(task *tasks.Task) {
				task.Deadline = "2026-12-25"
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := tasks.DefaultState()
			task := addSubtaskTask(t, &s, tasks.Task{Title: "Parent", Start: "2026-12-10", Clock: "18:00", Deadline: "2026-12-20",
				ColorID: tasks.DefaultColorID, Subtasks: []tasks.Subtask{tc.child}})
			if task.Subtasks[0].Reminder.Enabled && task.Subtasks[0].Reminder.Clock == "" {
				if err := s.SetSubtaskTiming(task.ID, "sub", "2026-12-11", "09:00", "", "", task.Subtasks[0].Reminder); err != nil {
					t.Fatal(err)
				}
			}
			ackSubtaskReminder(t, &s, tc.due)
			edited := s.Tasks[0]
			edited.Subtasks = append([]tasks.Subtask(nil), edited.Subtasks...)
			tc.edit(&edited)
			if err := s.PutTask(edited); err != nil {
				t.Fatal(err)
			}
			if receipts := s.Tasks[0].Subtasks[0].Receipts; len(receipts) != 1 || !receipts[""].Acknowledged {
				t.Fatalf("unrelated edit dropped the subtask receipt: %+v", receipts)
			}
			if due := s.DueNotifications(tc.due.Add(time.Minute)); len(due) != 0 {
				t.Fatalf("unrelated edit re-armed the subtask reminder: %+v", due)
			}
		})
	}
}

func TestSubtaskReminderChangingTimeStillRearms(t *testing.T) {
	s := tasks.DefaultState()
	task := addSubtaskTask(t, &s, tasks.Task{Title: "Parent", Start: "2026-12-10", Clock: "18:00", ColorID: tasks.DefaultColorID,
		Subtasks: []tasks.Subtask{{ID: "sub", Title: "Child"}}})
	if err := s.SetSubtaskTiming(task.ID, "sub", "", "", "", "", tasks.ReminderOptions{Enabled: true, Clock: "09:00"}); err != nil {
		t.Fatal(err)
	}
	ackSubtaskReminder(t, &s, reminderDate(10, 9, 0))
	// Moving the reminder time is a real schedule change and re-arms it.
	if err := s.SetSubtaskTiming(task.ID, "sub", "", "", "", "", tasks.ReminderOptions{Enabled: true, Clock: "10:00"}); err != nil {
		t.Fatal(err)
	}
	if receipts := s.Tasks[0].Subtasks[0].Receipts; len(receipts) != 0 {
		t.Fatalf("changed reminder time kept stale receipt: %+v", receipts)
	}
	expectNoReminder(t, s, reminderDate(10, 9, 59))
	if due := s.DueNotifications(reminderDate(10, 10, 0)); len(due) != 1 || due[0].Key.SubtaskID != "sub" || !due[0].ShowLocal {
		t.Fatalf("re-armed reminder = %+v", due)
	}
}

func TestSubtaskReminderReceiptTimezonePersistsThroughStore(t *testing.T) {
	// The production recording path uses time.Local; the receipt stored in
	// SQLite keeps its due instant and falls back to time.Local when pruned
	// after a restart.
	now := time.Date(2026, time.December, 10, 9, 0, 0, 0, time.Local)
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	store := openDB(t, path, "")
	if err := store.Update(func(s *tasks.State) error {
		if err := s.PutTask(tasks.Task{Title: "Parent", Start: "2026-12-10", Clock: "18:00", ColorID: tasks.DefaultColorID,
			Subtasks: []tasks.Subtask{{ID: "sub", Title: "Child"}}}); err != nil {
			return err
		}
		id := s.Tasks[0].ID
		if err := s.SetSubtaskTiming(id, "sub", "", "", "", "", tasks.ReminderOptions{Enabled: true, Clock: "09:00"}); err != nil {
			return err
		}
		due := s.DueNotifications(now)
		if len(due) != 1 {
			t.Fatalf("due = %+v", due)
		}
		return s.RecordReminder(due[0].Key, true, false, time.Local)
	}); err != nil {
		t.Fatal(err)
	}
	if item := store.Snapshot().Tasks[0].Subtasks[0]; len(item.Receipts) != 1 || item.Receipts[""].UTCOffsetMinutes == nil {
		t.Fatalf("stored receipt lacks timezone offset: %+v", item.Receipts)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openDB(t, path, "")
	defer reopened.Close()
	if err := reopened.Update(func(s *tasks.State) error {
		edited := s.Tasks[0]
		edited.Subtasks = append([]tasks.Subtask(nil), edited.Subtasks...)
		edited.Subtasks[0].Reminder.Delivery = tasks.ReminderBoth
		return s.PutTask(edited)
	}); err != nil {
		t.Fatal(err)
	}
	item := reopened.Snapshot().Tasks[0].Subtasks[0]
	if len(item.Receipts) != 1 || !item.Receipts[""].Acknowledged {
		t.Fatalf("reopened receipt = %+v", item.Receipts)
	}
	if due := reopened.Snapshot().DueNotifications(now.Add(time.Minute)); len(due) != 0 {
		t.Fatalf("reopened delivery change re-armed reminder: %+v", due)
	}
}

func TestRescheduleTaskNormalizesSubtaskSchedulesLikePreview(t *testing.T) {
	for _, tc := range []struct {
		name      string
		children  []tasks.Subtask
		newStart  tasks.Day
		newDue    tasks.Day
		wantStart []tasks.Day
		wantDue   []tasks.Day
	}{
		{
			name:     "explicit start equal to old parent start moves right",
			children: []tasks.Subtask{{ID: "a", Title: "A", Start: "2026-12-10"}},
			newStart: "2026-12-11", newDue: "2026-12-21",
			wantStart: []tasks.Day{"2026-12-11"}, wantDue: []tasks.Day{""},
		},
		{
			name:     "start and later deadline clamp start only",
			children: []tasks.Subtask{{ID: "a", Title: "A", Start: "2026-12-12", Deadline: "2026-12-15"}},
			newStart: "2026-12-13", newDue: "2026-12-23",
			wantStart: []tasks.Day{"2026-12-13"}, wantDue: []tasks.Day{"2026-12-15"},
		},
		{
			name:     "start and equal deadline both clamp",
			children: []tasks.Subtask{{ID: "a", Title: "A", Start: "2026-12-12", Deadline: "2026-12-12"}},
			newStart: "2026-12-13", newDue: "2026-12-23",
			wantStart: []tasks.Day{"2026-12-13"}, wantDue: []tasks.Day{"2026-12-13"},
		},
		{
			name:     "deadline-only child clamps to new parent start",
			children: []tasks.Subtask{{ID: "a", Title: "A", Deadline: "2026-12-11"}},
			newStart: "2026-12-13", newDue: "2026-12-23",
			wantStart: []tasks.Day{""}, wantDue: []tasks.Day{"2026-12-13"},
		},
		{
			name:     "dragging left keeps later child dates",
			children: []tasks.Subtask{{ID: "a", Title: "A", Start: "2026-12-12", Deadline: "2026-12-15"}},
			newStart: "2026-12-09", newDue: "2026-12-19",
			wantStart: []tasks.Day{"2026-12-12"}, wantDue: []tasks.Day{"2026-12-15"},
		},
		{
			name:     "inherited child stays empty",
			children: []tasks.Subtask{{ID: "a", Title: "A"}},
			newStart: "2026-12-13", newDue: "2026-12-23",
			wantStart: []tasks.Day{""}, wantDue: []tasks.Day{""},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := tasks.DefaultState()
			parent := addSubtaskTask(t, &s, tasks.Task{Title: "Parent", Start: "2026-12-10", Deadline: "2026-12-20",
				ColorID: tasks.DefaultColorID, Subtasks: tc.children})
			if err := s.RescheduleTask(parent.ID, tc.newStart, tc.newDue); err != nil {
				t.Fatalf("RescheduleTask() = %v", err)
			}
			got := s.Tasks[0]
			if got.Start != tc.newStart || got.Deadline != tc.newDue {
				t.Fatalf("parent dates = %s..%s, want %s..%s", got.Start, got.Deadline, tc.newStart, tc.newDue)
			}
			for i, child := range got.Subtasks {
				if child.Start != tc.wantStart[i] || child.Deadline != tc.wantDue[i] {
					t.Errorf("child %d = start %q deadline %q, want %q..%q", i, child.Start, child.Deadline, tc.wantStart[i], tc.wantDue[i])
				}
			}
		})
	}
}

func TestRescheduleTaskPreservesSubtaskReceiptsWhenDatesDoNotMove(t *testing.T) {
	s := tasks.DefaultState()
	parent := addSubtaskTask(t, &s, tasks.Task{Title: "Parent", Start: "2026-12-10", Deadline: "2026-12-20", ColorID: tasks.DefaultColorID,
		Subtasks: []tasks.Subtask{{ID: "early", Title: "Early", Start: "2026-12-10"}}})
	if err := s.SetSubtaskTiming(parent.ID, "early", "2026-12-10", "09:00", "", "", tasks.ReminderOptions{Enabled: true}); err != nil {
		t.Fatal(err)
	}
	ackSubtaskReminder(t, &s, reminderDate(10, 9, 0))
	if err := s.RescheduleTask(parent.ID, "2026-12-11", "2026-12-21"); err != nil {
		t.Fatal(err)
	}
	if child := s.Tasks[0].Subtasks[0]; child.Start != "2026-12-11" || child.Clock != "09:00" {
		t.Fatalf("clamped child = %+v", child)
	}
	// The clamped child moved from 12-10 to 12-11, so its old receipt no longer
	// matches and the reminder fires on the new day.
	if due := s.DueNotifications(reminderDate(10, 9, 1)); len(due) != 0 {
		t.Fatalf("old child reminder remained due: %+v", due)
	}
	if due := s.DueNotifications(reminderDate(11, 9, 0)); len(due) != 1 || due[0].Key.SubtaskID != "early" {
		t.Fatalf("moved child reminder = %+v", due)
	}

	// A child that does not move keeps its acknowledgement.
	s = tasks.DefaultState()
	parent = addSubtaskTask(t, &s, tasks.Task{Title: "Parent", Start: "2026-12-10", Deadline: "2026-12-20", ColorID: tasks.DefaultColorID,
		Subtasks: []tasks.Subtask{{ID: "late", Title: "Late", Start: "2026-12-15", Clock: "09:00", Reminder: tasks.ReminderOptions{Enabled: true}}}})
	ackSubtaskReminder(t, &s, reminderDate(15, 9, 0))
	if err := s.RescheduleTask(parent.ID, "2026-12-11", "2026-12-21"); err != nil {
		t.Fatal(err)
	}
	if child := s.Tasks[0].Subtasks[0]; child.Start != "2026-12-15" {
		t.Fatalf("later child moved: %+v", child)
	}
	if receipts := s.Tasks[0].Subtasks[0].Receipts; len(receipts) != 1 || !receipts[""].Acknowledged {
		t.Fatalf("unmoved child lost its receipt: %+v", receipts)
	}
	if due := s.DueNotifications(reminderDate(15, 9, 1)); len(due) != 0 {
		t.Fatalf("unmoved child reminder fired again: %+v", due)
	}
}

func TestConvertRepeatingToOnceMaterializesClockOnlySubtask(t *testing.T) {
	s := tasks.DefaultState()
	parent := addSubtaskTask(t, &s, tasks.Task{Title: "Series", Start: "2026-12-10", Clock: "09:00", ColorID: tasks.DefaultColorID,
		Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1},
		Subtasks: []tasks.Subtask{
			{ID: "clock", Title: "Clock override", Clock: "10:00"},
			{ID: "inherit", Title: "Inherit"},
		}})
	edited := s.Tasks[0]
	edited.Repeat = tasks.Repeat{}
	if err := s.PutTask(edited); err != nil {
		t.Fatalf("repeat->once with clock-only child rejected: %v", err)
	}
	got := s.Tasks[0]
	clockChild, inherit := got.Subtasks[0], got.Subtasks[1]
	if clockChild.Start != "2026-12-10" || clockChild.Clock != "10:00" {
		t.Fatalf("clock-only child = %+v, want start on parent date with clock preserved", clockChild)
	}
	if inherit.Start != "" || inherit.Clock != "" {
		t.Fatalf("inherited child was materialized: %+v", inherit)
	}
	if schedule := got.EffectiveSubtaskSchedule(clockChild); schedule.Start != "2026-12-10" || schedule.Clock != "10:00" {
		t.Fatalf("effective clock child = %+v", schedule)
	}
	_ = parent
}

func TestConvertRepeatingToOnceWithoutParentStartClearsClockOverride(t *testing.T) {
	s := tasks.DefaultState()
	addSubtaskTask(t, &s, tasks.Task{Title: "Series", Start: "2026-12-10", Clock: "09:00", ColorID: tasks.DefaultColorID,
		Repeat:   tasks.Repeat{Unit: tasks.Daily, Every: 1},
		Subtasks: []tasks.Subtask{{ID: "clock", Title: "Clock override", Clock: "10:00"}}})
	edited := s.Tasks[0]
	edited.Repeat = tasks.Repeat{}
	edited.Start, edited.Clock = "", ""
	if err := s.PutTask(edited); err != nil {
		t.Fatalf("repeat->undated once rejected: %v", err)
	}
	if child := s.Tasks[0].Subtasks[0]; child.Start != "" || child.Clock != "" {
		t.Fatalf("undated one-off kept clock override: %+v", child)
	}
}

func TestOneOffClockOverrideWithoutDateStillRejected(t *testing.T) {
	s := tasks.DefaultState()
	addSubtaskTask(t, &s, tasks.Task{Title: "Parent", Start: "2026-12-10", Clock: "09:00", ColorID: tasks.DefaultColorID,
		Subtasks: []tasks.Subtask{{ID: "child", Title: "Child"}}})
	edited := s.Tasks[0]
	edited.Subtasks = append([]tasks.Subtask(nil), edited.Subtasks...)
	edited.Subtasks[0].Clock = "10:00"
	if err := s.PutTask(edited); err == nil {
		t.Fatal("one-off task accepted a clock override without a start date")
	}
}

func TestSubtaskDeadlineBeforeStartRejectedButLegacyLoads(t *testing.T) {
	s := tasks.DefaultState()
	parent := addSubtaskTask(t, &s, tasks.Task{Title: "Parent", Start: "2026-12-10", Deadline: "2026-12-25", ColorID: tasks.DefaultColorID,
		Subtasks: []tasks.Subtask{{ID: "child", Title: "Child"}}})
	before := timelineStateJSON(t, s)
	if err := s.SetSubtaskTiming(parent.ID, "child", "2026-12-20", "", "2026-12-10", "", tasks.ReminderOptions{}); err == nil {
		t.Fatal("SetSubtaskTiming accepted a deadline before its start")
	}
	if got := timelineStateJSON(t, s); got != before {
		t.Fatal("rejected timing edit mutated state")
	}

	// Editing the child's dates through PutTask is also rejected.
	edited := s.Tasks[0]
	edited.Subtasks = append([]tasks.Subtask(nil), edited.Subtasks...)
	edited.Subtasks[0].Start, edited.Subtasks[0].Deadline = "2026-12-20", "2026-12-10"
	if err := s.PutTask(edited); err == nil {
		t.Fatal("PutTask accepted a deadline before start")
	}
	if got := timelineStateJSON(t, s); got != before {
		t.Fatal("rejected PutTask edit mutated state")
	}

	// A new task with inverted child dates is rejected without mutation.
	before = timelineStateJSON(t, s)
	if err := s.PutTask(tasks.Task{Title: "New", Start: "2026-12-10", ColorID: tasks.DefaultColorID,
		Subtasks: []tasks.Subtask{{ID: "bad", Title: "Bad", Start: "2026-12-20", Deadline: "2026-12-10"}}}); err == nil {
		t.Fatal("PutTask accepted a new task with a deadline before start")
	}
	if got := timelineStateJSON(t, s); got != before {
		t.Fatal("rejected new task mutated state")
	}

	// Structural snapshot loading stays lenient for legacy inverted bounds:
	// seed a valid task, then introduce the inversion directly in SQLite.
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	store := openDB(t, path, "")
	if err := store.Update(func(s *tasks.State) error {
		return s.PutTask(tasks.Task{Title: "Legacy", Start: "2026-12-10", Deadline: "2026-12-25", ColorID: tasks.DefaultColorID,
			Subtasks: []tasks.Subtask{{ID: "child", Title: "Child", Start: "2026-12-12", Deadline: "2026-12-15"}}})
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	execSQL(t, path, `UPDATE subtasks SET start_day = '2026-12-20', deadline = '2026-12-10' WHERE id = 'child';`)
	reopened := openDB(t, path, "")
	defer reopened.Close()
	got := reopened.Snapshot().Tasks[0]
	if got.Subtasks[0].Start != "2026-12-20" || got.Subtasks[0].Deadline != "2026-12-10" {
		t.Fatalf("reopened legacy inverted subtask = %+v", got.Subtasks[0])
	}
	if err := reopened.Update(func(s *tasks.State) error {
		return s.PutTask(tasks.Task{Title: "Unrelated", Start: "2026-12-12", ColorID: tasks.DefaultColorID})
	}); err != nil {
		t.Fatalf("unrelated save rejected legacy inverted subtask: %v", err)
	}
	// Editing another field on the legacy parent must not revalidate the
	// unchanged legacy child, while editing the child's dates does.
	if err := reopened.Update(func(s *tasks.State) error {
		edited := s.Tasks[0]
		edited.Title = "Legacy renamed"
		return s.PutTask(edited)
	}); err != nil {
		t.Fatalf("title edit rejected unchanged legacy inverted subtask: %v", err)
	}
	if err := reopened.Update(func(s *tasks.State) error {
		return s.SetSubtaskTiming(got.ID, "child", "2026-12-20", "", "2026-12-10", "", tasks.ReminderOptions{})
	}); err == nil {
		t.Fatal("editing legacy inverted child dates was accepted")
	}
}

func TestTimelineRangeLimit(t *testing.T) {
	s := tasks.State{Tasks: []tasks.Task{{ID: "daily", Start: "2020-01-01", Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}}}}
	// Exact boundary: MaxTimelineDays inclusive days accepted, one more rejected.
	const from tasks.Day = "2020-01-01"
	to := from.Add(tasks.MaxTimelineDays - 1)
	if got := s.Timeline(from, to, tasks.Filter{}, reminderDate(10, 0, 0)); len(got) != tasks.MaxTimelineDays {
		t.Fatalf("boundary range returned %d items, want %d", len(got), tasks.MaxTimelineDays)
	}
	if got := s.Timeline(from, to.Add(1), tasks.Filter{}, reminderDate(10, 0, 0)); len(got) != 0 {
		t.Fatalf("over-limit range returned %d items", len(got))
	}
	if got := s.SubtaskTimeline("1900-01-01", "9999-12-31", tasks.Filter{}, reminderDate(10, 0, 0)); len(got) != 0 {
		t.Fatalf("huge subtask range returned %d items", len(got))
	}
}
