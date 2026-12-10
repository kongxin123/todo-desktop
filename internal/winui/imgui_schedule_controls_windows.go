//go:build cgo

package winui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

func (v *imguiView) drawScheduleControls(r imguiBoardRect) {
	const dateWidth, daysWidth, quickWidth, gap = 156, 108, 56, 8
	ui.Place(r.start())
	if ui.Button("开始 "+string(v.scheduleStart)+"…###schedule-start", dateWidth, ui.Plain) {
		v.chooseScheduleStart()
	}
	ui.Tip("选择开始日期")
	ui.SameLine()
	if ui.Button(fmt.Sprintf("显示 %d 天…###schedule-days", v.a.state.Settings.ScheduleDays), daysWidth, ui.Plain) {
		v.editScheduleDays()
	}

	quickX := r.x + r.w - 3*quickWidth - 2*gap
	helpX := r.x + dateWidth + daysWidth + 3*gap
	if quickX-helpX >= 180 {
		imguiBoardRect{helpX, r.y, quickX - helpX - gap, r.h}.text("显示有任务时间或固定提醒时间的周期任务", ui.MutedInk, epSmallFontSize, 0)
	}
	for i, label := range [...]string{"今天", "明天", "后天"} {
		day := v.a.today.Add(i)
		ui.Place(imguiBoardPoint(quickX+float32(i)*(quickWidth+gap), r.y))
		ui.Disabled(day == "")
		if ui.Button(label, quickWidth, ui.Plain) {
			v.setSchedulePage(day)
		}
		ui.EndDisabled()
	}
}

func (v *imguiView) editScheduleDays() {
	draft := strconv.Itoa(v.a.state.Settings.ScheduleDays)
	invalid, focus := false, true
	v.open("周期日程显示天数", ui.Vec{X: 392, Y: 222}, func() {
		var enter bool
		if ui.Child("schedule-days-fields", ui.Vec{Y: max(1, ui.Available().Y-52)}, 0) {
			ui.Text(fmt.Sprintf("显示天数（1–%d）", tasks.MaxScheduleDays), ui.TextRegular)
			if focus {
				ui.FocusNext(true)
				focus = false
			}
			enter = ui.InputActive() && ui.KeyPressed(ui.Enter)
			if ui.Input("schedule-days", &draft, ui.Vec{X: 128}, 0) {
				invalid = false
			}
			if invalid {
				ui.Text(fmt.Sprintf("请输入 1–%d 之间的整数。", tasks.MaxScheduleDays), ui.TextDanger)
			} else {
				ui.Text("保存后，下次打开仍使用此天数。", ui.TextSmall)
			}
		}
		ui.EndChild()
		if v.scheduleDialogApply() || enter {
			days, err := strconv.Atoi(strings.TrimSpace(draft))
			if err != nil || days < 1 || days > tasks.MaxScheduleDays {
				invalid = true
				return
			}
			if days != v.a.state.Settings.ScheduleDays {
				if err := v.update(func(s *tasks.State) error { s.Settings.ScheduleDays = days; return nil }); err != nil {
					v.warn(err.Error())
					return
				}
				if !v.scheduleIncludes(v.a.day) {
					v.setSchedulePage(v.scheduleStart)
				}
			}
			v.close()
		}
	})
}

func (v *imguiView) chooseScheduleStart() {
	v.chooseDate("选择开始日期", string(v.scheduleStart), v.a.today, v.setSchedulePage)
}

