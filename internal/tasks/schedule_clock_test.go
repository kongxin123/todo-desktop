package tasks_test

import (
	"testing"

	"todo-desktop/internal/tasks"
)

func TestScheduleClockPrefersTaskTimeThenFixedReminder(t *testing.T) {
	for _, tc := range []struct {
		name         string
		task         tasks.Task
		clock        string
		fromReminder bool
	}{
		{name: "task time only", task: tasks.Task{Clock: "18:00"}, clock: "18:00"},
		{name: "task time wins", task: tasks.Task{Clock: "18:00",
			Reminder: tasks.ReminderOptions{Enabled: true, Clock: "16:30"}}, clock: "18:00"},
		{name: "fixed reminder only", task: tasks.Task{
			Reminder: tasks.ReminderOptions{Enabled: true, Clock: "16:30"}}, clock: "16:30", fromReminder: true},
		{name: "relative reminder without task time", task: tasks.Task{
			Reminder: tasks.ReminderOptions{Enabled: true, LeadMinutes: 30}}},
		{name: "disabled reminder", task: tasks.Task{
			Reminder: tasks.ReminderOptions{Clock: "16:30"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clock, fromReminder := tc.task.ScheduleClock()
			if clock != tc.clock || fromReminder != tc.fromReminder {
				t.Fatalf("ScheduleClock() = %q, %t; want %q, %t", clock, fromReminder, tc.clock, tc.fromReminder)
			}
		})
	}
}
