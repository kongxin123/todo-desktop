//go:build cgo

package winui

import (
	"strconv"
	"strings"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

// reminderIntervalText formats a repeat interval for labels. Zero means the
// channel is off; whole days and hours stay short in narrow controls.
func reminderIntervalText(minutes int) string {
	switch {
	case minutes <= 0:
		return "—"
	case minutes%1440 == 0:
		return tr("settings.reminders.daysValue", minutes/1440)
	case minutes%60 == 0:
		return tr("settings.reminders.hoursValue", minutes/60)
	default:
		return tr("settings.reminders.minutesValue", minutes)
	}
}

// advanceLeadText formats one preparation lead the same way.
func advanceLeadText(minutes int) string {
	switch {
	case minutes <= 0:
		return "—"
	case minutes%1440 == 0:
		return tr("settings.reminders.daysAhead", minutes/1440)
	case minutes%60 == 0:
		return tr("settings.reminders.hoursAhead", minutes/60)
	default:
		return tr("settings.reminders.minutesAhead", minutes)
	}
}

// advanceLeadSummary joins every configured lead for a defaults hint.
func advanceLeadSummary(offsets []int) string {
	if len(offsets) == 0 {
		return tr("reminder.disabled")
	}
	parts := make([]string, len(offsets))
	for i, lead := range offsets {
		parts[i] = advanceLeadText(lead)
	}
	return strings.Join(parts, " · ")
}

// reminderDefaultsDraft holds the text fields of the Settings page so a
// half-typed number survives across frames. The values resolve on save.
type reminderDefaultsDraft struct {
	overdueEnabled bool
	desktopText    string
	dingtalkText   string
	advanceEnabled bool
	offsetTexts    []string
}

func newReminderDefaultsDraft(s tasks.Settings) *reminderDefaultsDraft {
	overdue := s.EffectiveOverdueOptions()
	advance := s.EffectiveAdvanceOptions()
	draft := &reminderDefaultsDraft{
		overdueEnabled: overdue.Enabled,
		desktopText:    strconv.Itoa(overdue.DesktopMinutes),
		dingtalkText:   strconv.Itoa(overdue.DingTalkMinutes),
		advanceEnabled: advance.Enabled,
	}
	for _, lead := range advance.Offsets {
		draft.offsetTexts = append(draft.offsetTexts, strconv.Itoa(lead))
	}
	if draft.advanceEnabled && len(draft.offsetTexts) == 0 {
		draft.offsetTexts = []string{strconv.Itoa(3 * 24 * 60)}
	}
	return draft
}

// apply resolves the draft into Settings. Invalid text becomes zero so the
// domain validation reports the exact problem instead of silently keeping an
// old value.
func (d *reminderDefaultsDraft) apply(next *tasks.Settings) {
	minutes := func(text string) int {
		n, err := strconv.Atoi(strings.TrimSpace(text))
		if err != nil {
			return 0
		}
		return n
	}
	overdue := tasks.OverdueOptions{Enabled: d.overdueEnabled,
		DesktopMinutes: minutes(d.desktopText), DingTalkMinutes: minutes(d.dingtalkText)}
	var offsets []int
	for _, text := range d.offsetTexts {
		value := strings.TrimSpace(text)
		if value == "" {
			continue
		}
		n, err := strconv.Atoi(value)
		if err != nil {
			// Keep an unparsable entry as zero so validation rejects the save
			// instead of dropping the field without a message.
			offsets = append(offsets, 0)
			continue
		}
		offsets = append(offsets, n)
	}
	next.OverdueReminder = &overdue
	next.AdvanceReminder = &tasks.AdvanceOptions{Enabled: d.advanceEnabled, Offsets: offsets}
}

// drawReminderDefaults edits the Settings defaults for overdue repeats and
// advance reminders. The draft is resolved into Settings by the dialog's save
// handler, so switching tabs keeps the edits.
func (v *imguiView) drawReminderDefaults(draft *reminderDefaultsDraft) {
	ui.Text(tr("settings.reminders.title"), ui.TextTitle)
	imguiSettingsCheck("settings.reminders.overdue", &draft.overdueEnabled, ui.Available().X)
	if draft.overdueEnabled {
		ui.Wrap(tr("settings.reminders.overdueHint"), ui.TextSmall)
		for i, field := range []struct {
			labelKey string
			value    *string
		}{
			{"settings.reminders.desktop", &draft.desktopText},
			{"settings.reminders.dingtalk", &draft.dingtalkText},
		} {
			ui.Text(tr(field.labelKey), ui.TextRegular)
			ui.SameLine()
			ui.Input("overdue-interval/"+strconv.Itoa(i), field.value, ui.Vec{X: 78}, 0)
			ui.SameLine()
			ui.Text(tr("settings.reminders.minutes"), ui.TextRegular)
			if n, ok := parseReminderMinutes(*field.value); !ok || n < 0 {
				ui.SameLine()
				ui.Text(tr("settings.reminders.invalidInterval"), ui.TextDanger)
			}
		}
		ui.Wrap(tr("settings.reminders.intervalHint"), ui.TextSmall)
	}
	ui.Line()
	imguiSettingsCheck("settings.reminders.advance", &draft.advanceEnabled, ui.Available().X)
	if draft.advanceEnabled {
		ui.Wrap(tr("settings.reminders.advanceHint"), ui.TextSmall)
		drawAdvanceOffsetInputs("settings-advance", &draft.offsetTexts)
		ui.Wrap(tr("settings.reminders.hoursHint"), ui.TextSmall)
	}
}

func parseReminderMinutes(text string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	return n, err == nil
}

// drawAdvanceOffsetInputs edits up to MaxAdvanceOffsets minute values. Inputs
// keep their text in the draft so a half-typed number is not discarded while
// the dialog stays open.
func drawAdvanceOffsetInputs(id string, offsets *[]string) {
	for i := range *offsets {
		ui.Text(tr("settings.reminders.offset", i+1), ui.TextRegular)
		ui.SameLine()
		ui.Input(id+"/"+strconv.Itoa(i), &(*offsets)[i], ui.Vec{X: 90}, 0)
		ui.SameLine()
		ui.Text(tr("settings.reminders.minutes"), ui.TextRegular)
		if len(*offsets) > 1 {
			ui.SameLine()
			if ui.Button(tr("settings.reminders.removeOffset")+"###"+id+"-remove-"+strconv.Itoa(i), 72, ui.Plain) {
				*offsets = append(append([]string(nil), (*offsets)[:i]...), (*offsets)[i+1:]...)
				return
			}
		}
	}
	if len(*offsets) < tasks.MaxAdvanceOffsets {
		if ui.Button(tr("settings.reminders.addOffset")+"###"+id+"-add", 132, ui.Plain) {
			*offsets = append(*offsets, strconv.Itoa(defaultAdvanceLead(len(*offsets))))
		}
	}
}

// defaultAdvanceLead suggests a new lead that is shorter than the previous one.
func defaultAdvanceLead(count int) int {
	switch count {
	case 0:
		return 3 * 24 * 60
	case 1:
		return 3 * 60
	default:
		return 30
	}
}
