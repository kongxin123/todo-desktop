package tasks_test

import (
	"errors"
	"testing"
	"time"

	"todo-desktop/internal/tasks"
)

var reminderZone = time.FixedZone("UTC+8", 8*60*60)

func reminderDate(day, hour, minute int) time.Time {
	return time.Date(2026, time.December, day, hour, minute, 0, 0, reminderZone)
}

func expectReminder(t *testing.T, s tasks.State, now time.Time, day tasks.Day, trigger time.Time) tasks.Reminder {
	t.Helper()
	due := s.DueNotifications(now)
	if len(due) != 1 {
		t.Fatalf("at %s got %d reminders, want 1", now, len(due))
	}
	if got := due[0]; got.Key.Day != day || !got.Trigger.Equal(trigger) {
		t.Fatalf("got trigger %s for %s, want %s for %s", got.Trigger, got.Key.Day, trigger, day)
	}
	return due[0]
}

func expectNoReminder(t *testing.T, s tasks.State, now time.Time) {
	t.Helper()
	if due := s.DueNotifications(now); len(due) != 0 {
		t.Fatalf("at %s got %d unexpected reminders", now, len(due))
	}
}

func TestFixedReminderDoesNotDependOnTaskTime(t *testing.T) {
	s := tasks.DefaultState()
	s.Settings.Robot.Enabled = true
	const day tasks.Day = "2026-12-09"
	if err := s.PutTask(tasks.Task{Title: "取快递", Start: day, ColorID: tasks.DefaultColorID,
		Reminder: tasks.ReminderOptions{Enabled: true, Clock: "16:30"}}); err != nil {
		t.Fatal(err)
	}
	now := reminderDate(9, 16, 30)
	expectNoReminder(t, s, now.Add(-time.Second))
	first := expectReminder(t, s, now, day, now)
	if !first.Due.IsZero() || !first.ShowLocal || !first.Push {
		t.Fatal("a task without a task time should notify locally and by robot at the fixed time")
	}
	if err := s.RecordReminder(first.Key, true, false, reminderZone); err != nil {
		t.Fatal(err)
	}
	if item := expectReminder(t, s, now, day, now); item.ShowLocal || !item.Push {
		t.Fatal("acknowledging the popup must not suppress a pending push")
	}
	if err := s.RecordReminder(first.Key, false, true, reminderZone); err != nil {
		t.Fatal(err)
	}

	draft := s.Tasks[0]
	draft.Clock = "18:00"
	if err := s.PutTask(draft); err != nil {
		t.Fatal(err)
	}
	expectNoReminder(t, s, now.Add(time.Second))

	draft.Reminder.Clock = "16:45"
	if err := s.PutTask(draft); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordReminder(first.Key, false, true, reminderZone); !errors.Is(err, tasks.ErrStaleReminder) {
		t.Fatalf("result from the old reminder time was not rejected: %v", err)
	}
	next := now.Add(15 * time.Minute)
	expectNoReminder(t, s, next.Add(-time.Second))
	second := expectReminder(t, s, next, day, next)
	if !second.Due.Equal(reminderDate(9, 18, 0)) || !second.ShowLocal || !second.Push {
		t.Fatal("changing the reminder time must schedule a new reminder and retain the task time")
	}
	if row, ok := s.Occurrence(second.Key.Ref, next); !ok || !row.ReminderAt(reminderZone).Equal(next) {
		t.Fatal("task details did not resolve the same reminder time as the scheduler")
	}
}

func TestWeeklyFixedReminderFollowsOccurrenceDaysAndEndDate(t *testing.T) {
	s := tasks.DefaultState()
	s.Settings.Robot.Enabled = true
	if err := s.PutTask(tasks.Task{Title: "定时检查", Start: "2026-12-07", Clock: "18:00", ColorID: tasks.DefaultColorID,
		Repeat:   tasks.Repeat{Unit: tasks.Weekly, Every: 1, Weekdays: (1 << 0) | (1 << 2), Until: "2026-12-16"},
		Reminder: tasks.ReminderOptions{Enabled: true, Clock: "16:30"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetStatus(tasks.Ref{TaskID: s.Tasks[0].ID, Day: "2026-12-09"}, tasks.Done); err != nil {
		t.Fatal(err)
	}
	for _, day := range []int{7, 14, 16} { // Mondays and Wednesday, with one completed occurrence skipped.
		now := reminderDate(day, 16, 30)
		expectNoReminder(t, s, now.Add(-time.Second))
		item := expectReminder(t, s, now, tasks.DayOf(now), now)
		if !item.ShowLocal || !item.Push {
			t.Fatal("a new occurrence should notify even if the previous occurrence was handled")
		}
		if err := s.RecordReminder(item.Key, true, true, reminderZone); err != nil {
			t.Fatal(err)
		}
		expectNoReminder(t, s, now.Add(time.Minute))
	}
	for _, day := range []int{9, 12, 17, 21} { // completed, Saturday, after the end, and next matching weekday
		expectNoReminder(t, s, reminderDate(day, 16, 30))
	}
}

func TestReminderUsesSelectedDelivery(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		delivery             tasks.ReminderDelivery
		robot, desktop, push bool
	}{
		{name: "desktop only with robot enabled", delivery: tasks.ReminderDesktop, robot: true, desktop: true},
		{name: "DingTalk only", delivery: tasks.ReminderDingTalk, robot: true, push: true},
		{name: "both", delivery: tasks.ReminderBoth, robot: true, desktop: true, push: true},
		{name: "both with robot disabled", delivery: tasks.ReminderBoth, desktop: true},
		{name: "DingTalk only with robot disabled", delivery: tasks.ReminderDingTalk},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := tasks.DefaultState()
			s.Settings.Robot.Enabled = tc.robot
			const day tasks.Day = "2026-12-09"
			if err := s.PutTask(tasks.Task{Title: "选择通知方式", Start: day, ColorID: tasks.DefaultColorID,
				Reminder: tasks.ReminderOptions{Enabled: true, Clock: "16:37", Delivery: tc.delivery}}); err != nil {
				t.Fatal(err)
			}
			now := reminderDate(9, 16, 37)
			expectNoReminder(t, s, now.Add(-time.Second))
			if !tc.desktop && !tc.push {
				expectNoReminder(t, s, now)
				return
			}
			item := expectReminder(t, s, now, day, now)
			if item.ShowLocal != tc.desktop || item.Push != tc.push {
				t.Fatalf("desktop=%t and push=%t, want %t and %t", item.ShowLocal, item.Push, tc.desktop, tc.push)
			}
		})
	}
}

