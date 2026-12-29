//go:build cgo

package winui

import (
	"strconv"
	"strings"
	"time"

	"todo-desktop/internal/i18n"
	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

// holidayYearInputs labels use the same calendar limits as the cache years.
const (
	holidayCacheFirstYear = 1900
	holidayCacheLastYear  = 9999
)

// holidayYearFirstDay and holidayYearLastDay turn a cache year into the
// inclusive date range shown by the shared month picker.
func holidayYearFirstDay(year int) tasks.Day {
	if year < holidayCacheFirstYear || year > holidayCacheLastYear {
		return ""
	}
	return tasks.DayOf(time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC))
}

func holidayYearLastDay(year int) tasks.Day {
	if year < holidayCacheFirstYear || year > holidayCacheLastYear {
		return ""
	}
	return tasks.DayOf(time.Date(year, time.December, 31, 0, 0, 0, 0, time.UTC))
}

func holidayYearDays(years tasks.HolidayYears) (tasks.Day, tasks.Day) {
	if years == (tasks.HolidayYears{}) {
		return "", ""
	}
	return holidayYearFirstDay(years.From), holidayYearLastDay(years.To)
}

// holidayYearRangeError validates the date draft. Cache years are derived from
// the start and end dates, so the same picker can enforce the year limits.
func holidayYearRangeError(from, to tasks.Day) error {
	if _, ok := tasks.ParseDay(string(from)); !ok {
		return i18n.Error("timeline.validation.dateInvalid")
	}
	if _, ok := tasks.ParseDay(string(to)); !ok {
		return i18n.Error("timeline.validation.dateInvalid")
	}
	if to < from {
		return i18n.Error("timeline.validation.dateOrder")
	}
	return (tasks.HolidayYears{
		From: from.CalendarTime().Year(),
		To:   to.CalendarTime().Year(),
	}).Validate()
}

type holidayYearPreset struct {
	key      string
	from, to tasks.Day
}

// holidayYearPresets offers the common cache ranges around the current year.
func holidayYearPresets(now int) []holidayYearPreset {
	if now < holidayCacheFirstYear {
		now = holidayCacheFirstYear
	}
	if now > holidayCacheLastYear {
		now = holidayCacheLastYear
	}
	next := min(now+1, holidayCacheLastYear)
	presets := []holidayYearPreset{
		{"holiday.settings.presetThisYear", holidayYearFirstDay(now), holidayYearLastDay(now)},
		{"holiday.settings.presetThisAndNext", holidayYearFirstDay(now), holidayYearLastDay(next)},
	}
	if next != now {
		presets = append(presets, holidayYearPreset{"holiday.settings.presetNextYear", holidayYearFirstDay(next), holidayYearLastDay(next)})
	}
	return presets
}

func holidayCurrentYear(day tasks.Day) int {
	if day != "" {
		if year := day.CalendarTime().Year(); year >= holidayCacheFirstYear && year <= holidayCacheLastYear {
			return year
		}
	}
	return time.Now().Year()
}

// editHolidayYearRange opens the same linked month calendar used by the
// timeline date range picker. The selected dates are normalized to whole
// cache years: the start date's year through the end date's year.
func (v *imguiView) editHolidayYearRange(current tasks.HolidayYears, apply func(tasks.HolidayYears)) {
	nowYear := holidayCurrentYear(v.a.today)
	resolved := current.Resolve(nowYear)
	from, to := holidayYearDays(resolved)
	start, end := string(from), string(to)
	calendar := &datePickerState{}
	calendar.showDay(from)
	span := &datePickerRange{from: from, to: to}
	applied := false
	dirty := func() bool {
		return strings.TrimSpace(start) != string(from) || strings.TrimSpace(end) != string(to)
	}
	unchanged := func(a, b tasks.Day) bool {
		return a == from && b == to
	}

	v.cancelClick()
	v.openLocalized("holiday.settings.rangeTitle", ui.Vec{X: 560, Y: 700}, func() {
		if ui.Child("holiday-range-form", imguiTaskDialogBodySize(), 0) {
			ui.Text(tr("timeline.shortcuts"), ui.TextMuted)
			presets := holidayYearPresets(nowYear)
			width := max(float32(40), (ui.Available().X-16)/float32(len(presets)))
			for i, preset := range presets {
				if i > 0 {
					ui.SameLine()
				}
				if ui.Button(tr(preset.key)+"###holiday-range-shortcut/"+strconv.Itoa(i), width, ui.Plain) {
					start, end = string(preset.from), string(preset.to)
					*span = datePickerRange{from: preset.from, to: preset.to}
					calendar.showDay(preset.from)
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
			ui.Input("holiday-range-from", &start, ui.Vec{X: fieldWidth}, 0)
			ui.Place(ui.Vec{X: rightX, Y: inputY})
			ui.Input("holiday-range-to", &end, ui.Vec{X: fieldWidth}, 0)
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
			help := "holiday.settings.rangeHelp"
			if span.pickingEnd {
				help = "timeline.rangePickEnd"
			}
			ui.Wrap(tr(help, tasks.MaxHolidayYears), ui.TextSmall)
			a, b := tasks.Day(strings.TrimSpace(start)), tasks.Day(strings.TrimSpace(end))
			if !span.pickingEnd {
				if err := holidayYearRangeError(a, b); err != nil {
					ui.Wrap(trError(err), ui.TextDanger)
				}
			}
		}
		ui.EndChild()
		if v.taskDialogFooterEnabled(tr("common.cancel"), tr("timeline.apply"), !span.pickingEnd) {
			if span.pickingEnd {
				v.warn(tr("timeline.rangePickEnd"))
				return
			}
			a, b := tasks.Day(strings.TrimSpace(start)), tasks.Day(strings.TrimSpace(end))
			if err := holidayYearRangeError(a, b); err != nil {
				v.warn(trError(err))
				return
			}
			// Keeping the default (zero) range when the selection still matches
			// the resolved current-and-next-year range preserves its yearly rollover.
			years := current
			if !unchanged(a, b) {
				years = tasks.HolidayYears{
					From: a.CalendarTime().Year(),
					To:   b.CalendarTime().Year(),
				}
			}
			applied = true
			v.close()
			apply(years)
		}
	})
	v.setBeforeClose(func() bool {
		if applied || !dirty() {
			return true
		}
		v.confirmDiscard(func() { v.close() })
		return false
	})
}
