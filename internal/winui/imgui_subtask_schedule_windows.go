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

// subtaskScheduleDraft keeps raw overrides separate from effective parent values.
// An empty date/time pair follows its matching parent pair; a date with no time
// is explicitly date-only. Recurring subtasks may override the occurrence clock,
// but not the calendar date or deadline.
type subtaskScheduleDraft struct {
	start         string
	clock         string
	deadline      string
	deadlineClock string
	lunarStart    bool
	lunarDeadline bool
	reminder      taskReminderDraft
}

func newSubtaskScheduleDraft(t tasks.Task, item tasks.Subtask) *subtaskScheduleDraft {
	d := &subtaskScheduleDraft{
		start: string(item.Start), clock: item.Clock,
		deadline: string(item.Deadline), deadlineClock: item.DeadlineClock,
	}
	d.reminder = newReminderDraft(item.Reminder, t.Clock, true)
	d.reminder.repeating = t.Repeats()
	d.reminder.syncDeadline(t.EffectiveSubtaskSchedule(item))
	return d
}

func (d *subtaskScheduleDraft) signature() string {
	return fmt.Sprintf("%q|%q|%q|%q|%#v", d.start, d.clock, d.deadline, d.deadlineClock, d.reminder)
}

func (d *subtaskScheduleDraft) rawItem(item tasks.Subtask) tasks.Subtask {
	item.Start = tasks.Day(strings.TrimSpace(d.start))
	item.Clock = strings.TrimSpace(d.clock)
	item.Deadline = tasks.Day(strings.TrimSpace(d.deadline))
	item.DeadlineClock = strings.TrimSpace(d.deadlineClock)
	return item
}

func (d *subtaskScheduleDraft) effectiveTask(t tasks.Task, repeating bool) tasks.Task {
	if repeating {
		if !t.Repeats() {
			t.Repeat = tasks.Repeat{Unit: tasks.Daily, Every: 1}
		}
		// A parent's deadline is invalid as soon as its repeat rule is selected.
		t.Deadline, t.DeadlineClock = "", ""
	} else {
		t.Repeat = tasks.Repeat{}
	}
	item := d.rawItem(tasks.Subtask{})
	return t.EffectiveSubtaskSchedule(item)
}

// drawSubtaskTiming draws one independently inheritable date/time pair. Blank
// raw fields stay blank; the preview comes from the live parent draft instead.
func (v *imguiView) drawSubtaskTiming(t tasks.Task, repeating bool, d *subtaskScheduleDraft, start bool) {
	dateLabelKey, timeLabelKey, pickerTitleKey, dateID, pickerID, clockID, resetID :=
		"task.field.startDate", "task.field.time", "datePicker.title.start", "subtask-start", "subtask-start-picker", "subtask-start-clock", "subtask-start-parent"
	date, clock, lunar := &d.start, &d.clock, &d.lunarStart
	dateDisabled := repeating
	if !start {
		dateLabelKey, timeLabelKey, pickerTitleKey = "task.field.deadlineDate", "task.field.deadlineTime", "datePicker.title.deadline"
		dateID, pickerID, clockID, resetID = "subtask-deadline", "subtask-deadline-picker", "subtask-deadline-clock", "subtask-deadline-parent"
		date, clock, lunar = &d.deadline, &d.deadlineClock, &d.lunarDeadline
	}

	ui.Text(tr(dateLabelKey), ui.TextRegular)
	ui.SameLine()
	ui.Disabled(dateDisabled)
	v.imguiDateField(dateID, date, 136, pickerID, tr(pickerTitleKey), v.a.today, lunar, true)
	ui.EndDisabled()
	ui.Text(tr(timeLabelKey), ui.TextRegular)
	ui.SameLine()
	fallbackHour, fallbackMinute := 9, 0
	if !start {
		fallbackHour, fallbackMinute = 18, 0
	}
	hour, minute := clockOf(*clock, fallbackHour, fallbackMinute)
	v.imguiClockField(clockID, clockID+"-picker", clock, 82, hour, minute)
	ui.SameLine()
	if ui.Button(tr("subtask.schedule.useParent")+"###"+resetID, 0, ui.Link) {
		*date, *clock = "", ""
		*lunar = false
	}

	if !start && repeating {
		// The disabled controls are cleared in resolve(), not while merely viewing
		// the dialog, so Cancel cannot alter the raw draft value.
		ui.Wrap(tr("subtask.schedule.repeatingDeadlineHelp"), ui.TextMuted)
		return
	}
	if start && repeating {
		ui.Wrap(tr("subtask.schedule.repeatingStartHelp"), ui.TextMuted)
		return
	}
	if *date == "" && *clock != "" && !(start && repeating) {
		ui.Wrap(tr("subtask.schedule.timeRequiresDate"), ui.TextDanger)
	}

	effective := d.effectiveTask(t, repeating)
	day, effectiveClock := effective.Start, effective.Clock
	if !start {
		day, effectiveClock = effective.Deadline, effective.DeadlineClock
	}
	if day == "" {
		return
	}
	value := string(day)
	if effectiveClock != "" {
		value += " " + effectiveClock
	}
	inherited := *date == "" && *clock == ""
	key := "subtask.schedule.startSummary"
	if !start {
		key = "subtask.schedule.deadlineSummary"
	}
	if inherited {
		key = "subtask.schedule.startInherited"
		if !start {
			key = "subtask.schedule.deadlineInherited"
		}
	}
	ui.Wrap(tr(key, value), ui.TextMuted)
}

