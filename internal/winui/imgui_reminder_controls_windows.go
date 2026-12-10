//go:build cgo

package winui

import (
	"errors"
	"fmt"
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
}

const (
	reminderModeFixed = iota
	reminderModeRelative
	reminderModeDeadline
)

func newTaskReminderDraft(t tasks.Task) taskReminderDraft {
	r := t.Reminder
	draft := taskReminderDraft{
		enabled:  r.Enabled,
		mode:     reminderModeFixed,
		clock:    r.Clock,
		lead:     strconv.Itoa(r.LeadMinutes),
		delivery: r.Delivery,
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
		clock = t.Clock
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
			return tasks.ReminderOptions{}, errors.New("请输入大于 0 的提前分钟数，例如提前 3 天填 4320")
		}
		r.Anchor, r.LeadMinutes = tasks.ReminderAnchorDeadline, minutes
	case reminderModeRelative:
		minutes, err := strconv.Atoi(strings.TrimSpace(d.lead))
		if err != nil {
			return tasks.ReminderOptions{}, errors.New("请输入整数形式的提前分钟数（到点提醒请填 0）")
		}
		r.LeadMinutes = minutes
	default:
		clock, ok := tasks.ParseClock(strings.TrimSpace(d.clock))
		if !ok {
			return tasks.ReminderOptions{}, errors.New("提醒时间格式应为 HH:MM（24 小时制），例如 16:30。")
		}
		r.Clock = clock
	}
	return r, nil
}

func (v *imguiView) drawTaskReminder(d *taskReminderDraft, deadline tasks.Day) {
	ui.Check("开启提醒", &d.enabled)
	if !d.enabled {
		if deadline != "" {
			ui.Wrap("截止当天 09:00（有截止时间时改为截止时间）仍会强制提醒一次；此开关只控制提前提醒。", ui.TextMuted)
		}
		return
	}
	width := ui.Available().X
	const fixed, relative, beforeDeadline = "固定时间", "按任务时间", "按截止时间"
	modeLabel := [...]string{fixed, relative, beforeDeadline}[d.mode]
	ui.Text("触发时间", ui.TextRegular)
	ui.SameLine()
	if ui.Combo("reminder-mode", modeLabel, 136) {
		if imguiTaskDialogOption("fixed", fixed, d.mode == reminderModeFixed) {
			d.mode = reminderModeFixed
		}
		if imguiTaskDialogOption("relative", relative, d.mode == reminderModeRelative) {
			d.mode = reminderModeRelative
		}
		if imguiTaskDialogOption("deadline", beforeDeadline, d.mode == reminderModeDeadline) && d.deadline {
			d.mode = reminderModeDeadline
			if minutes, err := strconv.Atoi(strings.TrimSpace(d.lead)); err != nil || minutes <= 0 {
				d.lead = "4320"
			}
		}
		ui.EndCombo()
	}
	if width >= 480 {
		ui.SameLine()
	}
	switch d.mode {
	case reminderModeDeadline:
		ui.Text("截止前", ui.TextRegular)
		ui.SameLine()
		ui.Input("deadline-lead", &d.lead, ui.Vec{X: 66}, 0)
		ui.SameLine()
		ui.Text("分钟", ui.TextRegular)
		for _, preset := range [...]struct {
			label   string
			minutes int
		}{{"提前 1 天", 24 * 60}, {"提前 3 天", 3 * 24 * 60}, {"提前 1 周", 7 * 24 * 60}} {
			ui.SameLine()
			if ui.Button(preset.label+"###deadline-lead-"+strconv.Itoa(preset.minutes), 84, ui.Link) {
				d.lead = strconv.Itoa(preset.minutes)
			}
		}
	case reminderModeRelative:
		ui.Text("提前", ui.TextRegular)
		ui.SameLine()
		ui.Input("lead", &d.lead, ui.Vec{X: 66}, 0)
		ui.SameLine()
		ui.Text("分钟（0 表示到点）", ui.TextRegular)
	default:
		ui.Text("提醒时间", ui.TextRegular)
		ui.SameLine()
		hour, minute := clockOf(d.clock, 9, 0)
		v.imguiClockField("reminder-clock", "reminder-clock-picker", &d.clock, 82, hour, minute)
		if message := clockProblem(d.clock); message != "" {
			ui.Wrap(message, ui.TextDanger)
		}
	}
	if d.mode == reminderModeDeadline && !d.deadline {
		ui.Wrap("请先在任务中填写截止日期，再使用按截止时间提醒。", ui.TextDanger)
	}
	if d.mode == reminderModeDeadline {
		if d.deadlineClock {
			ui.Wrap("以截止日期和截止时间为准向前计算，例如提前 4320 分钟即提前 3 天。", ui.TextMuted)
		} else {
			ui.Wrap("未填截止时间时按截止当天 09:00 计算，例如提前 4320 分钟即截止前 3 天的 09:00。", ui.TextMuted)
		}
	}

	ui.Text("通知方式", ui.TextRegular)
	ui.SameLine()
	if ui.Combo("reminder-delivery", d.delivery.Label(), 218) {
		for _, delivery := range [...]tasks.ReminderDelivery{tasks.ReminderDesktop, tasks.ReminderDingTalk, tasks.ReminderBoth} {
			if imguiTaskDialogOption("delivery/"+string(delivery), delivery.Label(), d.delivery == delivery) {
				d.delivery = delivery
			}
		}
		ui.EndCombo()
	}
	if d.delivery != tasks.ReminderDesktop && !v.a.state.Settings.Robot.Enabled {
		message := "钉钉推送未启用，目前只会弹窗并响铃。"
		if d.delivery == tasks.ReminderDingTalk {
			message = "钉钉推送未启用，当前选择不会产生提醒。"
		}
		ui.Wrap(message, ui.TextDanger)
		if ui.Button("配置钉钉…", 108, ui.Plain) {
			v.settingsEditor()
		}
	}
	ui.Wrap("按电脑本地时间提醒，重复任务的每个匹配日期均适用。应用可在托盘运行。", ui.TextMuted)
}

func reminderTimeCombo(id string, count int, selected *int) {
	preview := "--"
	if *selected >= 0 {
		preview = fmt.Sprintf("%02d", *selected)
	}
	if ui.Combo(id, preview, 62) {
		for n := range count {
			label := fmt.Sprintf("%02d", n)
			if imguiTaskDialogOption(label, label, *selected == n) {
				*selected = n
			}
		}
		ui.EndCombo()
	}
}
