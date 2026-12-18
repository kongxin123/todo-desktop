package winui

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"todo-desktop/internal/dingtalk"
	"todo-desktop/internal/tasks"
)

func TestWindowsNotificationIsPostedOncePerDueReminder(t *testing.T) {
	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	day := tasks.DayOf(now)
	s := tasks.DefaultState()
	s.Tasks = append(s.Tasks, tasks.Task{
		ID: "notify", Title: "提交周报", Start: day, Clock: "09:00", Status: tasks.Pending,
		ColorID: tasks.DefaultColorID, Reminder: tasks.ReminderOptions{Enabled: true, Delivery: tasks.ReminderDesktop},
	})
	store, err := tasks.Open(filepath.Join(t.TempDir(), tasks.DatabaseName), "")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Update(func(st *tasks.State) error { *st = s; return nil }); err != nil {
		t.Fatal(err)
	}
	a := &app{ctx: t.Context(), store: store, state: store.Snapshot(), today: day}
	var posted []string
	a.toast = func(title, body string) bool {
		posted = append(posted, title+"\n"+body)
		return len(posted) == 1 // Pretend the second notification fails.
	}
	due := a.state.DueNotifications(now)
	if len(due) != 1 || !due[0].ShowLocal {
		t.Fatalf("expected one local reminder, got %+v", due)
	}
	for range 3 {
		for _, item := range due {
			a.showWindowsNotification(item)
		}
	}
	if len(posted) != 1 {
		t.Fatalf("posted %d Windows notifications, want one: %v", len(posted), posted)
	}
	if want := "任务日程 · 强制提醒\n提交周报\n"; len(posted[0]) < len(want) || posted[0][:len(want)] != want {
		t.Fatalf("notification = %q, want a title and the task name", posted[0])
	}
}

func TestRejectedPushDoesNotBlockOtherReminders(t *testing.T) {
	now := time.Date(2026, 12, 8, 11, 0, 0, 0, time.UTC)
	day := tasks.DayOf(now)
	s := tasks.DefaultState()
	s.Settings.Robot.Enabled = true
	for i, title := range []string{"rejected", "deliverable"} {
		due := time.Date(2026, 12, 8, 9+i, 0, 0, 0, time.UTC)
		s.Tasks = append(s.Tasks, tasks.Task{
			ID: title, Title: title, Start: day, Clock: due.Format("15:04"), Status: tasks.Pending,
			Reminder: tasks.ReminderOptions{Enabled: true},
			Receipts: map[tasks.Day]tasks.ReminderReceipt{day: {DueUnix: due.Unix(), Acknowledged: true}},
		})
	}
	a := &app{ctx: t.Context(), today: day, state: s, sendRobot: func(_ context.Context, _ dingtalk.Config, body string) error {
		if strings.Contains(body, "rejected") {
			return errors.New("synthetic rejection")
		}
		return nil
	}}
	// Re-enqueue the result so the actual timer loop handles it on the next tick.
	awaitPush := func(want string) {
		t.Helper()
		if a.reminders.pushing == nil {
			t.Fatalf("expected a send for %q, but none was started", want)
		}
		select {
		case got := <-a.reminders.pushing:
			if got.key.TaskID != want {
				t.Fatalf("sent %q, want %q", got.key.TaskID, want)
			}
			a.reminders.pushing <- got
		case <-time.After(2 * time.Second):
			t.Fatal("stubbed sender did not return")
		}
	}
	a.tick(now)
	awaitPush("rejected")
	a.tick(now.Add(time.Second))
	if a.reminders.pushing != nil {
		t.Fatal("started another request before the send gap")
	}
	a.tick(now.Add(5 * time.Second))
	awaitPush("deliverable")
}

