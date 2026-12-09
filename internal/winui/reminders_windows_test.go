package winui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"todo-desktop/internal/dingtalk"
	"todo-desktop/internal/tasks"
)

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
