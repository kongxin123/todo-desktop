//go:build cgo

package winui

import (
	"fmt"
	"strconv"
	"time"

	"todo-desktop/internal/tasks"
)

// timelineGeometry maps dates and times to horizontal pixels for one render.
// Each date cell is one view unit: a day in day view, a week in week view, a
// month in month view, a quarter in quarter view and a year in year view.
// Tasks occupy the cells their start and deadline dates fall into; day offsets
// are only computed in day view. Hourly mode is used when day view shows a
// single-day range: the one day cell covers 00:00–24:00 and blocks are placed
// by their start and deadline times.
type timelineGeometry struct {
	unit      timelineViewScale // cell unit: day, week, month, quarter or year
	from      tasks.Day         // start date of the first displayed cell
	to        tasks.Day         // end of the selected range
	rangeFrom tasks.Day         // selected range start, for preview visibility
	cells     int
	dayWidth  float32 // width of one cell in the current unit
	hourly    bool
}

func (g timelineGeometry) chartWidth() float32 { return float32(g.cells) * g.dayWidth }

// showsTodayMarker reports whether the current view marks today. Only day
// cells can place today; coarser units (week, month, quarter, year) hide it.
func (g timelineGeometry) showsTodayMarker() bool {
	return !g.hourly && timelineCellUnit(g.unit) == timelineScaleDay
}

// timelineCellUnit normalizes a perspective to a concrete cell unit. Automatic
// density is not a cell unit; it behaves as day cells.
func timelineCellUnit(scale timelineViewScale) timelineViewScale {
	if scale >= timelineScaleDay && scale <= timelineScaleYear {
		return scale
	}
	return timelineScaleDay
}

func timelineMonthStart(year int, month time.Month) tasks.Day {
	return tasks.DayOf(time.Date(year, month, 1, 0, 0, 0, 0, time.UTC))
}

// timelineCellStart returns the first date of the view unit cell that contains
// day: the day itself, its Monday, the first of its month, its quarter or its
// year.
func timelineCellStart(unit timelineViewScale, day tasks.Day) tasks.Day {
	if day == "" {
		return ""
	}
	d := day.CalendarTime()
	switch timelineCellUnit(unit) {
	case timelineScaleWeek:
		return day.Add(-tasks.WeekdayIndex(d))
	case timelineScaleMonth:
		return timelineMonthStart(d.Year(), d.Month())
	case timelineScaleQuarter:
		return timelineMonthStart(d.Year(), time.Month((int(d.Month())-1)/3*3+1))
	case timelineScaleYear:
		return timelineMonthStart(d.Year(), time.January)
	default:
		return day
	}
}

// timelineCellNext returns the first date of the cell after the cell starting
// at start.
func timelineCellNext(unit timelineViewScale, start tasks.Day) tasks.Day {
	if start == "" {
		return ""
	}
	switch timelineCellUnit(unit) {
	case timelineScaleWeek:
		return start.Add(7)
	case timelineScaleMonth:
		d := start.CalendarTime()
		return timelineMonthStart(d.Year(), d.Month()+1)
	case timelineScaleQuarter:
		d := start.CalendarTime()
		return timelineMonthStart(d.Year(), d.Month()+3)
	case timelineScaleYear:
		return timelineMonthStart(start.CalendarTime().Year()+1, time.January)
	default:
		return start.Add(1)
	}
}

// timelineCellEnd returns the last date of the cell starting at start.
func timelineCellEnd(unit timelineViewScale, start tasks.Day) tasks.Day {
	if start == "" {
		return ""
	}
	if timelineCellUnit(unit) == timelineScaleDay {
		return start
	}
	next := timelineCellNext(unit, start)
	if next == "" {
		return "9999-12-31"
	}
	return next.Add(-1)
}

// timelineCellAdd advances a cell start by n cells.
func timelineCellAdd(unit timelineViewScale, start tasks.Day, n int) tasks.Day {
	for i := 0; i < n && start != ""; i++ {
		start = timelineCellNext(unit, start)
	}
	return start
}