func TestFixedRecurringReminderPushesOnlyTasksThatSelectedDingTalk(t *testing.T) {
	store, err := tasks.Open(filepath.Join(t.TempDir(), tasks.DatabaseName), "")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Update(func(s *tasks.State) error {
		s.Settings.Robot = dingtalk.Config{
			Enabled: true,
			Webhook: "https://oapi.dingtalk.com/robot/send?access_token=test-fixture-only",
		}
		if err := s.PutTask(tasks.Task{
			Title: "只在桌面提醒", Start: "2026-12-09", ColorID: tasks.DefaultColorID,
			Repeat:   tasks.Repeat{Unit: tasks.Daily, Every: 1},
			Reminder: tasks.ReminderOptions{Enabled: true, Clock: "16:20", Delivery: tasks.ReminderDesktop},
		}); err != nil {
			return err
		}
		return s.PutTask(tasks.Task{
			Title: "检查库存", Notes: "不应出现在通知中", Start: "2026-12-09", Clock: "18:00", ColorID: tasks.DefaultColorID,
			Repeat:   tasks.Repeat{Unit: tasks.Daily, Every: 1},
			Reminder: tasks.ReminderOptions{Enabled: true, Clock: "16:30", Delivery: tasks.ReminderDingTalk},
		})
	}); err != nil {
		t.Fatal(err)
	}

	messages := make(chan string, 2)
	a := &app{ctx: t.Context(), store: store, state: store.Snapshot(), sendRobot: func(_ context.Context, _ dingtalk.Config, text string) error {
		messages <- text // Exercise the app's send loop without contacting a real group.
		return nil
	}}
	zone := time.FixedZone("UTC+8", 8*60*60)
	for _, day := range []int{9, 10} {
		now := time.Date(2026, time.December, day, 16, 30, 0, 0, zone)
		a.today = tasks.DayOf(now)
		a.tick(now.Add(-time.Second))
		if a.reminders.pushing != nil {
			t.Fatal("sent a desktop-only reminder or pushed before the configured time")
		}
		a.tick(now)
		if a.reminders.pushing == nil {
			t.Fatal("no push was started at the fixed reminder time")
		}
		var ref tasks.Ref
		select {
		case result := <-a.reminders.pushing:
			if result.key.Day != a.today || result.err != nil {
				t.Fatal("push targeted the wrong occurrence or failed")
			}
			ref = result.key.Ref
			a.reminders.pushing <- result // Let the timer persist the successful receipt.
		case <-time.After(2 * time.Second):
			t.Fatal("stubbed robot did not return")
		}
		want := "任务提醒\n检查库存\n提醒时间：" + string(a.today) + " 16:30\n任务时间：" + string(a.today) + " 18:00"
		if body := <-messages; body != want {
			t.Fatalf("wrong push body: %q", body)
		}
		a.tick(now.Add(time.Second))
		row, ok := store.Snapshot().Occurrence(ref, now)
		if r := row.Task.Receipts[a.today]; !ok || !r.Pushed || r.Acknowledged {
			t.Fatal("robot delivery was not recorded independently of local acknowledgment")
		}
		a.tick(now.Add(6 * time.Second))
		if a.reminders.pushing != nil {
			t.Fatal("sent the same occurrence again")
		}
	}
}

func TestTickCleansCompletedTasksAfterDelay(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	store, err := tasks.Open(path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	doneAt := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	if err := store.Update(func(s *tasks.State) error {
		s.Settings.CompletedCleanupMinutes = 60
		if err := s.PutTaskAt(tasks.Task{Title: "已完成", Start: "2026-12-10", ColorID: tasks.DefaultColorID}, doneAt); err != nil {
			return err
		}
		return s.SetStatusAt(tasks.Ref{TaskID: s.Tasks[0].ID, Day: "2026-12-10"}, tasks.Done, doneAt)
	}); err != nil {
		t.Fatal(err)
	}
	a := &app{ctx: t.Context(), store: store, state: store.Snapshot(), today: "2026-12-10"}
	a.tick(doneAt.Add(59 * time.Minute))
	if len(a.state.Tasks) != 1 {
		t.Fatalf("tasks before the delay = %d, want 1", len(a.state.Tasks))
	}
	a.tick(doneAt.Add(60 * time.Minute))
	if len(a.state.Tasks) != 0 {
		t.Fatalf("tasks after the delay = %d, want 0", len(a.state.Tasks))
	}
	if got := store.Snapshot().Tasks; len(got) != 0 {
		t.Fatalf("database still holds %d completed tasks", len(got))
	}
}