// Choose a date without altering the calling form or schedule until confirmed.
func (v *imguiView) chooseDate(title, draft string, fallback tasks.Day, apply func(tasks.Day)) {
	initial, ok := tasks.ParseDay(strings.TrimSpace(draft))
	if !ok {
		initial = fallback
	}
	month := imguiBoardMonthStart(initial)
	invalid := false
	v.open(title, ui.Vec{X: 392, Y: 454}, func() {
		var enter bool
		if ui.Child("date-fields", ui.Vec{Y: max(1, ui.Available().Y-52)}, 0) {
			ui.Text("日期（YYYY-MM-DD）", ui.TextRegular)
			enter = ui.InputActive() && ui.KeyPressed(ui.Enter)
			if ui.Input("picker-date", &draft, ui.Vec{X: max(120, ui.Available().X-72)}, 0) {
				invalid = false
				if day, ok := tasks.ParseDay(strings.TrimSpace(draft)); ok {
					month = imguiBoardMonthStart(day)
				}
			}
			ui.SameLine()
			if ui.Button("今天###picker-today", 64, ui.Plain) {
				draft, invalid = string(v.a.today), false
				month = imguiBoardMonthStart(v.a.today)
			}
			chosen, _ := tasks.ParseDay(strings.TrimSpace(draft))
			if day := drawMonthPicker(&month, chosen, v.a.today); day != "" {
				draft, invalid = string(day), false
			}
			if invalid {
				ui.Text("请输入有效日期，例如 2026-12-09。", ui.TextDanger)
			}
		}
		ui.EndChild()
		if v.scheduleDialogApply() || enter {
			day, ok := tasks.ParseDay(strings.TrimSpace(draft))
			if !ok {
				invalid = true
				return
			}
			v.close()
			apply(day)
		}
	})
}

func (v *imguiView) scheduleDialogApply() bool {
	p := ui.Cursor()
	p.X += max(0, ui.Available().X-184)
	ui.Place(p)
	cancel := ui.Button("取消", 88, ui.Plain)
	ui.SameLine()
	apply := ui.Button("确定", 88, ui.Primary)
	if cancel {
		v.close()
	}
	return apply
}

func drawMonthPicker(month *time.Time, chosen, today tasks.Day) tasks.Day {
	p, width := ui.Cursor(), ui.Available().X
	const navWidth = 64
	for _, nav := range [...]struct {
		label string
		step  int
		x     float32
	}{{"上个月", -1, p.X}, {"下个月", 1, p.X + width - navWidth}} {
		target := month.AddDate(0, nav.step, 0)
		ui.Place(imguiBoardPoint(nav.x, p.Y))
		ui.Disabled(tasks.DayOf(target) == "")
		if ui.Button(nav.label, navWidth, ui.Link) {
			*month = target
		}
		ui.EndDisabled()
	}
	imguiBoardRect{p.X + navWidth, p.Y, width - 2*navWidth, epControlHeight}.text(
		fmt.Sprintf("%d 年 %d 月", month.Year(), month.Month()), ui.Ink, epFontSize, .5)

	const weekHeight, cellHeight = 24, 28
	weekY, cellW := p.Y+epControlHeight+4, width/7
	for i, label := range weekLabels {
		imguiBoardRect{p.X + float32(i)*cellW, weekY, cellW, weekHeight}.text(label, ui.MutedInk, epSmallFontSize, .5)
	}
	var picked tasks.Day
	offset := tasks.WeekdayIndex(*month)
	for t := *month; t.Month() == month.Month(); t = t.AddDate(0, 0, 1) {
		day := tasks.DayOf(t)
		i := offset + t.Day() - 1
		cell := imguiBoardRect{p.X + float32(i%7)*cellW, weekY + weekHeight + float32(i/7)*cellHeight, cellW, cellHeight}
		ui.Place(cell.start())
		hit := ui.Hit("schedule-picker/"+string(day), cell.size())
		ink := ui.TextColor
		switch {
		case day == chosen:
			cell.inset(2, 2).box(ui.AccentFill, ui.NoColor, epRadius)
			ink = 0xffffff
		case hit.Hovered:
			cell.inset(2, 2).box(ui.AccentSoft, ui.NoColor, epRadius)
			ink = ui.AccentText
		case day == today:
			ink = ui.AccentText
		}
		cell.text(strconv.Itoa(t.Day()), ink, epFontSize, .5)
		if hit.Focused && hit.NavVisible {
			cell.inset(2, 2).box(ui.NoColor, ui.Accent, epRadius)
		}
		if hit.Pressed {
			picked = day
		}
	}
	ui.Space(2)
	return picked
}
