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
	case timelineDay:
		end = start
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
	case timelineDay:
		d = d.AddDate(0, 0, direction)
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

// The toolbar's day/week/month/quarter/year buttons switch the date-axis
// perspective only. They never change the browsed range, zoom, scroll or
// selection. Zero keeps the automatic, geometry-based tick density until the
// user picks a perspective; before that, the range's own period is displayed
// as the default perspective.
func (v *imguiView) effectiveTimelineAxisScale() timelineViewScale {
	if v.timelineAxisScale >= timelineScaleDay && v.timelineAxisScale <= timelineScaleYear {
		return v.timelineAxisScale
	}
	switch v.timelinePeriod {
	case timelineDay:
		return timelineScaleDay
	case timelineWeek:
		return timelineScaleWeek
	case timelineQuarter:
		return timelineScaleQuarter
	case timelineYear:
		return timelineScaleYear
	default:
		// Month ranges and custom ranges use month cells by default; the
		// toolbar buttons switch to another cell unit without changing range.
		return timelineScaleMonth
	}
}

func (v *imguiView) setTimelineAxisScale(scale timelineViewScale) {
	if scale < timelineScaleDay || scale > timelineScaleYear {
		return
	}
	v.timelineAxisScale = scale
}

// Calendar shortcuts in the range editor explicitly use today.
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
	calendar := &datePickerState{}
	calendar.showDay(from)
	span := &datePickerRange{from: from, to: to}
	applied := false
	preset := timelineCustom
	var presetStart, presetEnd string
	dirty := func() bool {
		return strings.TrimSpace(start) != string(from) || strings.TrimSpace(end) != string(to)
	}
	v.cancelClick()
	v.timelineDrag = nil
	v.openLocalized("timeline.rangeTitle", ui.Vec{X: 560, Y: 700}, func() {
		if ui.Child("timeline-range-form", imguiTaskDialogBodySize(), 0) {
			ui.Text(tr("timeline.shortcuts"), ui.TextMuted)
			width := max(float32(40), (ui.Available().X-16)/3)
			for i, key := range timelinePresetKeys {
				if i%3 != 0 {
					ui.SameLine()
				}
				if ui.Button(tr(key)+"###timeline-range-shortcut/"+key, width, ui.Plain) {
					a, b := timelinePresetRange(v.a.today, timelineRangePeriod(i))
					start, end = string(a), string(b)
					*span = datePickerRange{from: a, to: b}
					calendar.showDay(a)
					preset, presetStart, presetEnd = timelineRangePeriod(i), start, end
				}
			}
			ui.Space(10)
			fields, fieldWidth := ui.Cursor(), max(float32(60), (ui.Available().X-12)/2)
			beforeStart, beforeEnd := start, end
			ui.Text(tr("timeline.start"), ui.TextMuted)
			inputY := ui.Cursor().Y
			rightX := fields.X + fieldWidth + 12
			ui.Place(ui.Vec{X: rightX, Y: fields.Y})
			ui.Text(tr("timeline.end"), ui.TextMuted)
			inputY = max(inputY, ui.Cursor().Y)
			// Text advances to the window's next line, not the current column.
			// Position both inputs explicitly so the second cannot cover the first.
			ui.Place(ui.Vec{X: fields.X, Y: inputY})
			ui.Input("timeline-from", &start, ui.Vec{X: fieldWidth}, 0)
			ui.Place(ui.Vec{X: rightX, Y: inputY})
			ui.Input("timeline-to", &end, ui.Vec{X: fieldWidth}, 0)
			if start != beforeStart || end != beforeEnd {
				span.from, _ = tasks.ParseDay(strings.TrimSpace(start))
				span.to, _ = tasks.ParseDay(strings.TrimSpace(end))
				span.pickingEnd = false
				day := span.from
				if end != beforeEnd {
					day = span.to
				}
				if day != "" {
					calendar.showDay(day)
				}
			}
			ui.Space(8)
			p := ui.Cursor()
			p.X = fields.X
			card := imguiBoardRect{p.X, p.Y, ui.Available().X, datePickerCardHeight}
			v.drawDatePickerMonth(card, calendar, span, func(day tasks.Day) {
				if _, ok := tasks.ParseDay(string(day)); !ok {
					return
				}
				span.pick(day)
				calendar.showDay(day)
				start, end = string(span.from), string(span.to)
			})
			ui.Place(ui.Vec{X: p.X, Y: card.y + card.h + 8})
			ui.Space(0)
			help := "timeline.rangeHelp"
			if span.pickingEnd {
				help = "timeline.rangePickEnd"
			}
			ui.Wrap(tr(help), ui.TextSmall)
			a, b := tasks.Day(strings.TrimSpace(start)), tasks.Day(strings.TrimSpace(end))
			if issue := timelineRangeIssue(a, b); issue != "" && !span.pickingEnd {
				ui.Wrap(tr(issue), ui.TextDanger)
			}
		}
		ui.EndChild()
		if v.taskDialogFooterEnabled(tr("common.cancel"), tr("timeline.apply"), !span.pickingEnd) {
			if span.pickingEnd {
				v.warn(tr("timeline.rangePickEnd"))
				return
			}
			a, b := tasks.Day(strings.TrimSpace(start)), tasks.Day(strings.TrimSpace(end))
			if issue := timelineRangeIssue(a, b); issue != "" {
				v.warn(tr(issue))
				return
			}
			// Apply first: setTimelineRange updates the range and closes the
			// dialog through the guard, which sees the draft no longer dirty.
			period := timelineCustom
			if start == presetStart && end == presetEnd {
				period = preset
			}
			v.setTimelineRange(a, b, period)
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
