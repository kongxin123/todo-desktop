package tasks_test

import (
	"testing"
	"time"

	"todo-desktop/internal/tasks"
)

func deadlineTask(t *testing.T, s *tasks.State, task tasks.Task) tasks.Task {
	t.Helper()
	task.ColorID = tasks.DefaultColorID
	if err := s.PutTask(task); err != nil {
		t.Fatal(err)
	}
	return s.Tasks[len(s.Tasks)-1]
}

func TestDeadlineReminderFiresBeforeDeadlineWithNoTaskTime(t *testing.T) {
	s := tasks.DefaultState()
	s.Settings.Robot.Enabled = true
	task := deadlineTask(t, &s, tasks.Task{
		Title: "提交方案", Start: "2026-12-09", Deadline: "2026-12-12", DeadlineClock: "18:00",
		Reminder: tasks.ReminderOptions{Enabled: true, Anchor: tasks.ReminderAnchorDeadline, LeadMinutes: 3 * 24 * 60},
	})
	trigger := reminderDate(9, 18, 0)
	expectNoReminder(t, s, trigger.Add(-time.Second))
	item := expectReminder(t, s, trigger, "2026-12-12", trigger)
	if item.Key.Kind != tasks.DeadlineReminder || !item.Deadline.Equal(reminderDate(12, 18, 0)) {
		t.Fatalf("deadline reminder key or deadline = %+v", item)
	}
	if !item.ShowLocal || !item.Push {
		t.Fatal("a deadline reminder should notify locally and by robot")
	}
	if err := s.RecordReminder(item.Key, true, false, reminderZone); err != nil {
		t.Fatal(err)
	}
	if item := expectReminder(t, s, trigger, "2026-12-12", trigger); item.ShowLocal || !item.Push {
		t.Fatal("acknowledging the popup must not suppress the pending push")
	}
	if err := s.RecordReminder(item.Key, false, true, reminderZone); err != nil {
		t.Fatal(err)
	}
	expectNoReminder(t, s, trigger.Add(time.Second))
	if row, ok := s.Occurrence(tasks.Ref{TaskID: task.ID, Day: "2026-12-09"}, trigger); !ok || !row.ReminderAt(reminderZone).Equal(trigger) {
		t.Fatal("task details must show the same deadline reminder time")
	}
}

func TestDeadlineWithoutTimeAnchorsAtNineAndEndsAtEndOfDay(t *testing.T) {
	s := tasks.DefaultState()
	task := deadlineTask(t, &s, tasks.Task{Title: "缴费", Deadline: "2026-12-12"})
	if at := task.DeadlineAt(reminderZone); !at.Equal(reminderDate(12, 23, 59)) {
		t.Fatalf("date-only deadline end = %s", at)
	}
	strong := task.StrongReminderAt(reminderZone)
	if !strong.Equal(reminderDate(12, 9, 0)) {
		t.Fatalf("strong reminder = %s, want 09:00 on the deadline day", strong)
	}
	// 12 月 9 日仍应在截止前，12 日 09:00 之前不算逾期。
	if task.Overdue(reminderDate(12, 8, 59)) || !task.Overdue(reminderDate(12, 23, 59).Add(time.Second)) {
		t.Fatal("overdue must follow the end of the deadline day")
	}
}

func TestDeadlineStrongReminderShowsOnceOnDeadlineDay(t *testing.T) {
	s := tasks.DefaultState()
	deadlineTask(t, &s, tasks.Task{Title: "截止当天", Start: "2026-12-09", Deadline: "2026-12-12"})
	for _, at := range []time.Time{reminderDate(11, 23, 59), reminderDate(12, 8, 59)} {
		expectNoReminder(t, s, at)
	}
	item := expectReminder(t, s, reminderDate(12, 9, 0), "2026-12-12", reminderDate(12, 9, 0))
	if item.Key.Kind != tasks.DeadlineStrong || !item.ShowLocal || item.Push {
		t.Fatal("the deadline-day alert must appear locally regardless of robot settings")
	}
	if err := s.RecordReminder(item.Key, true, false, reminderZone); err != nil {
		t.Fatal(err)
	}
	expectNoReminder(t, s, reminderDate(12, 12, 0))
	// The next day is past the deadline, so the strong alert does not repeat.
	// Only the configured overdue repeats remain, which are checked separately.
	for _, item := range s.DueNotifications(reminderDate(13, 9, 0)) {
		if item.Key.Kind == tasks.DeadlineStrong {
			t.Fatal("the strong alert must not repeat the day after the deadline")
		}
	}
}

func TestDeadlineStrongUsesDeadlineTimeAndSkipsClosedTasks(t *testing.T) {
	s := tasks.DefaultState()
	task := deadlineTask(t, &s, tasks.Task{Title: "当天截止", Deadline: "2026-12-12", DeadlineClock: "18:30"})
	expectNoReminder(t, s, reminderDate(12, 18, 29))
	item := expectReminder(t, s, reminderDate(12, 18, 30), "2026-12-12", reminderDate(12, 18, 30))
	if err := s.RecordReminder(item.Key, true, false, reminderZone); err != nil {
		t.Fatal(err)
	}
	if err := s.SetStatus(tasks.Ref{TaskID: task.ID, Day: ""}, tasks.Done); err != nil {
		t.Fatal(err)
	}
	expectNoReminder(t, s, reminderDate(13, 9, 0))
}

