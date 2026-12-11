//go:build cgo

package winui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

// Date and time fields accept typing and offer a picker. Both routes write the
// same field, and the typed value is checked before the form is saved, so a
// mistyped date or time is reported instead of being silently dropped.

// imguiDateField draws the text field and its date picker button. pickerLabel
// must be unique in the dialog and is part of the button's ID. The value stays
// in YYYY-MM-DD; lunar only decides which calendar the picker opens on and
// whether the hint names the lunar date.
func (v *imguiView) imguiDateField(id string, value *string, width float32, pickerLabel, title string, fallback tasks.Day, lunar *bool, enabled bool) {
	ui.Disabled(!enabled)
	ui.Input(id, value, ui.Vec{X: width}, 0)
	ui.SameLine()
	if ui.Button(tr("datePicker.choose")+"###"+pickerLabel, 96, ui.Plain) {
		v.chooseDate(title, *value, fallback, lunar, func(day tasks.Day) { *value = string(day) })
	}
	ui.EndDisabled()
}

// imguiDateLunarToggle selects the calendar without changing the date.
func imguiDateLunarToggle(lunar *bool, allowLunar bool) {
	p, width := ui.Cursor(), ui.Available().X
	half := width / 2
	solar := imguiBoardRect{p.X, p.Y, half, 26}
	other := imguiBoardRect{p.X + half, p.Y, half, 26}
	solarHit := ui.Hit("picker-solar", solar.size())
	ui.Place(other.start())
	ui.Disabled(!allowLunar)
	lunarHit := ui.Hit("picker-lunar", other.size())
	ui.Tip(tr("datePicker.lunarToggleHelp"))
	ui.EndDisabled()
	if solarHit.Pressed {
		*lunar = false
	} else if lunarHit.Pressed {
		*lunar = true
	}

	for _, tab := range [...]struct {
		r       imguiBoardRect
		label   string
		hit     ui.HitState
		checked bool
	}{
		{solar, tr("datePicker.solarShort"), solarHit, !*lunar},
		{other, tr("datePicker.lunarShort"), lunarHit, *lunar},
	} {
		ink := ui.MutedInk
		if tab.checked {
			ink = ui.Ink
			x, y := tab.r.x+tab.r.w/2, tab.r.y+tab.r.h-2
			ui.Rule(imguiBoardPoint(x-12, y), imguiBoardPoint(x+12, y), ui.Accent)
		}
		if tab.hit.Focused && tab.hit.NavVisible {
			tab.r.inset(1, 1).box(ui.NoColor, ui.Accent, epRadius)
		}
		tab.r.text(tab.label, ink, epFontSize, .5)
	}
}

// lunarValueText is the lunar spelling of a stored solar date for hints, such
// as 农历 冬月初二. An empty or unrepresentable date returns "".
func lunarValueText(value string) string {
	lunar, ok := tasks.LunarOf(tasks.Day(strings.TrimSpace(value)))
	if !ok {
		return ""
	}
	return tr("datePicker.lunarValue", lunar.String())
}

// The ranges match the dates accepted by tasks.DayOf and tasks.LunarDate.
const (
	pickerFirstYear     = 1900
	pickerLastSolarYear = 9999
	pickerLastLunarYear = 2100
)

// chooseDate keeps the typed date and the wheels in sync. The caller gets a
// Gregorian date regardless of the calendar shown, and only on confirmation.
func (v *imguiView) chooseDate(title, draft string, fallback tasks.Day, lunar *bool, apply func(tasks.Day)) {
	selected, _ := tasks.ParseDay(strings.TrimSpace(draft))
	if selected == "" {
		selected = fallback
		if selected == "" {
			selected = v.a.today
		}
		if strings.TrimSpace(draft) == "" {
			draft = string(selected)
		}
	}
	lunarDate, canLunar := tasks.LunarOf(selected)
	useLunar, invalid := *lunar && canLunar, false
	var wheels [3]pickerWheel
	selectDay := func(day tasks.Day) {
		selected = day
		lunarDate, canLunar = tasks.LunarOf(day)
		useLunar = useLunar && canLunar
	}
	v.open(title, ui.Vec{X: 420, Y: 446}, func() {
		var enter bool
		if ui.Child("date-fields", ui.Vec{Y: max(1, ui.Available().Y-52)}, 0) {
			ui.Text(tr("datePicker.dateLabel", imguiTaskDateFormat), ui.TextRegular)
			before := draft
			enter = ui.InputSubmit("picker-date", &draft, ui.Vec{X: max(80, ui.Available().X-76)})
			if draft != before {
				invalid = false
				if day, ok := tasks.ParseDay(strings.TrimSpace(draft)); ok {
					selectDay(day)
					wheels = [3]pickerWheel{}
				}
			}
			ui.SameLine()
			if ui.Button(tr("common.today")+"###picker-today", 68, ui.Plain) {
				selectDay(v.a.today)
				draft, invalid = string(selected), false
				wheels = [3]pickerWheel{}
			}
			previousMode := useLunar
			imguiDateLunarToggle(&useLunar, canLunar)
			if useLunar != previousMode {
				wheels = [3]pickerWheel{}
			}
			if day := drawDatePickerWheels(&wheels, selected, lunarDate, useLunar); day != "" {
				if ui.InputActive() {
					ui.ClearActive()
				}
				selectDay(day)
				draft, invalid = string(day), false
			}
			if invalid {
				ui.Wrap(tr("datePicker.invalidDate", "2026-12-09"), ui.TextDanger)
			} else if !canLunar {
				ui.Wrap(tr("datePicker.lunarRange", pickerFirstYear, pickerLastLunarYear), ui.TextSmall)
			}
			ui.Wrap(tr("picker.wheelHelp"), ui.TextSmall)
		}
		ui.EndChild()
		if v.pickerDialogApply(enter) {
			day, ok := tasks.ParseDay(strings.TrimSpace(draft))
			if !ok {
				invalid = true
				return
			}
			*lunar = useLunar
			v.close()
			apply(day)
		}
	})
}

