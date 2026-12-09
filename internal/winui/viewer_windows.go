package winui

import (
	"fmt"
	"strings"

	"todo-desktop/internal/tasks"
)

const esReadOnly = 0x0800

func (a *app) taskViewer(row tasks.Occurrence) {
	t := row.Task
	repeat, series := "不重复", ""
	if t.Repeats() {
		repeat = t.RepeatLabel()
		if t.Repeat.Unit == tasks.Weekly {
			var days []string
			for i, label := range weekLabels {
				if t.Repeat.Weekdays&(1<<i) != 0 {
					days = append(days, label)
				}
			}
			if len(days) == 0 {
				days = append(days, weekLabels[tasks.WeekdayIndex(t.Start.CalendarTime())])
			}
			repeat += " · 星期" + strings.Join(days, "、")
		}
		series = "起始日期：" + string(t.Start) + "    结束日期：不设截止"
		if t.Repeat.Until != "" {
			series = "起始日期：" + string(t.Start) + "    结束日期：" + string(t.Repeat.Until) + "（含当天）"
		}
	}
	reminderY := 227
	if series != "" {
		reminderY += 24
	}
	notesY := reminderY + 34
	buttonY := notesY + 126
	const width, valueX, right = 620, 112, 600
	d := a.openDialog("任务详情", width, buttonY+52, false)
	if d == nil {
		return
	}
	const titleID, notesID, colorID = 601, 602, 603
	label := func(caption string, y int) { d.label(caption, 20, y, 86, 24) }
	field := func(caption, value string, y int) {
		label(caption, y)
		d.label(value, valueX, y, right-valueX, 24)
	}
	label("任务名称", 21)
	d.edit(titleID, t.Title, valueX, 16, right-valueX, epControlHeight, esAutoHScroll|esReadOnly, 240)
	field("状态", row.Status.Label(), 59)
	field("所属分类", a.state.CategoryName(t.CategoryID), 92)
	label("颜色", 126)
	color := a.state.Color(t.ColorID)
	d.colorSwatch(colorID, valueX, 126, 18, 18)(color.RGB, true)
	d.label(color.Label, valueX+28, 126, right-valueX-28, 24)
	when := "未安排日期"
	if row.Day != "" {
		when = string(row.Day)
		if t.Clock != "" {
			when += "  " + t.Clock
		}
	}
	field("任务时间", when, 160)
	field("重复规则", repeat, 193)
	if series != "" {
		d.hint(series, valueX, 216, right-valueX, 22)
	}
	reminder := "未开启"
	if t.Reminder.Enabled {
		reminder = "到点提醒"
		if t.Reminder.LeadMinutes > 0 {
			reminder = fmt.Sprintf("提前 %d 分钟", t.Reminder.LeadMinutes)
		}
	}
	field("强制提醒", reminder, reminderY)
	label("备注", notesY+5)
	// The native multiline edit displays Windows line breaks and permits
	// selection and copy without allowing changes to the notes.
	notes := strings.ReplaceAll(strings.ReplaceAll(t.Notes, "\r\n", "\n"), "\n", "\r\n")
	d.edit(notesID, notes, valueX, notesY, right-valueX, 108, wsVScroll|esMultiline|esAutoVScroll|esReadOnly, 8000)
	closeButton := d.button(idOK, "关闭", right-94, buttonY, 94)
	d.onCommand = func(id, code int) {
		if id == idOK && code == 0 {
			d.close()
		}
	}
	d.show(closeButton, idOK)
}
