//go:build cgo

package winui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

var imguiTaskDialogWeekdays = [...]string{"一", "二", "三", "四", "五", "六", "日"}

// Leave room beneath the scrolling form or panes for the fixed footer.
func imguiTaskDialogBodySize() ui.Vec {
	return ui.Vec{Y: max(1, ui.Available().Y-56)}
}

func (v *imguiView) taskDialogFooter(closeLabel, saveLabel string) bool {
	ui.Line()
	ui.Space(4)
	width := float32(96)
	if saveLabel != "" {
		width += 120
	}
	pos := ui.Cursor()
	pos.X += max(0, ui.Available().X-width)
	ui.Place(pos)
	cancel := ui.Button(closeLabel, 96, ui.Plain)
	save := false
	if saveLabel != "" {
		ui.SameLine()
		save = ui.Button(saveLabel, 108, ui.Primary)
	}
	if cancel {
		v.close()
		return false
	}
	return save
}

func imguiTaskDialogOption(id, label string, selected bool) bool {
	ui.PushID(id)
	pressed := ui.Option(label, selected)
	ui.PopID()
	return pressed
}

func imguiTaskCategoryCombo(state tasks.State, id *string, width float32) {
	if ui.Combo("category", state.CategoryName(*id), width) {
		if imguiTaskDialogOption("uncategorized", tasks.DefaultCategoryName, *id == "") {
			*id = ""
		}
		for _, c := range state.Categories {
			if imguiTaskDialogOption("category/"+imguiBoardIDs.Replace(c.ID), c.Name, *id == c.ID) {
				*id = c.ID
			}
		}
		ui.EndCombo()
	}
}

func imguiTaskDialogSwatch(pos ui.Vec, rgb uint32) {
	imguiColorSwatch(imguiBoardRect{pos.X, pos.Y, 14, 14}, rgb, 3)
}

// imguiTaskDialogSubtask draws one read-only checklist line: a ticked or empty
// box followed by the item title, which is muted once completed.
func imguiTaskDialogSubtask(title string, done bool) {
	pos := ui.Cursor()
	const size = 15
	centerY := pos.Y + size/2
	if done {
		ui.Box(pos, ui.Vec{X: pos.X + size, Y: pos.Y + size}, ui.SuccessSoft, ui.SuccessEdge, 3)
		ui.Rule(ui.Vec{X: pos.X + 3, Y: centerY}, ui.Vec{X: pos.X + 6, Y: centerY + 4}, ui.SuccessInk)
		ui.Rule(ui.Vec{X: pos.X + 6, Y: centerY + 4}, ui.Vec{X: pos.X + 12, Y: centerY - 4}, ui.SuccessInk)
	} else {
		ui.Box(pos, ui.Vec{X: pos.X + size, Y: pos.Y + size}, ui.NoColor, ui.Border, 3)
	}
	ink := ui.TextColor
	if done {
		ink = ui.MutedInk
	}
	// Center the text line on the checkbox: the 14px font is about 19px tall.
	ui.TextAt(ui.Vec{X: pos.X + size + 8, Y: pos.Y - 1}, ui.Vec{X: pos.X + ui.Available().X, Y: pos.Y + size + 1}, title, ink, 14, 0)
	ui.Space(size)
}

func imguiTaskDialogColorOption(c tasks.Color, selected bool) bool {
	pos := ui.Cursor()
	pressed := imguiTaskDialogOption(c.ID, "　　"+c.Label, selected)
	imguiTaskDialogSwatch(ui.Vec{X: pos.X + 3, Y: pos.Y + 1}, c.RGB)
	return pressed
}

func imguiTaskDialogColorCombo(s tasks.State, id *string, width float32) {
	c := s.Color(*id)
	pos := ui.Cursor()
	if ui.Combo("task-color", "　　"+c.Label, width) {
		for _, group := range s.ColorGroups() {
			ui.Text(group.Label, ui.TextMuted)
			for _, option := range group.Colors {
				if imguiTaskDialogColorOption(option, option.ID == *id) {
					*id = option.ID
				}
			}
		}
		ui.EndCombo()
	}
	imguiTaskDialogSwatch(ui.Vec{X: pos.X + 8, Y: pos.Y + 6}, c.RGB)
}

