package tasks_test

import (
	"path/filepath"
	"testing"

	"todo-desktop/internal/tasks"
)

func addSubtaskTask(t *testing.T, s *tasks.State, task tasks.Task) tasks.Task {
	t.Helper()
	if err := s.PutTask(task); err != nil {
		t.Fatal(err)
	}
	return s.Tasks[len(s.Tasks)-1]
}

func TestSubtaskFixedReminderFiresAtItsOwnClock(t *testing.T) {
	s := tasks.DefaultState()
	s.Settings.Robot.Enabled = true
	task := addSubtaskTask(t, &s, tasks.Task{Title: "发布", Start: "2026-12-10", Clock: "18:00", ColorID: tasks.DefaultColorID,
		Subtasks: []tasks.Subtask{{ID: "sub", Title: "写说明"}}})
	item := task.Subtasks[0]
	if err := s.SetSubtaskSchedule(task.ID, item.ID, "", "", tasks.ReminderOptions{Enabled: true, Clock: "09:30"}); err != nil {
		t.Fatal(err)
	}
	// The parent has no reminder; the subtask still fires on its own clock.
	expectNoReminder(t, s, reminderDate(10, 9, 29))
	due := s.DueNotifications(reminderDate(10, 9, 30))
	if len(due) != 1 || due[0].Key.SubtaskID != "sub" || !due[0].ShowLocal || !due[0].Push {
		t.Fatalf("subtask reminder = %+v", due)
	}
	if due[0].Title != "发布 · 写说明" || !due[0].Trigger.Equal(reminderDate(10, 9, 30)) {
		t.Fatalf("subtask reminder title/trigger = %q %s", due[0].Title, due[0].Trigger)
	}
	if err := s.RecordReminder(due[0].Key, true, false, reminderZone); err != nil {
		t.Fatal(err)
	}
	if got := s.DueNotifications(reminderDate(10, 9, 31)); len(got) != 1 || got[0].ShowLocal || !got[0].Push {
		t.Fatalf("acknowledged subtask reminder = %+v", got)
	}
	if err := s.RecordReminder(due[0].Key, false, true, reminderZone); err != nil {
		t.Fatal(err)
	}
	expectNoReminder(t, s, reminderDate(10, 9, 32))
}

