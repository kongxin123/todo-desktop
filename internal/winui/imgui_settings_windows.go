package winui

import (
	"strconv"
	"strings"
	"time"

	"todo-desktop/internal/dingtalk"
	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

var imguiFontChoices = [...]struct {
	style    tasks.FontStyle
	font     ui.Font
	labelKey string
}{
	{tasks.FontSystem, ui.SystemFont, "settings.font.system"},
	{tasks.FontYaHei, ui.YaHeiFont, "settings.font.yahei"},
	{tasks.FontYaHeiBold, ui.YaHeiBoldFont, "settings.font.yahei_bold"},
	{tasks.FontDengXian, ui.DengXianFont, "settings.font.dengxian"},
	{tasks.FontSimSun, ui.SimSunFont, "settings.font.simsun"},
}

func imguiFontIndex(style tasks.FontStyle) int {
	for i, choice := range imguiFontChoices {
		if choice.style == style {
			return i
		}
	}
	return 0
}

func minColumnsLabel(n int) string {
	if n == 1 {
		return tr("settings.tasks.column_count_one", n)
	}
	return tr("settings.tasks.column_count", n)
}

func fontSizeLabel(size int) string {
	if size == tasks.DefaultFontSize {
		return tr("settings.font.default_size", size)
	}
	return tr("settings.font.size", size)
}

func drawFontSettings(next *tasks.Settings, available [len(imguiFontChoices)]bool) {
	width := ui.Available().X
	ui.Text(tr("settings.font.size_label"), ui.TextRegular)
	ui.SameLine()
	current := next.EffectiveFontSize()
	if ui.Combo("font-size", fontSizeLabel(current), min(152, max(1, ui.Available().X))) {
		for size := tasks.MinFontSize; size <= tasks.MaxFontSize; size++ {
			if imguiBoardOption(strconv.Itoa(size), fontSizeLabel(size), size == current) {
				next.FontSize = size
				if size == tasks.DefaultFontSize {
					next.FontSize = 0
				}
			}
		}
		ui.EndCombo()
	}
	if width >= 580 {
		ui.SameLine()
	}
	ui.Text(tr("settings.font.style_label"), ui.TextRegular)
	ui.SameLine()
	selected := imguiFontIndex(next.FontStyle)
	if ui.Combo("font-style", tr(imguiFontChoices[selected].labelKey), min(272, max(1, ui.Available().X))) {
		for i, choice := range imguiFontChoices {
			label := tr(choice.labelKey)
			if !available[i] {
				label = tr("settings.font.not_installed_option", label)
			}
			ui.Disabled(!available[i])
			if imguiBoardOption("font/"+string(choice.style), label, i == selected) {
				next.FontStyle = choice.style
			}
			ui.EndDisabled()
		}
		ui.EndCombo()
	}
	if !available[imguiFontIndex(next.FontStyle)] {
		ui.Wrap(tr("settings.font.not_installed_hint"), ui.TextMuted)
	}
	ui.Wrap(tr("settings.font.scaling_hint"), ui.TextSmall)
}

// ui.Check uses its whole label as both ID and painted text. Keep the
// settings checkbox's hit target independent of the translated label.
func imguiSettingsCheck(key string, checked *bool, width float32) bool {
	p := ui.Cursor()
	hit := ui.Hit(key, ui.Vec{X: max(1, width), Y: 24})
	if hit.Pressed {
		*checked = !*checked
	}
	fill, edge, ink := ui.Panel, ui.Border, ui.TextColor
	if hit.Hovered {
		edge = ui.Accent
	}
	if *checked {
		fill, edge, ink = ui.AccentFill, ui.Accent, ui.AccentText
	}
	ui.Box(ui.Vec{X: p.X, Y: p.Y + 5}, ui.Vec{X: p.X + 14, Y: p.Y + 19}, fill, edge, 2)
	if *checked {
		ui.Rule(ui.Vec{X: p.X + 3.5, Y: p.Y + 12}, ui.Vec{X: p.X + 6, Y: p.Y + 15}, ui.OnAccent)
		ui.Rule(ui.Vec{X: p.X + 6, Y: p.Y + 15}, ui.Vec{X: p.X + 10.5, Y: p.Y + 9}, ui.OnAccent)
	}
	ui.TextAt(ui.Vec{X: p.X + 22, Y: p.Y}, ui.Vec{X: p.X + width, Y: p.Y + 24}, tr(key), ink, 14, 0)
	return hit.Pressed
}

type settingsActionField struct {
	labelKey string
	value    *tasks.Action
}

func drawSettingsActions(idPrefix string, fields []settingsActionField, actions []tasks.Action, text func(tasks.Action) string) {
	const minWidth, gap = 208, 14
	available := ui.Available().X
	columns := min(3, max(1, int((available+gap)/(minWidth+gap))))
	width := max(1, (available-gap*float32(columns-1))/float32(columns))
	var row ui.Vec
	for i, field := range fields {
		if i%columns == 0 {
			row = ui.Cursor()
		}
		x := row.X + float32(i%columns)*(width+gap)
		ui.Place(ui.Vec{X: x, Y: row.Y})
		ui.Text(tr(field.labelKey), ui.TextRegular)
		ui.Place(ui.Vec{X: x, Y: row.Y + 23})
		if ui.Combo(idPrefix+strconv.Itoa(i), text(*field.value), width) {
			for _, action := range actions {
				if imguiBoardOption(string(action), text(action), *field.value == action) {
					*field.value = action
				}
			}
			ui.EndCombo()
		}
	}
}

type settingsTab int

const (
	settingsGeneral settingsTab = iota
	settingsAppearance
	settingsCalendar
	settingsTasks
	settingsReminders
	settingsDingTalk
)

var settingsTabKeys = [...]string{
	settingsGeneral:    "settings.tab.general",
	settingsAppearance: "settings.appearance.title",
	settingsCalendar:   "settings.tab.calendar",
	settingsTasks:      "settings.tab.tasks",
	settingsReminders:  "settings.tab.reminders",
	settingsDingTalk:   "settings.tab.dingtalk",
}

func (v *imguiView) settingsEditor() {
	a := v.a
	next := a.state.Settings
	a.reloadLanguages()
	holidayYears := newHolidayYearInputs(next.CalendarHolidayYears)
	var fontAvailable [len(imguiFontChoices)]bool
	for i, choice := range imguiFontChoices {
		fontAvailable[i] = ui.FontAvailable(choice.font)
	}
	drawStartup := v.startupSetting()
	modalID := v.modalID + 1
	v.testResult = ""
	tab, revealSecrets := settingsGeneral, [2]bool{}
	var themePreview int
	cleanup := newCleanupDraft(next.CompletedCleanupMinutes)
	reminders := newReminderDefaultsDraft(next)
	// Only write the reminder draft back once its page was actually shown;
	// saving from another tab must not turn a "follow the defaults" setting
	// into an explicit copy of today's defaults.
	remindersVisited := false
	v.open(tr("settings.title"), ui.Vec{X: 704, Y: 622}, func() {
		p := ui.Cursor()
		strip := imguiBoardRect{p.X, p.Y, ui.Available().X, epControlHeight}
		selected := settingsTab(drawImguiTabs(strip, "settings-tab/", settingsTabKeys[:], int(tab)))
		if selected != tab {
			tab, revealSecrets = selected, [2]bool{}
		}
		ui.Place(ui.Vec{X: p.X, Y: p.Y + epControlHeight + 12})
		if ui.Child("settings/"+settingsTabKeys[tab], imguiTaskDialogBodySize(), 0) {
			switch tab {
			case settingsGeneral:
				v.drawLanguageSettings(&next)
				drawStartup()
				ui.Line()
				v.drawUpdateSettings(&next.AutoCheckUpdates)
			case settingsAppearance:
				v.drawThemeSettings(&next)
				ui.Line()
				drawFontSettings(&next, fontAvailable)
				ui.Line()
				drawThemePreview(next.EffectiveThemeFor(a.presets, a.darkMode()).Palette(), &themePreview)
			case settingsCalendar:
				v.drawCalendarSettings(&next, &holidayYears)
			case settingsTasks:
				v.drawTaskSettings(&next, cleanup)
			case settingsReminders:
				remindersVisited = true
				v.drawReminderDefaults(reminders)
			case settingsDingTalk:
				v.drawRobotSettings(&next.Robot, &revealSecrets, modalID)
			}
		}
		ui.EndChild()
		if !v.taskDialogFooter(tr("common.cancel"), tr("settings.save")) {
			return
		}
		if remindersVisited {
			reminders.apply(&next)
		}
		cleanup.apply(&next)
		values, fixTab, err := prepareSettings(next, holidayYears)
		if err != nil {
			tab, revealSecrets = fixTab, [2]bool{}
			v.warn(trError(err))
			return
		}
		v.saveSettings(values)
	})
}

func (v *imguiView) startupSetting() func() {
	a := v.a
	registered, currentPath, startupErr := a.startup.status()
	return func() {
		want := registered
		ui.Disabled(startupErr != nil)
		toggled := imguiSettingsCheck("settings.startup.toggle", &want, ui.Available().X)
		ui.EndDisabled()
		if toggled {
			err := a.startup.set(want)
			registered, currentPath, startupErr = a.startup.status()
			if err != nil {
				v.warn(trError(err))
			}
		}
		switch {
		case startupErr != nil:
			ui.Wrap(tr("settings.startup.unavailable"), ui.TextDanger)
		case registered && !currentPath:
			ui.Wrap(tr("settings.startup.other_location"), ui.TextSmall)
		case registered:
			ui.Wrap(tr("settings.startup.registered"), ui.TextSmall)
		default:
			ui.Wrap(tr("settings.startup.not_registered"), ui.TextSmall)
		}
	}
}

func (v *imguiView) drawCalendarSettings(next *tasks.Settings, years *holidayYearInputs) {
	ui.Text(tr("settings.calendar.title"), ui.TextTitle)
	markWidth := ui.Available().X
	oneRow := markWidth >= 552
	if oneRow {
		markWidth = (markWidth - 16) / 3
	}
	for i, mark := range [...]struct {
		key     string
		checked *bool
	}{
		{"settings.calendar.lunar", &next.CalendarLunar},
		{"settings.calendar.festivals", &next.CalendarFestival},
		{"settings.calendar.workdays", &next.CalendarWorkday},
	} {
		if i > 0 && oneRow {
			ui.SameLine()
		}
		imguiSettingsCheck(mark.key, mark.checked, markWidth)
	}
	ui.Wrap(tr("settings.calendar.marks_hint"), ui.TextSmall)
	imguiSettingsCheck("settings.calendar.wheel", &next.CalendarWheel, ui.Available().X)
	ui.Wrap(tr("settings.calendar.wheel_hint"), ui.TextSmall)
	ui.Line()
	v.drawHolidaySettings(next, years)
}

// cleanupDraft holds the Settings page's auto-cleanup fields so a
// half-typed delay survives across frames and switching tabs.
type cleanupDraft struct {
	enabled bool
	amount  string
	unit    int // 0 minutes, 1 hours, 2 days
}

func newCleanupDraft(minutes int) *cleanupDraft {
	d := &cleanupDraft{enabled: minutes > 0}
	switch {
	case minutes > 0 && minutes%(24*60) == 0:
		d.amount, d.unit = strconv.Itoa(minutes/(24*60)), 2
	case minutes > 0 && minutes%60 == 0:
		d.amount, d.unit = strconv.Itoa(minutes/60), 1
	case minutes > 0:
		d.amount, d.unit = strconv.Itoa(minutes), 0
	default:
		d.amount, d.unit = "7", 2
	}
	return d
}

func (d *cleanupDraft) minutes() (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(d.amount))
	if err != nil {
		return 0, false
	}
	switch d.unit {
	case 0:
		return n, true
	case 1:
		return n * 60, true
	default:
		return n * 24 * 60, true
	}
}