func imguiTaskDialogHex(rgb uint32) string { return fmt.Sprintf("#%06X", rgb) }

func imguiTaskDialogTime(row tasks.Occurrence) string {
	if row.Day == "" {
		return "未安排日期"
	}
	if row.Task.Clock != "" {
		return string(row.Day) + "  " + row.Task.Clock
	}
	return string(row.Day)
}

func (v *imguiView) taskEditor(original tasks.Task) {
	title := "新建任务"
	if original.ID != "" {
		title = "编辑任务"
		if original.Repeats() {
			title = "编辑周期系列"
		}
	} else if v.mode == imguiSchedule || v.mode == imguiRepeating {
		title = "新建周期任务"
	}
	draft := original
	if v.a.state.CategoryName(draft.CategoryID) == tasks.DefaultCategoryName {
		draft.CategoryID = ""
	}
	draft.ColorID = v.a.state.Color(draft.ColorID).ID
	start, until := string(original.Start), string(original.Repeat.Until)
	deadline, deadlineClock := string(original.Deadline), original.DeadlineClock
	bounded := original.Repeat.Until != ""
	every := strconv.Itoa(max(1, original.Repeat.Every))
	reminder := newTaskReminderDraft(original)
	reminder.syncDeadline(original)
	var weekdays [7]bool
	for i := range weekdays {
		weekdays[i] = original.Repeat.Weekdays&(1<<i) != 0
	}
	repeatOptions := [...]struct {
		unit          tasks.RepeatUnit
		label, suffix string
	}{
		{tasks.NoRepeat, "不重复", ""},
		{tasks.Daily, "按天", "天"},
		{tasks.Weekly, "按周", "周"},
		{tasks.Monthly, "按月", "月"},
		{tasks.Yearly, "按年", "年"},
	}
	repeat := 0
	for i, option := range repeatOptions {
		if option.unit == original.Repeat.Unit {
			repeat = i
			break
		}
	}

	keep := v.selected
	commit := func(next tasks.Task) {
		// PutTask validates dates, time and the schedule, and retains history on surviving dates.
		if err := v.update(func(s *tasks.State) error { return s.PutTask(next) }); err != nil {
			v.warn(err.Error())
			return
		}
		a := v.a
		if next.ID == "" {
			next = a.state.Tasks[len(a.state.Tasks)-1]
		}
		day := next.Start
		if next.Repeats() {
			switch {
			case v.mode == imguiSchedule:
				day = a.day
				if day == "" || next.NextDate(day) != day {
					day = next.NextDate(v.scheduleStart)
					if day == "" {
						day = next.PrevDate(v.scheduleStart)
					}
				}
			case v.mode == imguiCalendar:
				day = a.day
				if day == "" || next.NextDate(day) != day {
					day = next.NextDate(next.Start)
				}
			case keep.TaskID == next.ID && keep.Day != "" && next.NextDate(keep.Day) == keep.Day &&
				(original.History[keep.Day] != "" || (next.Repeat == original.Repeat && next.Start == original.Start)):
				day = keep.Day
			default:
				day = next.NextDate(a.today)
				if day == "" {
					day = next.PrevDate(a.today)
				}
			}
		}
		switch {
		case v.mode == imguiSchedule && isTimedRecurring(next):
			v.showScheduleDay(day)
		case v.mode == imguiRepeating:
			// Stay in the series overview, which lists every repeating task
			// regardless of dates. Turning off the rule leaves for the checklist.
			if !next.Repeats() {
				v.setBoardMode(imguiChecklist)
			}
		case v.mode != imguiChecklist:
			if day == "" {
				v.setBoardMode(imguiChecklist)
			} else {
				// Tasks which no longer meet the timed schedule's criteria
				// remain visible in the month calendar.
				v.setBoardMode(imguiCalendar)
				v.setBoardDay(day)
			}
		}
		v.close()
		v.refresh(tasks.Ref{TaskID: next.ID, Day: day})
		v.notice("任务已保存")
	}
	save := func() {
		// Manual date and time entry is checked here so the message points at
		// the exact field instead of a generic save failure.
		for _, field := range [...]struct{ label, value string }{
			{"起始日期", start},
			{"任务时间", draft.Clock},
			{"截止日期", deadline},
			{"截止时间", deadlineClock},
			{"结束日期", until},
		} {
			message := dateProblem(field.value)
			if field.label == "任务时间" || field.label == "截止时间" {
				message = clockProblem(field.value)
			}
			if message != "" {
				v.warn(field.label + "：" + message)
				return
			}
		}
		next := draft
		next.Start = tasks.Day(strings.TrimSpace(start))
		next.Clock = strings.TrimSpace(next.Clock)
		next.Deadline = tasks.Day(strings.TrimSpace(deadline))
		next.DeadlineClock = strings.TrimSpace(deadlineClock)
		next.Repeat = tasks.Repeat{Unit: repeatOptions[repeat].unit}
		if next.Repeats() {
			next.Deadline, next.DeadlineClock = "", ""
		}
		if next.Repeats() {
			interval, err := strconv.Atoi(strings.TrimSpace(every))
			if err != nil {
				v.warn("请输入整数形式的重复间隔")
				return
			}
			next.Repeat.Every = interval
			if bounded {
				end := strings.TrimSpace(until)
				if end == "" {
					v.warn("自定义日期范围需要填写结束日期。")
					return
				}
				last, valid := tasks.ParseDay(end)
				first, _ := tasks.ParseDay(string(next.Start))
				if !valid || last < first {
					v.warn("结束日期需为有效的 YYYY-MM-DD，且不能早于起始日期。")
					return
				}
				next.Repeat.Until = last
			}
			if next.Repeat.Unit == tasks.Weekly {
				for i, on := range weekdays {
					if on {
						next.Repeat.Weekdays |= 1 << i
					}
				}
			}
		}
		options, err := reminder.options()
		if err != nil {
			v.warn(err.Error())
			return
		}
		next.Reminder = options
		if next.Repeats() && next.Reminder.Anchor == tasks.ReminderAnchorDeadline {
			// Deadline reminders need a one-off deadline, so keep the reminder
			// on its fixed-clock mode instead of rejecting the whole save.
			next.Reminder = tasks.ReminderOptions{Enabled: true, Delivery: next.Reminder.Delivery}
			clock, ok := tasks.ParseClock(strings.TrimSpace(reminder.clock))
			if !ok {
				clock = "09:00"
			}
			next.Reminder.Clock = clock
		}
		if original.Repeats() && (original.Repeat != next.Repeat || original.Start != next.Start) {
			hasChecks := slices.ContainsFunc(original.Subtasks, func(item tasks.Subtask) bool { return len(item.Completed) > 0 })
			if len(original.History) > 0 || hasChecks {
				v.confirm("修改周期系列", "不再匹配新规则的日期将移除原有状态和子任务勾选记录。确定保存吗？", func() {
					commit(next)
				})
				return
			}
		}
		commit(next)
	}

	focusName := true
	v.open(title, ui.Vec{X: 640, Y: 650}, func() {
		if ui.Child("task-form", imguiTaskDialogBodySize(), ui.ChildPadding) {
			if original.ID != "" && original.Repeats() {
				ui.Wrap("此处编辑整个系列；只修改某天的状态，请用「设置状态…」。", ui.TextMuted)
			}
			ui.Text("任务名称", ui.TextRegular)
			if focusName {
				ui.FocusNext(false)
				focusName = false
			}
			ui.InputLines("title", &draft.Title, ui.Vec{Y: 30})
			ui.Wrap("名称中按 Enter 或 Alt+Enter 换行，保存请点下方按钮。", ui.TextSmall)
			ui.Space(4)

			width := ui.Available().X
			state := v.a.state
			ui.Text("所属分类", ui.TextRegular)
			ui.SameLine()
			imguiTaskCategoryCombo(state, &draft.CategoryID, min(196, width*0.4))
			if width >= 400 {
				ui.SameLine()
			}
			ui.Text("颜色", ui.TextRegular)
			ui.SameLine()
			imguiTaskDialogColorCombo(state, &draft.ColorID, max(1, ui.Available().X))

			ui.Text("起始日期", ui.TextRegular)
			ui.SameLine()
			v.imguiDateField("start", &start, 136, "task-start-picker", "选择起始日期", v.a.today, true)
			if width >= 450 {
				ui.SameLine()
			}
			ui.Text("任务时间", ui.TextRegular)
			ui.SameLine()
			hour, minute := clockOf(draft.Clock, 9, 0)
			v.imguiClockField("clock", "task-clock-picker", &draft.Clock, 82, hour, minute)
			dateHelp := "日期 YYYY-MM-DD，时间 HH:MM；无日期时只在清单显示。"
			switch {
			case v.mode == imguiSchedule:
				dateHelp = "日期 YYYY-MM-DD，时间 HH:MM。填写时间（或固定提醒时间）并设置重复规则后，会显示在「周期日程」。"
			case repeatOptions[repeat].unit != tasks.NoRepeat:
				dateHelp = "周期任务从起始日期生效。日期 YYYY-MM-DD，时间 HH:MM。"
			}
			ui.Wrap(dateHelp, ui.TextMuted)
			ui.Space(4)

			// A deadline only makes sense for a one-off task. The fields stay
			// visible for a repeating series but are disabled and cleared.
			repeating := repeatOptions[repeat].unit != tasks.NoRepeat
			ui.Text("截止日期", ui.TextRegular)
			ui.SameLine()
			ui.Disabled(repeating)
			ui.Input("deadline", &deadline, ui.Vec{X: 136}, 0)
			ui.SameLine()
			if ui.Button("今天###task-deadline-today", 56, ui.Plain) {
				deadline = string(v.a.today)
			}
			ui.Tip("将截止日期设为今天")
			ui.SameLine()
			if ui.Button("选日期…###task-deadline-picker", 88, ui.Plain) {
				v.chooseDate("选择截止日期", deadline, v.a.today, func(day tasks.Day) { deadline = string(day) })
			}
			ui.SameLine()
			ui.Text("截止时间", ui.TextRegular)
			ui.SameLine()
			deadlineHour, deadlineMinute := clockOf(deadlineClock, 18, 0)
			v.imguiClockField("deadline-clock", "task-deadline-clock-picker", &deadlineClock, 82, deadlineHour, deadlineMinute)
			ui.EndDisabled()
			deadlineHelp := "截止时间可留空，表示截止当天结束；留空时提醒按当天 09:00 计算。"
			if repeating {
				deadlineHelp = "周期任务不支持截止日期，请改用单次任务。"
			}
			ui.Wrap(deadlineHelp, ui.TextMuted)
			reminder.syncDeadline(tasks.Task{Deadline: tasks.Day(strings.TrimSpace(deadline)), DeadlineClock: strings.TrimSpace(deadlineClock)})
			if repeating && reminder.enabled && reminder.mode == reminderModeDeadline {
				ui.Wrap("周期任务不能按截止时间提醒，保存时会自动改为固定时间提醒。", ui.TextDanger)
			}
			ui.Space(4)
			v.drawTaskReminder(&reminder, tasks.Day(strings.TrimSpace(deadline)))
			ui.Space(4)

			ui.Text("重复规则", ui.TextRegular)
			ui.SameLine()
			if ui.Combo("repeat", repeatOptions[repeat].label, 136) {
				for i, option := range repeatOptions {
					if imguiTaskDialogOption(string(option.unit), option.label, repeat == i) {
						repeat = i
					}
				}
				ui.EndCombo()
			}
			if repeatOptions[repeat].unit != tasks.NoRepeat {
				if width >= 400 {
					ui.SameLine()
				}
				ui.Text("间隔", ui.TextRegular)
				ui.SameLine()
				ui.Input("every", &every, ui.Vec{X: 66}, 0)
				ui.SameLine()
				ui.Text(repeatOptions[repeat].suffix, ui.TextRegular)
				if repeatOptions[repeat].unit == tasks.Weekly {
					ui.Text("每周重复日（可多选；未勾选时按起始日期的星期）", ui.TextRegular)
					perLine := max(1, int(width/60))
					for i, label := range imguiTaskDialogWeekdays {
						if i%perLine != 0 {
							ui.SameLine()
						}
						ui.Check("周"+label, &weekdays[i])
					}
				}
				v.drawRepeatValidity(width, start, &until, &bounded)
			}
			ui.Space(4)
			ui.Text(fmt.Sprintf("子任务：%d 项", len(draft.Subtasks)), ui.TextRegular)
			ui.SameLine()
			if ui.Button("编辑子任务…", 112, ui.Plain) {
				v.editSubtaskDefinitions(&draft)
			}
			ui.Space(4)
			ui.Text("备注", ui.TextRegular)
			ui.Input("notes", &draft.Notes, ui.Vec{Y: 112}, ui.InputMultiline)
		}
		ui.EndChild()
		if v.taskDialogFooter("取消", "保存") {
			save()
		}
	})
}

