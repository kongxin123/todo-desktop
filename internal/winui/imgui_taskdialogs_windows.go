//go:build cgo

package winui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

const (
	imguiTaskDateFormat    = "YYYY-MM-DD"
	imguiTaskTimeFormat    = "HH:MM"
	imguiTaskSwatchPadding = "　　"
)

// Leave room beneath the scrolling form or panes for the fixed footer.
func imguiTaskDialogBodySize() ui.Vec {
	return ui.Vec{Y: max(1, ui.Available().Y-56)}
}

func (v *imguiView) taskDialogFooter(closeLabel, saveLabel string) bool {
	return v.taskDialogFooterEnabled(closeLabel, saveLabel, true)
}

func (v *imguiView) taskDialogFooterEnabled(closeLabel, saveLabel string, saveEnabled bool) bool {
	ui.Line()
	ui.Space(4)
	width := float32(96)
	if saveLabel != "" {
		width += 120
	}
	pos := ui.Cursor()
	pos.X += max(0, ui.Available().X-width)
	ui.Place(pos)
	cancel := ui.Button(closeLabel+"###task-dialog-close", 96, ui.Plain)
	save := false
	if saveLabel != "" {
		ui.SameLine()
		ui.Disabled(!saveEnabled)
		save = ui.Button(saveLabel+"###task-dialog-save", 108, ui.Primary)
		ui.EndDisabled()
	}
	if cancel {
		v.requestClose()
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

// Check uses its caption as its ID in the bridge. Draw the caption separately
// so switching languages does not change the checkbox's mouse or keyboard ID.
func imguiTaskDialogCheck(id, label string, checked *bool, width float32) {
	pos := ui.Cursor()
	hit := ui.Hit(id, ui.Vec{X: width, Y: 24})
	if hit.Pressed {
		*checked = !*checked
	}
	point := func(x, y float32) ui.Vec { return ui.Vec{X: pos.X + x, Y: pos.Y + y} }
	fill, edge, ink := ui.Field, ui.Border, ui.TextColor
	if hit.Hovered || *checked {
		edge = ui.Accent
	}
	if *checked {
		fill, ink = ui.AccentFill, ui.AccentText
	}
	ui.Box(point(0, 5), point(14, 19), fill, edge, 2)
	if *checked {
		ui.Rule(point(3.5, 12), point(6, 15), ui.OnAccent)
		ui.Rule(point(6, 15), point(10.5, 9), ui.OnAccent)
	}
	ui.TextAt(point(22, 0), point(width, 24), label, ink, epFontSize, 0)
}

// imguiTaskDialogSubtaskStatus draws one editable subtask row: the item
// title on the left and the status selector on the right. There is no
// checkbox; the selector is the only status control.
func imguiTaskDialogSubtaskStatus(label string, status *tasks.Status) bool {
	pos := ui.Cursor()
	width := max(1, ui.Available().X)
	const statusWidth = 112
	textWidth := max(1, width-statusWidth-8)
	rowHeight := max(float32(32), ui.TextLinesHeight(label, textWidth))
	textInk := ui.TextColor
	switch *status {
	case tasks.Done, tasks.Canceled:
		textInk = ui.MutedInk
	case tasks.Active:
		textInk = ui.AccentText
	}
	// Multi-line subtask names show every line in the editable row; wrapped
	// lines keep the same status ink as single-line titles.
	if strings.Contains(label, "\n") {
		textKind := ui.TextRegular
		switch *status {
		case tasks.Done, tasks.Canceled:
			textKind = ui.TextMuted
		case tasks.Active:
			textKind = ui.TextTitle
		}
		ui.Wrap(label, textKind)
	} else {
		// Center the single line on the 32-high status combo.
		ui.TextAt(ui.Vec{X: pos.X, Y: pos.Y}, ui.Vec{X: pos.X + textWidth, Y: pos.Y + 32}, label, textInk, epFontSize, 0)
	}
	// The combo is 32 high and defines the row height.
	ui.Place(ui.Vec{X: pos.X + width - statusWidth, Y: pos.Y})
	changed := imguiSubtaskStatusCombo("subtask-status", status, statusWidth)
	// The combo advanced the cursor by its 32-high frame. Reserve the full
	// row height for wrapped titles; the zero-height dummy keeps a real item
	// after the placement so ImGui has no pending cursor move.
	if rowHeight > 32 {
		ui.Place(ui.Vec{X: pos.X, Y: pos.Y + rowHeight})
		ui.Space(0)
	}
	return changed
}

// imguiSubtaskStatusCombo draws the status picker used by subtask rows. The
// id is scoped by the caller's PushID, so each row has its own popup.
func imguiSubtaskStatusCombo(id string, status *tasks.Status, width float32) bool {
	if !ui.Combo(id, statusText(*status), width) {
		return false
	}
	changed := false
	for _, option := range tasks.Statuses {
		if imguiTaskDialogOption(string(option), statusText(option), *status == option) {
			if *status != option {
				*status = option
				changed = true
			}
		}
	}
	ui.EndCombo()
	return changed
}

func imguiTaskCategoryCombo(a *app, id *string, width float32) {
	if ui.Combo("category", a.categoryText(*id), width) {
		if imguiTaskDialogOption("uncategorized", a.categoryText(""), *id == "") {
			*id = ""
		}
		for _, c := range a.state.Categories {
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

// imguiTaskDialogSubtask draws one read-only subtask line: the item title
// and its status tag, without a checkbox. schedule is the optional deadline
// and reminder summary shown under the title.
func imguiTaskDialogSubtask(title string, status tasks.Status, schedule string) {
	pos := ui.Cursor()
	const rowHeight = float32(24)
	ink := ui.TextColor
	switch status {
	case tasks.Done, tasks.Canceled:
		ink = ui.MutedInk
	case tasks.Active:
		ink = ui.AccentText
	}
	width := max(1, ui.Available().X)
	// Right-align the status tag: its pill width follows the label length.
	label := statusText(status)
	tagWidth := min(float32(18+utf8.RuneCountInString(label)*epSmallFontSize), width/2)
	ui.TextAt(ui.Vec{X: pos.X, Y: pos.Y - 1}, ui.Vec{X: pos.X + width - tagWidth - 6, Y: pos.Y + rowHeight - 1}, title, ink, 14, 0)
	imguiBoardStatusTag(imguiBoardRect{pos.X + width - tagWidth, pos.Y, tagWidth, rowHeight}, status)
	ui.Space(rowHeight)
	if schedule != "" {
		ui.TextAt(ui.Vec{X: pos.X, Y: pos.Y + rowHeight - 2}, ui.Vec{X: pos.X + width, Y: pos.Y + rowHeight + 16}, schedule, ui.MutedInk, epSmallFontSize, 0)
		ui.Space(18)
	}
}

func imguiTaskDialogColorOption(c tasks.Color, selected bool) bool {
	pos := ui.Cursor()
	pressed := imguiTaskDialogOption(c.ID, imguiTaskSwatchPadding+colorText(c), selected)
	imguiTaskDialogSwatch(ui.Vec{X: pos.X + 3, Y: pos.Y + 1}, c.RGB)
	return pressed
}

func imguiTaskDialogTime(row tasks.Occurrence) string {
	if row.Day == "" {
		return tr("task.details.unscheduled")
	}
	if row.Task.Clock != "" {
		return string(row.Day) + "  " + row.Task.Clock
	}
	return string(row.Day)
}

// taskCommitDay returns the occurrence date that the editor should select and
// show after saving next. It mirrors the original board-aware date choice so
// subtask progress and a changed status are applied to the same occurrence.
func (v *imguiView) taskCommitDay(next, original tasks.Task, keep tasks.Ref) tasks.Day {
	day := next.Start
	if !next.Repeats() {
		return day
	}
	a := v.a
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
	return day
}

func timelinePageAfterSave(next tasks.Task, occurrenceDay, from, to tasks.Day) tasks.Day {
	if next.Start == "" && next.Deadline == "" {
		return ""
	}
	if next.Repeats() {
		if occurrenceDay < from || occurrenceDay > to {
			return occurrenceDay
		}
		return ""
	}
	start, end := next.Start, next.Deadline
	if start == "" {
		start = end
	}
	if end == "" || end < start {
		end = start
	}
	if start <= to && end >= from {
		return ""
	}
	if next.Start != "" {
		return next.Start
	}
	return next.Deadline
}

func (v *imguiView) taskEditor(row tasks.Occurrence) {
	original := row.Task
	titleKey := "task.editor.title.new"
	if original.ID != "" {
		titleKey = "task.editor.title.edit"
		if original.Repeats() {
			titleKey = "task.editor.title.editSeries"
		}
	} else if v.mode == imguiSchedule || v.mode == imguiRepeating {
		titleKey = "task.editor.title.newSeries"
	}
	draft := original
	// Child schedule dialogs edit this draft's subtask elements in place. Give
	// them private storage so canceling the parent editor cannot mutate state.
	draft.Subtasks = cloneSubtaskDefinitions(original.Subtasks)
	if v.a.state.CategoryName(draft.CategoryID) == tasks.DefaultCategoryName {
		draft.CategoryID = ""
	}
	draft.ColorID = v.a.state.Color(draft.ColorID).ID
	start, until := string(original.Start), string(original.Repeat.Until)
	deadline, deadlineClock := string(original.Deadline), original.DeadlineClock
	bounded := original.Repeat.Until != ""
	// The end date has no stored calendar flag of its own; it follows the
	// start date, which is the date the range is anchored to.
	untilLunar := original.LunarStart
	every := strconv.Itoa(max(1, original.Repeat.Every))
	reminder := newTaskReminderDraft(original)
	reminder.syncDeadline(original)
	policies := newTaskReminderPolicyDraft(original, v.a.state.Settings)
	var weekdays [7]bool
	for i := range weekdays {
		weekdays[i] = original.Repeat.Weekdays&(1<<i) != 0
	}
	repeatOptions := [...]struct {
		unit                tasks.RepeatUnit
		labelKey, suffixKey string
	}{
		{tasks.NoRepeat, "task.repeat.none", ""},
		{tasks.Daily, "task.repeat.daily", "task.repeat.days"},
		{tasks.Weekly, "task.repeat.weekly", "task.repeat.weeks"},
		{tasks.Monthly, "task.repeat.monthly", "task.repeat.months"},
		{tasks.Yearly, "task.repeat.yearly", "task.repeat.years"},
	}
	repeat := 0
	for i, option := range repeatOptions {
		if option.unit == original.Repeat.Unit {
			repeat = i
			break
		}
	}
	originalStatus := row.StoredStatus()
	if originalStatus == "" {
		originalStatus = tasks.Pending
	}
	status := originalStatus
	changedStatus := func() bool { return status != originalStatus }
	// Subtask statuses in the editor mirror the occurrence being edited. Only
	// items the user changes are written back after saving, so unchanged
	// statuses of other occurrences are never copied to a new date. Keys are
	// subtask IDs; new subtasks get IDs when the definitions dialog is
	// confirmed.
	subtaskStatus := make(map[string]tasks.Status, len(draft.Subtasks))
	touched := make(map[string]bool, len(draft.Subtasks))
	if original.ID != "" {
		for _, item := range draft.Subtasks {
			if item.ID != "" {
				subtaskStatus[item.ID] = row.SubtaskStatus(item)
			}
		}
	}

	// The editor is a draft: every edit stays local until Save. Compare the
	// current form with its opening values so closing with unsaved edits can
	// ask before discarding them.
	subtaskSignature := func(items []tasks.Subtask) string {
		var b strings.Builder
		for _, item := range items {
			b.WriteString(item.ID)
			b.WriteByte(':')
			b.WriteString(item.Title)
			b.WriteByte(':')
			b.WriteString(string(subtaskStatus[item.ID]))
			b.WriteByte(':')
			fmt.Fprintf(&b, "%q/%q/%q/%q/%#v", item.Start, item.Clock, item.Deadline, item.DeadlineClock, item.Reminder)
			b.WriteByte('\n')
		}
		return b.String()
	}
	formSnapshot := func() string {
		var b strings.Builder
		for _, v := range []any{
			draft.Title, draft.CategoryID, draft.ColorID, draft.Notes, start, draft.Clock, deadline, deadlineClock,
			draft.LunarStart, draft.LunarDeadline, repeat, bounded, every, until, untilLunar, weekdays,
			reminder.enabled, reminder.mode, reminder.clock, reminder.lead, reminder.delivery,
			policies.overdueMode, policies.desktop, policies.dingtalk, policies.offsets,
			subtaskSignature(draft.Subtasks), status, draft.Pinned,
		} {
			fmt.Fprintf(&b, "%#v;", v)
		}
		return b.String()
	}
	initialForm := formSnapshot()

	keep := v.selected
	commit := func(next tasks.Task) {
		// PutTask validates dates, time and the schedule, and retains history on surviving dates.
		// Pass the chosen status for this occurrence. For a one-off task the
		// store keeps the restored previous status when the editor did not
		// change it; a new one-off task takes the chosen status directly.
		if !next.Repeats() && (changedStatus() || original.ID == "" || (status == originalStatus && originalStatus != tasks.Pending)) {
			next.Status = status
		} else {
			next.Status = ""
		}
		var saved tasks.Task
		if err := v.update(func(s *tasks.State) error {
			if err := s.PutTask(next); err != nil {
				return err
			}
			if next.ID == "" {
				saved = s.Tasks[len(s.Tasks)-1]
			} else {
				for _, item := range s.Tasks {
					if item.ID == next.ID {
						saved = item
						break
					}
				}
			}
			// A new task records progress on its start day. For an existing
			// repeating task prefer the occurrence that was open, so checkbox
			// edits never spill onto another date.
			day := row.Day
			if original.ID == "" {
				day = saved.Start
			} else if !saved.Repeats() {
				day = saved.Start
			} else if day == "" || saved.NextDate(day) != day {
				day = v.taskCommitDay(saved, original, keep)
			}
			if saved.Repeats() && (day == "" || saved.NextDate(day) != day) {
				return nil
			}
			ref := tasks.Ref{TaskID: saved.ID, Day: day}
			for _, item := range saved.Subtasks {
				if item.ID == "" || !touched[item.ID] {
					continue
				}
				if err := s.SetSubtaskStatus(ref, item.ID, subtaskStatus[item.ID]); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			v.warn(trError(err))
			return
		}
		next = saved
		day := v.taskCommitDay(next, original, keep)
		if changedStatus() && (next.Repeats() || original.Repeats()) {
			// Status changes are per occurrence. A new recurring task uses its
			// first date; an existing one uses the occurrence that was open or
			// the date now shown for the series.
			statusDay := row.Day
			if original.ID == "" {
				statusDay = next.Start
			}
			ref := tasks.Ref{TaskID: next.ID, Day: statusDay}
			valid := statusDay != "" && (!next.Repeats() && next.Start == statusDay || next.Repeats() && next.NextDate(statusDay) == statusDay)
			if !valid && next.Repeats() {
				statusDay = day
				ref = tasks.Ref{TaskID: next.ID, Day: statusDay}
				valid = statusDay != "" && next.NextDate(statusDay) == statusDay
			}
			if valid {
				if err := v.update(func(s *tasks.State) error { return s.SetStatus(ref, status) }); err != nil {
					v.warn(trError(err))
					return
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
		case v.mode == imguiTimeline:
			// Keep the timeline visible when the saved task still belongs to the
			// displayed range; otherwise reveal its new date or use the checklist
			// for an undated task. A recurring task's anchor is not its visible
			// occurrence, so non-date edits use the committed occurrence day.
			from, to := v.timelineRange()
			if next.Start == "" && next.Deadline == "" {
				v.setBoardMode(imguiChecklist)
			} else if page := timelinePageAfterSave(next, day, from, to); page != "" {
				v.setTimelinePage(page)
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
		v.notice(tr("task.saved"))
	}
	save := func() {
		// Manual date and time entry is checked here so the message points at
		// the exact field instead of a generic save failure.
		for _, field := range [...]struct {
			labelKey, value string
			isClock         bool
		}{
			{"task.field.startDate", start, false},
			{"task.field.time", draft.Clock, true},
			{"task.field.deadlineDate", deadline, false},
			{"task.field.deadlineTime", deadlineClock, true},
			{"task.repeat.endDate", until, false},
		} {
			problem := dateProblem
			if field.isClock {
				problem = clockProblem
			}
			if message := problem(field.value); message != "" {
				v.warn(tr("task.editor.invalidField", tr(field.labelKey), message))
				return
			}
		}
		next := draft
		next.Start = tasks.Day(strings.TrimSpace(start))
		next.Clock = strings.TrimSpace(next.Clock)
		next.Deadline = tasks.Day(strings.TrimSpace(deadline))
		next.DeadlineClock = strings.TrimSpace(deadlineClock)
		// A cleared field has no calendar to remember.
		next.LunarStart = next.LunarStart && next.Start != ""
		next.LunarDeadline = next.LunarDeadline && next.Deadline != ""
		next.Repeat = tasks.Repeat{Unit: repeatOptions[repeat].unit}
		if next.Repeats() {
			next.Deadline, next.DeadlineClock = "", ""
			next.LunarDeadline = false
		}
		if next.Repeats() {
			interval, err := strconv.Atoi(strings.TrimSpace(every))
			if err != nil {
				v.warn(tr("task.validation.repeatInterval"))
				return
			}
			next.Repeat.Every = interval
			if bounded {
				end := strings.TrimSpace(until)
				if end == "" {
					v.warn(tr("task.validation.endDateRequired"))
					return
				}
				last, valid := tasks.ParseDay(end)
				first, _ := tasks.ParseDay(string(next.Start))
				if !valid || last < first {
					v.warn(tr("task.validation.invalidEndDate", imguiTaskDateFormat))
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
			v.warn(trError(err))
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
		next.OverdueReminder, next.AdvanceReminder = policies.options(next.Deadline)
		if original.Repeats() && (original.Repeat != next.Repeat || original.Start != next.Start) {
			hasChecks := slices.ContainsFunc(original.Subtasks, func(item tasks.Subtask) bool { return len(item.Statuses) > 0 })
			if len(original.History) > 0 || hasChecks {
				v.confirm(tr("task.repeat.changeSeries"), tr("task.repeat.changeSeriesBody"), func() {
					commit(next)
				})
				return
			}
		}
		commit(next)
	}

	focusName := true
	v.openLocalized(titleKey, ui.Vec{X: 640, Y: 650}, func() {
		if ui.Child("task-form", imguiTaskDialogBodySize(), ui.ChildPadding) {
			if original.ID != "" && original.Repeats() {
				ui.Wrap(tr("task.editor.seriesScope", tr("board.action.status")), ui.TextMuted)
			}
			ui.Text(tr("task.field.title"), ui.TextRegular)
			if focusName {
				ui.FocusNext(false)
				focusName = false
			}
			ui.InputLines("title", &draft.Title, ui.Vec{Y: 30})
			ui.Wrap(tr("task.editor.titleHelp", tr("common.save")), ui.TextSmall)
			ui.Space(4)

			width := ui.Available().X
			ui.Text(tr("task.field.status"), ui.TextRegular)
			ui.SameLine()
			if ui.Combo("status", statusText(status), 136) {
				for _, option := range tasks.Statuses {
					if imguiTaskDialogOption(string(option), statusText(option), status == option) {
						status = option
					}
				}
				ui.EndCombo()
			}
			if original.ID != "" && original.Repeats() {
				ui.Wrap(tr("task.status.occurrenceScope"), ui.TextMuted)
			}
			ui.Space(4)
			ui.Text(tr("task.field.category"), ui.TextRegular)
			ui.SameLine()
			imguiTaskCategoryCombo(v.a, &draft.CategoryID, min(196, width*0.4))
			if width >= 400 {
				ui.SameLine()
			}
			ui.Text(tr("task.field.color"), ui.TextRegular)
			ui.SameLine()
			v.drawTaskColorPicker(&draft.ColorID, max(1, ui.Available().X))

			imguiTaskDialogCheck("task-pinned", tr("task.field.pinned"), &draft.Pinned, max(1, width))
			ui.Wrap(tr("task.field.pinnedHelp"), ui.TextSmall)
			ui.Space(4)

			ui.Text(tr("task.field.startDate"), ui.TextRegular)
			ui.SameLine()
			v.imguiDateField("start", &start, 136, "task-start-picker", tr("datePicker.title.start"), v.a.today, &draft.LunarStart, true)
			if width >= 600 {
				ui.SameLine()
			}
			ui.Text(tr("task.field.time"), ui.TextRegular)
			ui.SameLine()
			hour, minute := clockOf(draft.Clock, 9, 0)
			v.imguiClockField("clock", "task-clock-picker", &draft.Clock, 82, hour, minute)
			dateHelpKey := "task.editor.dateHelp"
			switch {
			case v.mode == imguiSchedule:
				dateHelpKey = "task.editor.scheduleDateHelp"
			case repeatOptions[repeat].unit != tasks.NoRepeat:
				dateHelpKey = "task.editor.repeatingDateHelp"
			}
			ui.Wrap(tr(dateHelpKey, imguiTaskDateFormat, imguiTaskTimeFormat), ui.TextMuted)
			if lunar := lunarValueText(start); draft.LunarStart && lunar != "" {
				ui.Wrap(tr("task.editor.lunarDateHint", lunar), ui.TextMuted)
			}
			ui.Space(4)

			// A deadline only makes sense for a one-off task. The fields stay
			// visible for a repeating series but are disabled and cleared.
			repeating := repeatOptions[repeat].unit != tasks.NoRepeat
			ui.Text(tr("task.field.deadlineDate"), ui.TextRegular)
			ui.SameLine()
			ui.Disabled(repeating)
			ui.Input("deadline", &deadline, ui.Vec{X: 136}, 0)
			ui.SameLine()
			if ui.Button(tr("common.today")+"###task-deadline-today", 56, ui.Plain) {
				deadline = string(v.a.today)
			}
			ui.Tip(tr("task.editor.setDeadlineToday"))
			ui.SameLine()
			if ui.Button(tr("datePicker.choose")+"###task-deadline-picker", 96, ui.Plain) {
				v.chooseDate(tr("datePicker.title.deadline"), deadline, v.a.today, &draft.LunarDeadline, func(day tasks.Day) { deadline = string(day) })
			}
			ui.Text(tr("task.field.deadlineTime"), ui.TextRegular)
			ui.SameLine()
			deadlineHour, deadlineMinute := clockOf(deadlineClock, 18, 0)
			v.imguiClockField("deadline-clock", "task-deadline-clock-picker", &deadlineClock, 82, deadlineHour, deadlineMinute)
			ui.EndDisabled()
			deadlineHelpKey := "task.editor.deadlineHelp"
			if repeating {
				deadlineHelpKey = "task.editor.repeatingDeadlineHelp"
			}
			ui.Wrap(tr(deadlineHelpKey), ui.TextMuted)
			if lunar := lunarValueText(deadline); draft.LunarDeadline && lunar != "" {
				ui.Wrap(tr("task.editor.lunarDateHint", lunar), ui.TextMuted)
			}
			reminder.syncDeadline(tasks.Task{Deadline: tasks.Day(strings.TrimSpace(deadline)), DeadlineClock: strings.TrimSpace(deadlineClock)})
			if repeating && reminder.enabled && reminder.mode == reminderModeDeadline {
				ui.Wrap(tr("task.editor.repeatingDeadlineReminderWarning"), ui.TextDanger)
			}
			ui.Space(4)
			v.drawTaskReminder(&reminder, tasks.Day(strings.TrimSpace(deadline)))
			v.drawTaskReminderPolicies(policies, tasks.Day(strings.TrimSpace(deadline)))
			ui.Space(4)

			ui.Text(tr("task.field.repeat"), ui.TextRegular)
			ui.SameLine()
			if ui.Combo("repeat", tr(repeatOptions[repeat].labelKey), 136) {
				for i, option := range repeatOptions {
					if imguiTaskDialogOption(string(option.unit), tr(option.labelKey), repeat == i) {
						repeat = i
					}
				}
				ui.EndCombo()
			}
			if repeatOptions[repeat].unit != tasks.NoRepeat {
				if width >= 400 {
					ui.SameLine()
				}
				ui.Text(tr("task.repeat.interval"), ui.TextRegular)
				ui.SameLine()
				ui.Input("every", &every, ui.Vec{X: 66}, 0)
				ui.SameLine()
				ui.Text(tr(repeatOptions[repeat].suffixKey), ui.TextRegular)
				if repeatOptions[repeat].unit == tasks.Weekly {
					ui.Wrap(tr("task.repeat.weeklyDays"), ui.TextRegular)
					const weekdayWidth, gap = 58, 8
					perLine := max(1, int((width+gap)/(weekdayWidth+gap)))
					for i := range weekdays {
						if i%perLine != 0 {
							ui.SameLine()
						}
						imguiTaskDialogCheck("repeat-weekday/"+strconv.Itoa(i), tr("task.repeat.weekday", shortWeekday(i)), &weekdays[i], weekdayWidth)
					}
				}
				v.drawRepeatValidity(width, start, &until, &bounded, &untilLunar)
			}
			ui.Space(4)
			ui.Text(tr("subtask.count", len(draft.Subtasks)), ui.TextRegular)
			ui.SameLine()
			parent := draft
			parent.Start = tasks.Day(strings.TrimSpace(start))
			parent.Clock = strings.TrimSpace(draft.Clock)
			parent.Deadline = tasks.Day(strings.TrimSpace(deadline))
			parent.DeadlineClock = strings.TrimSpace(deadlineClock)
			parent.Repeat = tasks.Repeat{Unit: repeatOptions[repeat].unit}
			parent.Reminder.Delivery = reminder.delivery
			if ui.Button(tr("subtask.editor.button")+"###edit-subtasks", 128, ui.Plain) {
				parent := draft
				parent.Start = tasks.Day(strings.TrimSpace(start))
				parent.Clock = strings.TrimSpace(draft.Clock)
				parent.Deadline = tasks.Day(strings.TrimSpace(deadline))
				parent.DeadlineClock = strings.TrimSpace(deadlineClock)
				parent.Repeat = tasks.Repeat{Unit: repeatOptions[repeat].unit}
				parent.Reminder.Delivery = reminder.delivery
				v.editSubtaskDefinitions(&draft, parent)
			}
			for i, item := range draft.Subtasks {
				if strings.TrimSpace(item.Title) == "" || item.ID == "" {
					continue
				}
				status := subtaskStatus[item.ID]
				if status == "" {
					status = tasks.Pending
				}
				ui.PushID("subtask-row/" + strconv.Itoa(i))
				if imguiTaskDialogSubtaskStatus(item.Title, &status) {
					subtaskStatus[item.ID] = status
					touched[item.ID] = true
				}
				repeating := repeatOptions[repeat].unit != tasks.NoRepeat
				ui.Space(2)
				if repeating {
					parent.Repeat.Unit = repeatOptions[repeat].unit
				}
				ui.Text(subtaskScheduleSummary(parent, item), ui.TextSmall)
				ui.SameLine()
				if ui.Button(tr("subtask.schedule.editButton")+"###subtask-schedule", 0, ui.Link) {
					v.editDraftSubtaskSchedule(&draft, item.ID, parent)
				}
				ui.Space(4)
				ui.PopID()
			}
			if len(draft.Subtasks) > 0 {
				ui.Wrap(tr("task.editor.subtaskProgressHint"), ui.TextSmall)
				ui.Wrap(tr("task.editor.subtaskScheduleHint"), ui.TextSmall)
			}
			ui.Space(4)
			ui.Text(tr("task.field.notes"), ui.TextRegular)
			ui.Input("notes", &draft.Notes, ui.Vec{Y: 112}, ui.InputMultiline|ui.InputWordWrap)
		}
		ui.EndChild()
		if v.taskDialogFooter(tr("common.cancel"), tr("common.save")) {
			save()
		}
	})
	v.setBeforeClose(func() bool {
		if formSnapshot() == initialForm {
			return true
		}
		v.confirmDiscard(func() { v.close() })
		return false
	})
}

func (v *imguiView) drawRepeatValidity(width float32, start string, until *string, bounded, lunar *bool) {
	unlimited, custom := tr("task.repeat.unlimited"), tr("task.repeat.dateRange")
	ui.Text(tr("task.repeat.validity"), ui.TextRegular)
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
		ui.Wrap(tr("task.repeat.unlimitedHelp"), ui.TextMuted)
		return
	}
	if width >= 560 {
		ui.SameLine()
	}
	ui.Text(tr("task.repeat.endDate"), ui.TextRegular)
	ui.SameLine()
	initial, ok := tasks.ParseDay(strings.TrimSpace(start))
	if !ok {
		initial = v.a.today
	}
	v.imguiDateField("until", until, 136, "task-end-picker", tr("datePicker.title.end"), initial, lunar, true)
	ui.Wrap(tr("task.repeat.dateRangeHelp"), ui.TextMuted)
	if text := lunarValueText(*until); *lunar && text != "" {
		ui.Wrap(tr("task.editor.lunarDateHint", text), ui.TextMuted)
	}
}

func (v *imguiView) taskViewer(row tasks.Occurrence) {
	t := row.Task
	// The read-only name field shows the stored line breaks on Windows.
	title, notes := strings.ReplaceAll(t.Title, "\n", "\r\n"), strings.ReplaceAll(t.Notes, "\r\n", "\n")
	repeat, series := tr("task.repeat.none"), ""
	if t.Repeats() {
		repeat = repeatText(t)
		if t.Repeat.Unit == tasks.Weekly {
			var days []string
			for i := range 7 {
				if t.Repeat.Weekdays&(1<<i) != 0 {
					days = append(days, shortWeekday(i))
				}
			}
			if len(days) == 0 {
				days = append(days, shortWeekday(tasks.WeekdayIndex(t.Start.CalendarTime())))
			}
			repeat = tr("task.details.weeklyRepeat", repeat, strings.Join(days, tr("task.details.weekdaySeparator")))
		}
		series = tr("task.details.seriesUnlimited", t.Start)
		if t.Repeat.Until != "" {
			series = tr("task.details.seriesRange", t.Start, t.Repeat.Until)
		}
	}
	reminder := reminderLabel(row)

	height := float32(484)
	if n := len(t.Subtasks); n > 0 {
		// The detail lists every subtask, so the dialog grows with the list
		// until the body starts scrolling instead. The summary line sits above
		// the list and the button to update progress sits below it. Subtasks
		// with a deadline or reminder add one summary line each.
		rows, scheduled := 0, 0
		for _, item := range t.Subtasks {
			rows++
			if item.Reminder.Enabled || t.Repeat.Unit == tasks.NoRepeat && item.Deadline != "" {
				scheduled++
			}
		}
		height += 80 + min(float32(rows)*24+float32(scheduled)*18, 240)
		if t.Repeats() {
			height += 22
		}
	}
	if t.Deadline != "" {
		height += 24
	}
	// The reminder summary lines are wrapped, so leave room for each one.
	if v.a.state.OverdueReminderEnabled(t) {
		height += 34
	}
	if v.a.state.AdvanceReminderEnabled(t) {
		height += 34
	}
	v.openModal(tr("task.details.title"), ui.Vec{X: 600, Y: height}, true, func() {
		if ui.Child("task-details", imguiTaskDialogBodySize(), ui.ChildPadding) {
			ui.Text(tr("task.field.title"), ui.TextMuted)
			ui.Input("title", &title, ui.Vec{}, ui.InputReadOnly)
			ui.Space(4)
			ui.Text(tr("task.details.status", statusText(row.Status)), ui.TextRegular)
			if t.Pinned {
				ui.Text(tr("task.details.pinned"), ui.TextRegular)
			}
			ui.Text(tr("task.details.time", imguiTaskDialogTime(row)), ui.TextRegular)
			ui.Wrap(tr("task.details.category", v.a.categoryText(t.CategoryID)), ui.TextRegular)
			color := v.a.state.Color(t.ColorID)
			ui.Text(tr("task.details.colorLabel"), ui.TextRegular)
			ui.SameLine()
			pos := ui.Cursor()
			ui.Wrap(imguiTaskSwatchPadding+colorText(color), ui.TextRegular)
			imguiTaskDialogSwatch(pos, color.RGB)
			ui.Wrap(tr("task.details.repeat", repeat), ui.TextRegular)
			if series != "" {
				ui.Wrap(series, ui.TextMuted)
			}
			if t.Deadline != "" {
				deadline := string(t.Deadline)
				if t.DeadlineClock != "" {
					deadline += "  " + t.DeadlineClock
				}
				if row.Status == tasks.Overdue {
					deadline = tr("task.details.overdue", deadline)
				}
				ui.Wrap(tr("task.details.deadline", deadline), ui.TextRegular)
			}
			ui.Text(tr("task.details.reminderTime", reminder), ui.TextRegular)
			if t.Reminder.Enabled {
				delivery := imguiTaskReminderDeliveryText(t.Reminder.Delivery)
				if t.Reminder.Delivery != tasks.ReminderDesktop && !v.a.state.Settings.Robot.Enabled {
					delivery = tr("reminder.settings.delivery.dingTalkDisabled", delivery)
				}
				ui.Wrap(tr("task.details.delivery", delivery), ui.TextRegular)
			}
			if alert := deadlineAlertText(t); alert != "" {
				ui.Text(tr("task.details.deadlineAlert", alert), ui.TextRegular)
			}
			if v.a.state.OverdueReminderEnabled(t) {
				o := v.a.state.OverdueOptionsFor(t)
				ui.Wrap(tr("task.details.overdueRepeat", reminderIntervalText(o.DesktopMinutes),
					reminderIntervalText(o.DingTalkMinutes)), ui.TextRegular)
			}
			if v.a.state.AdvanceReminderEnabled(t) {
				a := v.a.state.AdvanceOptionsFor(t)
				ui.Wrap(tr("task.details.advanceReminder", advanceLeadSummary(a.Offsets)), ui.TextRegular)
			}
			if current, ok := v.a.state.Occurrence(row.Ref(), time.Now()); ok && len(current.Task.Subtasks) > 0 {
				done, total := current.SubtaskProgress()
				ui.Text(tr("subtask.summaryProgress", done, total), ui.TextRegular)
				for _, item := range current.Task.Subtasks {
					schedule := subtaskOccurrenceScheduleSummary(current, item)
					if schedule == tr("subtask.schedule.none") {
						schedule = ""
					}
					imguiTaskDialogSubtask(item.Title, current.SubtaskStatus(item), schedule)
				}
				if current.Task.Repeats() {
					ui.Wrap(tr("subtask.checklist.occurrenceScope", current.Day), ui.TextMuted)
				}
				if ui.Button(tr("subtask.checklist.button")+"###check-subtasks", 0, ui.Plain) {
					v.subtaskChecklist(row.Ref())
				}
			}
			ui.Space(4)
			ui.Text(tr("task.field.notes"), ui.TextMuted)
			ui.Input("notes", &notes, ui.Vec{Y: max(120, ui.Available().Y-4)}, ui.InputReadOnly|ui.InputMultiline|ui.InputWordWrap)
		}
		ui.EndChild()
		v.taskDialogFooter(tr("common.close"), "")
	})
}

func (v *imguiView) statusEditor(row tasks.Occurrence) {
	status := row.StoredStatus()
	if status == "" {
		status = tasks.Pending
	}
	original := status
	v.open(tr("task.status.title"), ui.Vec{X: 444, Y: 270}, func() {
		if ui.Child("status-form", imguiTaskDialogBodySize(), ui.ChildPadding) {
			ui.Wrap(row.Task.Title, ui.TextTitle)
			ui.Text(imguiTaskDialogTime(row), ui.TextMuted)
			if row.Task.Repeats() {
				ui.Wrap(tr("task.status.occurrenceScope"), ui.TextMuted)
			}
			ui.Text(tr("task.field.status"), ui.TextRegular)
			if ui.Combo("status", statusText(status), min(240, ui.Available().X)) {
				for _, option := range tasks.Statuses {
					if imguiTaskDialogOption(string(option), statusText(option), status == option) {
						status = option
					}
				}
				ui.EndCombo()
			}
		}
		ui.EndChild()
		if v.taskDialogFooter(tr("common.cancel"), tr("common.save")) && v.changeStatus(row, status) {
			v.close()
		}
	})
	v.setBeforeClose(func() bool {
		if status == original {
			return true
		}
		v.confirmDiscard(func() { v.close() })
		return false
	})
}

func (v *imguiView) moveTask(row tasks.Occurrence) {
	task := row.Task
	category := task.CategoryID
	v.open(tr("task.move.title"), ui.Vec{X: 460, Y: 292}, func() {
		if ui.Child("move-task", imguiTaskDialogBodySize(), ui.ChildPadding) {
			ui.Wrap(task.Title, ui.TextRegular)
			ui.Space(4)
			ui.Text(tr("task.move.destination"), ui.TextRegular)
			imguiTaskCategoryCombo(v.a, &category, ui.Available().X)
			if task.Repeats() {
				ui.Wrap(tr("task.move.seriesScope"), ui.TextSmall)
			}
		}
		ui.EndChild()
		if v.taskDialogFooter(tr("common.cancel"), tr("task.move.button")) && v.moveTaskToCategory(row.Ref(), category) {
			v.close()
		}
	})
}

func (v *imguiView) moveTaskToCategory(ref tasks.Ref, categoryID string) bool {
	row, ok := v.a.state.Occurrence(ref, time.Now())
	if !ok {
		v.warn(tr("task.notFound"))
		return false
	}
	if row.Task.CategoryID == categoryID {
		return true
	}
	if err := v.update(func(s *tasks.State) error { return s.MoveTask(ref.TaskID, categoryID) }); err != nil {
		v.warn(trError(err))
		return false
	}
	// Follow the moved task under a single-category filter, but keep an
	// explicit multi-category selection intact.
	if ids := v.filter.CategoryIDs; len(ids) == 1 && ids[0] != categoryID {
		ids[0] = categoryID
		v.boardChanged()
	}
	v.selected = ref
	v.notice(tr("task.move.moved", v.a.categoryText(categoryID)))
	return true
}

func (v *imguiView) deleteTask(row tasks.Occurrence) {
	body := tr("task.delete.task", row.Task.Title)
	if row.Task.Repeats() {
		body = tr("task.delete.series", row.Task.Title, statusText(tasks.Canceled))
	}
	v.confirm(tr("task.delete.title"), body, func() {
		if err := v.update(func(s *tasks.State) error { return s.DeleteTask(row.Task.ID) }); err != nil {
			v.warn(trError(err))
			return
		}
		v.refresh(tasks.Ref{})
		v.notice(tr("task.delete.deleted"))
	})
}

func (v *imguiView) categoryEditor() {
	var selectedID, name string
	focusName := true
	changed := func() {
		v.refresh(tasks.Ref{})
		v.notice(tr("task.category.updated"))
	}
	save := func(id string) {
		if err := v.update(func(s *tasks.State) error { return s.PutCategory(id, name) }); err != nil {
			v.warn(trError(err))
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
		body := tr("task.category.deleteBody", v.a.categoryText(id), v.a.categoryText(""))
		v.confirm(tr("task.category.deleteTitle"), body, func() {
			if err := v.update(func(s *tasks.State) error { return s.DeleteCategory(id) }); err != nil {
				v.warn(trError(err))
				return
			}
			selectedID, name = "", ""
			changed()
		})
	}

	v.open(tr("task.category.manage"), ui.Vec{X: 550, Y: 332}, func() {
		body := imguiTaskDialogBodySize()
		list := ui.Vec{X: min(180, ui.Available().X*0.37), Y: body.Y}
		if ui.Child("categories", list, ui.ChildBorder|ui.ChildPadding|ui.ChildHorizontal) {
			ui.Text(tr("task.category.existing"), ui.TextTitle)
			if imguiTaskDialogOption("uncategorized", v.a.categoryText(""), selectedID == "") {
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
			ui.Text(tr("task.category.name"), ui.TextRegular)
			if focusName {
				ui.FocusNext(false)
				focusName = false
			}
			submit := ui.InputSubmit("category-name", &name, ui.Vec{})
			ui.Space(4)
			if ui.Button(tr("task.category.add")+"###category-add", 72, ui.Primary) || submit {
				save("")
			}
			ui.SameLine()
			ui.Disabled(selectedID == "")
			if ui.Button(tr("task.category.rename")+"###category-rename", 78, ui.Plain) {
				save(selectedID)
			}
			ui.SameLine()
			if ui.Button(tr("task.manage.delete")+"###category-delete", 76, ui.Danger) {
				remove(selectedID)
			}
			ui.EndDisabled()
			ui.Wrap(tr("task.category.deleteHelp", v.a.categoryText("")), ui.TextMuted)
		}
		ui.EndChild()
		v.taskDialogFooter(tr("common.close"), "")
	})
}

func (v *imguiView) colorEditor() {
	var selectedID, name string
	defaultRGB := v.a.state.Color(tasks.DefaultColorID).RGB
	picked := defaultRGB
	var field rgbField
	focusName := true
	selectColor := func(c tasks.Color) {
		picked = c.RGB
		if c.ID == "" {
			picked = defaultRGB
		}
		selectedID, name = c.ID, c.Label
		field = rgbField{}
	}
	changed := func() {
		v.refresh(tasks.Ref{})
		v.notice(tr("task.color.updated"))
	}
	remove := func(id string) {
		label := colorText(v.a.state.Color(id))
		fallback := colorText(v.a.state.Color(tasks.DefaultColorID))
		v.confirm(tr("task.color.deleteTitle"), tr("task.color.deleteBody", label, fallback), func() {
			if err := v.update(func(s *tasks.State) error { return s.DeleteCustomColor(id) }); err != nil {
				v.warn(trError(err))
				return
			}
			selectColor(tasks.Color{})
			changed()
		})
	}

	v.open(tr("task.color.manage"), ui.Vec{X: 620, Y: 552}, func() {
		body := imguiTaskDialogBodySize()
		list := ui.Vec{X: min(206, ui.Available().X*0.38), Y: body.Y}
		if ui.Child("custom-colors", list, ui.ChildBorder|ui.ChildPadding|ui.ChildHorizontal) {
			ui.Text(tr("task.color.custom"), ui.TextTitle)
			if imguiTaskDialogOption("new", tr("task.color.createEntry"), selectedID == "") {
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
			ui.Text(tr("task.color.name"), ui.TextRegular)
			if focusName {
				ui.FocusNext(false)
				focusName = false
			}
			ui.Input("color-name", &name, ui.Vec{}, 0)
			ui.Wrap(tr("task.color.value", "#RRGGBB"), ui.TextRegular)
			reset, label := defaultRGB, "color.picker.default"
			if selectedID != "" {
				reset, label = v.a.state.Color(selectedID).RGB, "color.picker.original"
			}
			if change, rgb := field.draw("task-color-rgb", picked, reset, tr(label), ui.Available().X); change != colorUnchanged {
				picked = rgb
			}
			if field.invalid {
				ui.Wrap(tr("validation.color.hex"), ui.TextDanger)
			}
			if selectedID != "" && ui.Button(tr("task.manage.delete")+"###color-delete", 84, ui.Danger) {
				remove(selectedID)
			}
		}
		ui.EndChild()
		saveLabelKey := "task.color.add"
		if selectedID != "" {
			saveLabelKey = "task.color.saveChanges"
		}
		if v.taskDialogFooter(tr("common.close"), tr(saveLabelKey)) && !field.invalid {
			var nextID string
			if err := v.update(func(s *tasks.State) error {
				var putErr error
				nextID, putErr = s.PutCustomColor(selectedID, name, picked)
				return putErr
			}); err != nil {
				v.warn(trError(err))
				return
			}
			selectColor(v.a.state.Color(nextID))
			changed()
		}
	})
}
