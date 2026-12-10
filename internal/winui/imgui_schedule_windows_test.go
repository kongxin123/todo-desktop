//go:build cgo

package winui

import (
	"testing"

	"todo-desktop/internal/tasks"
)

// A recurring task with only a fixed reminder time must appear on the
// schedule at that time, so users who never set a task time still see it.
func TestScheduleIncludesRecurringFixedReminder(t *testing.T) {
	s := tasks.DefaultState()
	s.Settings.ScheduleDays = 7
	for _, task := range []tasks.Task{
		{Title: "周报", Start: "2026-12-09", ColorID: tasks.DefaultColorID,
			Repeat:   tasks.Repeat{Unit: tasks.Weekly, Every: 1, Weekdays: 1 << 4},
			Reminder: tasks.ReminderOptions{Enabled: true, Clock: "16:30"}},
		{Title: "无时间无提醒", Start: "2026-12-09", ColorID: tasks.DefaultColorID,
			Repeat: tasks.Repeat{Unit: tasks.Weekly, Every: 1, Weekdays: 1 << 4}},
	} {
		if err := s.PutTask(task); err != nil {
			t.Fatal(err)
		}
	}
	v := &imguiView{a: &app{state: s, today: "2026-12-09"}}
	v.scheduleStart = "2026-12-09"
	schedule := v.boardSchedule()
	found := false
	for _, day := range schedule.days {
		for _, row := range day.rows {
			if row.Task.Title == "周报" {
				found = true
				if clock, fromReminder := row.Task.ScheduleClock(); clock != "16:30" || !fromReminder {
					t.Fatalf("schedule clock = %q fromReminder=%t", clock, fromReminder)
				}
			}
			if row.Task.Title == "无时间无提醒" {
				t.Fatal("a recurring task without any time must stay off the schedule")
			}
		}
	}
	if !found {
		t.Fatal("recurring task with a fixed reminder was not scheduled")
	}
}