func (v *imguiView) drawRepeatValidity(width float32, start string, until *string, bounded *bool) {
	const unlimited, custom = "无限期", "自定义日期范围"
	ui.Text("生效期限", ui.TextRegular)
	ui.SameLine()
	label := unlimited
	if *bounded {
		label = custom
	}
	if ui.Combo("repeat-validity", label, 156) {
		if imguiTaskDialogOption("unlimited", unlimited, !*bounded) {
			*bounded = false
		}
		if imguiTaskDialogOption("date-range", custom, *bounded) {
			*bounded = true
		}
		ui.EndCombo()
	}
	if !*bounded {
		ui.Wrap("从起始日期生效，不设结束日期。", ui.TextMuted)
		return
	}
	if width >= 540 {
		ui.SameLine()
	}
	ui.Text("结束日期", ui.TextRegular)
	ui.SameLine()
	initial, ok := tasks.ParseDay(strings.TrimSpace(start))
	if !ok {
		initial = v.a.today
	}
	v.imguiDateField("until", until, 136, "task-end-picker", "选择结束日期", initial, true)
	ui.Wrap("从起始日期到结束日期生效，包含首尾两天。", ui.TextMuted)
}

func (v *imguiView) taskViewer(row tasks.Occurrence) {
	t := row.Task
	// The read-only name field shows the stored line breaks on Windows.
	title, notes := strings.ReplaceAll(t.Title, "\n", "\r\n"), strings.ReplaceAll(t.Notes, "\r\n", "\n")
	repeat, series := "不重复", ""
	if t.Repeats() {
		repeat = t.RepeatLabel()
		if t.Repeat.Unit == tasks.Weekly {
			var days []string
			for i, label := range imguiTaskDialogWeekdays {
				if t.Repeat.Weekdays&(1<<i) != 0 {
					days = append(days, label)
				}
			}
			if len(days) == 0 {
				days = append(days, imguiTaskDialogWeekdays[tasks.WeekdayIndex(t.Start.CalendarTime())])
			}
			repeat += " · 星期" + strings.Join(days, "、")
		}
		series = "生效期限：" + string(t.Start) + " 起 · 无限期"
		if t.Repeat.Until != "" {
			series = "生效期限：" + string(t.Start) + " 至 " + string(t.Repeat.Until) + "（含首尾）"
		}
	}
	reminder := reminderLabel(row)

	height := float32(484)
	if n := len(t.Subtasks); n > 0 {
		// The detail lists every subtask, so the dialog grows with the list
		// until the body starts scrolling instead.
		height += 40 + min(float32(n)*23, 184)
		if t.Repeats() {
			height += 22
		}
	}
	if t.Deadline != "" {
		height += 24
	}
	v.openModal("任务详情", ui.Vec{X: 600, Y: height}, true, func() {
		if ui.Child("task-details", imguiTaskDialogBodySize(), ui.ChildPadding) {
			ui.Text("任务名称", ui.TextMuted)
			ui.Input("title", &title, ui.Vec{}, ui.InputReadOnly)
			ui.Space(4)
			ui.Text("状态："+row.Status.Label(), ui.TextRegular)
			ui.Text("任务时间："+imguiTaskDialogTime(row), ui.TextRegular)
			ui.Wrap("所属分类："+v.a.state.CategoryName(t.CategoryID), ui.TextRegular)
			color := v.a.state.Color(t.ColorID)
			ui.Text("颜色：", ui.TextRegular)
			ui.SameLine()
			pos := ui.Cursor()
			ui.Wrap("　　"+color.Label, ui.TextRegular)
			imguiTaskDialogSwatch(pos, color.RGB)
			ui.Wrap("重复规则："+repeat, ui.TextRegular)
			if series != "" {
				ui.Wrap(series, ui.TextMuted)
			}
			if t.Deadline != "" {
				deadline := "截止：" + string(t.Deadline)
				if t.DeadlineClock != "" {
					deadline += "  " + t.DeadlineClock
				}
				if t.Overdue(time.Now()) {
					deadline += "（已逾期）"
				}
				ui.Wrap(deadline, ui.TextRegular)
			}
			ui.Text("提醒时间："+reminder, ui.TextRegular)
			if t.Reminder.Enabled {
				delivery := t.Reminder.Delivery.Label()
				if t.Reminder.Delivery != tasks.ReminderDesktop && !v.a.state.Settings.Robot.Enabled {
					delivery += "（钉钉未启用）"
				}
				ui.Text("通知方式："+delivery, ui.TextRegular)
			}
			if alert := deadlineAlertText(t); alert != "" {
				ui.Text("截止提醒："+alert, ui.TextRegular)
			}
			if current, ok := v.a.state.Occurrence(row.Ref()); ok && len(current.Task.Subtasks) > 0 {
				done, total := current.SubtaskProgress()
				ui.Text(fmt.Sprintf("子任务：%d / %d", done, total), ui.TextRegular)
				ui.SameLine()
				if ui.Button("勾选子任务…", 112, ui.Plain) {
					v.subtaskChecklist(row.Ref())
				}
				for _, item := range current.Task.Subtasks {
					imguiTaskDialogSubtask(item.Title, current.SubtaskDone(item))
				}
				if current.Task.Repeats() {
					ui.Wrap("以上为 "+string(current.Day)+" 这一次的勾选状态，其他日期各自独立。", ui.TextMuted)
				}
			}
			ui.Space(4)
			ui.Text("备注", ui.TextMuted)
			ui.Input("notes", &notes, ui.Vec{Y: max(120, ui.Available().Y-4)}, ui.InputReadOnly|ui.InputMultiline)
		}
		ui.EndChild()
		v.taskDialogFooter("关闭", "")
	})
}