var solarPickerMonths = [...]int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}

func drawDatePickerWheels(w *[3]pickerWheel, solar tasks.Day, lunar tasks.LunarDate, useLunar bool) tasks.Day {
	year, solarMonth, day := solar.CalendarTime().Date()
	month, lastYear := int(solarMonth), pickerLastSolarYear
	if useLunar {
		year, month, day, lastYear = lunar.Year, lunar.Month, lunar.Day, pickerLastLunarYear
	}
	g := beginPickerWheels(3)
	y, yearPicked := g.column(&w[0], 0, "picker-year", tr("datePicker.year"), year-pickerFirstYear, lastYear-pickerFirstYear+1,
		func(i int) string { return strconv.Itoa(i + pickerFirstYear) })
	year = y + pickerFirstYear

	months := solarPickerMonths[:]
	if useLunar {
		months = tasks.LunarMonths(year)
	}
	m, monthPicked := g.column(&w[1], 1, "picker-month", tr("datePicker.month"), pickerMonthIndex(months, month), len(months), func(i int) string {
		if useLunar {
			return tasks.LunarMonthName(months[i])
		}
		return pickerTwoDigits(months[i])
	})
	month = months[m]
	var days int
	if useLunar {
		days = tasks.LunarMonthDays(year, month)
	} else {
		days = time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
	}
	d, dayPicked := g.column(&w[2], 2, "picker-day", tr("datePicker.day"), min(day, days)-1, days, func(i int) string {
		if useLunar {
			return tasks.LunarDayName(i + 1)
		}
		return pickerTwoDigits(i + 1)
	})
	if !yearPicked && !monthPicked && !dayPicked {
		return ""
	}
	if useLunar {
		selected, _ := (tasks.LunarDate{Year: year, Month: month, Day: d + 1}).SolarDay()
		return selected
	}
	return tasks.DayOf(time.Date(year, time.Month(month), d+1, 0, 0, 0, 0, time.UTC))
}

func pickerMonthIndex(months []int, month int) int {
	if i := slices.Index(months, month); i >= 0 {
		return i
	}
	// When changing lunar years, a leap month that doesn't exist in the
	// destination year falls back to the regular month of the same number.
	return slices.Index(months, -month)
}

func pickerTwoDigits(n int) string { return fmt.Sprintf("%02d", n) }

// imguiClockField draws a HH:MM text field and a picker. The hour and minute
// determine where the picker starts, even when the text is not valid yet.
func (v *imguiView) imguiClockField(id, pickerLabel string, value *string, width float32, hour, minute int) {
	ui.Input(id, value, ui.Vec{X: width}, 0)
	ui.SameLine()
	if ui.Button(tr("clockPicker.choose")+"###"+pickerLabel, 96, ui.Plain) {
		v.chooseClock(value, hour, minute)
	}
}

// clockProblem returns a message for a time that does not match HH:MM, or "".
// An empty field is allowed: whether it is required depends on the caller.
func clockProblem(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if _, ok := tasks.ParseClock(value); !ok {
		return tr("clockPicker.invalidFormat")
	}
	return ""
}

// dateProblem returns a message for a date that does not match YYYY-MM-DD.
// An empty field is allowed here; callers enforce their own requirements.
func dateProblem(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if _, ok := tasks.ParseDay(value); !ok {
		return tr("datePicker.invalidFormat")
	}
	return ""
}

// chooseClock edits hours and minutes independently and only writes HH:MM on
// confirmation. The calling form still supports typing the time directly.
func (v *imguiView) chooseClock(value *string, hour, minute int) {
	if hour < 0 || hour > 23 {
		hour = 9
	}
	if minute < 0 || minute > 59 {
		minute = 0
	}
	var hours, minutes pickerWheel
	v.open(tr("clockPicker.title"), ui.Vec{X: 360, Y: 330}, func() {
		if ui.Child("clock-fields", ui.Vec{Y: max(1, ui.Available().Y-52)}, 0) {
			g := beginPickerWheels(2)
			hour, _ = g.column(&hours, 0, "picker-hour", tr("clockPicker.hour"), hour, 24, pickerTwoDigits)
			minute, _ = g.column(&minutes, 1, "picker-minute", tr("clockPicker.minute"), minute, 60, pickerTwoDigits)
			ui.Wrap(tr("picker.wheelHelp"), ui.TextSmall)
		}
		ui.EndChild()
		if v.pickerDialogApply(false) {
			*value = fmt.Sprintf("%02d:%02d", hour, minute)
			v.close()
		}
	})
}

// clockOf returns the hour and minute a picker should show for value, using
// fallback when value is empty or malformed.
func clockOf(value string, fallbackHour, fallbackMinute int) (int, int) {
	if at, ok := tasks.ParseClock(strings.TrimSpace(value)); ok {
		parsed, _ := time.Parse("15:04", at)
		return parsed.Hour(), parsed.Minute()
	}
	return fallbackHour, fallbackMinute
}
