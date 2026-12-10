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

// imguiDateField draws the text field and its "选日期…" button. pickerLabel must
// be unique in the dialog and is part of the button's id.
func (v *imguiView) imguiDateField(id string, value *string, width float32, pickerLabel, title string, fallback tasks.Day, enabled bool) {
	ui.Disabled(!enabled)
	ui.Input(id, value, ui.Vec{X: width}, 0)
	ui.SameLine()
	if ui.Button("选日期…###"+pickerLabel, 88, ui.Plain) {
		v.chooseDate(title, *value, fallback, func(day tasks.Day) { *value = string(day) })
	}
	ui.EndDisabled()
}

// imguiClockField draws a HH:MM text field and a picker. selected is the hour
// and minute pair the picker should start from; a zero or negative value means
// the current text is not a valid time yet.
func (v *imguiView) imguiClockField(id, pickerLabel string, value *string, width float32, hour, minute int) {
	ui.Input(id, value, ui.Vec{X: width}, 0)
	ui.SameLine()
	if ui.Button("选时间…###"+pickerLabel, 88, ui.Plain) {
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
		return "时间格式应为 HH:MM（24 小时制），例如 16:30。"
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
		return "日期格式应为 YYYY-MM-DD，例如 2026-12-10。"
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
	v.open("选择时间", ui.Vec{X: 360, Y: 250}, func() {
		ui.Text("小时", ui.TextRegular)
		ui.SameLine()
		reminderTimeCombo("picker-hour", 24, &hour)
		ui.SameLine()
		ui.Text("分", ui.TextRegular)
		ui.SameLine()
		reminderTimeCombo("picker-minute", 60, &minute)
		p := ui.Cursor()
		p.X += max(0, ui.Available().X-184)
		ui.Place(p)
		if ui.Button("取消", 88, ui.Plain) {
			v.close()
			return
		}
		ui.SameLine()
		if ui.Button("确定", 88, ui.Primary) {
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