func (v *imguiView) statusEditor(row tasks.Occurrence) {
	status := row.Status
	if status == "" {
		status = tasks.Pending
	}
	v.open("设置任务状态", ui.Vec{X: 444, Y: 270}, func() {
		if ui.Child("status-form", imguiTaskDialogBodySize(), ui.ChildPadding) {
			ui.Wrap(row.Task.Title, ui.TextTitle)
			ui.Text(imguiTaskDialogTime(row), ui.TextMuted)
			if row.Task.Repeats() {
				ui.Wrap("仅更改这一次任务的状态，不影响系列中的其他日期。", ui.TextMuted)
			}
			ui.Text("状态", ui.TextRegular)
			if ui.Combo("status", status.Label(), min(240, ui.Available().X)) {
				for _, option := range tasks.Statuses {
					if imguiTaskDialogOption(string(option), option.Label(), status == option) {
						status = option
					}
				}
				ui.EndCombo()
			}
		}
		ui.EndChild()
		if v.taskDialogFooter("取消", "保存") && v.changeStatus(row, status) {
			v.close()
		}
	})
}

func (v *imguiView) moveTask(row tasks.Occurrence) {
	task := row.Task
	category := task.CategoryID
	v.open("移到清单", ui.Vec{X: 460, Y: 292}, func() {
		if ui.Child("move-task", imguiTaskDialogBodySize(), ui.ChildPadding) {
			ui.Wrap(task.Title, ui.TextRegular)
			ui.Space(4)
			ui.Text("目标清单", ui.TextRegular)
			imguiTaskCategoryCombo(v.a.state, &category, ui.Available().X)
			if task.Repeats() {
				ui.Wrap("移动整个周期系列，原有日期、状态和提醒保留。", ui.TextSmall)
			}
		}
		ui.EndChild()
		if v.taskDialogFooter("取消", "移动") && v.moveTaskToCategory(row.Ref(), category) {
			v.close()
		}
	})
}