func (d *cleanupDraft) apply(next *tasks.Settings) {
	if !d.enabled {
		next.CompletedCleanupMinutes = 0
		return
	}
	if minutes, ok := d.minutes(); ok {
		next.CompletedCleanupMinutes = minutes
	} else {
		next.CompletedCleanupMinutes = -1
	}
}

func cleanupDelayLabel(minutes int) string {
	switch {
	case minutes <= 0:
		return tr("settings.tasks.cleanup.never")
	case minutes%(24*60) == 0:
		return tr("settings.tasks.cleanup.days", minutes/(24*60))
	case minutes%60 == 0:
		return tr("settings.tasks.cleanup.hours", minutes/60)
	default:
		return tr("settings.tasks.cleanup.minutes", minutes)
	}
}

func (v *imguiView) drawCleanupSettings(d *cleanupDraft) {
	ui.Line()
	ui.Text(tr("settings.tasks.cleanup.title"), ui.TextTitle)
	ui.Text(tr("settings.tasks.cleanup.mode"), ui.TextRegular)
	ui.SameLine()
	never, after := tr("settings.tasks.cleanup.never"), tr("settings.tasks.cleanup.afterMode")
	preview := never
	if d.enabled {
		preview = after
	}
	if ui.Combo("cleanup-mode", preview, 176) {
		if imguiBoardOption("cleanup-never", never, !d.enabled) {
			d.enabled = false
		}
		if imguiBoardOption("cleanup-after", after, d.enabled) {
			d.enabled = true
		}
		ui.EndCombo()
	}
	ui.Space(2)
	if d.enabled {
		unitLabels := [...]string{
			tr("settings.tasks.cleanup.minutesUnit"),
			tr("settings.tasks.cleanup.hoursUnit"),
			tr("settings.tasks.cleanup.daysUnit"),
		}
		ui.Text(tr("settings.tasks.cleanup.lead"), ui.TextRegular)
		ui.SameLine()
		ui.Input("cleanup-amount", &d.amount, ui.Vec{X: 88}, 0)
		ui.SameLine()
		if ui.Combo("cleanup-unit", unitLabels[d.unit], 92) {
			for i, label := range unitLabels {
				if imguiBoardOption("cleanup-unit/"+strconv.Itoa(i), label, i == d.unit) {
					d.unit = i
				}
			}
			ui.EndCombo()
		}
		ui.SameLine()
		ui.Text(tr("settings.tasks.cleanup.trail"), ui.TextRegular)
		limit := tasks.MaxCompletedCleanupMinutes
		if d.unit == 1 {
			limit /= 60
		} else if d.unit == 2 {
			limit /= 24 * 60
		}
		if minutes, ok := d.minutes(); !ok || minutes < tasks.MinCompletedCleanupMinutes || minutes > tasks.MaxCompletedCleanupMinutes {
			ui.Wrap(tr("settings.tasks.cleanup.invalid", 1, limit), ui.TextDanger)
		} else {
			cutoff := time.Now().Add(-time.Duration(minutes) * time.Minute).Format("2006-01-02 15:04")
			ui.Wrap(tr("settings.tasks.cleanup.afterPreview", cleanupDelayLabel(minutes), cutoff), ui.TextSmall)
		}
	}
	ui.Wrap(tr("settings.tasks.cleanup.hint"), ui.TextSmall)
}

