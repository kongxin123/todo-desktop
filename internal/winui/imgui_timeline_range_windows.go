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

func timelinePresetRange(anchor tasks.Day, period timelineZoom) (tasks.Day, tasks.Day) {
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

func timelineShiftRange(from, to tasks.Day, period timelineZoom, direction int) (tasks.Day, tasks.Day) {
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
	// Initialize once. Rendering and changing display granularity never
	// normalize a valid explicit range, even when it straddles calendar periods.
	if timelineRangeIssue(v.timelineStart, v.timelineEnd) == "" {
		return v.timelineStart, v.timelineEnd
	}
	anchor := v.timelineStart
	if !validTimelineDay(anchor) {
		anchor = v.a.today
	}
	if v.timelineZoom > timelineYear {
		v.timelineZoom = timelineMonth
	}
	v.timelinePeriod = v.timelineZoom
	v.timelineStart, v.timelineEnd = timelinePresetRange(anchor, v.timelinePeriod)
	v.timelineFit = true
	return v.timelineStart, v.timelineEnd
}

func (v *imguiView) setTimelineRange(from, to tasks.Day, period timelineZoom) bool {
	if timelineRangeIssue(from, to) != "" {
		return false
	}
	v.cancelClick()
	v.timelineDrag = nil
	v.timelineStart, v.timelineEnd, v.timelinePeriod = from, to, period
	v.selected = tasks.Ref{}
	v.timelineScrollX, v.timelineScrollY = 0, 0
	v.timelineScrollReset = true
	v.boardChanged()
	return true
}

func (v *imguiView) setTimelinePreset(period timelineZoom) {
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

func timelineScaleWidth(zoom timelineZoom) float32 {
	switch zoom {
	case timelineWeek:
		return 76
	case timelineQuarter:
		return 12
	case timelineYear:
		return 3
	default:
		return 30
	}
}

func (v *imguiView) setTimelineZoom(zoom timelineZoom) {
	if zoom > timelineYear {
		return
	}
	v.timelineRange()
	if zoom == v.timelineZoom && !v.timelineFit {
		return
	}
	v.cancelClick()
	v.timelineDrag = nil
	oldWidth := v.timelineRenderedDayWidth
	if oldWidth <= 0 {
		oldWidth = timelineScaleWidth(v.timelineZoom)
	}
	// Keep the leftmost visible date anchored while changing scale.
	v.timelineScrollX *= timelineScaleWidth(zoom) / oldWidth
	v.timelineZoom, v.timelineFit = zoom, false
	v.timelineScrollReset = true
}

func (v *imguiView) timelineRangeEditor() {
	from, to := v.timelineRange()
	start, end := string(from), string(to)
	lunar := false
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
			v.setTimelineRange(a, b, timelineCustom)
			v.requestClose()
		}
	})
}