func (v *imguiView) moveTaskToCategory(ref tasks.Ref, categoryID string) bool {
	row, ok := v.a.state.Occurrence(ref)
	if !ok {
		v.warn("任务已不存在")
		return false
	}
	if row.Task.CategoryID == categoryID {
		return true
	}
	if err := v.update(func(s *tasks.State) error { return s.MoveTask(ref.TaskID, categoryID) }); err != nil {
		v.warn(err.Error())
		return false
	}
	if v.filter.ByCategory {
		v.setBoardCategory(true, categoryID)
	}
	v.selected = ref
	v.notice("已移到「" + v.a.state.CategoryName(categoryID) + "」")
	return true
}

func (v *imguiView) deleteTask(row tasks.Occurrence) {
	body := "确定删除任务「" + row.Task.Title + "」？此操作不可撤销。"
	if row.Task.Repeats() {
		body = "确定删除周期系列「" + row.Task.Title + "」？所有日期及状态记录都会删除。\n如只需跳过某天，请把当天状态设为「已取消」。"
	}
	v.confirm("确认删除", body, func() {
		if err := v.update(func(s *tasks.State) error { return s.DeleteTask(row.Task.ID) }); err != nil {
			v.warn(err.Error())
			return
		}
		v.refresh(tasks.Ref{})
		v.notice("任务已删除")
	})
}