// timelineCellCount returns how many view-unit cells cover [from, to], where
// from is a cell start and to is the end of the range.
func timelineCellCount(unit timelineViewScale, from, to tasks.Day) int {
	if from == "" || to == "" || to < from {
		return 0
	}
	if timelineCellUnit(unit) == timelineScaleDay {
		return timelineDayCount(from, to)
	}
	count := 0
	for c := from; c != "" && c <= to; c = timelineCellNext(unit, c) {
		count++
	}
	return count
}

// timelineCellIndexOf returns the zero-based cell index of day, counting from
// the displayed cell start from. Dates before from map to the first cell.
func timelineCellIndexOf(unit timelineViewScale, from, day tasks.Day) int {
	if from == "" || day == "" || day <= from {
		return 0
	}
	unit = timelineCellUnit(unit)
	if unit == timelineScaleDay {
		if n := timelineDayCount(from, day); n > 0 {
			return n - 1
		}
		return 0
	}
	index := 0
	for c := from; c != "" && c <= day; {
		next := timelineCellNext(unit, c)
		if next == "" || day < next {
			return index
		}
		c = next
		index++
	}
	return index
}

// timelineShiftUnit moves a date by delta view-unit cells for timeline drags.
// Month and quarter shifts clamp to the end of a shorter target month.
func timelineShiftUnit(unit timelineViewScale, day tasks.Day, delta int) (tasks.Day, bool) {
	if day == "" || delta == 0 {
		return day, true
	}
	switch timelineCellUnit(unit) {
	case timelineScaleWeek:
		return timelineShiftDay(day, 7*delta)
	case timelineScaleMonth:
		return timelineShiftMonths(day, delta)
	case timelineScaleQuarter:
		return timelineShiftMonths(day, 3*delta)
	case timelineScaleYear:
		return timelineShiftMonths(day, 12*delta)
	default:
		return timelineShiftDay(day, delta)
	}
}

func timelineShiftMonths(day tasks.Day, months int) (tasks.Day, bool) {
	d := day.CalendarTime()
	first := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, months, 0)
	lastDay := first.AddDate(0, 1, -1).Day()
	target := time.Date(first.Year(), first.Month(), min(d.Day(), lastDay), 0, 0, 0, 0, time.UTC)
	shifted := tasks.DayOf(target)
	return shifted, shifted != ""
}

// timelineDisplayStart returns the first displayed cell start. A multi-day
// range skips leading empty cells before the earliest visible task block, so a
// task late in the range does not sit behind a large blank. The selected range,
// paging and stored task dates stay unchanged.
func timelineDisplayStart(board *imguiBoardTimeline, from, to tasks.Day, unit timelineViewScale, hourly bool) tasks.Day {
	first := timelineCellStart(unit, from)
	if hourly || board == nil {
		return first
	}
	earliest := tasks.Day("")
	consider := func(day tasks.Day) {
		if day == "" {
			return
		}
		if day < from {
			day = from
		}
		if day > to {
			return
		}
		if earliest == "" || day < earliest {
			earliest = day
		}
	}
	for _, item := range board.items {
		consider(item.Start)
	}
	for _, row := range board.rows {
		for _, items := range row.children {
			for _, child := range items {
				consider(child.Start)
			}
		}
	}
	if earliest == "" {
		return first
	}
	cell := timelineCellStart(unit, earliest)
	if cell > first {
		return cell
	}
	return first
}

// timelineClockMinutes parses an optional HH:MM clock into minutes since
// midnight. An empty or invalid clock is not a valid time.
func timelineClockMinutes(clock string) (int, bool) {
	at, ok := tasks.ParseClock(clock)
	if !ok {
		return 0, false
	}
	hour := int(at[0]-'0')*10 + int(at[1]-'0')
	minute := int(at[3]-'0')*10 + int(at[4]-'0')
	return hour*60 + minute, true
}