func drawTimelineSettings(next *tasks.Settings) {
	ui.Text(tr("settings.timeline.title"), ui.TextTitle)
	imguiSettingsCheck("settings.timeline.adaptive", &next.TimelineAdaptive, ui.Available().X)
	ui.Wrap(tr("settings.timeline.adaptive_hint"), ui.TextSmall)
}

func (v *imguiView) drawTaskSettings(next *tasks.Settings, cleanup *cleanupDraft) {
	ui.Text(tr("settings.tasks.title"), ui.TextTitle)
	if ui.Button(tr("settings.tasks.categories")+"###settings-categories", 0, ui.Plain) {
		v.categoryEditor()
	}
	ui.SameLine()
	if ui.Button(tr("settings.tasks.colors")+"###settings-colors", 0, ui.Plain) {
		v.colorEditor()
	}
	ui.Space(4)
	ui.Text(tr("settings.tasks.min_columns"), ui.TextRegular)
	ui.SameLine()
	if ui.Combo("checklist-min-columns", minColumnsLabel(next.EffectiveChecklistMinColumns()), 136) {
		for n := tasks.MinChecklistMinColumns; n <= tasks.MaxChecklistMinColumns; n++ {
			if imguiBoardOption("min-columns/"+strconv.Itoa(n), minColumnsLabel(n), n == next.EffectiveChecklistMinColumns()) {
				next.ChecklistMinColumns = n
			}
		}
		ui.EndCombo()
	}
	ui.Wrap(tr("settings.tasks.columns_hint"), ui.TextSmall)
	ui.Wrap(tr("settings.tasks.layout_hint"), ui.TextSmall)
	ui.Line()
	drawTimelineSettings(next)
	ui.Line()
	ui.Text(tr("settings.gestures.title"), ui.TextTitle)
	drawSettingsActions("gesture/", []settingsActionField{
		{"settings.gestures.left_click", &next.SingleClick},
		{"settings.gestures.right_click", &next.RightClick},
		{"settings.gestures.double_click", &next.DoubleClick},
		{"settings.gestures.wheel_click", &next.WheelClick},
		{"settings.gestures.wheel_double_click", &next.WheelDoubleClick},
	}, tasks.Actions[:], actionText)
	ui.Wrap(tr("settings.gestures.task_hint"), ui.TextSmall)
	ui.Wrap(tr("settings.gestures.wheel_hint"), ui.TextSmall)
	ui.Wrap(tr("settings.gestures.finish_hint"), ui.TextSmall)
	drawSettingsActions("blank/", []settingsActionField{
		{"settings.gestures.blank_click", &next.BlankClick},
		{"settings.gestures.blank_double_click", &next.BlankDoubleClick},
	}, tasks.BlankActions[:], blankActionText)
	ui.Wrap(tr("settings.gestures.blank_hint"), ui.TextSmall)
	v.drawCleanupSettings(cleanup)
}