func (v *imguiView) categoryEditor() {
	var selectedID, name string
	focusName := true
	changed := func() {
		v.refresh(tasks.Ref{})
		v.notice("分类已更新")
	}
	save := func(id string) {
		if err := v.update(func(s *tasks.State) error { return s.PutCategory(id, name) }); err != nil {
			v.warn(err.Error())
			return
		}
		if id == "" {
			categories := v.a.state.Categories
			id = categories[len(categories)-1].ID
		}
		selectedID, name = id, v.a.state.CategoryName(id)
		changed()
	}
	remove := func(id string) {
		v.confirm("删除分类", "确定删除分类「"+v.a.state.CategoryName(id)+"」？关联任务会移到「未分类」。", func() {
			if err := v.update(func(s *tasks.State) error { return s.DeleteCategory(id) }); err != nil {
				v.warn(err.Error())
				return
			}
			if v.filter.CategoryID == id {
				v.filter.ByCategory, v.filter.CategoryID = false, ""
			}
			selectedID, name = "", ""
			changed()
		})
	}

	v.open("分类管理", ui.Vec{X: 550, Y: 332}, func() {
		body := imguiTaskDialogBodySize()
		list := ui.Vec{X: min(180, ui.Available().X*0.37), Y: body.Y}
		if ui.Child("categories", list, ui.ChildBorder|ui.ChildPadding|ui.ChildHorizontal) {
			ui.Text("已有分类", ui.TextTitle)
			if imguiTaskDialogOption("uncategorized", tasks.DefaultCategoryName, selectedID == "") {
				selectedID, name = "", ""
			}
			for _, c := range v.a.state.Categories {
				if imguiTaskDialogOption(c.ID, c.Name, selectedID == c.ID) {
					selectedID, name = c.ID, c.Name
				}
			}
		}
		ui.EndChild()
		ui.SameLine()
		if ui.Child("category-form", body, ui.ChildPadding) {
			ui.Text("分类名称", ui.TextRegular)
			if focusName {
				ui.FocusNext(false)
				focusName = false
			}
			submit := ui.InputSubmit("category-name", &name, ui.Vec{})
			ui.Space(4)
			if ui.Button("新增", 72, ui.Primary) || submit {
				save("")
			}
			ui.SameLine()
			ui.Disabled(selectedID == "")
			if ui.Button("重命名", 78, ui.Plain) {
				save(selectedID)
			}
			ui.SameLine()
			if ui.Button("删除…", 76, ui.Danger) {
				remove(selectedID)
			}
			ui.EndDisabled()
			ui.Wrap("删除分类会将关联任务移到「未分类」，任务本身不会删除。", ui.TextMuted)
		}
		ui.EndChild()
		v.taskDialogFooter("关闭", "")
	})
}

