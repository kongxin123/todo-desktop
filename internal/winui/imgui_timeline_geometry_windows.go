//go:build cgo

package winui

import (
	"fmt"
	"strconv"

	"todo-desktop/internal/tasks"
)

// timelineGeometry maps dates and times to horizontal pixels for one render.
// Date mode places every block on the day columns of [from, to]. Hourly mode
// is used when the browsed range is a single day: the one column covers
// 00:00–24:00 and blocks are placed by the task's start and deadline times.
type timelineGeometry struct {
	from, to tasks.Day
	days     int
	dayWidth float32
	hourly   bool
}

func (g timelineGeometry) chartWidth() float32 { return float32(g.days) * g.dayWidth }

// timelineDisplayStart returns the first date drawn on the date axis. A
// multi-day range skips leading empty dates before the earliest visible task
// block, so a short task late in a month does not sit behind a large blank.
// The selected range, paging and stored task dates stay unchanged.
func timelineDisplayStart(board *imguiBoardTimeline, from, to tasks.Day, hourly bool) tasks.Day {
	if hourly || board == nil {
		return from
	}
	start := from
	found := false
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
		if !found || day < start {
			start, found = day, true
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
	return start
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

func (g timelineGeometry) barRect(row imguiBoardRect, item tasks.TimelineItem) (imguiBoardRect, bool) {
	if !g.hourly {
		return timelineBarRect(row, item, g.from, g.to, g.dayWidth)
	}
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

func (g timelineGeometry) childRect(row imguiBoardRect, parent imguiTimelineTaskRow, child tasks.SubtaskTimelineItem) (imguiBoardRect, bool) {
	if !g.hourly {
		bar, ok := timelineBarRect(row, tasks.TimelineItem{Start: child.Start, End: child.End}, g.from, g.to, g.dayWidth)
		if !ok {
			return imguiBoardRect{}, false
		}
		return timelineChildScheduleMarkRect(bar), true
	}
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

func (g timelineGeometry) childLabelWidth(parent imguiTimelineTaskRow, child tasks.SubtaskTimelineItem, textWidth float32) float32 {
	if !g.hourly {
		return timelineChildLabelWidth(child, g.from, g.to, g.dayWidth, textWidth)
	}
	block, ok := g.childRect(imguiBoardRect{0, 0, g.chartWidth(), timelineRowHeight}, parent, child)
	if !ok {
		return 0
	}
	return min(max(float32(0), block.w-28), timelineChildTextWidth(textWidth))
}

// itemSpanDays is the visible horizontal extent of an item in day units; the
// adaptive layout divides title widths by it.
func (g timelineGeometry) itemSpanDays(item tasks.TimelineItem) float32 {
	if g.hourly {
		start, end, ok := timelineHourlyMinutes(item, g.from)
		if !ok || g.dayWidth <= 0 {
			return 0
		}
		return float32(end-start) / 1440
	}
	return float32(timelineVisibleSpan(item.Start, item.End, g.from, g.to))
}

func (g timelineGeometry) childSpanDays(parent imguiTimelineTaskRow, child tasks.SubtaskTimelineItem) float32 {
	if g.hourly {
		start, end, ok := timelineHourlyChildMinutes(parent, child, g.from)
		if !ok || g.dayWidth <= 0 {
			return 0
		}
		return float32(end-start) / 1440
	}
	return float32(timelineVisibleSpan(child.Start, child.End, g.from, g.to))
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