// draw renders raw start/due overrides, their effective values, and reminder
// controls. t must reflect the latest parent form values, not only saved state.
func (v *imguiView) drawSubtaskSchedule(t tasks.Task, repeating bool, d *subtaskScheduleDraft) {
	// A recurring subtask date is always the occurrence date. Keep raw draft
	// fields untouched while drawing; only Save normalizes disabled fields.
	v.drawSubtaskTiming(t, repeating, d, true)
	if t.Start != "" {
		bound := string(t.Start)
		if t.Clock != "" {
			bound += " " + t.Clock
		}
		ui.Wrap(tr("subtask.schedule.startBound", bound), ui.TextMuted)
	}
	ui.Space(4)
	v.drawSubtaskTiming(t, repeating, d, false)

	effective := d.effectiveTask(t, repeating)
	// Recurring parents have no deadline; tell the reminder controls so the
	// deadline-anchored trigger is hidden and never silently converted.
	d.reminder.repeating = repeating
	d.reminder.syncDeadline(effective)
	ui.Space(4)
	v.drawTaskReminder(&d.reminder, effective.Deadline)
	ui.Wrap(tr("subtask.schedule.help"), ui.TextMuted)
}

// resolve validates raw overrides and returns the subtask fields to store. It
// never materializes the parent's values into empty child fields.
func (d *subtaskScheduleDraft) resolve(t tasks.Task, repeating bool, item tasks.Subtask) (tasks.Subtask, error) {
	startText, deadlineText, deadlineClockText := d.start, d.deadline, d.deadlineClock
	if repeating {
		startText, deadlineText, deadlineClockText = "", "", ""
	}
	for _, field := range [...]struct {
		labelKey, value string
		isClock         bool
	}{
		{"task.field.startDate", startText, false},
		{"task.field.time", d.clock, true},
		{"task.field.deadlineDate", deadlineText, false},
		{"task.field.deadlineTime", deadlineClockText, true},
	} {
		problem := dateProblem
		if field.isClock {
			problem = clockProblem
		}
		if message := problem(field.value); message != "" {
			return tasks.Subtask{}, errors.New(tr("task.editor.invalidField", tr(field.labelKey), message))
		}
	}
	if !repeating && strings.TrimSpace(d.start) == "" && strings.TrimSpace(d.clock) != "" {
		return tasks.Subtask{}, errors.New(tr("subtask.schedule.timeRequiresDate"))
	}
	if !repeating && strings.TrimSpace(d.deadline) == "" && strings.TrimSpace(d.deadlineClock) != "" {
		return tasks.Subtask{}, errors.New(tr("subtask.schedule.timeRequiresDate"))
	}

	if repeating && d.reminder.enabled && d.reminder.mode == reminderModeDeadline {
		// Recurring tasks have no deadline, so a deadline-anchored reminder
		// cannot be kept. Reject it with an explicit message rather than
		// silently rewriting the user's chosen trigger to a fixed time.
		return tasks.Subtask{}, errors.New(tr("subtask.schedule.repeatingReminderHelp"))
	}
	options, err := d.reminder.options()
	if err != nil {
		return tasks.Subtask{}, err
	}
	// A subtask reminder follows the parent's notification method.
	options.Delivery = t.Reminder.Delivery
	resolved := d.rawItem(item)
	resolved.Reminder = options
	if repeating {
		resolved.Start = ""
		resolved.Deadline, resolved.DeadlineClock = "", ""
		t.Repeat = tasks.Repeat{Unit: tasks.Daily, Every: 1}
	} else {
		t.Repeat = tasks.Repeat{}
	}
	if err := t.ValidateSubtaskSchedule(resolved); err != nil {
		return tasks.Subtask{}, err
	}
	return resolved, nil
}

// subtaskScheduleSummary describes effective dates and reminder settings. The
// raw item decides whether each effective date follows its parent dynamically.
func subtaskScheduleSummary(t tasks.Task, item tasks.Subtask) string {
	return subtaskScheduleSummaryResolved(t.EffectiveSubtaskSchedule(item), item)
}

func subtaskOccurrenceScheduleSummary(o tasks.Occurrence, item tasks.Subtask) string {
	return subtaskScheduleSummaryResolved(o.EffectiveSubtaskSchedule(item), item)
}