func TestDeadlineReminderHandlesLeadsAcrossDays(t *testing.T) {
	s := tasks.DefaultState()
	deadlineTask(t, &s, tasks.Task{Title: "三天前", Deadline: "2026-12-12",
		Reminder: tasks.ReminderOptions{Enabled: true, Anchor: tasks.ReminderAnchorDeadline, LeadMinutes: 3 * 24 * 60}})
	// Without a deadline time the reminder is three days before 09:00, and the
	// strong alert still follows at 09:00 on the deadline day.
	expectNoReminder(t, s, reminderDate(9, 8, 59))
	expectReminder(t, s, reminderDate(9, 9, 0), "2026-12-12", reminderDate(9, 9, 0))
	expectReminder(t, s, reminderDate(12, 9, 0), "2026-12-12", reminderDate(12, 9, 0))
}

func TestMissedDeadlineAlertIsRecoveredOnce(t *testing.T) {
	s := tasks.DefaultState()
	// Keep the configured overdue repeats out of the way for this test.
	s.Settings.OverdueReminder = &tasks.OverdueOptions{}
	deadlineTask(t, &s, tasks.Task{Title: "隔天开机", Deadline: "2026-12-12"})
	// The app was closed on the deadline day; the first run afterwards shows
	// the alert once, and acknowledging it stops further repeats.
	item := expectReminder(t, s, reminderDate(13, 8, 0), "2026-12-12", reminderDate(12, 9, 0))
	if item.Key.Kind != tasks.DeadlineStrong {
		t.Fatal("a missed deadline should raise the strong alert on the next run")
	}
	if err := s.RecordReminder(item.Key, true, false, reminderZone); err != nil {
		t.Fatal(err)
	}
	expectNoReminder(t, s, reminderDate(14, 9, 0))
}

func TestDeadlineDingTalkDeliveryStillShowsStrongAlert(t *testing.T) {
	s := tasks.DefaultState()
	s.Settings.Robot.Enabled = true
	deadlineTask(t, &s, tasks.Task{Title: "仅钉钉", Deadline: "2026-12-12", DeadlineClock: "18:00",
		Reminder: tasks.ReminderOptions{Enabled: true, Anchor: tasks.ReminderAnchorDeadline, LeadMinutes: 60,
			Delivery: tasks.ReminderDingTalk}})
	pre := expectReminder(t, s, reminderDate(12, 17, 0), "2026-12-12", reminderDate(12, 17, 0))
	if pre.ShowLocal || !pre.Push {
		t.Fatal("DingTalk-only deadline reminders must not open a desktop popup")
	}
	strong := expectReminder(t, s, reminderDate(12, 18, 0), "2026-12-12", reminderDate(12, 18, 0))
	if !strong.ShowLocal {
		t.Fatal("the deadline-day alert must always appear on the desktop")
	}
}

func TestCompletedDeadlineTaskDoesNotAlert(t *testing.T) {
	s := tasks.DefaultState()
	task := deadlineTask(t, &s, tasks.Task{Title: "已完成", Deadline: "2026-12-12"})
	if err := s.SetStatus(tasks.Ref{TaskID: task.ID, Day: ""}, tasks.Done); err != nil {
		t.Fatal(err)
	}
	expectNoReminder(t, s, reminderDate(12, 9, 0))
}

func TestChangingDeadlineReArmsTheStrongAlert(t *testing.T) {
	s := tasks.DefaultState()
	task := deadlineTask(t, &s, tasks.Task{Title: "改期", Deadline: "2026-12-12"})
	first := expectReminder(t, s, reminderDate(12, 9, 0), "2026-12-12", reminderDate(12, 9, 0))
	if err := s.RecordReminder(first.Key, true, false, reminderZone); err != nil {
		t.Fatal(err)
	}
	task.Deadline = "2026-12-15"
	if err := s.PutTask(task); err != nil {
		t.Fatal(err)
	}
	expectNoReminder(t, s, reminderDate(12, 9, 1))
	expectNoReminder(t, s, reminderDate(15, 8, 59))
	expectReminder(t, s, reminderDate(15, 9, 0), "2026-12-15", reminderDate(15, 9, 0))
}

