//go:build cgo

package winui

import (
	"fmt"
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

// imguiDateLunarToggle is the "公历 / 农历" switch at the top of the date
// picker. Each half is its own hit target, so a click or keyboard activation
// selects exactly that calendar; the current choice is underlined.
func imguiDateLunarToggle(id string, lunar *bool, width float32) {
	pos := ui.Cursor()
	half := width / 2
	solar := ui.Hit("date-solar/"+id, ui.Vec{X: half, Y: 24})
	ui.Place(ui.Vec{X: pos.X + half, Y: pos.Y})
	lunarHit := ui.Hit("date-lunar/"+id, ui.Vec{X: half, Y: 24})
	ui.Place(ui.Vec{X: pos.X, Y: pos.Y})
	if solar.Pressed {
		*lunar = false
	}
	if lunarHit.Pressed {
		*lunar = true
	}
	ink, muted := ui.TextColor, ui.MutedInk
	solarInk, lunarInk := ink, muted
	if *lunar {
		solarInk, lunarInk = muted, ink
	}
	ui.TextAt(ui.Vec{X: pos.X, Y: pos.Y}, ui.Vec{X: pos.X + half, Y: pos.Y + 24}, tr("datePicker.solarShort"), solarInk, epSmallFontSize, .5)
	ui.TextAt(ui.Vec{X: pos.X + half, Y: pos.Y}, ui.Vec{X: pos.X + width, Y: pos.Y + 24}, tr("datePicker.lunarShort"), lunarInk, epSmallFontSize, .5)
	underline := func(x float32, on bool) {
		if on {
			ui.Rule(ui.Vec{X: pos.X + x, Y: pos.Y + 22}, ui.Vec{X: pos.X + x + 18, Y: pos.Y + 22}, ui.Accent)
		}
	}
	underline(4, !*lunar)
	underline(half+4, *lunar)
	if (solar.Focused || lunarHit.Focused) && (solar.NavVisible || lunarHit.NavVisible) {
		ui.Box(pos, ui.Vec{X: pos.X + width, Y: pos.Y + 24}, ui.NoColor, ui.Accent, epRadius)
	}
	ui.Tip(tr("datePicker.lunarToggleHelp"))
	ui.Space(24)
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

// chooseClock opens a small hour and minute picker. It writes the canonical
// HH:MM form into value only when confirmed.
func (v *imguiView) chooseClock(value *string, hour, minute int) {
	if hour < 0 || hour > 23 {
		hour = 9
	}
	if minute < 0 || minute > 59 {
		minute = 0
	}
	v.open(tr("clockPicker.title"), ui.Vec{X: 360, Y: 250}, func() {
		ui.Text(tr("clockPicker.hour"), ui.TextRegular)
		ui.SameLine()
		reminderTimeCombo("picker-hour", 24, &hour)
		ui.SameLine()
		ui.Text(tr("clockPicker.minute"), ui.TextRegular)
		ui.SameLine()
		reminderTimeCombo("picker-minute", 60, &minute)
		p := ui.Cursor()
		p.X += max(0, ui.Available().X-184)
		ui.Place(p)
		if ui.Button(tr("common.cancel")+"###clock-picker-cancel", 88, ui.Plain) {
			v.close()
			return
		}
		ui.SameLine()
		if ui.Button(tr("common.confirm")+"###clock-picker-confirm", 88, ui.Primary) {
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
