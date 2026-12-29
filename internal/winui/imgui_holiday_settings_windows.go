package winui

import (
	"context"
	"strconv"
	"strings"
	"time"

	"todo-desktop/internal/i18n"
	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

type holidayYearInputs struct{ from, to string }

func newHolidayYearInputs(years tasks.HolidayYears) holidayYearInputs {
	if years == (tasks.HolidayYears{}) {
		return holidayYearInputs{}
	}
	return holidayYearInputs{strconv.Itoa(years.From), strconv.Itoa(years.To)}
}

func (input holidayYearInputs) years() (tasks.HolidayYears, error) {
	from, to := strings.TrimSpace(input.from), strings.TrimSpace(input.to)
	if from == "" && to == "" {
		return tasks.HolidayYears{}, nil
	}
	first, err1 := strconv.Atoi(from)
	last, err2 := strconv.Atoi(to)
	if len(from) != 4 || len(to) != 4 || err1 != nil || err2 != nil || first == 0 || last == 0 {
		return tasks.HolidayYears{}, i18n.Error("holiday.settings.invalid_years")
	}
	years := tasks.HolidayYears{From: first, To: last}
	return years, years.Validate()
}

func (input *holidayYearInputs) set(years tasks.HolidayYears) {
	if years == (tasks.HolidayYears{}) {
		*input = holidayYearInputs{}
		return
	}
	input.from, input.to = strconv.Itoa(years.From), strconv.Itoa(years.To)
}

func (input holidayYearInputs) label(today tasks.Day) string {
	years, err := input.years()
	if err != nil {
		return tr("holiday.settings.rangeInvalid")
	}
	if years == (tasks.HolidayYears{}) {
		years = years.Resolve(holidayCurrentYear(today))
	}
	from, to := holidayYearDays(years)
	if from == "" || to == "" {
		return tr("holiday.settings.rangeDefault")
	}
	return string(from) + " – " + string(to)
}

func (v *imguiView) drawHolidaySettings(next *tasks.Settings, input *holidayYearInputs) {
	a := v.a
	sync := &a.holidaySync
	imguiSettingsCheck("holiday.settings.auto_update", &next.CalendarHolidaySync, ui.Available().X)
	ui.Wrap(tr("holiday.settings.cache_years"), ui.TextTitle)
	rangeWidth := min(float32(360), max(float32(180), ui.Available().X))
	if ui.Button(input.label(v.a.today)+"###holiday-range", rangeWidth, ui.Plain) {
		years, _ := input.years()
		v.editHolidayYearRange(years, func(chosen tasks.HolidayYears) {
			input.set(chosen)
		})
	}
	ui.Tip(tr("holiday.settings.rangeTip"))
	ui.Wrap(tr("holiday.settings.rangeHint", tasks.MaxHolidayYears), ui.TextSmall)
	if sync.cacheLabel == "" {
		sync.cacheLabel = holidayCacheLabel(a.holidays.CachedYears())
	}
	ui.Wrap(sync.cacheLabel, ui.TextSmall)
	ui.Disabled(sync.busy())
	update := ui.Button(tr("holiday.settings.update_now")+"###holiday-update", 0, ui.Plain)
	ui.SameLine()
	importFiles := ui.Button(tr("holiday.settings.import_offline")+"###holiday-import", 0, ui.Plain)
	ui.EndDisabled()
	if update {
		years, err := input.years()
		if err != nil {
			v.warn(trError(err))
		} else {
			now := time.Now()
			a.startHolidayRefresh(now, years.Resolve(now.Year()), holidayManual)
		}
	}
	if importFiles {
		// The native picker runs a modal message loop. Release the ImGui
		// context before Win32 can dispatch another paint or timer message.
		v.onFrame(v.pickHolidayImport)
	}
	if sync.result != nil {
		ui.SameLine()
		ui.Disabled(sync.stopping)
		if ui.Button(tr("holiday.settings.stop")+"###holiday-stop", 0, ui.Plain) {
			sync.stop()
		}
		ui.EndDisabled()
	}
	ui.Wrap(tr("holiday.settings.import_hint"), ui.TextSmall)
	switch {
	case sync.choosing:
		ui.Text(tr("holiday.settings.choosing"), ui.TextSmall)
	case sync.stopping:
		ui.Text(tr("holiday.settings.stopping"), ui.TextSmall)
	case sync.result != nil:
		ui.Text(holidaySettingsProgress(sync.job), ui.TextSmall)
	case sync.message != "":
		ui.Wrap(sync.message, ui.TextRegular)
	}
	if !sync.busy() && sync.details != nil && ui.Button(tr("holiday.settings.error_details")+"###holiday-errors", 0, ui.Link) {
		v.warn(trError(sync.details))
	}
}

func holidaySettingsProgress(job holidayJob) string {
	switch job {
	case holidayManual:
		return tr("holiday.settings.updating_manual")
	case holidayImport:
		return tr("holiday.settings.importing")
	default:
		return tr("holiday.settings.updating_automatic")
	}
}

func (v *imguiView) pickHolidayImport() {
	a := v.a
	sync := &a.holidaySync
	if sync.busy() {
		return
	}
	sync.choosing = true
	paths, err := chooseHolidayFiles(a.h)
	sync.choosing = false
	if err != nil {
		v.warn(trError(err))
	} else if len(paths) != 0 {
		sync.start(a.ctx, holidayImport, func(ctx context.Context) (tasks.HolidayBatch, error) {
			return a.holidays.ImportFiles(ctx, paths)
		})
	}
	invalidatePaint(a.h)
}

func holidayCacheLabel(years []int) string {
	if len(years) == 0 {
		return tr("holiday.settings.cache_empty")
	}
	var ranges []string
	separator := tr("holiday.settings.cache_separator")
	for i := 0; i < len(years); {
		start := years[i]
		for i++; i < len(years) && years[i] == years[i-1]+1; i++ {
		}
		end := years[i-1]
		if start == end {
			ranges = append(ranges, strconv.Itoa(start))
		} else {
			ranges = append(ranges, strconv.Itoa(start)+"–"+strconv.Itoa(end))
		}
		if len(ranges) == 8 && i < len(years) {
			return tr("holiday.settings.cache_more", len(years), strings.Join(ranges, separator))
		}
	}
	return tr("holiday.settings.cache_count", len(years), strings.Join(ranges, separator))
}
