//go:build cgo

package winui

import (
	"testing"

	"todo-desktop/internal/tasks"
)

func TestSubtaskScheduleDraftKeepsInheritanceRawAndDynamic(t *testing.T) {
	parent := tasks.Task{
		Start: "2026-11-10", Clock: "09:15",
		Deadline: "2026-11-20", DeadlineClock: "17:30",
	}
	item := tasks.Subtask{ID: "child", Title: "Child"}
	draft := newSubtaskScheduleDraft(parent, item)
	resolved, err := draft.resolve(parent, false, item)
	if err != nil {
		t.Fatalf("resolve inherited draft: %v", err)
	}
	if resolved.Start != "" || resolved.Clock != "" || resolved.Deadline != "" || resolved.DeadlineClock != "" {
		t.Fatalf("resolve materialized parent dates into raw values: %+v", resolved)
	}
	first := parent.EffectiveSubtaskSchedule(resolved)
	if first.Start != parent.Start || first.Clock != parent.Clock || first.Deadline != parent.Deadline || first.DeadlineClock != parent.DeadlineClock {
		t.Fatalf("initial effective schedule = %+v, parent = %+v", first, parent)
	}
	parent.Start, parent.Clock = "2026-11-12", "10:40"
	parent.Deadline, parent.DeadlineClock = "2026-11-24", "18:10"
	second := parent.EffectiveSubtaskSchedule(resolved)
	if second.Start != parent.Start || second.Clock != parent.Clock || second.Deadline != parent.Deadline || second.DeadlineClock != parent.DeadlineClock {
		t.Fatalf("inherited schedule did not follow parent changes: %+v", second)
	}
}

func TestSubtaskScheduleDraftOverridesDatePairsIndependently(t *testing.T) {
	parent := tasks.Task{
		Start: "2026-11-10", Clock: "09:15",
		Deadline: "2026-11-20", DeadlineClock: "17:30",
	}
	item := tasks.Subtask{ID: "child", Title: "Child"}
	draft := newSubtaskScheduleDraft(parent, item)
	draft.start, draft.clock = "2026-11-14", ""
	draft.deadline, draft.deadlineClock = "", ""
	resolved, err := draft.resolve(parent, false, item)
	if err != nil {
		t.Fatalf("resolve independent overrides: %v", err)
	}
	effective := parent.EffectiveSubtaskSchedule(resolved)
	if effective.Start != "2026-11-14" || effective.Clock != "" {
		t.Fatalf("explicit date-only start = %s %q, want date-only override", effective.Start, effective.Clock)
	}
	if effective.Deadline != parent.Deadline || effective.DeadlineClock != parent.DeadlineClock {
		t.Fatalf("blank due pair failed to inherit: got %s %q", effective.Deadline, effective.DeadlineClock)
	}
}

func TestSubtaskScheduleDraftAllowsRecurringOccurrenceClockOverride(t *testing.T) {
	parent := tasks.Task{Start: "2026-11-10", Clock: "09:15", Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}}
	item := tasks.Subtask{ID: "child", Title: "Child"}
	draft := newSubtaskScheduleDraft(parent, item)
	draft.clock = "10:45"
	resolved, err := draft.resolve(parent, true, item)
	if err != nil {
		t.Fatalf("resolve recurring clock override: %v", err)
	}
	if resolved.Start != "" || resolved.Clock != "10:45" {
		t.Fatalf("recurring raw schedule = %s %q, want empty date and clock override", resolved.Start, resolved.Clock)
	}
	effective := parent.EffectiveSubtaskSchedule(resolved)
	if effective.Clock != "10:45" || effective.Start != parent.Start {
		t.Fatalf("recurring effective schedule = %s %q", effective.Start, effective.Clock)
	}
}

