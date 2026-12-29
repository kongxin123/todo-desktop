//go:build cgo

package winui

import (
	"strconv"
	"time"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

// The date picker shows a month grid with a weekday header and a summary of
// the selected date, so the weekday of the chosen date is always visible.
// The Gregorian grid retains lunar annotations without a separate calendar mode.
const (
	datePickerCardHeader = 34
	datePickerWeekdayRow = 24
	datePickerCellHeight = 40
	datePickerRows       = 6
	datePickerCardPad    = 8
	datePickerCardHeight = datePickerCardHeader + 4 + datePickerWeekdayRow + datePickerRows*datePickerCellHeight + 8
	datePickerNavButtonW = 28
	datePickerNavGap     = 2
)

type datePickerCell struct {
	day     tasks.Day
	inMonth bool
}

type datePickerState struct {
	selected   tasks.Day
	solarYear  int
	solarMonth time.Month
}

// datePickerRange keeps one anchor while the user browses months to pick the
// other endpoint. A third click starts a new range; the second click may be
// before the first and is normalized to chronological order.
type datePickerRange struct {
	from, to   tasks.Day
	pickingEnd bool
}

func (r *datePickerRange) pick(day tasks.Day) {
	if _, ok := tasks.ParseDay(string(day)); !ok {
		return
	}
	if !r.pickingEnd {
		r.from, r.to, r.pickingEnd = day, "", true
		return
	}
	r.to, r.pickingEnd = day, false
	if r.to < r.from {
		r.from, r.to = r.to, r.from
	}
}

func (r *datePickerRange) bounds(hover tasks.Day) (tasks.Day, tasks.Day) {
	from, to := r.from, r.to
	if r.pickingEnd {
		if _, ok := tasks.ParseDay(string(hover)); ok {
			to = hover
		} else {
			to = ""
		}
	}
	if from == "" {
		return "", ""
	}
	if to == "" {
		to = from
	}
	if to < from {
		from, to = to, from
	}
	return from, to
}

// showDay selects day and brings the Gregorian calendar to its month.
func (st *datePickerState) showDay(day tasks.Day) {
	st.selected = day
	if day == "" {
		return
	}
	y, m, _ := day.CalendarTime().Date()
	st.solarYear, st.solarMonth = y, m
}

// stepSolar moves the visible solar month by whole months or years. It
// returns false at the supported limits.
func (st *datePickerState) stepSolar(months, years int) bool {
	t := time.Date(st.solarYear, st.solarMonth, 1, 0, 0, 0, 0, time.UTC).AddDate(years, months, 0)
	if t.Year() < pickerFirstYear || t.Year() > pickerLastSolarYear {
		return false
	}
	st.solarYear, st.solarMonth = t.Year(), t.Month()
	return true
}

func (st *datePickerState) solarCanStep(months, years int) bool {
	probe := *st
	return probe.stepSolar(months, years)
}

func (st *datePickerState) title() string {
	return tr("datePicker.solarMonth", st.solarYear, tr("month."+strconv.Itoa(int(st.solarMonth))))
}

// datePickerSolarCells fills a 6×7 Monday-first grid for one solar month.
// Neighbouring months' days fill the remaining cells and stay clickable.
func datePickerSolarCells(year int, month time.Month) [datePickerRows * 7]datePickerCell {
	var cells [datePickerRows * 7]datePickerCell
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	start := first.AddDate(0, 0, -tasks.WeekdayIndex(first))
	for i := range cells {
		day := tasks.DayOf(start.AddDate(0, 0, i))
		if day == "" {
			continue
		}
		date := day.CalendarTime()
		cells[i] = datePickerCell{
			day:     day,
			inMonth: date.Year() == year && date.Month() == month,
		}
	}
	return cells
}

// drawDatePickerCalendar draws the month card, navigation header, weekday
// row and day grid. onPick is called with the solar date the user chose.
func (v *imguiView) drawDatePickerCalendar(card imguiBoardRect, st *datePickerState, onPick func(tasks.Day)) {
	v.drawDatePickerMonth(card, st, nil, onPick)
}

// A non-nil span turns the same single month into a linked range picker.
// Weekday headings are labels here, not shortcuts that could move the anchor.
func (v *imguiView) drawDatePickerMonth(card imguiBoardRect, st *datePickerState, span *datePickerRange, onPick func(tasks.Day)) {
	card.box(ui.Panel, ui.Divider, epRadius)
	innerX, innerW := card.x+datePickerCardPad, card.w-2*datePickerCardPad
	navY := card.y + 4
	// Invisible navigation targets with drawn glyphs: a text button's label
	// would show the ### suffix from the shared button helper.
	button := func(x float32, glyph, id, tip string, enabled bool, action func()) {
		ui.Place(imguiBoardPoint(x, navY))
		ui.Disabled(!enabled)
		hit := ui.Hit(id, ui.Vec{X: datePickerNavButtonW, Y: epControlHeight})
		ui.EndDisabled()
		if hit.Pressed && enabled {
			action()
		}
		ink := ui.TextColor
		switch {
		case !enabled:
			ink = ui.FaintInk
		case hit.Hovered:
			ink = ui.AccentText
		}
		if hit.Hovered && enabled {
			imguiBoardRect{x, navY, datePickerNavButtonW, epControlHeight}.box(ui.HoverFill, ui.NoColor, epRadius)
		}
		imguiBoardRect{x, navY, datePickerNavButtonW, epControlHeight}.text(glyph, ink, epTitleSize, .5)
		if hit.Focused && hit.NavVisible {
			imguiBoardRect{x, navY, datePickerNavButtonW, epControlHeight}.inset(1, 1).box(ui.NoColor, ui.Focus, epRadius)
		}
		ui.Tip(tip)
	}
	canPrevYear, canNextYear := st.solarCanStep(0, -1), st.solarCanStep(0, 1)
	canPrevMonth, canNextMonth := st.solarCanStep(-1, 0), st.solarCanStep(1, 0)
	step := func(months, years int) { st.stepSolar(months, years) }
	stepX := float32(datePickerNavButtonW + datePickerNavGap)
	button(innerX, "«", "picker-prev-year", tr("datePicker.yearPrev"), canPrevYear, func() { step(0, -1) })
	button(innerX+stepX, "‹", "picker-prev-month", tr("datePicker.monthPrev"), canPrevMonth, func() { step(-1, 0) })
	right := innerX + innerW
	button(right-datePickerNavButtonW, "»", "picker-next-year", tr("datePicker.yearNext"), canNextYear, func() { step(0, 1) })
	button(right-datePickerNavButtonW-stepX, "›", "picker-next-month", tr("datePicker.monthNext"), canNextMonth, func() { step(1, 0) })
	titleX := innerX + 2*stepX + 4
	titleW := right - 2*datePickerNavButtonW - 2*stepX - 8 - titleX
	imguiBoardRect{titleX, navY, titleW, epControlHeight}.text(st.title(), ui.Ink, 15, .5)

	weekY := card.y + datePickerCardHeader + 4
	cellW := innerW / 7
	for i := range 7 {
		ink := ui.TextColor
		if i >= 5 {
			ink = ui.MutedInk
		}
		label := tr("series.weekdays", shortWeekday(i))
		head := imguiBoardRect{innerX + float32(i)*cellW, weekY, cellW, datePickerWeekdayRow}
		if span != nil {
			head.text(label, ink, epSmallFontSize, .5)
			continue
		}
		ui.Place(head.start())
		hit := ui.Hit("picker-weekday/"+strconv.Itoa(i), head.size())
		if hit.Pressed {
			// Pick the same weekday in the week of the selected date.
			base := st.selected
			if base == "" {
				base = v.a.today
			}
			if day := pickerWeekdayInWeek(base, i); day != "" {
				onPick(day)
			}
		}
		if hit.Hovered {
			head.inset(2, 1).box(ui.HoverFill, ui.NoColor, epRadius)
			ink = ui.AccentText
		}
		head.text(label, ink, epSmallFontSize, .5)
		ui.Tip(tr("datePicker.pickWeekday", tr("weekday.full."+strconv.Itoa(i+1))))
	}

	grid := imguiBoardRect{innerX, weekY + datePickerWeekdayRow, innerW, datePickerRows * datePickerCellHeight}
	cells := datePickerSolarCells(st.solarYear, st.solarMonth)
	var hits [datePickerRows * 7]ui.HitState
	var hovered, picked tasks.Day
	cellRect := func(i int) imguiBoardRect {
		return imguiBoardRect{grid.x + float32(i%7)*cellW, grid.y + float32(i/7)*datePickerCellHeight, cellW, datePickerCellHeight}
	}
	// Resolve all hits before drawing so the entire hover preview changes in
	// the same frame, including dates drawn before the hovered cell.
	for i, cell := range cells {
		if cell.day == "" {
			continue
		}
		rect := cellRect(i)
		ui.Place(rect.start())
		hits[i] = ui.Hit("picker-day/"+string(cell.day), rect.size())
		if hits[i].Hovered {
			hovered = cell.day
		}
		if hits[i].Pressed {
			picked = cell.day
		}
	}
	if picked != "" {
		onPick(picked)
	}
	var rangeFrom, rangeTo tasks.Day
	if span != nil {
		rangeFrom, rangeTo = span.bounds(hovered)
	}
	for i, cell := range cells {
		if cell.day == "" {
			continue
		}
		rect, hit := cellRect(i), hits[i]
		selected, today := cell.day == st.selected, cell.day == v.a.today
		inRange := span != nil && rangeFrom != "" && cell.day >= rangeFrom && cell.day <= rangeTo
		if span != nil {
			selected = cell.day == rangeFrom || cell.day == rangeTo
		}
		// Connect the range beneath its endpoint markers. The outer half of
		// each endpoint stays clear so the range retains rounded outer ends,
		// while its inner half reaches the adjacent date with no white seam.
		if inRange && rangeFrom != rangeTo {
			band := rect.inset(0, 2)
			if cell.day == rangeFrom {
				band.x += band.w / 2
				band.w /= 2
			} else if cell.day == rangeTo {
				band.w /= 2
			}
			band.box(ui.AccentSoft, ui.NoColor, 0)
		}
		switch {
		case selected:
			rect.inset(2, 2).box(ui.AccentSoft, ui.AccentEdge, epRadius)
		case hit.Hovered && !inRange:
			rect.inset(2, 2).box(ui.HoverFill, ui.NoColor, epRadius)
		}
		ink := ui.Ink
		switch {
		case selected:
			ink = ui.AccentText
		case today:
			ink = ui.TodayInk
		case !cell.inMonth:
			ink = ui.FaintInk
		}
		date := cell.day.CalendarTime()
		imguiBoardRect{rect.x, rect.y + 3, rect.w, 19}.text(strconv.Itoa(date.Day()), ink, epFontSize, .5)
		mark := v.a.holidays.Mark(cell.day)
		subInk := ui.MutedInk
		if !cell.inMonth {
			subInk = ui.FaintInk
		}
		imguiBoardRect{rect.x, rect.y + 21, rect.w, 16}.text(lunarText(mark, true), subInk, epSmallFontSize, .5)
		if today {
			imguiBoardRect{rect.x + rect.w - 12, rect.y + 6, 5, 5}.box(ui.Accent, ui.NoColor, 3)
		}
		if hit.Focused && hit.NavVisible {
			rect.inset(2, 2).box(ui.NoColor, ui.Focus, epRadius)
		}
	}
}

// datePickerSummaryLines describes the selected date for the summary under
// the grid: the first line names the date and weekday, the second its lunar
// date and any festival or official rest/workday mark.
func (v *imguiView) datePickerSummaryLines(st *datePickerState) (string, string) {
	date := st.selected.CalendarTime()
	first := string(st.selected) + "  " + weekdayText(tasks.WeekdayIndex(date))
	if st.selected == v.a.today {
		first += "  ·  " + tr("datePicker.todayMark")
	}
	lunar, ok := tasks.LunarOf(st.selected)
	if !ok {
		return first, tr("datePicker.lunarRange", pickerFirstYear, pickerLastLunarYear)
	}
	second := tr("datePicker.lunarValue", lunar.String())
	mark := v.a.holidays.Mark(st.selected)
	if mark.Festival != "" {
		second += " · " + festivalText(mark.Festival)
	}
	if mark.Holiday != "" {
		if mark.Workday == tasks.WorkdayShift {
			second += " · " + tr("calendar.shift")
		} else {
			second += " · " + tr("calendar.holidayRest", festivalText(mark.Holiday))
		}
	}
	return first, second
}

// pickerWeekdayInWeek returns the date in the Monday-first week containing
// base that falls on weekday index (0 = Monday), clamped to the supported range.
func pickerWeekdayInWeek(base tasks.Day, weekday int) tasks.Day {
	if base == "" {
		return ""
	}
	offset := tasks.WeekdayIndex(base.CalendarTime())
	day := base.Add(weekday - offset)
	if day == "" {
		return ""
	}
	return day
}
