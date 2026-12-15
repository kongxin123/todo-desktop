package tasks_test

import (
	"path/filepath"
	"testing"
	"time"

	"todo-desktop/internal/tasks"
)

// findReminder returns every notification of one kind, in trigger order.
func findReminder(s tasks.State, now time.Time, kind tasks.ReminderKind) []tasks.Reminder {
	var out []tasks.Reminder
	for _, item := range s.DueNotifications(now) {
		if item.Key.Kind == kind {
			out = append(out, item)
		}
	}
	return out
}

func TestAdvanceRemindersFireOnePerLeadAndKeepTheirOwnReceipts(t *testing.T) {
	s := tasks.DefaultState()
	s.Settings.Robot.Enabled = true
	if err := s.PutTask(tasks.Task{Title: "准备材料", Start: "2026-12-12", Clock: "18:00", ColorID: tasks.DefaultColorID,
		AdvanceReminder: &tasks.AdvanceOptions{Enabled: true, Offsets: []int{3 * 24 * 60, 2 * 60}}}); err != nil {
		t.Fatal(err)
	}
	threeDays := reminderDate(9, 18, 0)
	expectNoReminder(t, s, threeDays.Add(-time.Second))
	items := findReminder(s, threeDays, tasks.AdvanceReminder)
	if len(items) != 1 || !items[0].Trigger.Equal(threeDays) {
		t.Fatalf("three-day advance reminder = %+v", items)
	}
	if items[0].AdvanceReference != tasks.AdvanceFromTask || items[0].Key.LeadMinutes != 3*24*60 {
		t.Fatalf("advance reminder key or reference = %+v", items[0])
	}
	if err := s.RecordReminder(items[0].Key, true, true, reminderZone); err != nil {
		t.Fatal(err)
	}
	if got := findReminder(s, threeDays.Add(time.Minute), tasks.AdvanceReminder); len(got) != 0 {
		t.Fatalf("acknowledged three-day reminder reappeared: %+v", got)
	}
	// The two-hour reminder is a separate step and still fires.
	twoHours := reminderDate(12, 16, 0)
	items = findReminder(s, twoHours, tasks.AdvanceReminder)
	if len(items) != 1 || items[0].Key.LeadMinutes != 2*60 {
		t.Fatalf("two-hour advance reminder = %+v", items)
	}
}

func TestAdvanceReminderCountsFromDeadlineForDeadlineTasks(t *testing.T) {
	s := tasks.DefaultState()
	if err := s.PutTask(tasks.Task{Title: "提交方案", Deadline: "2026-12-12", DeadlineClock: "18:00", ColorID: tasks.DefaultColorID,
		Reminder:        tasks.ReminderOptions{Enabled: true, Anchor: tasks.ReminderAnchorDeadline, LeadMinutes: 60},
		AdvanceReminder: &tasks.AdvanceOptions{Enabled: true, Offsets: []int{2 * 60}}}); err != nil {
		t.Fatal(err)
	}
	items := findReminder(s, reminderDate(12, 16, 0), tasks.AdvanceReminder)
	if len(items) != 1 || items[0].AdvanceReference != tasks.AdvanceFromDeadline {
		t.Fatalf("deadline advance reminder = %+v", items)
	}
	if !items[0].Trigger.Equal(reminderDate(12, 16, 0)) {
		t.Fatalf("advance reminder trigger = %s", items[0].Trigger)
	}
}

func TestAdvanceReminderRecoversOnlyTheLatestOccurrence(t *testing.T) {
	s := tasks.DefaultState()
	if err := s.PutTask(tasks.Task{Title: "每日准备", Start: "2026-12-01", Clock: "18:00", ColorID: tasks.DefaultColorID,
		Repeat:          tasks.Repeat{Unit: tasks.Daily, Every: 1},
		AdvanceReminder: &tasks.AdvanceOptions{Enabled: true, Offsets: []int{60}}}); err != nil {
		t.Fatal(err)
	}
	// The app was closed for several days. Only the most recent occurrence
	// (today at 17:00) is still pending; older occurrences are not replayed.
	items := findReminder(s, reminderDate(12, 18, 30), tasks.AdvanceReminder)
	for _, item := range items {
		if item.Key.Day != "2026-12-12" {
			t.Fatalf("recovered advance reminder from %s, want only 2026-12-12", item.Key.Day)
		}
	}
}