func TestChangingDeadlineLeadReArmsThePreDeadlineReminder(t *testing.T) {
	s := tasks.DefaultState()
	task := deadlineTask(t, &s, tasks.Task{Title: "提前量", Deadline: "2026-12-12", DeadlineClock: "18:00",
		Reminder: tasks.ReminderOptions{Enabled: true, Anchor: tasks.ReminderAnchorDeadline, LeadMinutes: 3 * 24 * 60}})
	first := expectReminder(t, s, reminderDate(9, 18, 0), "2026-12-12", reminderDate(9, 18, 0))
	if err := s.RecordReminder(first.Key, true, false, reminderZone); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordReminder(first.Key, false, true, reminderZone); err != nil {
		t.Fatalf("the same key must be accepted for the other channel: %v", err)
	}
	// Repeating the same options keeps the acknowledgement.
	task = s.Tasks[0]
	if err := s.PutTask(task); err != nil {
		t.Fatal(err)
	}
	expectNoReminder(t, s, reminderDate(9, 18, 0))
	task.Reminder.LeadMinutes = 2 * 24 * 60
	if err := s.PutTask(task); err != nil {
		t.Fatal(err)
	}
	expectNoReminder(t, s, reminderDate(10, 17, 59))
	expectReminder(t, s, reminderDate(10, 18, 0), "2026-12-12", reminderDate(10, 18, 0))
}

func TestDeadlineReminderAndStrongAlertShareOneOccurrence(t *testing.T) {
	s := tasks.DefaultState()
	deadlineTask(t, &s, tasks.Task{Title: "双提醒", Deadline: "2026-12-12", DeadlineClock: "18:00",
		Reminder: tasks.ReminderOptions{Enabled: true, Anchor: tasks.ReminderAnchorDeadline, LeadMinutes: 60}})
	// The pre-deadline reminder fires at 17:00 and is acknowledged.
	pre := expectReminder(t, s, reminderDate(12, 17, 0), "2026-12-12", reminderDate(12, 17, 0))
	if err := s.RecordReminder(pre.Key, true, false, reminderZone); err != nil {
		t.Fatal(err)
	}
	expectNoReminder(t, s, reminderDate(12, 17, 30))
	// The strong alert still appears at the deadline time.
	strong := expectReminder(t, s, reminderDate(12, 18, 0), "2026-12-12", reminderDate(12, 18, 0))
	if strong.Key.Kind != tasks.DeadlineStrong {
		t.Fatal("the deadline-day alert must not be suppressed by the earlier reminder")
	}
}

func TestDeadlineValidation(t *testing.T) {
	for _, tc := range []struct {
		name string
		task tasks.Task
	}{
		{name: "invalid deadline", task: tasks.Task{Deadline: "2026-02-30"}},
		{name: "clock without date", task: tasks.Task{DeadlineClock: "18:00"}},
		{name: "invalid clock", task: tasks.Task{Deadline: "2026-12-12", DeadlineClock: "24:00"}},
		{name: "recurring with deadline", task: tasks.Task{Start: "2026-12-09", Deadline: "2026-12-12",
			Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}}},
		{name: "deadline anchor without date", task: tasks.Task{Start: "2026-12-09",
			Reminder: tasks.ReminderOptions{Enabled: true, Anchor: tasks.ReminderAnchorDeadline, LeadMinutes: 60}}},
		{name: "deadline anchor with fixed clock", task: tasks.Task{Deadline: "2026-12-12",
			Reminder: tasks.ReminderOptions{Enabled: true, Anchor: tasks.ReminderAnchorDeadline, Clock: "18:00"}}},
		{name: "deadline anchor without lead", task: tasks.Task{Deadline: "2026-12-12",
			Reminder: tasks.ReminderOptions{Enabled: true, Anchor: tasks.ReminderAnchorDeadline}}},
		{name: "unknown anchor", task: tasks.Task{Deadline: "2026-12-12",
			Reminder: tasks.ReminderOptions{Enabled: true, Anchor: "unsupported", LeadMinutes: 60}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := tasks.DefaultState()
			tc.task.Title, tc.task.ColorID = "截止校验", tasks.DefaultColorID
			if err := s.PutTask(tc.task); err == nil || len(s.Tasks) != 0 {
				t.Fatal("invalid deadline settings were accepted")
			}
		})
	}
}

func TestDeadlinePersistsAcrossEditsAndStorage(t *testing.T) {
	s := tasks.DefaultState()
	task := deadlineTask(t, &s, tasks.Task{Title: "持久化", Deadline: "2026-12-12", DeadlineClock: "18:00"})
	item := expectReminder(t, s, reminderDate(12, 18, 0), "2026-12-12", reminderDate(12, 18, 0))
	if err := s.RecordReminder(item.Key, true, false, reminderZone); err != nil {
		t.Fatal(err)
	}
	// Editing the title keeps the deadline and its acknowledgement.
	task.Title = "持久化（改名）"
	if err := s.PutTask(task); err != nil {
		t.Fatal(err)
	}
	expectNoReminder(t, s, reminderDate(12, 18, 0))
	// Clearing the deadline clears its delivery history and the alert.
	task = s.Tasks[0]
	task.Deadline, task.DeadlineClock = "", ""
	task.Reminder = tasks.ReminderOptions{}
	if err := s.PutTask(task); err != nil {
		t.Fatal(err)
	}
	if s.Tasks[0].DeadlineReceipt != nil {
		t.Fatal("clearing the deadline must clear its receipt")
	}
	expectNoReminder(t, s, reminderDate(12, 18, 0))
}