func (v *imguiView) colorEditor() {
	var selectedID, name string
	defaultRGB := v.a.state.Color(tasks.DefaultColorID).RGB
	picked := defaultRGB
	hex := imguiTaskDialogHex(picked)
	focusName := true
	selectColor := func(c tasks.Color) {
		picked = c.RGB
		if c.ID == "" {
			picked = defaultRGB
		}
		selectedID, name, hex = c.ID, c.Label, imguiTaskDialogHex(picked)
	}
	changed := func() {
		v.refresh(tasks.Ref{})
		v.notice("自定义颜色已更新")
	}
	remove := func(id string) {
		label := v.a.state.Color(id).Label
		v.confirm("删除颜色", "确定删除颜色「"+label+"」？使用它的任务会改用灰色，任务及历史记录不变。", func() {
			if err := v.update(func(s *tasks.State) error { return s.DeleteCustomColor(id) }); err != nil {
				v.warn(err.Error())
				return
			}
			selectColor(tasks.Color{})
			changed()
		})
	}

	v.open("颜色管理", ui.Vec{X: 620, Y: 552}, func() {
		body := imguiTaskDialogBodySize()
		list := ui.Vec{X: min(206, ui.Available().X*0.38), Y: body.Y}
		if ui.Child("custom-colors", list, ui.ChildBorder|ui.ChildPadding|ui.ChildHorizontal) {
			ui.Text("自定义颜色", ui.TextTitle)
			if imguiTaskDialogOption("new", "＋ 新建颜色", selectedID == "") {
				selectColor(tasks.Color{})
			}
			for _, c := range v.a.state.CustomColors {
				if imguiTaskDialogColorOption(c, selectedID == c.ID) {
					selectColor(c)
				}
			}
		}
		ui.EndChild()
		ui.SameLine()
		if ui.Child("color-form", body, ui.ChildPadding) {
			ui.Text("颜色名称", ui.TextRegular)
			if focusName {
				ui.FocusNext(false)
				focusName = false
			}
			ui.Input("color-name", &name, ui.Vec{}, 0)
			ui.Text("颜色值（#RRGGBB，可在下方直接选色）", ui.TextRegular)
			ui.Input("hex", &hex, ui.Vec{}, 0)
			rgb, err := tasks.ParseColorHex(hex)
			if err == nil {
				picked = rgb
			}
			if ui.ColorPicker("picker", &picked) {
				hex = imguiTaskDialogHex(picked)
				err = nil
			}
			if err == nil {
				pos := ui.Cursor()
				ui.Text("　　预览  "+imguiTaskDialogHex(picked), ui.TextRegular)
				imguiTaskDialogSwatch(pos, picked)
			} else {
				ui.Text("请输入有效色值，或直接使用拾色器。", ui.TextMuted)
			}
			if selectedID != "" && ui.Button("删除…", 84, ui.Danger) {
				remove(selectedID)
			}
		}
		ui.EndChild()
		saveLabel := "新增颜色"
		if selectedID != "" {
			saveLabel = "保存修改"
		}
		if v.taskDialogFooter("关闭", saveLabel) {
			rgb, err := tasks.ParseColorHex(hex)
			if err != nil {
				v.warn(err.Error())
				return
			}
			var nextID string
			if err := v.update(func(s *tasks.State) error {
				var putErr error
				nextID, putErr = s.PutCustomColor(selectedID, name, rgb)
				return putErr
			}); err != nil {
				v.warn(err.Error())
				return
			}
			selectColor(v.a.state.Color(nextID))
			changed()
		}
	})
}
