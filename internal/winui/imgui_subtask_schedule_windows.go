//go:build cgo

package winui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

// subtaskScheduleDraft edits one subtask's own deadline and reminder. The
// deadline only applies to one-off tasks; a subtask reminder may use a fixed
// clock, count back from the parent task time, or count back from the
// subtask's own deadline.
type subtaskScheduleDraft struct {
	deadline      string
	deadlineClock string
	lunarDeadline bool
	reminder      taskReminderDraft
}

func newSubtaskScheduleDraft(t tasks.Task, item tasks.Subtask) *subtaskScheduleDraft {
	d := &subtaskScheduleDraft{deadline: string(item.Deadline), deadlineClock: item.DeadlineClock}
	d.reminder = newReminderDraft(item.Reminder, t.Clock, true)
	d.reminder.syncDeadline(tasks.Task{Deadline: item.Deadline, DeadlineClock: item.DeadlineClock})
	return d
}

func (d *subtaskScheduleDraft) signature() string {
	return fmt.Sprintf("%q|%q|%#v", d.deadline, d.deadlineClock, d.reminder)
}

// draw renders the deadline fields and the reminder controls. repeating is the
// repeat state currently selected in the task editor, which may differ from
// the saved task until Save is pressed.
func (v *imguiView) drawSubtaskSchedule(t tasks.Task, repeating bool, d *subtaskScheduleDraft) {
	width := ui.Available().X
	ui.Text(tr("task.field.deadlineDate"), ui.TextRegular)
	ui.SameLine()
	ui.Disabled(repeating)
	ui.Input("subtask-deadline", &d.deadline, ui.Vec{X: 136}, 0)
	ui.SameLine()
	if ui.Button(tr("common.today")+"###subtask-deadline-today", 56, ui.Plain) {
		d.deadline = string(v.a.today)
	}
	ui.Tip(tr("task.editor.setDeadlineToday"))
	ui.SameLine()
	if ui.Button(tr("datePicker.choose")+"###subtask-deadline-picker", 96, ui.Plain) {
		v.chooseDate(tr("datePicker.title.deadline"), d.deadline, v.a.today, &d.lunarDeadline, func(day tasks.Day) {
			d.deadline = string(day)
		})
	}
	if width < 480 {
		ui.Line()
	}
	ui.Text(tr("task.field.deadlineTime"), ui.TextRegular)
	ui.SameLine()
	hour, minute := clockOf(d.deadlineClock, 18, 0)
	v.imguiClockField("subtask-deadline-clock", "subtask-deadline-clock-picker", &d.deadlineClock, 82, hour, minute)
	ui.EndDisabled()
	deadline := tasks.Day(strings.TrimSpace(d.deadline))
	deadlineClock := strings.TrimSpace(d.deadlineClock)
	if repeating {
		deadline, deadlineClock = "", ""
		ui.Wrap(tr("subtask.schedule.repeatingDeadlineHelp"), ui.TextMuted)
	} else {
		ui.Wrap(tr("task.editor.deadlineHelp"), ui.TextMuted)
		if lunar := lunarValueText(d.deadline); d.lunarDeadline && lunar != "" {
			ui.Wrap(tr("task.editor.lunarDateHint", lunar), ui.TextMuted)
		}
	}
	if repeating {
		d.reminder.syncDeadline(tasks.Task{Deadline: "", DeadlineClock: ""})
	} else {
		d.reminder.syncDeadline(tasks.Task{Deadline: deadline, DeadlineClock: deadlineClock})
	}
	ui.Space(4)
	v.drawTaskReminder(&d.reminder, deadline)
	ui.Wrap(tr("subtask.schedule.help"), ui.TextMuted)
}

// resolve validates the draft and returns the subtask fields to store.
func (d *subtaskScheduleDraft) resolve(t tasks.Task, repeating bool, item tasks.Subtask) (tasks.Day, string, tasks.ReminderOptions, error) {
	for _, field := range [...]struct {
		labelKey, value string
		isClock         bool
	}{
		{"task.field.deadlineDate", d.deadline, false},
		{"task.field.deadlineTime", d.deadlineClock, true},
	} {
		problem := dateProblem
		if field.isClock {
			problem = clockProblem
		}
		if message := problem(field.value); message != "" {
			return "", "", tasks.ReminderOptions{}, errors.New(tr("task.editor.invalidField", tr(field.labelKey), message))
		}
	}
	options, err := d.reminder.options()
	if err != nil {
		return "", "", tasks.ReminderOptions{}, err
	}
	// A subtask reminder follows the parent task's notification method.
	options.Delivery = t.Reminder.Delivery
	deadline := tasks.Day(strings.TrimSpace(d.deadline))
	deadlineClock := strings.TrimSpace(d.deadlineClock)
	if repeating {
		deadline, deadlineClock = "", ""
		if options.Anchor == tasks.ReminderAnchorDeadline {
			clock, ok := tasks.ParseClock(strings.TrimSpace(d.reminder.clock))
			if !ok {
				clock = "09:00"
			}
			options = tasks.ReminderOptions{Enabled: true, Delivery: options.Delivery, Clock: clock}
		}
	}
	check := item
	check.Deadline, check.DeadlineClock, check.Reminder = deadline, deadlineClock, options
	view := t
	if repeating {
		view.Repeat = tasks.Repeat{Unit: tasks.Daily, Every: 1}
	} else {
		view.Repeat = tasks.Repeat{}
	}
	if err := view.ValidateSubtaskSchedule(check); err != nil {
		return "", "", tasks.ReminderOptions{}, err
	}
	return deadline, deadlineClock, options, nil
}

