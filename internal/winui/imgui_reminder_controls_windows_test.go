package winui

import (
	"strings"
	"testing"

	"todo-desktop/internal/tasks"
)

func TestReminderFixedClockAcceptsTypedAndPickedTimes(t *testing.T) {
	task := tasks.Task{Start: "2026-12-10", Clock: "10:00", ColorID: tasks.DefaultColorID}
	// A picked time is stored as canonical text; loading and saving it again
	// must not change it.
	draft := newTaskReminderDraft(task)
	draft.enabled, draft.mode, draft.clock = true, reminderModeFixed, "07:05"
	options, err := draft.options()
	if err != nil || options.Clock != "07:05" {
		t.Fatalf("fixed clock options = %+v, %v", options, err)
	}
	// A typed time with the same format is accepted.
	draft.clock = "18:45"
	if options, err = draft.options(); err != nil || options.Clock != "18:45" {
		t.Fatalf("typed clock options = %+v, %v", options, err)
	}
	// A malformed time is rejected with a message that names the format.
	draft.clock = "6:5"
	if _, err = draft.options(); err == nil || !strings.Contains(err.Error(), "HH:MM") {
		t.Fatalf("malformed reminder time error = %v", err)
	}
}

func TestReminderDraftKeepsTheTaskTimeWhenNoFixedClockIsSet(t *testing.T) {
	task := tasks.Task{Start: "2026-12-10", Clock: "10:00", ColorID: tasks.DefaultColorID,
		Reminder: tasks.ReminderOptions{Enabled: true, Delivery: tasks.ReminderDesktop}}
	draft := newTaskReminderDraft(task)
	if draft.mode != reminderModeRelative {
		t.Fatalf("a reminder without a clock should follow the task time, mode = %d", draft.mode)
	}
	draft.mode = reminderModeFixed
	if draft.clock != "10:00" {
		t.Fatalf("switching to a fixed clock should start from the task time, got %q", draft.clock)
	}
}