func TestOverdueRepeatsDesktopAndDingTalkIndependently(t *testing.T) {
	s := tasks.DefaultState()
	s.Settings.Robot.Enabled = true
	s.Settings.OverdueReminder = &tasks.OverdueOptions{Enabled: true, DesktopMinutes: 60, DingTalkMinutes: 24 * 60}
	deadlineTask(t, &s, tasks.Task{Title: "逾期任务", Deadline: "2026-12-10"})
	// A date-only deadline ends at 23:59, so the first desktop slot opens one
	// hour later and the DingTalk slot one day later.
	if got := findReminder(s, reminderDate(11, 0, 58), tasks.OverdueReminder); len(got) != 0 {
		t.Fatalf("overdue repeat fired before the first interval: %+v", got)
	}
	desktop := findReminder(s, reminderDate(11, 0, 59), tasks.OverdueReminder)
	if len(desktop) != 1 || !desktop[0].ShowLocal || desktop[0].Push {
		t.Fatalf("desktop overdue repeat = %+v", desktop)
	}
	if err := s.RecordReminder(desktop[0].Key, true, false, reminderZone); err != nil {
		t.Fatal(err)
	}
	// Acknowledging the desktop slot silences that slot; the next desktop slot
	// is a fresh interval and repeats.
	if got := findReminder(s, reminderDate(11, 1, 0), tasks.OverdueReminder); len(got) != 0 {
		t.Fatalf("acknowledged overdue slot reappeared: %+v", got)
	}
	if got := findReminder(s, reminderDate(11, 1, 59), tasks.OverdueReminder); len(got) != 1 || !got[0].ShowLocal {
		t.Fatalf("next desktop interval should repeat: %+v", got)
	}
	// One day after the deadline ends, the DingTalk slot opens independently.
	push := findReminder(s, reminderDate(11, 23, 59), tasks.OverdueReminder)
	found := false
	for _, item := range push {
		if item.Push {
			found = true
		}
	}
	if !found {
		t.Fatalf("no DingTalk overdue slot after one day: %+v", push)
	}
}

func TestPerTaskOverdueOptionsOverrideSettings(t *testing.T) {
	s := tasks.DefaultState()
	s.Settings.OverdueReminder = &tasks.OverdueOptions{Enabled: true, DesktopMinutes: 24 * 60, DingTalkMinutes: 0}
	task := deadlineTask(t, &s, tasks.Task{Title: "单独设置", Deadline: "2026-12-10",
		OverdueReminder: &tasks.OverdueOptions{Enabled: true, DesktopMinutes: 30}})
	if got := findReminder(s, reminderDate(11, 0, 20), tasks.OverdueReminder); len(got) != 0 {
		t.Fatalf("task override fired too early: %+v", got)
	}
	if got := findReminder(s, reminderDate(11, 0, 30), tasks.OverdueReminder); len(got) != 1 {
		t.Fatalf("task override did not use its own interval: %+v", got)
	}
	// A disabled override keeps the task quiet even though Settings enables it.
	task.OverdueReminder = &tasks.OverdueOptions{}
	if err := s.PutTask(task); err != nil {
		t.Fatal(err)
	}
	if got := findReminder(s, reminderDate(11, 0, 30), tasks.OverdueReminder); len(got) != 0 {
		t.Fatalf("disabled task override still notified: %+v", got)
	}
}

func TestAdvanceOptionsValidateOffsets(t *testing.T) {
	for _, tc := range []struct {
		name    string
		options tasks.AdvanceOptions
	}{
		{name: "zero offset", options: tasks.AdvanceOptions{Enabled: true, Offsets: []int{0}}},
		{name: "duplicate offset", options: tasks.AdvanceOptions{Enabled: true, Offsets: []int{60, 60}}},
		{name: "too many offsets", options: tasks.AdvanceOptions{Enabled: true, Offsets: []int{60, 120, 180, 240, 300}}},
		{name: "too long", options: tasks.AdvanceOptions{Enabled: true, Offsets: []int{8 * 24 * 60}}},
		{name: "enabled without offsets", options: tasks.AdvanceOptions{Enabled: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := tasks.DefaultState()
			options := tc.options
			err := s.PutTask(tasks.Task{Title: "校验", ColorID: tasks.DefaultColorID,
				AdvanceReminder: &options})
			if err == nil {
				t.Fatal("invalid advance options were accepted")
			}
		})
	}
}