type robotSettingsField struct {
	id       string
	labelKey string
	value    *string
	secret   *bool // nil for a field that is not masked
}

// robotSettingsFields describes the DingTalk credential rows. The Webhook and
// signing secret are masked password fields with their own reveal state; the
// optional keyword is an ordinary text field.
func robotSettingsFields(next *dingtalk.Config, reveal *[2]bool) [3]robotSettingsField {
	return [3]robotSettingsField{
		{"robot/0", "settings.robot.webhook", &next.Webhook, &reveal[0]},
		{"robot/1", "settings.robot.secret", &next.Secret, &reveal[1]},
		{"robot/2", "settings.robot.keyword", &next.Keyword, nil},
	}
}

func (v *imguiView) drawRobotSettings(next *dingtalk.Config, reveal *[2]bool, modalID uint64) {
	a := v.a
	ui.Text(tr("settings.robot.title"), ui.TextTitle)
	imguiSettingsCheck("settings.robot.enabled", &next.Enabled, ui.Available().X)
	// Whether a credential is shown as plain text is a page-local option and
	// is never saved. Each secret field has its own eye button.
	const labelWidth = 188
	for _, field := range robotSettingsFields(next, reveal) {
		p := ui.Cursor()
		label := tr(field.labelKey)
		rowHeight := max(float32(32), ui.TextLinesHeight(label, labelWidth))
		ui.TextAt(p, ui.Vec{X: p.X + labelWidth, Y: p.Y + rowHeight}, label, ui.TextColor, 14, 0)
		ui.Place(ui.Vec{X: p.X + labelWidth + 8, Y: p.Y})
		if field.secret != nil {
			tipKey := "settings.robot.reveal"
			if *field.secret {
				tipKey = "settings.robot.hide"
			}
			ui.PasswordInput(field.id, field.value, field.secret, tr(tipKey))
		} else {
			ui.Input(field.id, field.value, ui.Vec{}, 0)
		}
	}
	if ui.Button(tr("settings.robot.open_guide")+"###settings-robot-guide", 0, ui.Link) {
		if !openURL(dingTalkSecurityDocURL) {
			v.warn(tr("settings.robot.open_guide_failed", dingTalkSecurityDocURL))
		}
	}
	ui.Tip(dingTalkSecurityDocURL)
	ui.Wrap(tr("settings.robot.privacy_hint"), ui.TextSmall)
	ui.Space(4)
	ui.Disabled(a.reminders.testing != nil)
	test := ui.Button(tr("settings.robot.send_test")+"###settings-test", 112, ui.Plain)
	ui.EndDisabled()
	if a.reminders.testing != nil {
		ui.Text(tr("settings.robot.testing"), ui.TextSmall)
	} else if v.testModal == modalID && v.testResult != "" {
		ui.Wrap(v.testResult, ui.TextRegular)
	}
	if test {
		cfg := trimRobotSettings(*next)
		cfg.Enabled = true
		if err := cfg.Validate(); err != nil {
			v.warn(trError(err))
			return
		}
		v.confirm(tr("settings.robot.test_title"), tr("settings.robot.test_confirm"), func() {
			ch := make(chan error, 1)
			a.reminders.testing = ch
			v.testModal = modalID
			v.testResult = ""
			go func() { ch <- a.sendRobot(a.ctx, cfg, tr("settings.robot.test_message", tr("app.name"))) }()
		})
	}
}

