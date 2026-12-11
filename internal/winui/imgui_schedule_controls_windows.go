//go:build cgo

package winui

import (
	"slices"
	"strconv"
	"strings"
	"time"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

func (v *imguiView) drawScheduleControls(r imguiBoardRect) {
	const dateWidth, daysWidth, quickWidth, gap = 156, 128, 88, 8
	ui.Place(r.start())
	if ui.Button(tr("datePicker.schedule.start", v.scheduleStart)+"###schedule-start", dateWidth, ui.Plain) {
		v.chooseScheduleStart()
	}
	ui.Tip(tr("datePicker.title.scheduleStart"))
	ui.SameLine()
	if ui.Button(tr("datePicker.schedule.days", v.a.state.Settings.ScheduleDays)+"###schedule-days", daysWidth, ui.Plain) {
		v.editScheduleDays()
	}

	quickX := r.x + r.w - 3*quickWidth - 2*gap
	helpX := r.x + dateWidth + daysWidth + 3*gap
	if quickX-helpX >= 292 {
		imguiBoardRect{helpX, r.y, quickX - helpX - gap, r.h}.text(tr("datePicker.schedule.help"), ui.MutedInk, epSmallFontSize, 0)
	}
	for i, label := range [...]string{
		tr("common.today") + "###schedule-today",
		tr("datePicker.schedule.tomorrow") + "###schedule-tomorrow",
		tr("datePicker.schedule.inTwoDays") + "###schedule-in-two-days",
	} {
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
	v.open(tr("datePicker.schedule.daysTitle"), ui.Vec{X: 392, Y: 222}, func() {
		var enter bool
		if ui.Child("schedule-days-fields", ui.Vec{Y: max(1, ui.Available().Y-52)}, 0) {
			ui.Text(tr("datePicker.schedule.daysLabel", tasks.MaxScheduleDays), ui.TextRegular)
			if focus {
				ui.FocusNext(true)
				focus = false
			}
			enter = ui.InputActive() && ui.KeyPressed(ui.Enter)
			if ui.Input("schedule-days", &draft, ui.Vec{X: 128}, 0) {
				invalid = false
			}
			if invalid {
				ui.Wrap(tr("datePicker.schedule.invalidDays", tasks.MaxScheduleDays), ui.TextDanger)
			} else {
				ui.Wrap(tr("datePicker.schedule.daysHelp"), ui.TextSmall)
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
					v.warn(trError(err))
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
	// The schedule header has no stored calendar choice; start in solar.
	lunar := false
	v.chooseDate(tr("datePicker.title.scheduleStart"), string(v.scheduleStart), v.a.today, &lunar, v.setSchedulePage)
}

// Choose a date without altering the calling form or schedule until confirmed.
// The picker opens on the calendar chosen by lunar, and the solar/lunar switch
// inside it flips the grid; the caller receives the Gregorian day either way.
func (v *imguiView) chooseDate(title, draft string, fallback tasks.Day, lunar *bool, apply func(tasks.Day)) {
	initial, ok := tasks.ParseDay(strings.TrimSpace(draft))
	if !ok {
		initial = fallback
	}
	month := imguiBoardMonthStart(initial)
	lunarDate, _ := tasks.LunarOf(initial)
	if lunarDate.Year == 0 {
		lunarDate, _ = tasks.LunarOf(v.a.today)
	}
	wasLunar := *lunar
	invalid := false
	v.open(title, ui.Vec{X: 392, Y: 466}, func() {
		var enter bool
		if ui.Child("date-fields", ui.Vec{Y: max(1, ui.Available().Y-52)}, 0) {
			chosen, _ := tasks.ParseDay(strings.TrimSpace(draft))
			imguiDateLunarToggle("picker", lunar, ui.Available().X)
			if *lunar && !wasLunar {
				// Follow a date typed on the solar grid into the lunar grid.
				if l, ok := tasks.LunarOf(tasks.Day(strings.TrimSpace(draft))); ok {
					lunarDate = l
				}
			}
			wasLunar = *lunar
			if *lunar {
				// The typed field still stores YYYY-MM-DD; the lunar grid picks
				// the date, and the hint names the lunar day it maps to.
				ui.Text(tr("datePicker.lunarDateLabel"), ui.TextRegular)
				ui.SameLine()
				ui.Text(lunarValueText(draft), ui.TextRegular)
				ui.SameLine()
				if ui.Button(tr("common.today")+"###lunar-picker-today", 64, ui.Plain) {
					draft, invalid = string(v.a.today), false
					lunarDate, _ = tasks.LunarOf(v.a.today)
				}
				if day := drawLunarMonthPicker(&lunarDate, chosen, v.a.today); day != "" {
					draft, invalid = string(day), false
					lunarDate, _ = tasks.LunarOf(day)
				}
			} else {
				ui.Text(tr("datePicker.dateLabel", imguiTaskDateFormat), ui.TextRegular)
				enter = ui.InputActive() && ui.KeyPressed(ui.Enter)
				if ui.Input("picker-date", &draft, ui.Vec{X: max(120, ui.Available().X-72)}, 0) {
					invalid = false
					if day, ok := tasks.ParseDay(strings.TrimSpace(draft)); ok {
						month = imguiBoardMonthStart(day)
					}
				}
				ui.SameLine()
				if ui.Button(tr("common.today")+"###picker-today", 64, ui.Plain) {
					draft, invalid = string(v.a.today), false
					month = imguiBoardMonthStart(v.a.today)
				}
				if day := drawMonthPicker(&month, chosen, v.a.today); day != "" {
					draft, invalid = string(day), false
				}
			}
			if invalid {
				ui.Wrap(tr("datePicker.invalidDate", "2026-12-09"), ui.TextDanger)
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

// drawLunarMonthPicker draws one lunar month: the month name and its year
// above a grid of lunar days. Clicking a day returns its Gregorian date, so
// the caller never needs a separate lunar representation.
func drawLunarMonthPicker(lunar *tasks.LunarDate, chosen, today tasks.Day) tasks.Day {
	p, width := ui.Cursor(), ui.Available().X
	const navWidth = 100
	months := tasks.LunarMonths(lunar.Year)
	index := slices.Index(months, lunar.Month)
	if index < 0 {
		index = 0
	}
	for _, nav := range [...]struct {
		label string
		step  int
		x     float32
	}{
		{tr("datePicker.previousMonth") + "###lunar-previous-month", -1, p.X},
		{tr("datePicker.nextMonth") + "###lunar-next-month", 1, p.X + width - navWidth},
	} {
		ui.Place(imguiBoardPoint(nav.x, p.Y))
		year, target := lunar.Year, index+nav.step
		// Stepping past either end moves into the neighbouring lunar year.
		if target < 0 {
			year, target = year-1, len(tasks.LunarMonths(year-1))-1
		} else if target >= len(months) {
			year, target = year+1, 0
		}
		next := tasks.LunarMonths(year)
		ui.Disabled(target < 0 || target >= len(next))
		if ui.Button(nav.label, navWidth, ui.Link) && target >= 0 && target < len(next) {
			lunar.Year, lunar.Month = year, next[target]
			lunar.Day = min(lunar.Day, tasks.LunarMonthDays(lunar.Year, lunar.Month))
		}
		ui.EndDisabled()
	}
	heading := tr("datePicker.lunarHeading", tasks.LunarMonthName(lunar.Month), lunar.Year)
	imguiBoardRect{p.X + navWidth, p.Y, width - 2*navWidth, epControlHeight}.text(heading, ui.Ink, epFontSize, .5)

	const weekHeight, cellHeight = 24, 28
	weekY, cellW := p.Y+epControlHeight+4, width/7
	for i := range 7 {
		imguiBoardRect{p.X + float32(i)*cellW, weekY, cellW, weekHeight}.text(shortWeekday(i), ui.MutedInk, epSmallFontSize, .5)
	}
	days := tasks.LunarMonthDays(lunar.Year, lunar.Month)
	first, ok := (tasks.LunarDate{Year: lunar.Year, Month: lunar.Month, Day: 1}).SolarDay()
	if !ok || days == 0 {
		ui.Space(2)
		return ""
	}
	offset := tasks.WeekdayIndex(first.CalendarTime())
	var picked tasks.Day
	for d := 1; d <= days; d++ {
		solar, ok := (tasks.LunarDate{Year: lunar.Year, Month: lunar.Month, Day: d}).SolarDay()
		if !ok {
			continue
		}
		i := offset + d - 1
		cell := imguiBoardRect{p.X + float32(i%7)*cellW, weekY + weekHeight + float32(i/7)*cellHeight, cellW, cellHeight}
		ui.Place(cell.start())
		hit := ui.Hit("lunar-picker/"+string(solar), cell.size())
		ink := ui.TextColor
		switch {
		case solar == chosen:
			cell.inset(2, 2).box(ui.AccentFill, ui.NoColor, epRadius)
			ink = 0xffffff
		case hit.Hovered:
			cell.inset(2, 2).box(ui.AccentSoft, ui.NoColor, epRadius)
			ink = ui.AccentText
		case solar == today:
			ink = ui.AccentText
		}
		cell.text(tasks.LunarDayName(d), ink, epSmallFontSize, .5)
		if hit.Focused && hit.NavVisible {
			cell.inset(2, 2).box(ui.NoColor, ui.Accent, epRadius)
		}
		if hit.Pressed {
			picked = solar
		}
	}
	ui.Space(2)
	return picked
}

func (v *imguiView) scheduleDialogApply() bool {
	p := ui.Cursor()
	p.X += max(0, ui.Available().X-184)
	ui.Place(p)
	cancel := ui.Button(tr("common.cancel")+"###schedule-cancel", 88, ui.Plain)
	ui.SameLine()
	apply := ui.Button(tr("common.confirm")+"###schedule-confirm", 88, ui.Primary)
	if cancel {
		v.close()
	}
	return apply
}

func drawMonthPicker(month *time.Time, chosen, today tasks.Day) tasks.Day {
	p, width := ui.Cursor(), ui.Available().X
	const navWidth = 100
	for _, nav := range [...]struct {
		label string
		step  int
		x     float32
	}{
		{tr("datePicker.previousMonth") + "###picker-previous-month", -1, p.X},
		{tr("datePicker.nextMonth") + "###picker-next-month", 1, p.X + width - navWidth},
	} {
		target := month.AddDate(0, nav.step, 0)
		ui.Place(imguiBoardPoint(nav.x, p.Y))
		ui.Disabled(tasks.DayOf(target) == "")
		if ui.Button(nav.label, navWidth, ui.Link) {
			*month = target
		}
		ui.EndDisabled()
	}
	imguiBoardRect{p.X + navWidth, p.Y, width - 2*navWidth, epControlHeight}.text(monthText(*month), ui.Ink, epFontSize, .5)

	const weekHeight, cellHeight = 24, 28
	weekY, cellW := p.Y+epControlHeight+4, width/7
	for i := range 7 {
		imguiBoardRect{p.X + float32(i)*cellW, weekY, cellW, weekHeight}.text(shortWeekday(i), ui.MutedInk, epSmallFontSize, .5)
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
