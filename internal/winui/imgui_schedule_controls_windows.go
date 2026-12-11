//go:build cgo

package winui

import (
	"strconv"
	"strings"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

func (v *imguiView) drawScheduleControls(r imguiBoardRect) {
	const dateWidth, daysWidth, quickWidth, gap = 156, 128, 88, 8
	ui.Place(r.start())
	if ui.Button(tr("datePicker.schedule.start", v.scheduleStart)+"###schedule-start", dateWidth, ui.Plain) {
		v.chooseScheduleStart()
	}
	ui.Tip(tr("datePicker.title.scheduleStart"))
	ui.SameLine()
	if ui.Button(tr("datePicker.schedule.days", v.a.state.Settings.ScheduleDays)+"###schedule-days", daysWidth, ui.Plain) {
		v.editScheduleDays()
	}

	quickX := r.x + r.w - 3*quickWidth - 2*gap
	helpX := r.x + dateWidth + daysWidth + 3*gap
	if quickX-helpX >= 292 {
		imguiBoardRect{helpX, r.y, quickX - helpX - gap, r.h}.text(tr("datePicker.schedule.help"), ui.MutedInk, epSmallFontSize, 0)
	}
	for i, label := range [...]string{
		tr("common.today") + "###schedule-today",
		tr("datePicker.schedule.tomorrow") + "###schedule-tomorrow",
		tr("datePicker.schedule.inTwoDays") + "###schedule-in-two-days",
	} {
		day := v.a.today.Add(i)
		ui.Place(imguiBoardPoint(quickX+float32(i)*(quickWidth+gap), r.y))
		ui.Disabled(day == "")
		if ui.Button(label, quickWidth, ui.Plain) {
			v.setSchedulePage(day)
		}
		ui.EndDisabled()
	}
}

func (v *imguiView) editScheduleDays() {
	draft := strconv.Itoa(v.a.state.Settings.ScheduleDays)
	invalid, focus := false, true
	v.open(tr("datePicker.schedule.daysTitle"), ui.Vec{X: 392, Y: 222}, func() {
		var enter bool
		if ui.Child("schedule-days-fields", ui.Vec{Y: max(1, ui.Available().Y-52)}, 0) {
			ui.Text(tr("datePicker.schedule.daysLabel", tasks.MaxScheduleDays), ui.TextRegular)
			if focus {
				ui.FocusNext(true)
				focus = false
			}
			enter = ui.InputActive() && ui.KeyPressed(ui.Enter)
			if ui.Input("schedule-days", &draft, ui.Vec{X: 128}, 0) {
				invalid = false
			}
			if invalid {
				ui.Wrap(tr("datePicker.schedule.invalidDays", tasks.MaxScheduleDays), ui.TextDanger)
			} else {
				ui.Wrap(tr("datePicker.schedule.daysHelp"), ui.TextSmall)
			}
		}
		ui.EndChild()
		if v.pickerDialogApply(enter) {
			days, err := strconv.Atoi(strings.TrimSpace(draft))
			if err != nil || days < 1 || days > tasks.MaxScheduleDays {
				invalid = true
				return
			}
			if days != v.a.state.Settings.ScheduleDays {
				if err := v.update(func(s *tasks.State) error { s.Settings.ScheduleDays = days; return nil }); err != nil {
					v.warn(trError(err))
					return
				}
				if !v.scheduleIncludes(v.a.day) {
					v.setSchedulePage(v.scheduleStart)
				}
			}
			v.close()
		}
	})
}

func (v *imguiView) chooseScheduleStart() {
	// The schedule header has no stored calendar choice; start in solar.
	lunar := false
	v.chooseDate(tr("datePicker.title.scheduleStart"), string(v.scheduleStart), v.a.today, &lunar, v.setSchedulePage)
}