func trimRobotSettings(cfg dingtalk.Config) dingtalk.Config {
	cfg.Webhook = strings.TrimSpace(cfg.Webhook)
	cfg.Secret = strings.TrimSpace(cfg.Secret)
	cfg.Keyword = strings.TrimSpace(cfg.Keyword)
	return cfg
}

// prepareSettings validates all pages before saving, even if another tab is open.
func prepareSettings(draft tasks.Settings, years holidayYearInputs) (tasks.Settings, settingsTab, error) {
	yearRange, err := years.years()
	if err != nil {
		return tasks.Settings{}, settingsCalendar, err
	}
	draft.CalendarHolidayYears = yearRange
	draft.Robot = trimRobotSettings(draft.Robot)
	if err := draft.Robot.Validate(); err != nil {
		return tasks.Settings{}, settingsDingTalk, err
	}
	if err := draft.ValidateReminderDefaults(); err != nil {
		return tasks.Settings{}, settingsReminders, err
	}
	return draft, settingsGeneral, nil
}

func (v *imguiView) saveSettings(next tasks.Settings) {
	a := v.a
	previous := a.state.Settings
	if err := v.update(func(s *tasks.State) error {
		// Category management can remove column widths while Settings is open.
		// Preserve fields that are edited outside the draft.
		next.ColumnWidths, next.ScheduleDays = s.Settings.ColumnWidths, s.Settings.ScheduleDays
		s.Settings = next
		return nil
	}); err != nil {
		v.warn(trError(err))
		return
	}
	if previous.Robot != next.Robot {
		a.robotChanged()
	}
	if previous.ThemeMode != next.ThemeMode || previous.SystemLight != next.SystemLight ||
		previous.SystemDark != next.SystemDark {
		a.resetSystemThemeCache()
	}
	if previous.CalendarHolidaySync != next.CalendarHolidaySync || previous.CalendarHolidayYears != next.CalendarHolidayYears {
		a.tickHolidays(time.Now())
	}
	if previous.CompletedCleanupMinutes != next.CompletedCleanupMinutes {
		a.cleanupCompleted(time.Now())
	}
	v.close()
	v.onFrame(func() {
		if language() != a.languages.Resolve(a.state.Settings.Language) {
			a.applyLanguage()
		}
		if next.Robot.Enabled {
			v.notice(tr("settings.saved_robot_enabled"))
		} else {
			v.notice(tr("settings.saved_robot_disabled"))
		}
	})
}

func (v *imguiView) finishRobotTest(err error) {
	if err != nil {
		v.testResult = trError(err)
	} else {
		v.testResult = tr("settings.robot.test_success")
	}
}