func TestAdvanceReminderNeedsAReferenceTime(t *testing.T) {
	s := tasks.DefaultState()
	err := s.PutTask(tasks.Task{Title: "没有时间", Start: "2026-12-12", ColorID: tasks.DefaultColorID,
		AdvanceReminder: &tasks.AdvanceOptions{Enabled: true, Offsets: []int{60}}})
	if err == nil {
		t.Fatal("an advance reminder without a task time or deadline was accepted")
	}
	// A deadline-only task is a valid reference.
	if err := s.PutTask(tasks.Task{Title: "截止准备", Deadline: "2026-12-12", ColorID: tasks.DefaultColorID,
		AdvanceReminder: &tasks.AdvanceOptions{Enabled: true, Offsets: []int{60}}}); err != nil {
		t.Fatalf("deadline-anchored advance reminder was rejected: %v", err)
	}
	// Settings may keep a disabled advance policy, but an enabled one needs
	// lead times and valid intervals.
	if err := (tasks.Settings{AdvanceReminder: &tasks.AdvanceOptions{Enabled: true}}).ValidateReminderDefaults(); err == nil {
		t.Fatal("settings accepted an enabled advance default without lead times")
	}
	if err := (tasks.Settings{OverdueReminder: &tasks.OverdueOptions{Enabled: true, DesktopMinutes: 1}}).ValidateReminderDefaults(); err == nil {
		t.Fatal("settings accepted an overdue interval below the minimum")
	}
	if err := (tasks.Settings{OverdueReminder: &tasks.OverdueOptions{Enabled: true, DesktopMinutes: 60}}).ValidateReminderDefaults(); err != nil {
		t.Fatalf("valid overdue defaults were rejected: %v", err)
	}
}

func TestOverdueOptionsValidateIntervalsAndDeadline(t *testing.T) {
	for _, tc := range []struct {
		name    string
		options tasks.OverdueOptions
		deadline tasks.Day
	}{
		{name: "no deadline", options: tasks.OverdueOptions{Enabled: true, DesktopMinutes: 60}},
		{name: "interval too small", options: tasks.OverdueOptions{Enabled: true, DesktopMinutes: 1}, deadline: "2026-12-10"},
		{name: "interval too long", options: tasks.OverdueOptions{Enabled: true, DingTalkMinutes: 8 * 24 * 60}, deadline: "2026-12-10"},
		{name: "enabled with no channel", options: tasks.OverdueOptions{Enabled: true}, deadline: "2026-12-10"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := tasks.DefaultState()
			options := tc.options
			err := s.PutTask(tasks.Task{Title: "校验", ColorID: tasks.DefaultColorID, Deadline: tc.deadline,
				OverdueReminder: &options})
			if err == nil {
				t.Fatal("invalid overdue options were accepted")
			}
		})
	}
}

func TestNotificationHistorySupportsReadPinAndClear(t *testing.T) {
	s := tasks.DefaultState()
	first := tasks.Notification{ID: "first", TaskTitle: "第一条", At: reminderDate(9, 9, 0)}
	second := tasks.Notification{ID: "second", TaskTitle: "第二条", At: reminderDate(10, 9, 0)}
	third := tasks.Notification{ID: "third", TaskTitle: "第三条", At: reminderDate(11, 9, 0)}
	s.AddNotification(first)
	s.AddNotification(second)
	s.AddNotification(third)
	if got := s.SortedNotifications(); len(got) != 3 || got[0].ID != "third" {
		t.Fatalf("newest-first order = %+v", got)
	}
	if err := s.MarkNotificationRead("first", true); err != nil {
		t.Fatal(err)
	}
	if err := s.ToggleNotificationPin("first"); err != nil {
		t.Fatal(err)
	}
	if got := s.SortedNotifications(); got[0].ID != "first" {
		t.Fatalf("pinned entry must sort first: %+v", got)
	}
	if err := s.MarkNotificationRead("missing", true); err == nil {
		t.Fatal("marking an unknown notification was accepted")
	}
	// Clearing read entries keeps pinned ones.
	if n := s.ClearNotifications(tasks.ClearReadNotifications); n != 0 {
		t.Fatalf("clear read removed %d entries, want 0", n)
	}
	if n := s.ClearNotifications(tasks.ClearUnpinnedNotifications); n != 2 {
		t.Fatalf("clear unpinned removed %d entries, want 2", n)
	}
	if got := s.Notifications; len(got) != 1 || got[0].ID != "first" {
		t.Fatalf("pinned entry did not survive clearing: %+v", got)
	}
	if err := s.ToggleNotificationPin("first"); err != nil {
		t.Fatal(err)
	}
	if n := s.ClearNotifications(tasks.ClearAllNotifications); n != 1 {
		t.Fatalf("clear all removed %d entries, want 1", n)
	}
	if len(s.Notifications) != 0 {
		t.Fatal("clearing all left entries behind")
	}
}