func TestSubtaskScheduleDraftRejectsStartBeforeParentWithoutChangingItem(t *testing.T) {
	for _, tc := range []struct {
		name      string
		start     string
		clock     string
		repeating bool
	}{
		{"earlier date", "2026-11-09", "10:45", false},
		{"earlier time", "2026-11-10", "08:45", false},
		{"earlier recurring time", "", "08:45", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parent := tasks.Task{Start: "2026-11-10", Clock: "09:15"}
			item := tasks.Subtask{ID: "child", Title: "Child", Start: "2026-11-11", Clock: "10:45"}
			draft := newSubtaskScheduleDraft(parent, item)
			draft.start, draft.clock = tc.start, tc.clock
			if _, err := draft.resolve(parent, tc.repeating, item); err == nil {
				t.Fatal("accepted a subtask start before its parent")
			}
			if item.Start != "2026-11-11" || item.Clock != "10:45" {
				t.Fatalf("failed draft validation changed the original item: %+v", item)
			}
		})
	}
}

func TestSubtaskDefinitionsDirtyKeyIncludesTiming(t *testing.T) {
	rows, _ := newSubtaskRows([]tasks.Subtask{{ID: "child", Title: "Child"}})
	initial := subtaskDefinitionsKey(rows)
	rows[0].item.Start = "2026-11-14"
	if subtaskDefinitionsKey(rows) == initial {
		t.Fatal("changing only the subtask start schedule did not mark definitions dirty")
	}
}

func TestNestedSubtaskScheduleSaveThenParentCancelStaysIsolated(t *testing.T) {
	saved := tasks.Task{Subtasks: []tasks.Subtask{{ID: "child", Title: "Child", Start: "2026-11-10"}}}
	parentDraft := saved
	parentDraft.Subtasks = cloneSubtaskDefinitions(saved.Subtasks)
	parentDraft.Subtasks[0].Start = "2026-11-14"
	parentDraft.Subtasks[0].Deadline = "2026-11-20"

	// Canceling the parent task editor discards its entire draft; a nested page
	// save must not have changed the saved task's backing subtask slice.
	if got := saved.Subtasks[0]; got.Start != "2026-11-10" || got.Deadline != "" {
		t.Fatalf("parent cancel leaked nested edit to saved task: %+v", got)
	}
}

func TestSubtaskDefinitionRowsStayIsolatedUntilPageConfirm(t *testing.T) {
	saved := []tasks.Subtask{{ID: "child", Title: "Child", Start: "2026-11-10"}}
	rows, _ := newSubtaskRows(saved)
	rows[0].item.Start = "2026-11-14"
	if saved[0].Start != "2026-11-10" {
		t.Fatalf("unconfirmed definitions page edit leaked to source: %+v", saved[0])
	}
}

func TestSubtaskScheduleDraftRejectsDeadlineReminderWhenParentRepeats(t *testing.T) {
	parent := tasks.Task{Start: "2026-11-10", Clock: "09:15", Deadline: "2026-11-20", DeadlineClock: "17:30"}
	item := tasks.Subtask{ID: "child", Title: "Child", Reminder: tasks.ReminderOptions{
		Enabled: true, Delivery: tasks.ReminderDesktop, Anchor: tasks.ReminderAnchorDeadline, LeadMinutes: 60,
	}}
	// The draft starts from a one-off parent with a deadline.
	draft := newSubtaskScheduleDraft(parent, item)
	if draft.reminder.mode != reminderModeDeadline {
		t.Fatalf("deadline reminder draft mode = %d, want deadline", draft.reminder.mode)
	}
	// The parent form switches to repeating while the draft is open. The
	// deadline mode must survive so Save reports the change instead of
	// silently rewriting the trigger to a fixed time.
	repeatingParent := parent
	repeatingParent.Repeat = tasks.Repeat{Unit: tasks.Daily, Every: 1}
	draft.reminder.repeating = true
	draft.reminder.syncDeadline(draft.effectiveTask(repeatingParent, true))
	if draft.reminder.mode != reminderModeDeadline {
		t.Fatalf("repeating sync silently rewrote reminder mode to %d", draft.reminder.mode)
	}
	_, err := draft.resolve(repeatingParent, true, item)
	if err == nil {
		t.Fatal("accepted a deadline-anchored reminder for a repeating parent")
	}
	if got, want := err.Error(), tr("subtask.schedule.repeatingReminderHelp"); got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
	if item.Reminder.Anchor != tasks.ReminderAnchorDeadline || item.Reminder.LeadMinutes != 60 {
		t.Fatalf("failed resolve changed the original reminder: %+v", item.Reminder)
	}
	// Choosing a fixed time resolves normally for the repeating parent.
	draft.reminder.mode = reminderModeFixed
	draft.reminder.clock = "08:30"
	resolved, err := draft.resolve(repeatingParent, true, item)
	if err != nil {
		t.Fatalf("resolve fixed reminder for repeating parent: %v", err)
	}
	if resolved.Reminder.Anchor != "" || resolved.Reminder.Clock != "08:30" || resolved.Reminder.LeadMinutes != 0 {
		t.Fatalf("repeating fixed reminder = %+v", resolved.Reminder)
	}
}