func timelineMinutesClock(minutes int) string {
	return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60)
}

// timelineHourlyMinimum keeps a zero-length or reversed time interval visible
// as a short block instead of disappearing.
func timelineHourlyMinimum(start, end int) (int, int) {
	const minimum = 30
	if end > start {
		return start, end
	}
	if start+minimum > 1440 {
		start = 1440 - minimum
	}
	return start, start + minimum
}

// timelineHourlyMinutes resolves the visible minutes of an item on the single
// day. Date-only tasks span the whole day; a start or deadline on another day
// extends to midnight. Repeating occurrences sit at their schedule time for one
// hour, or fill the day when they have no time at all.
func timelineHourlyMinutes(item tasks.TimelineItem, day tasks.Day) (start, end int, ok bool) {
	if day == "" || item.Start == "" || item.End == "" || item.End < day || item.Start > day {
		return 0, 0, false
	}
	if item.Task.Repeats() {
		if clock, _ := item.Task.ScheduleClock(); clock != "" {
			if minutes, valid := timelineClockMinutes(clock); valid {
				return minutes, min(1440, minutes+60), true
			}
		}
		return 0, 1440, true
	}
	start = 0
	if item.Start == day {
		if minutes, valid := timelineClockMinutes(item.Task.Clock); valid {
			start = minutes
		}
	}
	end = 1440
	if item.End == day {
		if minutes, valid := timelineClockMinutes(item.Task.DeadlineClock); valid {
			end = minutes
		}
	}
	start, end = timelineHourlyMinimum(start, end)
	return start, end, true
}

// timelineHourlyChildMinutes resolves a subtask's visible minutes using its
// effective schedule. The parent row carries the preview task while dragging.
func timelineHourlyChildMinutes(parent imguiTimelineTaskRow, child tasks.SubtaskTimelineItem, day tasks.Day) (start, end int, ok bool) {
	if day == "" || child.Start == "" || child.End == "" || child.End < day || child.Start > day {
		return 0, 0, false
	}
	occurrence := tasks.Occurrence{Task: parent.task, Day: parent.anchor.Day}
	schedule := occurrence.EffectiveSubtaskSchedule(child.Subtask)
	if parent.task.Repeats() {
		if minutes, valid := timelineClockMinutes(schedule.Clock); valid {
			return minutes, min(1440, minutes+60), true
		}
		return 0, 1440, true
	}
	start = 0
	if child.Start == day && schedule.Start == day {
		if minutes, valid := timelineClockMinutes(schedule.Clock); valid {
			start = minutes
		}
	}
	end = 1440
	if child.End == day && schedule.Deadline == day {
		if minutes, valid := timelineClockMinutes(schedule.DeadlineClock); valid {
			end = minutes
		}
	}
	start, end = timelineHourlyMinimum(start, end)
	return start, end, true
}

// cellSpan maps the visible part of [start, end] to first and last cell
// indices within the displayed cells. Day view uses day offsets; other views
// map each date to the cell of its view unit.
func (g timelineGeometry) cellSpan(start, end tasks.Day) (int, int, bool) {
	if g.dayWidth <= 0 || start == "" || end == "" || end < g.from || start > g.to {
		return 0, 0, false
	}
	start, end = max(start, g.from), min(end, g.to)
	if end < start {
		return 0, 0, false
	}
	unit := timelineCellUnit(g.unit)
	if unit == timelineScaleDay {
		return timelineDayCount(g.from, start) - 1, timelineDayCount(g.from, end) - 1, true
	}
	return timelineCellIndexOf(unit, g.from, start), timelineCellIndexOf(unit, g.from, end), true
}

