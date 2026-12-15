//go:build cgo

package winui

import (
	"strconv"
	"strings"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

// Task-level reminder policies are explicit three-way choices. Following the
// default stores a nil pointer, so changing Settings later moves the task with
// it; "off" stores a disabled override and "custom" stores its own interval.
const (
	reminderPolicyFollow = iota
	reminderPolicyCustom
	reminderPolicyOff
)

// taskReminderPolicyDraft keeps the task editor's overdue and advance choices,
// including half-typed numbers, so the form can be redrawn without losing text.
type taskReminderPolicyDraft struct {
	overdueMode int
	desktop     string
	dingtalk    string

	advanceMode int
	offsets     []string
}

func newTaskReminderPolicyDraft(t tasks.Task, settings tasks.Settings) *taskReminderPolicyDraft {
	draft := &taskReminderPolicyDraft{overdueMode: reminderPolicyFollow, advanceMode: reminderPolicyFollow}
	// Show the values the task would use if it kept following Settings, so the
	// custom form starts from something useful.
	overdue := settings.EffectiveOverdueOptions()
	if t.OverdueReminder != nil {
		overdue = *t.OverdueReminder
		draft.overdueMode = reminderPolicyCustom
		if !overdue.Enabled {
			draft.overdueMode = reminderPolicyOff
		}
	}
	draft.desktop = strconv.Itoa(overdue.DesktopMinutes)
	draft.dingtalk = strconv.Itoa(overdue.DingTalkMinutes)
	if draft.overdueMode == reminderPolicyCustom && overdue.DesktopMinutes == 0 && overdue.DingTalkMinutes == 0 {
		draft.desktop, draft.dingtalk = strconv.Itoa(tasks.DefaultOverdueDesktopMinutes), strconv.Itoa(tasks.DefaultOverdueDingTalkMinutes)
	}

	advance := settings.EffectiveAdvanceOptions()
	if t.AdvanceReminder != nil {
		advance = *t.AdvanceReminder
		draft.advanceMode = reminderPolicyCustom
		if !advance.Enabled {
			draft.advanceMode = reminderPolicyOff
		}
	}
	for _, lead := range advance.Offsets {
		draft.offsets = append(draft.offsets, strconv.Itoa(lead))
	}
	if len(draft.offsets) == 0 {
		draft.offsets = []string{strconv.Itoa(3 * 24 * 60)}
	}
	return draft
}

// options resolves the draft into task overrides. A following policy returns
// nil, which the domain reads as "use Settings". Overdue options are dropped
// for tasks without a deadline, including repeating series, because the domain
// rejects an overdue override that can never fire.
func (d *taskReminderPolicyDraft) options(deadline tasks.Day) (*tasks.OverdueOptions, *tasks.AdvanceOptions) {
	var overdue *tasks.OverdueOptions
	switch d.overdueMode {
	case reminderPolicyCustom:
		o := tasks.OverdueOptions{Enabled: true, DesktopMinutes: parsePolicyMinutes(d.desktop), DingTalkMinutes: parsePolicyMinutes(d.dingtalk)}
		overdue = &o
	case reminderPolicyOff:
		overdue = &tasks.OverdueOptions{}
	}
	if deadline == "" {
		overdue = nil
	}
	var advance *tasks.AdvanceOptions
	switch d.advanceMode {
	case reminderPolicyCustom:
		var offsets []int
		for _, text := range d.offsets {
			if strings.TrimSpace(text) == "" {
				continue
			}
			// Keep unparsable input as zero so validation rejects the save
			// instead of quietly dropping the field.
			offsets = append(offsets, parsePolicyMinutes(text))
		}
		advance = &tasks.AdvanceOptions{Enabled: true, Offsets: offsets}
	case reminderPolicyOff:
		advance = &tasks.AdvanceOptions{}
	}
	return overdue, advance
}

func parsePolicyMinutes(text string) int {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil {
		return 0
	}
	return n
}

// drawTaskReminderPolicies edits the task's own overdue and preparation
// reminders beneath the ordinary reminder controls.
func (v *imguiView) drawTaskReminderPolicies(d *taskReminderPolicyDraft, deadline tasks.Day) {
	settings := v.a.state.Settings
	ui.Space(4)
	ui.Text(tr("task.reminder.overdue.title"), ui.TextRegular)
	if deadline == "" {
		ui.Wrap(tr("task.reminder.overdue.requiresDeadline"), ui.TextMuted)
	} else {
		effective := settings.EffectiveOverdueOptions()
		summary := tr("reminder.disabled")
		if effective.Enabled && (effective.DesktopMinutes > 0 || effective.DingTalkMinutes > 0) {
			summary = tr("task.reminder.overdue.defaultSummary",
				reminderIntervalText(effective.DesktopMinutes), reminderIntervalText(effective.DingTalkMinutes))
		}
		imguiTaskDialogRadio("overdue-policy", "overdue-policy/", &d.overdueMode, [...]string{
			tr("task.reminder.overdue.follow", summary),
			tr("task.reminder.overdue.custom"),
			tr("task.reminder.overdue.off"),
		})
		if d.overdueMode == reminderPolicyCustom {
			drawPolicyIntervalFields("task-overdue", &d.desktop, &d.dingtalk)
			ui.Wrap(tr("settings.reminders.intervalHint"), ui.TextSmall)
		}
	}

	ui.Space(4)
	ui.Text(tr("task.reminder.advance.title"), ui.TextRegular)
	effective := settings.EffectiveAdvanceOptions()
	summary := tr("reminder.disabled")
	if effective.Enabled {
		summary = advanceLeadSummary(effective.Offsets)
	}
	imguiTaskDialogRadio("advance-policy", "advance-policy/", &d.advanceMode, [...]string{
		tr("task.reminder.advance.follow", summary),
		tr("task.reminder.advance.custom"),
		tr("task.reminder.advance.off"),
	})
	if d.advanceMode == reminderPolicyCustom {
		drawAdvanceOffsetInputs("task-advance", &d.offsets)
		ui.Wrap(tr("settings.reminders.hoursHint"), ui.TextSmall)
	}
}

func drawPolicyIntervalFields(id string, desktop, dingtalk *string) {
	for i, field := range []struct {
		labelKey string
		value    *string
	}{
		{"settings.reminders.desktop", desktop},
		{"settings.reminders.dingtalk", dingtalk},
	} {
		ui.Text(tr(field.labelKey), ui.TextRegular)
		ui.SameLine()
		ui.Input(id+"/"+strconv.Itoa(i), field.value, ui.Vec{X: 78}, 0)
		ui.SameLine()
		ui.Text(tr("settings.reminders.minutes"), ui.TextRegular)
		if _, ok := parseReminderMinutes(*field.value); !ok {
			ui.SameLine()
			ui.Text(tr("settings.reminders.invalidInterval"), ui.TextDanger)
		}
	}
}

// imguiTaskDialogRadio draws a horizontal three-way choice. Each option keeps
// a stable ID independent of the translated label.
func imguiTaskDialogRadio(id, prefix string, value *int, labels [3]string) {
	ui.PushID(id)
	defer ui.PopID()
	width := ui.Available().X
	for i, label := range labels {
		if i > 0 {
			if width < 560 {
				ui.Line()
			} else {
				ui.SameLine()
			}
		}
		mark := "○ "
		if *value == i {
			mark = "◉ "
		}
		if ui.Button(mark+label+"###"+prefix+strconv.Itoa(i), 0, ui.Plain) {
			*value = i
		}
	}
}
