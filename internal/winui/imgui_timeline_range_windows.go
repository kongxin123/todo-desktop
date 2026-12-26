//go:build cgo

package winui

import (
	"strings"
	"time"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

// Bound recurring-occurrence expansion, not task dates. Long projects can be
// inspected in consecutive custom ranges without changing their stored dates.
const timelineMaxDays = 3660

func timelineDayCount(from, to tasks.Day) int {
	if !validTimelineDay(from) || !validTimelineDay(to) || to < from {
		return 0
	}
	// time.Duration saturates after ~292 years; Unix seconds do not.
	return int((to.CalendarTime().Unix()-from.CalendarTime().Unix())/86400) + 1
}

func timelineRangeIssue(from, to tasks.Day) string {
	if !validTimelineDay(from) || !validTimelineDay(to) {
		return "timeline.validation.dateInvalid"
	}
	if to < from {
		return "timeline.validation.dateOrder"
	}
	if timelineDayCount(from, to) > timelineMaxDays {
		return "timeline.validation.rangeTooLong"
	}
	return ""
}

func timelinePresetRange(anchor tasks.Day, period timelineRangePeriod) (tasks.Day, tasks.Day) {
	if !validTimelineDay(anchor) {
		return "", ""
	}
	d := anchor.CalendarTime()
	start := d
	var end time.Time
	switch period {
	case timelineWeek:
		start = d.AddDate(0, 0, -tasks.WeekdayIndex(d))
		end = start.AddDate(0, 0, 6)
	case timelineQuarter:
		month := (int(d.Month())-1)/3*3 + 1
		start = time.Date(d.Year(), time.Month(month), 1, 0, 0, 0, 0, time.UTC)
		end = start.AddDate(0, 3, -1)
	case timelineYear:
		start = time.Date(d.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
		end = start.AddDate(1, 0, -1)
	default:
		start = time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
		end = start.AddDate(0, 1, -1)
	}
	first := time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
	last := time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
	if start.Before(first) {
		start = first
	}
	if end.After(last) {
		end = last
	}
	return tasks.DayOf(start), tasks.DayOf(end)
}

func timelineShiftRange(from, to tasks.Day, period timelineRangePeriod, direction int) (tasks.Day, tasks.Day) {
	if timelineRangeIssue(from, to) != "" || direction == 0 {
		return from, to
	}
	if period == timelineCustom {
		delta := timelineDayCount(from, to) * direction
		nextFrom, nextTo := from.Add(delta), to.Add(delta)
		if timelineRangeIssue(nextFrom, nextTo) == "" {
			return nextFrom, nextTo
		}
		return from, to
	}
	d := from.CalendarTime()
	switch period {
	case timelineWeek:
		d = d.AddDate(0, 0, 7*direction)
	case timelineQuarter:
		d = d.AddDate(0, 3*direction, 0)
	case timelineYear:
		d = d.AddDate(direction, 0, 0)
	default:
		d = d.AddDate(0, direction, 0)
	}
	anchor := tasks.DayOf(d)
	if !validTimelineDay(anchor) {
		return from, to
	}
	return timelinePresetRange(anchor, period)
}

func (v *imguiView) timelineRange() (tasks.Day, tasks.Day) {
	// Initialize once. Responsive rendering never normalizes a valid explicit
	// range, even when it straddles calendar periods.
	if timelineRangeIssue(v.timelineStart, v.timelineEnd) == "" {
		return v.timelineStart, v.timelineEnd
	}
	anchor := v.timelineStart
	if !validTimelineDay(anchor) {
		anchor = v.a.today
	}
	if v.timelinePeriod > timelineYear {
		v.timelinePeriod = timelineMonth
	}
	v.timelineStart, v.timelineEnd = timelinePresetRange(anchor, v.timelinePeriod)
	return v.timelineStart, v.timelineEnd
}

func (v *imguiView) setTimelineRange(from, to tasks.Day, period timelineRangePeriod) bool {
	if timelineRangeIssue(from, to) != "" {
		return false
	}
	v.cancelClick()
	v.timelineDrag = nil
	v.clearTimelineUndo()
	v.timelineDisplayWidths = nil
	v.timelineStart, v.timelineEnd, v.timelinePeriod = from, to, period
	v.selected = tasks.Ref{}
	v.timelineScrollX, v.timelineScrollY = 0, 0
	v.timelineScrollReset = true
	v.timelineReveal = ""
	v.boardChanged()
	return true
}

func (v *imguiView) setTimelinePreset(period timelineRangePeriod) {
	if period > timelineYear {
		return
	}
	from, to := timelinePresetRange(v.a.today, period)
	v.setTimelineRange(from, to, period)
}

func (v *imguiView) setTimelinePage(day tasks.Day) {
	if !validTimelineDay(day) {
		return
	}
	from, to := v.timelineRange()
	if v.timelinePeriod == timelineCustom {
		count := timelineDayCount(from, to)
		from, to = day, day.Add(count-1)
		if to == "" {
			to = "9999-12-31"
			from = to.Add(1 - count)
		}
	} else {
		from, to = timelinePresetRange(day, v.timelinePeriod)
	}
	v.setTimelineRange(from, to, v.timelinePeriod)
}

func (v *imguiView) shiftTimelinePage(direction int) {
	from, to := v.timelineRange()
	nextFrom, nextTo := timelineShiftRange(from, to, v.timelinePeriod, direction)
	if nextFrom != from || nextTo != to {
		v.setTimelineRange(nextFrom, nextTo, v.timelinePeriod)
	}
}

func (v *imguiView) timelineRangeEditor() {
	from, to := v.timelineRange()
	start, end := string(from), string(to)
	lunar := false
	applied := false
	dirty := func() bool {
		return strings.TrimSpace(start) != string(from) || strings.TrimSpace(end) != string(to)
	}
	v.cancelClick()
	v.timelineDrag = nil
	v.openLocalized("timeline.rangeTitle", ui.Vec{X: 520, Y: 350}, func() {
		if ui.Child("timeline-range-form", imguiTaskDialogBodySize(), 0) {
			ui.Text(tr("timeline.start"), ui.TextMuted)
			v.imguiDateField("timeline-from", &start, max(60, ui.Available().X-110), "timeline-from-picker", tr("timeline.start"), from, &lunar, true)
			ui.Space(10)
			ui.Text(tr("timeline.end"), ui.TextMuted)
			v.imguiDateField("timeline-to", &end, max(60, ui.Available().X-110), "timeline-to-picker", tr("timeline.end"), to, &lunar, true)
			ui.Space(8)
			a, b := tasks.Day(strings.TrimSpace(start)), tasks.Day(strings.TrimSpace(end))
			if issue := timelineRangeIssue(a, b); issue != "" {
				ui.Wrap(tr(issue), ui.TextMuted)
			}
		}
		ui.EndChild()
		if v.taskDialogFooter(tr("common.cancel"), tr("timeline.apply")) {
			a, b := tasks.Day(strings.TrimSpace(start)), tasks.Day(strings.TrimSpace(end))
			if issue := timelineRangeIssue(a, b); issue != "" {
				v.warn(tr(issue))
				return
			}
			// Apply first: setTimelineRange updates the range and closes the
			// dialog through the guard, which sees the draft no longer dirty.
			v.setTimelineRange(a, b, timelineCustom)
			applied = true
			v.requestClose()
		}
	})
	// Typed dates are a draft; Esc, the close button and Cancel must not discard
	// them silently. Applying the range sets applied first so its own close passes.
	v.setBeforeClose(func() bool {
		if applied || !dirty() {
			return true
		}
		v.confirmDiscard(func() { v.close() })
		return false
	})
}