func TestSubtaskReminderUsesParentTaskTimeAndSubtaskDeadline(t *testing.T) {
	s := tasks.DefaultState()
	task := addSubtaskTask(t, &s, tasks.Task{Title: "交付", Start: "2026-12-10", Clock: "18:00", ColorID: tasks.DefaultColorID,
		Subtasks: []tasks.Subtask{{ID: "rel", Title: "准备"}, {ID: "due", Title: "提交"}}})
	if err := s.SetSubtaskSchedule(task.ID, "rel", "", "", tasks.ReminderOptions{Enabled: true, LeadMinutes: 30}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSubtaskSchedule(task.ID, "due", "2026-12-10", "12:00", tasks.ReminderOptions{Enabled: true, Anchor: tasks.ReminderAnchorDeadline, LeadMinutes: 60}); err != nil {
		t.Fatal(err)
	}
	// The deadline subtask fires one hour before 12:00.
	due := s.DueNotifications(reminderDate(10, 11, 0))
	if len(due) != 1 || due[0].Key.SubtaskID != "due" {
		t.Fatalf("deadline subtask reminder = %+v", due)
	}
	// The relative subtask fires 30 minutes before the parent task time.
	due = s.DueNotifications(reminderDate(10, 17, 30))
	found := false
	for _, item := range due {
		if item.Key.SubtaskID == "rel" {
			found = true
		}
	}
	if !found {
		t.Fatalf("relative subtask reminder missing: %+v", due)
	}
}

func TestSubtaskReminderStaysQuietWhenClosedAndRearmsOnChange(t *testing.T) {
	s := tasks.DefaultState()
	task := addSubtaskTask(t, &s, tasks.Task{Title: "检查", Start: "2026-12-10", ColorID: tasks.DefaultColorID,
		Subtasks: []tasks.Subtask{{ID: "a", Title: "第一步"}, {ID: "b", Title: "第二步"}}})
	if err := s.SetSubtaskSchedule(task.ID, "a", "", "", tasks.ReminderOptions{Enabled: true, Clock: "09:00"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSubtaskSchedule(task.ID, "b", "", "", tasks.ReminderOptions{Enabled: true, Clock: "12:00"}); err != nil {
		t.Fatal(err)
	}
	first := s.DueNotifications(reminderDate(10, 9, 0))
	if len(first) != 1 || first[0].Key.SubtaskID != "a" {
		t.Fatalf("first subtask reminder = %+v", first)
	}
	if err := s.RecordReminder(first[0].Key, true, false, reminderZone); err != nil {
		t.Fatal(err)
	}
	ref := tasks.Ref{TaskID: task.ID, Day: "2026-12-10"}
	// A completed subtask no longer reminds.
	if err := s.SetSubtaskStatus(ref, "a", tasks.Done); err != nil {
		t.Fatal(err)
	}
	expectNoReminder(t, s, reminderDate(10, 9, 5))
	// Changing the time re-arms the reminder; the old receipt does not match.
	if err := s.SetSubtaskSchedule(task.ID, "a", "", "", tasks.ReminderOptions{Enabled: true, Clock: "11:00"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSubtaskStatus(ref, "a", tasks.Pending); err != nil {
		t.Fatal(err)
	}
	expectNoReminder(t, s, reminderDate(10, 10, 59))
	next := s.DueNotifications(reminderDate(10, 11, 0))
	if len(next) != 1 || next[0].Key.SubtaskID != "a" || !next[0].ShowLocal {
		t.Fatalf("rearmed subtask reminder = %+v", next)
	}
	// A closed parent stops subtask reminders too.
	if err := s.SetStatus(ref, tasks.Canceled); err != nil {
		t.Fatal(err)
	}
	expectNoReminder(t, s, reminderDate(10, 11, 1))
}

func TestRecurringSubtaskRemindersArePerOccurrenceAndKeepNoDeadline(t *testing.T) {
	s := tasks.DefaultState()
	task := addSubtaskTask(t, &s, tasks.Task{Title: "每日站会", Start: "2026-12-07", Clock: "10:00", ColorID: tasks.DefaultColorID,
		Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}, Subtasks: []tasks.Subtask{{ID: "note", Title: "记纪要"}}})
	if err := s.SetSubtaskSchedule(task.ID, "note", "", "", tasks.ReminderOptions{Enabled: true, Clock: "09:45"}); err != nil {
		t.Fatal(err)
	}
	first := s.DueNotifications(reminderDate(7, 9, 45))
	if len(first) != 1 || first[0].Key.Day != "2026-12-07" || first[0].Key.SubtaskID != "note" {
		t.Fatalf("first occurrence reminder = %+v", first)
	}
	if err := s.RecordReminder(first[0].Key, true, false, reminderZone); err != nil {
		t.Fatal(err)
	}
	// The next day is a separate occurrence and reminds again.
	second := s.DueNotifications(reminderDate(8, 9, 45))
	if len(second) != 1 || second[0].Key.Day != "2026-12-08" || !second[0].ShowLocal {
		t.Fatalf("second occurrence reminder = %+v", second)
	}
	// Completing the parent occurrence for that day silences it.
	if err := s.SetStatus(tasks.Ref{TaskID: task.ID, Day: "2026-12-08"}, tasks.Done); err != nil {
		t.Fatal(err)
	}
	expectNoReminder(t, s, reminderDate(8, 9, 46))
	// Deadlines are rejected on a series, and converting a one-off task to a
	// series clears subtask deadlines.
	if err := s.SetSubtaskSchedule(task.ID, "note", "2026-12-09", "", tasks.ReminderOptions{}); err == nil {
		t.Fatal("recurring task accepted a subtask deadline")
	}
}

func TestSubtaskScheduleSurvivesSQLiteRestartAndLegacyUpgrade(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	store := openDB(t, path, "")
	if err := store.Update(func(s *tasks.State) error {
		task := addSubtaskTask(t, s, tasks.Task{Title: "上线", Start: "2026-12-10", Clock: "18:00", ColorID: tasks.DefaultColorID,
			Subtasks: []tasks.Subtask{{ID: "check", Title: "检查"}}})
		if err := s.SetSubtaskSchedule(task.ID, "check", "2026-12-10", "17:00", tasks.ReminderOptions{Enabled: true, Clock: "09:00"}); err != nil {
			return err
		}
		due := s.DueNotifications(reminderDate(10, 9, 0))
		if len(due) != 1 {
			t.Fatalf("expected one subtask reminder before restart, got %+v", due)
		}
		return s.RecordReminder(due[0].Key, true, false, reminderZone)
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openDB(t, path, "")
	got := reopened.Snapshot().Tasks[0]
	item := got.Subtasks[0]
	if item.Deadline != "2026-12-10" || item.DeadlineClock != "17:00" || !item.Reminder.Enabled || item.Reminder.Clock != "09:00" {
		t.Fatalf("reopened subtask schedule = %+v", item)
	}
	if len(item.Receipts) != 1 || !item.Receipts[""].Acknowledged {
		t.Fatalf("reopened subtask receipts = %+v", item.Receipts)
	}
	if due := reopened.Snapshot().DueNotifications(reminderDate(10, 9, 1)); len(due) != 0 {
		t.Fatalf("acknowledged subtask reminder reappeared after restart: %+v", due)
	}
	// Editing the parent title keeps the subtask schedule.
	got.Title = "上线（改）"
	if err := reopened.Update(func(s *tasks.State) error { return s.PutTask(got) }); err != nil {
		t.Fatal(err)
	}
	item = reopened.Snapshot().Tasks[0].Subtasks[0]
	if item.Deadline != "2026-12-10" || item.Reminder.Clock != "09:00" {
		t.Fatalf("editing the parent lost the subtask schedule: %+v", item)
	}
}

func TestSubtaskReminderValidation(t *testing.T) {
	s := tasks.DefaultState()
	task := addSubtaskTask(t, &s, tasks.Task{Title: "校验", Start: "2026-12-10", ColorID: tasks.DefaultColorID,
		Subtasks: []tasks.Subtask{{ID: "a", Title: "一项"}}})
	if err := s.SetSubtaskSchedule(task.ID, "a", "2026-12-10", "18:00", tasks.ReminderOptions{Enabled: true, Anchor: tasks.ReminderAnchorDeadline, LeadMinutes: 60}); err != nil {
		t.Fatalf("valid subtask deadline reminder rejected: %v", err)
	}
	if err := s.SetSubtaskSchedule(task.ID, "a", "", "", tasks.ReminderOptions{Enabled: true, Clock: "25:00"}); err == nil {
		t.Fatal("invalid subtask reminder clock accepted")
	}
	if err := s.SetSubtaskSchedule(task.ID, "a", "2026-12-10", "18:00", tasks.ReminderOptions{Enabled: true, Anchor: tasks.ReminderAnchorDeadline, LeadMinutes: 0}); err == nil {
		t.Fatal("deadline reminder without lead accepted")
	}
	if err := s.SetSubtaskSchedule(task.ID, "a", "", "18:00", tasks.ReminderOptions{}); err == nil {
		t.Fatal("deadline time without date accepted")
	}
	// A one-off task with a subtask deadline turns into a series: the deadline
	// is cleared and the deadline reminder becomes a fixed-time reminder.
	next := s.Tasks[0]
	next.Repeat = tasks.Repeat{Unit: tasks.Daily, Every: 1}
	next.Subtasks[0].Deadline = "2026-12-10"
	next.Subtasks[0].DeadlineClock = "18:00"
	next.Subtasks[0].Reminder = tasks.ReminderOptions{Enabled: true, Anchor: tasks.ReminderAnchorDeadline, LeadMinutes: 60}
	if err := s.PutTask(next); err != nil {
		t.Fatalf("converting to a series failed: %v", err)
	}
	item := s.Tasks[0].Subtasks[0]
	if item.Deadline != "" || item.DeadlineClock != "" || item.Reminder.Anchor != "" || item.Reminder.Clock == "" {
		t.Fatalf("series subtask schedule = %+v", item)
	}
}

func TestSubtaskReminderHistoryIsRecordedAsSubtaskNotification(t *testing.T) {
	s := tasks.DefaultState()
	task := addSubtaskTask(t, &s, tasks.Task{Title: "报告", Start: "2026-12-10", ColorID: tasks.DefaultColorID,
		Subtasks: []tasks.Subtask{{ID: "sub", Title: "校对"}}})
	if err := s.SetSubtaskSchedule(task.ID, "sub", "", "", tasks.ReminderOptions{Enabled: true, Clock: "08:00"}); err != nil {
		t.Fatal(err)
	}
	due := s.DueNotifications(reminderDate(10, 8, 0))
	if len(due) != 1 {
		t.Fatalf("due = %+v", due)
	}
	at := reminderDate(10, 8, 0)
	s.RecordNotification(due[0], at, true, false)
	s.RecordNotification(due[0], at, false, true)
	if len(s.Notifications) != 1 {
		t.Fatalf("subtask reminder history = %+v", s.Notifications)
	}
	n := s.Notifications[0]
	if n.Kind != tasks.NotificationSubtask || n.SubtaskID != "sub" || !n.Desktop || !n.Pushed || n.TaskTitle != "报告 · 校对" {
		t.Fatalf("subtask notification = %+v", n)
	}
}

func TestSubtaskScheduleMigratesV30DatabaseToV31(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	seedSQLiteV1(t, path)
	execSQL(t, path, sqliteV2Migration+sqliteV3Migration+sqliteV4Migration+sqliteV5Migration+
		sqliteV6Migration+sqliteV7Migration+sqliteV8Migration+sqliteV9Migration+sqliteV10Migration+
		sqliteV11Migration+sqliteV12Migration+sqliteV13Migration+sqliteV14Migration+sqliteV15Migration+
		sqliteV16Migration+sqliteV17Migration+sqliteV18Migration+sqliteV19Migration+sqliteV20Migration+
		sqliteV21Migration+sqliteV22Migration+sqliteV23Migration+sqliteV24Migration+sqliteV25Migration+
		sqliteV26Migration+sqliteV27Migration+sqliteV28Migration+sqliteV29Migration+sqliteV30Migration+`
		INSERT INTO subtasks (task_id, id, position, title) VALUES ('single', 'old', 0, '旧子任务');
		INSERT INTO subtask_status (task_id, subtask_id, day, status) VALUES ('single', 'old', '', 'active');
	`)
	store := openDB(t, path, "")
	got := store.Snapshot()
	task := got.Tasks[1]
	if task.ID != "single" || len(task.Subtasks) != 1 {
		t.Fatalf("v31 upgrade lost subtasks: %+v", task.Subtasks)
	}
	item := task.Subtasks[0]
	if item.Title != "旧子任务" || item.Statuses[""] != tasks.Active || item.Deadline != "" || item.Reminder.Enabled {
		t.Fatalf("v31 upgrade changed existing subtask data: %+v", item)
	}
	if err := store.Update(func(s *tasks.State) error {
		task := &s.Tasks[1]
		task.Start = "2026-12-12"
		if err := s.PutTask(*task); err != nil {
			return err
		}
		return s.SetSubtaskSchedule("single", "old", "2026-12-12", "18:00", tasks.ReminderOptions{Enabled: true, Clock: "09:00"})
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openDB(t, path, "").Snapshot().Tasks[1].Subtasks[0]
	if reopened.Deadline != "2026-12-12" || reopened.DeadlineClock != "18:00" || reopened.Reminder.Clock != "09:00" {
		t.Fatalf("reopened upgraded subtask = %+v", reopened)
	}
}