func (g timelineGeometry) barRect(row imguiBoardRect, item tasks.TimelineItem) (imguiBoardRect, bool) {
	if g.hourly {
		start, end, ok := timelineHourlyMinutes(item, g.from)
		if !ok {
			return imguiBoardRect{}, false
		}
		return imguiBoardRect{
			row.x + float32(start)/1440*g.dayWidth,
			row.y,
			float32(end-start) / 1440 * g.dayWidth,
			row.h,
		}, true
	}
	first, last, ok := g.cellSpan(item.Start, item.End)
	if !ok {
		return imguiBoardRect{}, false
	}
	return imguiBoardRect{
		row.x + float32(first)*g.dayWidth,
		row.y,
		float32(last-first+1) * g.dayWidth,
		row.h,
	}, true
}

func (g timelineGeometry) childRect(row imguiBoardRect, parent imguiTimelineTaskRow, child tasks.SubtaskTimelineItem) (imguiBoardRect, bool) {
	if g.hourly {
		start, end, ok := timelineHourlyChildMinutes(parent, child, g.from)
		if !ok {
			return imguiBoardRect{}, false
		}
		return timelineChildScheduleMarkRect(imguiBoardRect{
			row.x + float32(start)/1440*g.dayWidth,
			row.y,
			float32(end-start) / 1440 * g.dayWidth,
			row.h,
		}), true
	}
	first, last, ok := g.cellSpan(child.Start, child.End)
	if !ok {
		return imguiBoardRect{}, false
	}
	return timelineChildScheduleMarkRect(imguiBoardRect{
		row.x + float32(first)*g.dayWidth,
		row.y,
		float32(last-first+1) * g.dayWidth,
		row.h,
	}), true
}

func (g timelineGeometry) childLabelWidth(parent imguiTimelineTaskRow, child tasks.SubtaskTimelineItem, textWidth float32) float32 {
	if !g.hourly {
		first, last, ok := g.cellSpan(child.Start, child.End)
		if !ok || g.dayWidth <= 0 {
			return 0
		}
		blockWidth := float32(last-first+1) * g.dayWidth
		return min(max(float32(0), blockWidth-28), timelineChildTextWidth(textWidth))
	}
	block, ok := g.childRect(imguiBoardRect{0, 0, g.chartWidth(), timelineRowHeight}, parent, child)
	if !ok {
		return 0
	}
	return min(max(float32(0), block.w-28), timelineChildTextWidth(textWidth))
}

// itemSpanCells is the visible horizontal extent of an item in cell units;
// the adaptive layout divides title widths by it.
func (g timelineGeometry) itemSpanCells(item tasks.TimelineItem) float32 {
	if g.hourly {
		start, end, ok := timelineHourlyMinutes(item, g.from)
		if !ok || g.dayWidth <= 0 {
			return 0
		}
		return float32(end-start) / 1440
	}
	first, last, ok := g.cellSpan(item.Start, item.End)
	if !ok {
		return 0
	}
	return float32(last - first + 1)
}

func (g timelineGeometry) childSpanCells(parent imguiTimelineTaskRow, child tasks.SubtaskTimelineItem) float32 {
	if g.hourly {
		start, end, ok := timelineHourlyChildMinutes(parent, child, g.from)
		if !ok || g.dayWidth <= 0 {
			return 0
		}
		return float32(end-start) / 1440
	}
	first, last, ok := g.cellSpan(child.Start, child.End)
	if !ok {
		return 0
	}
	return float32(last - first + 1)
}

// axisTicks builds the date axis for the current cell unit: hourly ticks for a
// single day, day labels for day cells, and one labeled cell per week, month,
// quarter or year for the coarser units.
func (g timelineGeometry) axisTicks() (major, minor []timelineTick) {
	if g.hourly {
		return timelineHourTicks(g.from, g.dayWidth)
	}
	unit := timelineCellUnit(g.unit)
	if unit == timelineScaleDay {
		return timelineTicksForScale(g.from, g.cells, g.dayWidth, timelineScaleDay)
	}
	return timelineCellTicks(unit, g.from, g.cells)
}

