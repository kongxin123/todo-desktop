//go:build cgo

package winui

import (
	"errors"
	"strconv"
	"strings"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

// taskReminderDraft edits ReminderOptions. "Before deadline" is a third
// trigger mode available only to one-off tasks with a deadline; it keeps
// the reminder time itself independent from the task time.
type taskReminderDraft struct {
	enabled       bool
	mode          int    // 0 fixed clock, 1 relative to task time, 2 relative to deadline
	clock         string // typed HH:MM kept while the picker is open
	lead          string
	delivery      tasks.ReminderDelivery
	deadline      bool // the edited task has a deadline date
	deadlineClock bool // the edited task has a deadline time
	// subtask hides the delivery selector: a subtask reminder follows the
	// parent task's notification method and only its time is edited here.
	subtask bool
	// repeating marks a subtask schedule whose parent repeats. Recurring
	// tasks have no deadline, so the deadline-anchored trigger is unavailable.
	repeating bool
}

const (
	reminderModeFixed = iota
	reminderModeRelative
	reminderModeDeadline
)

func newTaskReminderDraft(t tasks.Task) taskReminderDraft {
	return newReminderDraft(t.Reminder, t.Clock, false)
}

func newReminderDraft(r tasks.ReminderOptions, taskClock string, subtask bool) taskReminderDraft {
	draft := taskReminderDraft{
		enabled:  r.Enabled,
		mode:     reminderModeFixed,
		clock:    r.Clock,
		lead:     strconv.Itoa(r.LeadMinutes),
		delivery: r.Delivery,
		subtask:  subtask,
	}
	switch {
	case r.Anchor == tasks.ReminderAnchorDeadline:
		draft.mode = reminderModeDeadline
	case r.Enabled && r.Clock == "":
		draft.mode = reminderModeRelative
	}
	if draft.mode == reminderModeRelative && r.LeadMinutes == 0 {
		draft.lead = "0"
	}
	if draft.mode == reminderModeDeadline && r.LeadMinutes <= 0 {
		draft.lead = "4320"
	}
	if !r.Enabled {
		draft.delivery = tasks.ReminderDesktop
	}
	clock := r.Clock
	if clock == "" {
		clock = taskClock
	}
	if at, ok := tasks.ParseClock(clock); ok {
		draft.clock = at
	}
	return draft
}

// syncDeadline keeps the draft valid when the task's deadline fields change
// while the editor is open.
func (d *taskReminderDraft) syncDeadline(t tasks.Task) {
	d.deadline = t.Deadline != ""
	d.deadlineClock = t.DeadlineClock != ""
	// A recurring task never has a deadline. Keep the user's chosen deadline
	// mode so resolve() can reject it with an explicit message instead of
	// silently switching to a fixed clock; ordinary callers still get the
	// fixed-clock fallback below.
	if d.repeating {
		return
	}
	if !d.deadline && d.mode == reminderModeDeadline {
		// Keep a usable fallback for a repeating series, where the editor
		// still shows the mode until the repeat rule changes.
		d.mode = reminderModeFixed
	}
}

func (d taskReminderDraft) options() (tasks.ReminderOptions, error) {
	if !d.enabled {
		return tasks.ReminderOptions{}, nil
	}
	r := tasks.ReminderOptions{Enabled: true, Delivery: d.delivery}
	switch d.mode {
	case reminderModeDeadline:
		minutes, err := strconv.Atoi(strings.TrimSpace(d.lead))
		if err != nil || minutes <= 0 {
			return tasks.ReminderOptions{}, errors.New(tr("reminder.settings.validation.deadlineLead"))
		}
		r.Anchor, r.LeadMinutes = tasks.ReminderAnchorDeadline, minutes
	case reminderModeRelative:
		minutes, err := strconv.Atoi(strings.TrimSpace(d.lead))
		if err != nil {
			return tasks.ReminderOptions{}, errors.New(tr("reminder.settings.validation.relativeLead"))
		}
		r.LeadMinutes = minutes
	default:
		clock, ok := tasks.ParseClock(strings.TrimSpace(d.clock))
		if !ok {
			return tasks.ReminderOptions{}, errors.New(tr("validation.reminder.clock"))
		}
		r.Clock = clock
	}
	return r, nil
}

func imguiTaskReminderDeliveryText(delivery tasks.ReminderDelivery) string {
	switch delivery {
	case tasks.ReminderDesktop:
		return tr("reminder.settings.delivery.desktop")
	case tasks.ReminderDingTalk:
		return tr("reminder.settings.delivery.dingTalk")
	default:
		return tr("reminder.settings.delivery.both")
	}
}

func (v *imguiView) drawTaskReminder(d *taskReminderDraft, deadline tasks.Day) {
	imguiTaskDialogCheck("task-reminder-enabled", tr("reminder.settings.enabled"), &d.enabled, min(192, ui.Available().X))
	if !d.enabled {
		if deadline != "" {
			ui.Wrap(tr("reminder.settings.deadlineAlertAlwaysOn"), ui.TextMuted)
		}
		return
	}
	width := ui.Available().X
	fixed := tr("reminder.settings.mode.fixed")
	relative := tr("reminder.settings.mode.relative")
	beforeDeadline := tr("reminder.settings.mode.deadline")
	modeLabel := [...]string{fixed, relative, beforeDeadline}[d.mode]
	ui.Text(tr("reminder.settings.trigger"), ui.TextRegular)
	ui.SameLine()
	if ui.Combo("reminder-mode", modeLabel, 160) {
		if imguiTaskDialogOption("fixed", fixed, d.mode == reminderModeFixed) {
			d.mode = reminderModeFixed
		}
		if imguiTaskDialogOption("relative", relative, d.mode == reminderModeRelative) {
			d.mode = reminderModeRelative
		}
		// Recurring tasks have no deadline, so the deadline-anchored trigger
		// is hidden for them instead of being shown as an unavailable choice.
		if !d.repeating && imguiTaskDialogOption("deadline", beforeDeadline, d.mode == reminderModeDeadline) && d.deadline {
			d.mode = reminderModeDeadline
			if minutes, err := strconv.Atoi(strings.TrimSpace(d.lead)); err != nil || minutes <= 0 {
				d.lead = "4320"
			}
		}
		ui.EndCombo()
	}
	if width >= 540 && d.mode != reminderModeDeadline {
		ui.SameLine()
	}
	switch d.mode {
	case reminderModeDeadline:
		if d.repeating {
			// No deadline exists on a recurring task, so the lead-time
			// controls are not offered; the hint below asks for another mode.
			break
		}
		ui.Text(tr("reminder.settings.deadline.before"), ui.TextRegular)
		ui.SameLine()
		ui.Input("deadline-lead", &d.lead, ui.Vec{X: 66}, 0)
		ui.SameLine()
		ui.Text(tr("reminder.settings.deadline.minutes"), ui.TextRegular)
		for i, preset := range [...]struct {
			labelKey string
			minutes  int
		}{
			{"reminder.settings.deadline.oneDayEarly", 24 * 60},
			{"reminder.settings.deadline.threeDaysEarly", 3 * 24 * 60},
			{"reminder.settings.deadline.oneWeekEarly", 7 * 24 * 60},
		} {
			if i > 0 || width >= 560 {
				ui.SameLine()
			}
			if ui.Button(tr(preset.labelKey)+"###deadline-lead-"+strconv.Itoa(preset.minutes), 100, ui.Link) {
				d.lead = strconv.Itoa(preset.minutes)
			}
		}
	case reminderModeRelative:
		ui.Text(tr("reminder.settings.relative.before"), ui.TextRegular)
		ui.SameLine()
		ui.Input("lead", &d.lead, ui.Vec{X: 66}, 0)
		ui.SameLine()
		ui.Text(tr("reminder.settings.relative.minutes"), ui.TextRegular)
	default:
		ui.Text(tr("reminder.settings.fixed.time"), ui.TextRegular)
		ui.SameLine()
		hour, minute := clockOf(d.clock, 9, 0)
		v.imguiClockField("reminder-clock", "reminder-clock-picker", &d.clock, 82, hour, minute)
		if message := clockProblem(d.clock); message != "" {
			ui.Wrap(message, ui.TextDanger)
		}
	}
	if d.mode == reminderModeDeadline && !d.deadline && !d.repeating {
		ui.Wrap(tr("reminder.settings.deadline.required"), ui.TextDanger)
	}
	if d.mode == reminderModeDeadline && !d.repeating {
		if d.deadlineClock {
			ui.Wrap(tr("reminder.settings.deadline.withTimeHelp"), ui.TextMuted)
		} else {
			ui.Wrap(tr("reminder.settings.deadline.dateOnlyHelp"), ui.TextMuted)
		}
	}
	if d.repeating && d.subtask {
		// Recurring tasks have no deadline; explain why the deadline trigger
		// is unavailable and that saving with it selected is rejected.
		ui.Wrap(tr("subtask.schedule.repeatingReminderHelp"), ui.TextMuted)
	}

	if d.subtask {
		ui.Wrap(tr("subtask.schedule.deliveryFollowsTask"), ui.TextMuted)
	} else {
		ui.Text(tr("reminder.settings.delivery.label"), ui.TextRegular)
		ui.SameLine()
		if ui.Combo("reminder-delivery", imguiTaskReminderDeliveryText(d.delivery), 218) {
			for _, delivery := range [...]tasks.ReminderDelivery{tasks.ReminderDesktop, tasks.ReminderDingTalk, tasks.ReminderBoth} {
				if imguiTaskDialogOption("delivery/"+string(delivery), imguiTaskReminderDeliveryText(delivery), d.delivery == delivery) {
					d.delivery = delivery
				}
			}
			ui.EndCombo()
		}
		if d.delivery != tasks.ReminderDesktop && !v.a.state.Settings.Robot.Enabled {
			messageKey := "reminder.settings.delivery.desktopFallback"
			if d.delivery == tasks.ReminderDingTalk {
				messageKey = "reminder.settings.delivery.noDelivery"
			}
			ui.Wrap(tr(messageKey), ui.TextDanger)
			if ui.Button(tr("reminder.settings.delivery.configureDingTalk")+"###configure-dingtalk", 136, ui.Plain) {
				v.settingsEditor()
			}
		}
		ui.Wrap(tr("reminder.settings.help"), ui.TextMuted)
	}
	// The task's own overdue and advance policies sit under the ordinary
	// reminder: they share the same delivery choice but keep their own timing.
}