func subtaskScheduleSummaryResolved(effective tasks.Task, item tasks.Subtask) string {
	var parts []string
	if effective.Start != "" {
		value := string(effective.Start)
		if effective.Clock != "" {
			value += " " + effective.Clock
		}
		key := "subtask.schedule.startSummary"
		if item.Start == "" && item.Clock == "" {
			key = "subtask.schedule.startInherited"
		}
		parts = append(parts, tr(key, value))
	}
	if effective.Deadline != "" {
		value := string(effective.Deadline)
		if effective.DeadlineClock != "" {
			value += " " + effective.DeadlineClock
		}
		key := "subtask.schedule.deadlineSummary"
		if item.Deadline == "" && item.DeadlineClock == "" {
			key = "subtask.schedule.deadlineInherited"
		}
		parts = append(parts, tr(key, value))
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

// editSubtaskDefinitionTiming opens the same schedule page from the subtask
// definitions page. It edits only the page's private row draft; the parent task
// draft is updated only when the definitions page itself is confirmed.
func (v *imguiView) editSubtaskDefinitionTiming(parent tasks.Task, row *subtaskRow) {
	if row == nil || row.ghost {
		return
	}
	item := row.item
	draft := newSubtaskScheduleDraft(parent, item)
	initial := draft.signature()
	v.open(tr("subtask.schedule.title", item.Title), ui.Vec{X: 540, Y: 540}, func() {
		if ui.Child("subtask-schedule-form", imguiTaskDialogBodySize(), ui.ChildPadding) {
			ui.Wrap(item.Title, ui.TextTitle)
			if parent.Repeats() {
				ui.Wrap(tr("subtask.schedule.repeatingScope"), ui.TextMuted)
			}
			v.drawSubtaskSchedule(parent, parent.Repeats(), draft)
		}
		ui.EndChild()
		if v.taskDialogFooter(tr("common.cancel"), tr("common.save")) {
			resolved, err := draft.resolve(parent, parent.Repeats(), item)
			if err != nil {
				v.warn(trError(err))
				return
			}
			row.item.Start, row.item.Clock = resolved.Start, resolved.Clock
			row.item.Deadline, row.item.DeadlineClock = resolved.Deadline, resolved.DeadlineClock
			row.item.Reminder = resolved.Reminder
			v.close()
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

// editSubtaskSchedule opens the immediately-saving editor for one subtask.
// Statuses remain per occurrence; timing and reminders belong to its definition.
func (v *imguiView) editSubtaskSchedule(row tasks.Occurrence, item tasks.Subtask) {
	parent := row.Task
	if parent.Repeats() {
		parent.Start = row.Day
	}
	draft := newSubtaskScheduleDraft(parent, item)
	initial := draft.signature()
	v.open(tr("subtask.schedule.title", item.Title), ui.Vec{X: 540, Y: 540}, func() {
		if ui.Child("subtask-schedule-form", imguiTaskDialogBodySize(), ui.ChildPadding) {
			ui.Wrap(item.Title, ui.TextTitle)
			if parent.Repeats() {
				ui.Wrap(tr("subtask.schedule.repeatingScope"), ui.TextMuted)
			}
			v.drawSubtaskSchedule(parent, parent.Repeats(), draft)
		}
		ui.EndChild()
		if v.taskDialogFooter(tr("common.cancel"), tr("common.save")) {
			resolved, err := draft.resolve(parent, parent.Repeats(), item)
			if err != nil {
				v.warn(trError(err))
				return
			}
			if err := v.update(func(s *tasks.State) error {
				return s.SetSubtaskTiming(parent.ID, item.ID, resolved.Start, resolved.Clock,
					resolved.Deadline, resolved.DeadlineClock, resolved.Reminder)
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

// editDraftSubtaskSchedule edits a subtask inside the unsaved parent task draft.
// parent contains current, unsaved date/time and reminder-delivery values.
func (v *imguiView) editDraftSubtaskSchedule(draft *tasks.Task, itemID string, parent tasks.Task) {
	idx := slices.IndexFunc(draft.Subtasks, func(item tasks.Subtask) bool { return item.ID == itemID })
	if idx < 0 {
		return
	}
	item := draft.Subtasks[idx]
	repeating := parent.Repeats()
	editor := newSubtaskScheduleDraft(parent, item)
	initial := editor.signature()
	v.open(tr("subtask.schedule.title", item.Title), ui.Vec{X: 540, Y: 540}, func() {
		if ui.Child("subtask-schedule-form", imguiTaskDialogBodySize(), ui.ChildPadding) {
			ui.Wrap(item.Title, ui.TextTitle)
			if repeating {
				ui.Wrap(tr("subtask.schedule.repeatingScope"), ui.TextMuted)
			}
			v.drawSubtaskSchedule(parent, repeating, editor)
		}
		ui.EndChild()
		if v.taskDialogFooter(tr("common.cancel"), tr("common.save")) {
			resolved, err := editor.resolve(parent, repeating, item)
			if err != nil {
				v.warn(trError(err))
				return
			}
			if i := slices.IndexFunc(draft.Subtasks, func(it tasks.Subtask) bool { return it.ID == itemID }); i >= 0 {
				draft.Subtasks[i].Start = resolved.Start
				draft.Subtasks[i].Clock = resolved.Clock
				draft.Subtasks[i].Deadline = resolved.Deadline
				draft.Subtasks[i].DeadlineClock = resolved.DeadlineClock
				draft.Subtasks[i].Reminder = resolved.Reminder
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