// timelineCellTicks labels one tick per view-unit cell. The major row groups
// cells by a coarser calendar unit: months for weeks, years for months and
// quarters, and decades for years.
func timelineCellTicks(unit timelineViewScale, from tasks.Day, cells int) (major, minor []timelineTick) {
	if cells <= 0 || from == "" {
		return nil, nil
	}
	starts := make([]tasks.Day, 0, cells)
	for c := from; c != "" && len(starts) < cells; c = timelineCellNext(unit, c) {
		starts = append(starts, c)
	}
	cells = len(starts)
	prevKey := ""
	for i, start := range starts {
		d := start.CalendarTime()
		key, label := "", ""
		switch timelineCellUnit(unit) {
		case timelineScaleWeek, timelineScaleMonth:
			key = fmt.Sprintf("%04d-%02d", d.Year(), int(d.Month()))
			label = fmt.Sprintf("%04d · %s", d.Year(), tr("month."+strconv.Itoa(int(d.Month()))))
		case timelineScaleQuarter:
			key = strconv.Itoa(d.Year())
			label = key
		case timelineScaleYear:
			decade := d.Year() - d.Year()%10
			key = strconv.Itoa(decade)
			label = fmt.Sprintf("%d–%d", decade, decade+9)
		}
		if i == 0 || key != prevKey {
			major = append(major, timelineTick{offset: float32(i), label: label, major: true})
		}
		prevKey = key
	}
	for i := range major {
		end := float32(cells)
		if i+1 < len(major) {
			end = major[i+1].offset
		}
		major[i].span = end - major[i].offset
	}
	for i, start := range starts {
		d := start.CalendarTime()
		label := ""
		switch timelineCellUnit(unit) {
		case timelineScaleWeek:
			label = fmt.Sprintf("%02d/%02d", d.Month(), d.Day())
		case timelineScaleMonth:
			label = tr("month." + strconv.Itoa(int(d.Month())))
		case timelineScaleQuarter:
			label = fmt.Sprintf("Q%d", (int(d.Month())-1)/3+1)
		case timelineScaleYear:
			label = strconv.Itoa(d.Year())
		}
		minor = append(minor, timelineTick{offset: float32(i), span: 1, label: label})
	}
	return major, minor
}

// timelineHourlyTipSpan formats the visible time range of an item on the day
// axis, for example "09:00 — 17:30". Whole-day items keep their date range.
func timelineHourlyTipSpan(item tasks.TimelineItem, day tasks.Day) string {
	start, end, ok := timelineHourlyMinutes(item, day)
	if !ok || (start == 0 && end == 1440) {
		return string(item.Start) + " — " + string(item.End)
	}
	endLabel := timelineMinutesClock(end)
	if end >= 1440 {
		endLabel = "24:00"
	}
	return timelineMinutesClock(start) + " — " + endLabel
}

// timelineHourTicks builds the single-day time axis: the date is the major
// tick and clock labels are minor ticks. The step widens when an hour is too
// narrow for a readable HH:00 label.
func timelineHourTicks(day tasks.Day, dayWidth float32) (major, minor []timelineTick) {
	d := day.CalendarTime()
	label := fmt.Sprintf("%04d · %s · %02d %s", d.Year(), tr("month."+strconv.Itoa(int(d.Month()))), d.Day(), shortWeekday(tasks.WeekdayIndex(d)))
	major = []timelineTick{{offset: 0, span: 1, label: label, major: true}}
	hourWidth := dayWidth / 24
	step := 12
	for _, candidate := range [...]int{1, 2, 3, 4, 6, 12} {
		if float32(candidate)*hourWidth >= 36 {
			step = candidate
			break
		}
	}
	for hour := 0; hour < 24; hour += step {
		minor = append(minor, timelineTick{
			offset: float32(hour) / 24,
			span:   float32(step) / 24,
			label:  fmt.Sprintf("%02d:00", hour),
		})
	}
	return major, minor
}