func TestSubtaskScheduleDraftRepeatingParentWithDeadlineReminderErrors(t *testing.T) {
	parent := tasks.Task{Start: "2026-11-10", Clock: "09:15", Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}}
	item := tasks.Subtask{ID: "child", Title: "Child", Reminder: tasks.ReminderOptions{
		Enabled: true, Delivery: tasks.ReminderDesktop, Anchor: tasks.ReminderAnchorDeadline, LeadMinutes: 4320,
	}}
	draft := newSubtaskScheduleDraft(parent, item)
	if !draft.reminder.repeating || draft.reminder.mode != reminderModeDeadline {
		t.Fatalf("repeating draft = repeating %v, mode %d; want repeating deadline", draft.reminder.repeating, draft.reminder.mode)
	}
	if _, err := draft.resolve(parent, true, item); err == nil {
		t.Fatal("accepted a deadline-anchored reminder for a repeating parent")
	}
}

func TestSubtaskScheduleDraftRepeatingFixedAndRelativeRemindersResolve(t *testing.T) {
	parent := tasks.Task{Start: "2026-11-10", Clock: "09:15", Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}}
	item := tasks.Subtask{ID: "child", Title: "Child", Reminder: tasks.ReminderOptions{
		Enabled: true, Delivery: tasks.ReminderDesktop, Anchor: tasks.ReminderAnchorTask, LeadMinutes: 15,
	}}
	draft := newSubtaskScheduleDraft(parent, item)
	if draft.reminder.mode != reminderModeRelative {
		t.Fatalf("relative reminder draft mode = %d, want relative", draft.reminder.mode)
	}
	resolved, err := draft.resolve(parent, true, item)
	if err != nil {
		t.Fatalf("resolve relative reminder for repeating parent: %v", err)
	}
	if resolved.Reminder.Anchor != tasks.ReminderAnchorTask || resolved.Reminder.LeadMinutes != 15 || resolved.Reminder.Clock != "" {
		t.Fatalf("repeating relative reminder = %+v", resolved.Reminder)
	}
	draft.reminder.mode = reminderModeFixed
	draft.reminder.clock = "07:45"
	resolved, err = draft.resolve(parent, true, item)
	if err != nil {
		t.Fatalf("resolve fixed reminder for repeating parent: %v", err)
	}
	if resolved.Reminder.Clock != "07:45" || resolved.Reminder.Anchor != "" || resolved.Reminder.LeadMinutes != 0 {
		t.Fatalf("repeating fixed reminder = %+v", resolved.Reminder)
	}
}

func TestReminderSyncDeadlineNonRepeatingStillFallsBackToFixed(t *testing.T) {
	item := tasks.Subtask{ID: "child", Title: "Child", Reminder: tasks.ReminderOptions{
		Enabled: true, Delivery: tasks.ReminderDesktop, Anchor: tasks.ReminderAnchorDeadline, LeadMinutes: 60,
	}}
	parent := tasks.Task{Start: "2026-11-10", Clock: "09:15"}
	draft := newSubtaskScheduleDraft(parent, item)
	if draft.reminder.mode != reminderModeFixed {
		t.Fatalf("one-off draft without deadline mode = %d, want fixed fallback", draft.reminder.mode)
	}
}
