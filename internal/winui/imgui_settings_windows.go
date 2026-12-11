package winui

import (
	"strconv"
	"strings"
	"time"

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

// drawAccentSetting lets the user keep the built-in accent or pick a custom
// one for the buttons, selections and focus outlines. The same accent is
// derived differently for the light and night themes, so one saved color
// stays legible in both. The hex field accepts #RRGGBB; an incomplete edit
// keeps the last valid color rather than clearing it.
func drawAccentSetting(next *tasks.Settings) {
	ui.Text(tr("settings.appearance.accent"), ui.TextRegular)
	useDefault := next.EffectiveAccent() == 0
	if imguiSettingsCheck("settings.appearance.accent_default", &useDefault, ui.Available().X) {
		if useDefault {
			next.Accent = tasks.DefaultAccent
		} else {
			next.Accent = epPrimary // the built-in light accent as a starting point
		}
	}
	if !useDefault {
		picked := next.EffectiveAccent()
		if ui.ColorPicker("accent-picker", &picked) {
			// Zero is reserved for "built-in"; store a chosen black as 0x010101.
			if picked == 0 {
				picked = 0x010101
			}
			next.Accent = int(picked)
		}
		hex := colorHex(next.EffectiveAccent())
		pos := ui.Cursor()
		ui.Place(ui.Vec{X: pos.X + 2, Y: pos.Y + 2})
		ui.Box(pos, ui.Vec{X: pos.X + 18, Y: pos.Y + 18}, next.EffectiveAccent(), ui.Border, 4)
		ui.Place(ui.Vec{X: pos.X + 26, Y: pos.Y})
		if ui.Input("accent-hex", &hex, ui.Vec{X: 128, Y: epControlHeight}, 0) {
			if rgb, err := tasks.ParseColorHex(hex); err == nil {
				if rgb == 0 {
					rgb = 0x010101
				}
				next.Accent = int(rgb)
			}
		}
		ui.Space(epControlHeight + 4)
	}
	ui.Wrap(tr("settings.appearance.accent_hint"), ui.TextSmall)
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
		ui.Rule(ui.Vec{X: p.X + 3.5, Y: p.Y + 12}, ui.Vec{X: p.X + 6, Y: p.Y + 15}, 0xffffff)
		ui.Rule(ui.Vec{X: p.X + 6, Y: p.Y + 15}, ui.Vec{X: p.X + 10.5, Y: p.Y + 9}, 0xffffff)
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

func (v *imguiView) settingsEditor() {
	a := v.a
	next := a.state.Settings
	a.reloadLanguages()
	holidayYears := newHolidayYearInputs(next.CalendarHolidayYears)
	var fontAvailable [len(imguiFontChoices)]bool
	for i, choice := range imguiFontChoices {
		fontAvailable[i] = ui.FontAvailable(choice.font)
	}
	var registered, currentPath bool
	var startupErr error
	readStartup := func() { registered, currentPath, startupErr = a.startup.status() }
	readStartup()
	modalID := v.modalID + 1
	v.testResult = ""
	showSecrets := false
	v.open(tr("settings.title"), ui.Vec{X: 704, Y: 742}, func() {
		if ui.Child("settings-fields", ui.Vec{Y: max(1, ui.Available().Y-56)}, 0) {
			v.drawUpdateSettings(&next.AutoCheckUpdates)
			ui.Line()
			v.drawLanguageSettings(&next)
			ui.Text(tr("settings.appearance.title"), ui.TextTitle)
			imguiSettingsCheck("settings.appearance.dark_mode", &next.DarkMode, ui.Available().X)
			drawAccentSetting(&next)
			drawFontSettings(&next, fontAvailable)
			ui.Line()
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
			v.drawHolidaySettings(&next, &holidayYears)
			ui.Line()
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
			ui.Text(tr("settings.gestures.title"), ui.TextTitle)
			drawSettingsActions("gesture/", []settingsActionField{
				{"settings.gestures.left_click", &next.SingleClick},
				{"settings.gestures.right_click", &next.RightClick},
				{"settings.gestures.double_click", &next.DoubleClick},
			}, tasks.Actions[:], actionText)
			ui.Wrap(tr("settings.gestures.task_hint"), ui.TextSmall)
			drawSettingsActions("blank/", []settingsActionField{
				{"settings.gestures.blank_click", &next.BlankClick},
				{"settings.gestures.blank_double_click", &next.BlankDoubleClick},
			}, tasks.BlankActions[:], blankActionText)
			ui.Wrap(tr("settings.gestures.blank_hint"), ui.TextSmall)
			want := registered
			ui.Disabled(startupErr != nil)
			toggled := imguiSettingsCheck("settings.startup.toggle", &want, ui.Available().X)
			ui.EndDisabled()
			if toggled {
				err := a.startup.set(want)
				readStartup()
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
			ui.Line()
			ui.Text(tr("settings.robot.title"), ui.TextTitle)
			imguiSettingsCheck("settings.robot.enabled", &next.Robot.Enabled, ui.Available().X)
			// The webhook and signing secret are credentials, so they stay masked
			// unless the user explicitly asks to see them. The switch is a view
			// option only and is never saved.
			imguiSettingsCheck("settings.robot.show_secrets", &showSecrets, ui.Available().X)
			flags := ui.InputPassword
			if showSecrets {
				flags = 0
			}
			for i, field := range [...]struct {
				labelKey string
				val      *string
				flags    ui.InputFlags
			}{
				{"settings.robot.webhook", &next.Robot.Webhook, flags},
				{"settings.robot.secret", &next.Robot.Secret, flags},
				{"settings.robot.keyword", &next.Robot.Keyword, 0},
			} {
				const labelWidth = 188
				p := ui.Cursor()
				ui.TextAt(p, ui.Vec{X: p.X + labelWidth, Y: p.Y + 32}, tr(field.labelKey), ui.TextColor, 14, 0)
				ui.Place(ui.Vec{X: p.X + labelWidth + 8, Y: p.Y})
				ui.Input("##robot/"+strconv.Itoa(i), field.val, ui.Vec{}, field.flags)
			}
			if ui.Button(tr("settings.robot.open_guide")+"###settings-robot-guide", 0, ui.Link) {
				if !openURL(dingTalkSecurityDocURL) {
					v.warn(tr("settings.robot.open_guide_failed", dingTalkSecurityDocURL))
				}
			}
			ui.Tip(dingTalkSecurityDocURL)
			ui.Wrap(tr("settings.robot.privacy_hint"), ui.TextSmall)
			if a.reminders.testing != nil {
				ui.Text(tr("settings.robot.testing"), ui.TextSmall)
			} else if v.testModal == modalID && v.testResult != "" {
				ui.Wrap(v.testResult, ui.TextRegular)
			}
		}
		ui.EndChild()
		ui.Line()
		ui.Space(4)
		const testWidth, cancelWidth, saveWidth, gap = 112, 88, 124, 8
		p, available := ui.Cursor(), ui.Available()
		ui.Disabled(a.reminders.testing != nil)
		test := ui.Button(tr("settings.robot.send_test")+"###settings-test", testWidth, ui.Plain)
		ui.EndDisabled()
		ui.Place(ui.Vec{X: p.X + max(testWidth+gap, available.X-(cancelWidth+gap+saveWidth)), Y: p.Y})
		cancel := ui.Button(tr("common.cancel")+"###settings-cancel", cancelWidth, ui.Plain)
		ui.SameLine()
		save := ui.Button(tr("settings.save")+"###settings-save", saveWidth, ui.Primary)
		if cancel {
			v.close()
			return
		}
		cfg := next.Robot
		cfg.Webhook, cfg.Secret, cfg.Keyword = strings.TrimSpace(cfg.Webhook), strings.TrimSpace(cfg.Secret), strings.TrimSpace(cfg.Keyword)
		if test {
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
				go func() { ch <- a.sendRobot(a.ctx, cfg, "任务日程：这是一条钉钉机器人测试消息。") }()
			})
			return
		}
		if save {
			years, err := holidayYears.years()
			if err != nil {
				v.warn(trError(err))
				return
			}
			previous := a.state.Settings
			next.CalendarHolidayYears = years
			next.Robot = cfg
			if err := v.update(func(s *tasks.State) error { s.Settings = next; return nil }); err != nil {
				v.warn(trError(err))
				return
			}
			if previous.Robot != cfg {
				a.robotChanged()
			}
			if previous.CalendarHolidaySync != next.CalendarHolidaySync || previous.CalendarHolidayYears != next.CalendarHolidayYears {
				a.tickHolidays(time.Now())
			}
			v.close()
			v.onFrame(func() {
				if language() != a.languages.Resolve(a.state.Settings.Language) {
					a.applyLanguage()
				}
				if cfg.Enabled {
					v.notice(tr("settings.saved_robot_enabled"))
				} else {
					v.notice(tr("settings.saved_robot_disabled"))
				}
			})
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