// subtaskScheduleSummary describes a subtask's deadline and reminder for the
// task editor, task details and subtask dialog.
func subtaskScheduleSummary(t tasks.Task, item tasks.Subtask) string {
	var parts []string
	if t.Repeat.Unit == tasks.NoRepeat && item.Deadline != "" {
		deadline := string(item.Deadline)
		if item.DeadlineClock != "" {
			deadline += " " + item.DeadlineClock
		}
		parts = append(parts, tr("subtask.schedule.deadlineSummary", deadline))
	}
	if item.Reminder.Enabled {
		var text string
		switch {
		case item.Reminder.Anchor == tasks.ReminderAnchorDeadline:
			text = tr("subtask.schedule.reminderDeadline", item.Reminder.LeadMinutes)
		case item.Reminder.Clock != "":
			text = tr("subtask.schedule.reminderFixed", item.Reminder.Clock)
		default:
			text = tr("subtask.schedule.reminderRelative", item.Reminder.LeadMinutes)
		}
		parts = append(parts, text)
	}
	if len(parts) == 0 {
		return tr("subtask.schedule.none")
	}
	return strings.Join(parts, tr("subtask.schedule.separator"))
}

// editSubtaskSchedule opens the deadline and reminder editor for one subtask
// in the immediately-saving subtask dialog. The schedule belongs to the
// subtask definition and applies to every occurrence of the task; statuses
// remain per occurrence.
func (v *imguiView) editSubtaskSchedule(row tasks.Occurrence, item tasks.Subtask) {
	draft := newSubtaskScheduleDraft(row.Task, item)
	initial := draft.signature()
	v.open(tr("subtask.schedule.title", item.Title), ui.Vec{X: 520, Y: 480}, func() {
		if ui.Child("subtask-schedule-form", imguiTaskDialogBodySize(), ui.ChildPadding) {
			ui.Wrap(item.Title, ui.TextTitle)
			if row.Task.Repeats() {
				ui.Wrap(tr("subtask.schedule.repeatingScope"), ui.TextMuted)
			}
			v.drawSubtaskSchedule(row.Task, row.Task.Repeats(), draft)
		}
		ui.EndChild()
		if v.taskDialogFooter(tr("common.cancel"), tr("common.save")) {
			deadline, deadlineClock, reminder, err := draft.resolve(row.Task, row.Task.Repeats(), item)
			if err != nil {
				v.warn(trError(err))
				return
			}
			if err := v.update(func(s *tasks.State) error {
				return s.SetSubtaskSchedule(row.Task.ID, item.ID, deadline, deadlineClock, reminder)
			}); err != nil {
				v.warn(trError(err))
				return
			}
			v.close()
			v.notice(tr("subtask.schedule.saved"))
		}
	})
	v.setBeforeClose(func() bool {
		if draft.signature() == initial {
			return true
		}
		v.confirmDiscard(func() { v.close() })
		return false
	})
}

// editDraftSubtaskSchedule opens the same editor for a subtask in the task
// editor. Changes stay in the task draft and are written with Save.
func (v *imguiView) editDraftSubtaskSchedule(draft *tasks.Task, itemID string, repeating bool) {
	idx := slices.IndexFunc(draft.Subtasks, func(item tasks.Subtask) bool { return item.ID == itemID })
	if idx < 0 {
		return
	}
	item := draft.Subtasks[idx]
	editor := newSubtaskScheduleDraft(*draft, item)
	initial := editor.signature()
	v.open(tr("subtask.schedule.title", item.Title), ui.Vec{X: 520, Y: 480}, func() {
		if ui.Child("subtask-schedule-form", imguiTaskDialogBodySize(), ui.ChildPadding) {
			ui.Wrap(item.Title, ui.TextTitle)
			if repeating {
				ui.Wrap(tr("subtask.schedule.repeatingScope"), ui.TextMuted)
			}
			view := *draft
			if repeating {
				view.Repeat = tasks.Repeat{Unit: tasks.Daily, Every: 1}
			} else {
				view.Repeat = tasks.Repeat{}
			}
			v.drawSubtaskSchedule(view, repeating, editor)
		}
		ui.EndChild()
		if v.taskDialogFooter(tr("common.cancel"), tr("common.save")) {
			deadline, deadlineClock, reminder, err := editor.resolve(*draft, repeating, item)
			if err != nil {
				v.warn(trError(err))
				return
			}
			if i := slices.IndexFunc(draft.Subtasks, func(it tasks.Subtask) bool { return it.ID == itemID }); i >= 0 {
				draft.Subtasks[i].Deadline = deadline
				draft.Subtasks[i].DeadlineClock = deadlineClock
				draft.Subtasks[i].Reminder = reminder
			}
			v.close()
		}
	})
	v.setBeforeClose(func() bool {
		if editor.signature() == initial {
			return true
		}
		v.confirmDiscard(func() { v.close() })
		return false
	})
}