func TestEditingReminderDeliveryKeepsReceiptsForTheSameTime(t *testing.T) {
	s := tasks.DefaultState()
	s.Settings.Robot.Enabled = true
	const day tasks.Day = "2026-12-09"
	if err := s.PutTask(tasks.Task{Title: "核对清单", Start: day, ColorID: tasks.DefaultColorID,
		Reminder: tasks.ReminderOptions{Enabled: true, Clock: "16:30", Delivery: tasks.ReminderDesktop}}); err != nil {
		t.Fatal(err)
	}
	now := reminderDate(9, 16, 30)
	first := expectReminder(t, s, now, day, now)
	if err := s.RecordReminder(first.Key, true, false, reminderZone); err != nil {
		t.Fatal(err)
	}
	draft := s.Tasks[0]
	draft.Reminder.Delivery = tasks.ReminderBoth
	if err := s.PutTask(draft); err != nil {
		t.Fatal(err)
	}
	if item := expectReminder(t, s, now, day, now); item.ShowLocal || !item.Push {
		t.Fatal("adding DingTalk must not repeat a confirmed desktop reminder")
	}
	if err := s.RecordReminder(first.Key, false, true, reminderZone); err != nil {
		t.Fatal(err)
	}
	draft.Reminder.Delivery = tasks.ReminderDingTalk
	if err := s.PutTask(draft); err != nil {
		t.Fatal(err)
	}
	expectNoReminder(t, s, now)
}

func TestRelativeReminderStillTriggersBeforeMidnight(t *testing.T) {
	s := tasks.DefaultState()
	if err := s.PutTask(tasks.Task{Title: "旧版提前提醒", Start: "2026-12-10", Clock: "00:15", ColorID: tasks.DefaultColorID,
		Reminder: tasks.ReminderOptions{Enabled: true, LeadMinutes: 45}}); err != nil {
		t.Fatal(err)
	}
	at, due := reminderDate(9, 23, 30), reminderDate(10, 0, 15)
	expectNoReminder(t, s, at.Add(-time.Second))
	item := expectReminder(t, s, at, "2026-12-10", at)
	if !item.Due.Equal(due) || item.Key.DueUnix != due.Unix() || item.Key.LeadMinutes != 45 || item.Push {
		t.Fatal("the existing relative reminder and receipt format must still work without the robot")
	}
}

func TestReminderValidation(t *testing.T) {
	for _, tc := range []struct {
		name             string
		date             tasks.Day
		taskClock, clock string
		lead             int
		delivery         tasks.ReminderDelivery
	}{
		{name: "missing date", clock: "16:30"},
		{name: "hour out of range", date: "2026-12-09", clock: "24:00"},
		{name: "minute out of range", date: "2026-12-09", clock: "16:60"},
		{name: "noncanonical clock", date: "2026-12-09", clock: "6:30"},
		{name: "conflicting modes", date: "2026-12-09", taskClock: "18:00", clock: "16:30", lead: 5},
		{name: "relative without task time", date: "2026-12-09"},
		{name: "unknown delivery", date: "2026-12-09", clock: "16:30", delivery: "unsupported"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := tasks.DefaultState()
			err := s.PutTask(tasks.Task{Title: "格式校验", Start: tc.date, Clock: tc.taskClock, ColorID: tasks.DefaultColorID,
				Reminder: tasks.ReminderOptions{Enabled: true, Clock: tc.clock, LeadMinutes: tc.lead, Delivery: tc.delivery}})
			if err == nil || len(s.Tasks) != 0 {
				t.Fatal("invalid reminder was accepted")
			}
		})
	}
}
