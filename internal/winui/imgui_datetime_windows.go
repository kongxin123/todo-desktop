//go:build cgo

package winui

import (
	"fmt"
	"slices"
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

// imguiDateLunarToggleInline is the compact 公历/农历 switch that shares the
// row with the date field. It keeps the same hit targets and underline style.
func imguiDateLunarToggleInline(lunar *bool, allowLunar bool, width float32) {
	p := ui.Cursor()
	solar := imguiBoardRect{p.X, p.Y, width / 2, epControlHeight}
	other := imguiBoardRect{p.X + width/2, p.Y, width / 2, epControlHeight}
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
			x, y := tab.r.x+tab.r.w/2, tab.r.y+tab.r.h-3
			ui.Rule(imguiBoardPoint(x-10, y), imguiBoardPoint(x+10, y), ui.Accent)
		}
		if tab.hit.Focused && tab.hit.NavVisible {
			tab.r.inset(1, 1).box(ui.NoColor, ui.Focus, epRadius)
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

// chooseDate shows a month grid with weekday columns and a summary line
// naming the weekday of the selected date. The typed field, grid and lunar
// switch stay in sync; the caller gets a Gregorian date only on confirmation.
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
	_, canLunar := tasks.LunarOf(selected)
	useLunar, invalid := *lunar && canLunar, false
	st := &datePickerState{selected: selected, useLunar: useLunar}
	st.showDay(selected)
	selectDay := func(day tasks.Day) {
		st.showDay(day)
		_, canLunar = tasks.LunarOf(day)
		st.useLunar = st.useLunar && canLunar
	}
	v.open(title, ui.Vec{X: 480, Y: 640}, func() {
		var enter bool
		if ui.Child("date-fields", ui.Vec{Y: max(1, ui.Available().Y-52)}, 0) {
			ui.Text(tr("datePicker.dateLabel", imguiTaskDateFormat), ui.TextRegular)
			before := draft
			enter = ui.InputSubmit("picker-date", &draft, ui.Vec{X: max(80, ui.Available().X-196)})
			if draft != before {
				invalid = false
				if day, ok := tasks.ParseDay(strings.TrimSpace(draft)); ok {
					selectDay(day)
				}
			}
			ui.SameLine()
			if ui.Button(tr("common.today")+"###picker-today", 68, ui.Plain) {
				selectDay(v.a.today)
				draft, invalid = string(st.selected), false
			}
			ui.SameLine()
			// Keep the 公历/农历 switch on the same row as the date field so
			// the weekday grid below stays compact.
			imguiDateLunarToggleInline(&st.useLunar, canLunar, 112)
			if st.useLunar != useLunar {
				st.showDay(st.selected)
				useLunar = st.useLunar
			}
			ui.Space(8)
			p, width := ui.Cursor(), ui.Available().X
			card := imguiBoardRect{p.X, p.Y, width, datePickerCardHeight}
			v.drawDatePickerCalendar(card, st, func(day tasks.Day) {
				if ui.InputActive() {
					ui.ClearActive()
				}
				selectDay(day)
				draft, invalid = string(st.selected), false
			})
			summaryY := card.y + card.h + 10
			first, second := v.datePickerSummaryLines(st)
			imguiBoardRect{p.X + 2, summaryY, width - 4, 24}.text(first, ui.Ink, 16, 0)
			if invalid {
				imguiBoardRect{p.X + 2, summaryY + 26, width - 4, 20}.text(tr("datePicker.invalidDate", "2026-12-09"), ui.DangerInk, epSmallFontSize, 0)
			} else {
				imguiBoardRect{p.X + 2, summaryY + 26, width - 4, 20}.text(second, ui.MutedInk, epSmallFontSize, 0)
			}
			imguiBoardRect{p.X + 2, summaryY + 52, width - 4, 18}.text(tr("datePicker.weekdayHelp"), ui.MutedInk, epSmallFontSize, 0)
			ui.Place(ui.Vec{X: p.X, Y: summaryY + 70})
			ui.Space(0)
		}
		ui.EndChild()
		if v.pickerDialogApply(enter) {
			day, ok := tasks.ParseDay(strings.TrimSpace(draft))
			if !ok {
				invalid = true
				return
			}
			*lunar = st.useLunar
			v.close()
			apply(day)
		}
	})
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
