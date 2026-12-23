//go:build cgo

package winui

import (
	"cmp"
	"slices"
	"strings"
	"time"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

type imguiScheduleDay struct {
	day  tasks.Day
	rows []tasks.Occurrence
}

type imguiBoardSchedule struct {
	key  imguiBoardKey
	span int
	days []imguiScheduleDay
	rows []tasks.Occurrence
}

// A recurring task belongs on the schedule when it has a task time or a
// fixed reminder time; the reminder time is the column's time otherwise.
func isTimedRecurring(t tasks.Task) bool {
	clock, _ := t.ScheduleClock()
	return t.Repeats() && clock != ""
}

func (v *imguiView) boardSchedule() *imguiBoardSchedule {
	key := imguiBoardKey{v.scheduleStart, v.revision}
	span := v.a.state.Settings.ScheduleDays
	if s := v.board.schedule; s != nil && s.key == key && s.span == span {
		return s
	}
	s := &imguiBoardSchedule{key: key, span: span}
	for day := key.date; len(s.days) < span && day != ""; day = day.Add(1) {
		s.days = append(s.days, imguiScheduleDay{day: day})
	}
	v.board.schedule = s
	if len(s.days) == 0 {
		return s
	}
	byDay := v.a.state.OnDates(key.date, s.days[len(s.days)-1].day, v.filter, time.Now())
	for i := range s.days {
		col := &s.days[i]
		col.rows = slices.DeleteFunc(byDay[col.day], func(row tasks.Occurrence) bool {
			return !isTimedRecurring(row.Task)
		})
		// The month projects open tasks first. In the schedule, marking a
		// task done should not move it out of its chronological position.
		clock := func(t tasks.Task) string {
			value, _ := t.ScheduleClock()
			return value
		}
		slices.SortFunc(col.rows, func(a, b tasks.Occurrence) int {
			return cmp.Or(strings.Compare(clock(a.Task), clock(b.Task)),
				strings.Compare(a.Task.Title, b.Task.Title), strings.Compare(a.Task.ID, b.Task.ID))
		})
		s.rows = append(s.rows, col.rows...)
	}
	return s
}

func (v *imguiView) scheduleIncludes(day tasks.Day) bool {
	first := v.scheduleStart
	last := first.Add(v.a.state.Settings.ScheduleDays - 1)
	return first != "" && day >= first && (last == "" || day <= last)
}

// Keep the current range when highlighting another date in it.
func (v *imguiView) showScheduleDay(day tasks.Day) {
	if day == "" {
		return
	}
	if !v.scheduleIncludes(day) {
		v.setSchedulePage(day)
		return
	}
	v.scheduleReveal = day
	v.setBoardDay(day)
}

func (v *imguiView) setSchedulePage(first tasks.Day) {
	if first == "" {
		return
	}
	v.wheelAccum = 0
	v.selected = tasks.Ref{}
	v.scheduleStart, v.scheduleReveal = first, first
	v.setBoardDay(first)
}

func (v *imguiView) adjacentSchedulePage(direction int) tasks.Day {
	first := v.scheduleStart.Add(direction * v.a.state.Settings.ScheduleDays)
	const earliest tasks.Day = "1900-01-01"
	if first == "" && direction < 0 && v.scheduleStart > earliest {
		return earliest
	}
	return first
}

func (v *imguiView) drawBoardSchedule(r imguiBoardRect) int {
	const arrowWidth, gutter = 28, 10
	y := r.y + epControlHeight + 12
	actionsY := r.y + r.h - epControlHeight
	grid := imguiBoardRect{r.x + arrowWidth + gutter, y, r.w - 2*(arrowWidth+gutter), actionsY - 12 - y}
	if grid.w <= 0 || grid.h <= scheduleHeaderHeight {
		return 0
	}
	if !v.scheduleIncludes(v.a.day) {
		v.setSchedulePage(v.scheduleStart)
	}
	if step := v.boardWheelStep(grid); step != 0 {
		v.setSchedulePage(v.adjacentSchedulePage(step))
	}
	v.drawScheduleControls(imguiBoardRect{r.x, r.y, r.w, epControlHeight})
	y = grid.y + (grid.h-epControlHeight)/2
	days := v.a.state.Settings.ScheduleDays
	previous, next := v.adjacentSchedulePage(-1), v.adjacentSchedulePage(1)
	for _, button := range [...]struct {
		x, direction float32
		label, tip   string
		first        tasks.Day
	}{
		{r.x, -1, "##schedule-prev", tr("schedule.previousDays", days), previous},
		{r.x + r.w - arrowWidth, 1, "##schedule-next", tr("schedule.nextDays", days), next},
	} {
		ui.Place(imguiBoardPoint(button.x, y))
		ui.Disabled(button.first == "")
		if ui.Button(button.label, arrowWidth, ui.Link) {
			v.setSchedulePage(button.first)
		}
		ui.Tip(button.tip)
		ui.EndDisabled()
		ink := ui.AccentText
		if button.first == "" {
			ink = ui.FaintInk
		}
		x, centerY := button.x+arrowWidth/2, y+epControlHeight/2
		tip := imguiBoardPoint(x+3*button.direction, centerY)
		ui.Rule(imguiBoardPoint(x-3*button.direction, centerY-6), tip, ink)
		ui.Rule(tip, imguiBoardPoint(x-3*button.direction, centerY+6), ink)
	}

	s := v.boardSchedule()
	if len(s.days) != 0 {
		v.drawScheduleGrid(grid, s.days)
	}
	v.drawBoardActions(imguiBoardRect{r.x, actionsY, r.w, epControlHeight}, s.rows, false)
	return len(s.rows)
}

const scheduleHeaderHeight = 44

func (v *imguiView) drawScheduleGrid(grid imguiBoardRect, columns []imguiScheduleDay) {
	const minWidth, scrollSpace = 86, 10
	gap := float32(10)
	if len(columns) > 7 {
		gap = 6
	}
	n := float32(len(columns))
	width := max(minWidth, (grid.w-(n-1)*gap)/n)
	contentWidth := n*width + (n-1)*gap
	ui.Place(grid.start())
	if ui.Child("schedule-grid", grid.size(), ui.ChildHorizontal) {
		start := ui.Cursor()
		height := grid.h
		if contentWidth > grid.w+.5 {
			height -= scrollSpace
		}
		for i, col := range columns {
			offset := float32(i) * (width + gap)
			if col.day == v.scheduleReveal {
				ui.SetScrollX(min(offset, max(0, contentWidth-grid.w)))
				v.scheduleReveal = ""
			}
			x := start.X + offset
			v.drawScheduleHeader(imguiBoardRect{x, start.Y, width, scheduleHeaderHeight}, col.day)
			list := imguiBoardRect{x, start.Y + scheduleHeaderHeight, width, height - scheduleHeaderHeight}
			v.drawBoardTaskList(list, "schedule/"+string(col.day), "", col.rows, 0, false, nil, nil, false)
		}
	}
	ui.EndChild()
}

func (v *imguiView) drawScheduleHeader(r imguiBoardRect, day tasks.Day) {
	ui.Place(r.start())
	hit := ui.Hit("schedule-day/"+string(day), r.size())
	if hit.Pressed {
		v.setBoardDay(day)
		v.selected = tasks.Ref{}
	}
	switch {
	case v.a.day == day:
		r.box(ui.AccentSoft, ui.NoColor, epRadius)
	case hit.Hovered:
		r.box(ui.HoverFill, ui.NoColor, epRadius)
	}
	ink := ui.Ink
	if day == v.a.today {
		ink = ui.AccentText
	}
	label := weekdayText(tasks.WeekdayIndex(day.CalendarTime()))
	imguiBoardRect{r.x, r.y + 2, r.w, 22}.text(label, ink, epFontSize, .5)
	imguiBoardRect{r.x, r.y + 23, r.w, 18}.text(string(day), ui.TextColor, epSmallFontSize, .5)
	r.bottomRule(ui.LightBorder)
	if hit.Focused && hit.NavVisible {
		r.inset(2, 2).box(ui.NoColor, ui.Focus, epRadius)
	}
	ui.Tip(tr("schedule.pickDate", day))
}

func imguiBoardScheduleRow(r imguiBoardRect, row tasks.Occurrence, rgb, bg uint32) {
	const titleStart, pad = 20, 4
	clock, fromReminder := row.Task.ScheduleClock()
	label, clockWidth := clock, float32(36)
	if fromReminder {
		// Keep the fixed reminder time visible even when the task has no time.
		label, clockWidth = tr("schedule.reminderClock", clock), 72
	}
	if r.w < 106 {
		// Keep the title and time readable when many days fit side by side.
		half := r.h / 2
		ink := imguiBoardTaskMarker(r.x+pad, r.y+(half-10)/2, row.Status, rgb, bg)
		imguiBoardRect{r.x + titleStart, r.y, r.w - titleStart - pad, half}.text(label, ink, epSmallFontSize, 0)
		imguiBoardRect{r.x + pad, r.y + half, r.w - 2*pad, half}.text(row.Task.Title, ink, epSmallFontSize, 0)
		return
	}
	ink := imguiBoardTaskMarker(r.x+4, r.y+(r.h-10)/2, row.Status, rgb, bg)
	imguiBoardRect{r.x + titleStart, r.y, r.w - titleStart - clockWidth - 2*pad, r.h}.text(row.Task.Title, ink, epFontSize, 0)
	imguiBoardRect{r.x + r.w - clockWidth - pad, r.y, clockWidth, r.h}.text(label, ink, epSmallFontSize, 1)
}