func TestRecordNotificationMergesChannelsAndSlots(t *testing.T) {
	s := tasks.DefaultState()
	day := reminderDate(10, 9, 0)
	item := tasks.Reminder{Key: tasks.ReminderKey{Ref: tasks.Ref{TaskID: "t1", Day: "2026-12-10"}},
		Title: "写周报", Trigger: day}
	// The desktop channel runs first; a second call for the same delivery is
	// how both the 1s tick and the DingTalk success report the same reminder.
	s.RecordNotification(item, day, true, false)
	s.RecordNotification(item, day, false, true)
	s.RecordNotification(item, day, true, true)
	if got := s.Notifications; len(got) != 1 {
		t.Fatalf("history holds %d entries for one reminder, want 1: %+v", len(got), got)
	}
	if n := s.Notifications[0]; !n.Desktop || !n.Pushed || n.Day != "2026-12-10" {
		t.Fatalf("merged entry = %+v", n)
	}
	// A later overdue slot is a separate reminder and gets its own line.
	next := item
	next.Key.Kind = tasks.OverdueReminder
	next.Key.DueUnix = day.Add(4 * time.Hour).Unix()
	next.Trigger = day.Add(4 * time.Hour)
	s.RecordNotification(next, next.Trigger, true, false)
	if got := s.Notifications; len(got) != 2 {
		t.Fatalf("a new overdue slot was merged into the old entry: %+v", got)
	}
}

func TestNotificationHistoryIsBoundedAndCountsUnread(t *testing.T) {
	s := tasks.DefaultState()
	for i := 0; i < tasks.MaxNotifications+5; i++ {
		s.AddNotification(tasks.Notification{ID: string(rune('a' + i%26)) + string(rune('a'+i/26)),
			At: reminderDate(9, 9, 0).Add(time.Duration(i) * time.Minute)})
	}
	if len(s.Notifications) != tasks.MaxNotifications {
		t.Fatalf("history holds %d entries, want %d", len(s.Notifications), tasks.MaxNotifications)
	}
	if got := s.NotificationUnread(); got != tasks.MaxNotifications {
		t.Fatalf("unread count = %d", got)
	}
}

func TestReminderOptionsAndHistorySurviveRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	store := openDB(t, path, "")
	zone := reminderZone
	var advanceKey, overdueKey tasks.ReminderKey
	var overdueItem tasks.Reminder
	var taskID string
	if err := store.Update(func(s *tasks.State) error {
		s.Settings.OverdueReminder = &tasks.OverdueOptions{Enabled: true, DesktopMinutes: 90, DingTalkMinutes: 0}
		s.Settings.AdvanceReminder = &tasks.AdvanceOptions{Enabled: true, Offsets: []int{3 * 24 * 60}}
		if err := s.PutTask(tasks.Task{Title: "准备", Start: "2026-12-12", Clock: "18:00", ColorID: tasks.DefaultColorID,
			AdvanceReminder: &tasks.AdvanceOptions{Enabled: true, Offsets: []int{2 * 60}}}); err != nil {
			return err
		}
		taskID = s.Tasks[0].ID
		if err := s.PutTask(tasks.Task{Title: "逾期", Deadline: "2026-12-10", ColorID: tasks.DefaultColorID,
			OverdueReminder: &tasks.OverdueOptions{Enabled: true, DesktopMinutes: 30}}); err != nil {
			return err
		}
		for _, item := range s.DueNotifications(reminderDate(12, 16, 0)) {
			if item.Key.Kind == tasks.AdvanceReminder {
				advanceKey = item.Key
			}
		}
		for _, item := range s.DueNotifications(reminderDate(12, 0, 30)) {
			if item.Key.Kind == tasks.OverdueReminder {
				overdueKey, overdueItem = item.Key, item
			}
		}
		if err := s.RecordReminder(advanceKey, true, false, zone); err != nil {
			return err
		}
		if err := s.RecordReminder(overdueKey, true, false, zone); err != nil {
			return err
		}
		s.AddNotification(tasks.Notification{ID: "kept", Kind: tasks.NotificationAdvance, TaskID: taskID,
			TaskTitle: "准备", Body: "2026-12-12 16:00", At: reminderDate(12, 16, 0), Desktop: true})
		s.AddNotification(tasks.Notification{ID: "pin", Kind: tasks.NotificationOverdue, TaskID: taskID,
			TaskTitle: "逾期", Body: "2026-12-12 00:30", At: reminderDate(12, 0, 30), Desktop: true})
		return s.ToggleNotificationPin("pin")
	}); err != nil {
		t.Fatal(err)
	}
	// Without this the receipt assertions below would check an empty key.
	if overdueKey.Kind != tasks.OverdueReminder || overdueItem.Key != overdueKey {
		t.Fatalf("no overdue reminder was due at the saved slot: %+v", overdueItem)
	}
	if advanceKey.Kind != tasks.AdvanceReminder {
		t.Fatalf("no advance reminder was due at the saved slot: %+v", advanceKey)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	reopened := openDB(t, path, "")
	got := reopened.Snapshot()
	if o := got.Settings.EffectiveOverdueOptions(); !o.Enabled || o.DesktopMinutes != 90 || o.DingTalkMinutes != 0 {
		t.Fatalf("default overdue options after restart = %+v", o)
	}
	if a := got.Settings.EffectiveAdvanceOptions(); !a.Enabled || len(a.Offsets) != 1 || a.Offsets[0] != 3*24*60 {
		t.Fatalf("default advance options after restart = %+v", a)
	}
	var prepared, overdue tasks.Task
	for _, task := range got.Tasks {
		switch task.Title {
		case "准备":
			prepared = task
		case "逾期":
			overdue = task
		}
	}
	if prepared.AdvanceReminder == nil || len(prepared.AdvanceReminder.Offsets) != 1 || prepared.AdvanceReminder.Offsets[0] != 120 {
		t.Fatalf("task advance override after restart = %+v", prepared.AdvanceReminder)
	}
	if receipt := prepared.AdvanceReceipts["2026-12-12"][120]; receipt == nil || !receipt.Acknowledged {
		t.Fatalf("advance receipt after restart = %+v", receipt)
	}
	if overdue.OverdueReminder == nil || overdue.OverdueReminder.DesktopMinutes != 30 {
		t.Fatalf("task overdue override after restart = %+v", overdue.OverdueReminder)
	}
	if receipt, ok := overdue.OverdueReceipts[overdueKey.DueUnix]; !ok || !receipt.Acknowledged {
		t.Fatalf("overdue receipt after restart = %+v", receipt)
	}
	for _, item := range got.DueNotifications(reminderDate(12, 16, 1)) {
		if item.Key == advanceKey || item.Key == overdueKey {
			t.Fatalf("acknowledged reminder reappeared after restart: %+v", item)
		}
	}
	history := got.SortedNotifications()
	if len(history) != 2 || history[0].ID != "pin" || !history[0].Pinned {
		t.Fatalf("notification history after restart = %+v", history)
	}
	if err := reopened.Update(func(s *tasks.State) error {
		if n := s.ClearNotifications(tasks.ClearUnpinnedNotifications); n != 1 {
			t.Fatalf("cleared %d entries, want 1", n)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := reopened.Close(); err != nil {
		t.Fatal(err)
	}
	if got := openDB(t, path, "").Snapshot(); len(got.Notifications) != 1 || got.Notifications[0].ID != "pin" {
		t.Fatalf("clearing history after restart = %+v", got.Notifications)
	}
}
