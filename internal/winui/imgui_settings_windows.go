package winui

import (
	"strconv"
	"strings"
	"time"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

var imguiFontChoices = [...]struct {
	style tasks.FontStyle
	font  ui.Font
	label string
}{
	{tasks.FontSystem, ui.SystemFont, "系统默认"},
	{tasks.FontYaHei, ui.YaHeiFont, "微软雅黑"},
	{tasks.FontYaHeiBold, ui.YaHeiBoldFont, "微软雅黑（加粗）"},
	{tasks.FontDengXian, ui.DengXianFont, "等线"},
	{tasks.FontSimSun, ui.SimSunFont, "宋体"},
}

func imguiFontIndex(style tasks.FontStyle) int {
	for i, choice := range imguiFontChoices {
		if choice.style == style {
			return i
		}
	}
	return 0
}

func minColumnsLabel(n int) string { return strconv.Itoa(n) + " 列" }

func fontSizeLabel(size int) string {
	label := strconv.Itoa(size) + " px"
	if size == tasks.DefaultFontSize {
		label += "（默认）"
	}
	return label
}

func drawFontSettings(next *tasks.Settings, available [len(imguiFontChoices)]bool) {
	width := ui.Available().X
	ui.Text("字号", ui.TextRegular)
	ui.SameLine()
	current := next.EffectiveFontSize()
	if ui.Combo("font-size", fontSizeLabel(current), min(132, max(1, ui.Available().X))) {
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
	if width >= 480 {
		ui.SameLine()
	}
	ui.Text("字体样式", ui.TextRegular)
	ui.SameLine()
	selected := imguiFontIndex(next.FontStyle)
	if ui.Combo("font-style", imguiFontChoices[selected].label, min(228, max(1, ui.Available().X))) {
		for i, choice := range imguiFontChoices {
			label := choice.label
			if !available[i] {
				label += "（未安装）"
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
		ui.Wrap("所选字体未安装，暂用系统默认字体。", ui.TextMuted)
	}
	ui.Wrap("保存后生效，字号仍随 Windows 显示缩放。", ui.TextSmall)
}

func (v *imguiView) settingsEditor() {
	a := v.a
	next := a.state.Settings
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
	v.open("设置", ui.Vec{X: 620, Y: 742}, func() {
		if ui.Child("settings-fields", ui.Vec{Y: max(1, ui.Available().Y-56)}, 0) {
			ui.Text("外观", ui.TextTitle)
			ui.Check("夜间黑色主题", &next.DarkMode)
			drawFontSettings(&next, fontAvailable)
			ui.Line()
			ui.Text("任务日历显示", ui.TextTitle)
			markWidth := max(1, (ui.Available().X-16)/3)
			markAt := ui.Cursor()
			ui.Place(markAt)
			ui.Check("农历日期", &next.CalendarLunar)
			ui.Place(ui.Vec{X: markAt.X + markWidth, Y: markAt.Y})
			ui.Check("节日与节气", &next.CalendarFestival)
			ui.Place(ui.Vec{X: markAt.X + 2*markWidth, Y: markAt.Y})
			ui.Check("班休标记", &next.CalendarWorkday)
			ui.Wrap("节日开启后，节日或节气会取代当格的农历日期；班休按国务院公布的安排显示「休」「班」。", ui.TextSmall)
			v.drawHolidaySettings(&next, &holidayYears)
			ui.Line()
			ui.Text("任务管理", ui.TextTitle)
			if ui.Button("分类管理", 112, ui.Plain) {
				v.categoryEditor()
			}
			ui.SameLine()
			if ui.Button("颜色管理", 112, ui.Plain) {
				v.colorEditor()
			}
			ui.Space(4)
			ui.Text("分类最少显示", ui.TextRegular)
			ui.SameLine()
			if ui.Combo("checklist-min-columns", minColumnsLabel(next.EffectiveChecklistMinColumns()), 112) {
				for n := tasks.MinChecklistMinColumns; n <= tasks.MaxChecklistMinColumns; n++ {
					if imguiBoardOption("min-columns/"+strconv.Itoa(n), minColumnsLabel(n), n == next.EffectiveChecklistMinColumns()) {
						next.ChecklistMinColumns = n
					}
				}
				ui.EndCombo()
			}
			ui.SameLine()
			ui.Text("列（列多时横向滚动查看其余分类）", ui.TextSmall)
			ui.Wrap("「全部分类」会把可用的列宽平均分给各分类。列太多时至少保留所选列数，并可拖动底部的横向滚动条查看其余分类；各列的拖动分隔线仍可单独调整宽度。分类和颜色的改动会即时保存。", ui.TextSmall)
			ui.Line()
			ui.Text("列表鼠标动作", ui.TextTitle)
			width := max(1, (ui.Available().X-28)/3)
			origin := ui.Cursor()
			for i, field := range [...]struct {
				name string
				val  *tasks.Action
			}{{"左键单击", &next.SingleClick}, {"右键单击", &next.RightClick}, {"左键双击", &next.DoubleClick}} {
				x := origin.X + float32(i)*(width+14)
				ui.Place(ui.Vec{X: x, Y: origin.Y})
				ui.Text(field.name, ui.TextRegular)
				ui.Place(ui.Vec{X: x, Y: origin.Y + 23})
				if ui.Combo("gesture/"+strconv.Itoa(i), field.val.Label(), width) {
					for _, action := range tasks.Actions {
						ui.PushID(string(action))
						if ui.Option(action.Label(), *field.val == action) {
							*field.val = action
						}
						ui.PopID()
					}
					ui.EndCombo()
				}
			}
			ui.Wrap("左键单击会等待系统双击间隔；右键动作立即执行。", ui.TextSmall)
			blankOrigin := ui.Cursor()
			for i, field := range [...]struct {
				name string
				val  *tasks.Action
			}{{"空白处单击", &next.BlankClick}, {"空白处双击", &next.BlankDoubleClick}} {
				x := blankOrigin.X + float32(i)*(width+14)
				ui.Place(ui.Vec{X: x, Y: blankOrigin.Y})
				ui.Text(field.name, ui.TextRegular)
				ui.Place(ui.Vec{X: x, Y: blankOrigin.Y + 23})
				if ui.Combo("blank/"+strconv.Itoa(i), field.val.BlankLabel(), width) {
					for _, action := range tasks.BlankActions {
						ui.PushID(string(action))
						if ui.Option(action.BlankLabel(), *field.val == action) {
							*field.val = action
						}
						ui.PopID()
					}
					ui.EndCombo()
				}
			}
			ui.Wrap("在任务清单中，空白处指任务下方没有任务的列区域。单击会等待系统双击间隔；检测到双击时只执行双击动作。", ui.TextSmall)
			want := registered
			ui.Disabled(startupErr != nil)
			toggled := ui.Check("开机自启（即时保存）", &want)
			ui.EndDisabled()
			if toggled {
				err := a.startup.set(want)
				readStartup()
				if err != nil {
					v.warn(err.Error())
				}
			}
			switch {
			case startupErr != nil:
				ui.Wrap("无法读取 Windows 启动项，暂不能更改。", ui.TextDanger)
			case registered && !currentPath:
				ui.Wrap("启动项指向其他位置。取消后重新勾选可更新为当前程序。", ui.TextSmall)
			case registered:
				ui.Wrap("已登记：登录后进入托盘；双击程序会显示窗口。是否运行以 Windows「启动应用」设置为准。", ui.TextSmall)
			default:
				ui.Wrap("未登记启动项。勾选后将在登录 Windows 时启动并进入托盘；双击程序会显示窗口。", ui.TextSmall)
			}
			ui.Line()
			ui.Text("钉钉群机器人", ui.TextTitle)
			ui.Check("启用钉钉群推送", &next.Robot.Enabled)
			// The webhook and signing secret are credentials, so they stay masked
			// unless the user explicitly asks to see them. The switch is a view
			// option only and is never saved.
			ui.Check("显示 Webhook 和加签密钥明文", &showSecrets)
			flags := ui.InputPassword
			if showSecrets {
				flags = 0
			}
			for i, field := range [...]struct {
				label string
				val   *string
				flags ui.InputFlags
			}{{"Webhook", &next.Robot.Webhook, flags}, {"加签密钥（可选）", &next.Robot.Secret, flags}, {"关键词（可选）", &next.Robot.Keyword, 0}} {
				p := ui.Cursor()
				ui.TextAt(p, ui.Vec{X: p.X + 123, Y: p.Y + 32}, field.label, ui.TextColor, 14, 0)
				ui.Place(ui.Vec{X: p.X + 128, Y: p.Y})
				ui.Input("##robot/"+strconv.Itoa(i), field.val, ui.Vec{}, field.flags)
			}
			if ui.Button("如何配置机器人？打开官方教程 ↗", 252, ui.Link) {
				if !openURL(dingTalkSecurityDocURL) {
					v.warn("无法打开浏览器，请手动访问：\n" + dingTalkSecurityDocURL)
				}
			}
			ui.Tip(dingTalkSecurityDocURL)
			ui.Wrap("仅推送通知方式包含钉钉的任务。消息包含任务标题和时间，不发送备注；凭据存于本机。", ui.TextSmall)
			if a.reminders.testing != nil {
				ui.Text("测试消息正在发送…", ui.TextSmall)
			} else if v.testModal == modalID && v.testResult != "" {
				ui.Wrap(v.testResult, ui.TextRegular)
			}
		}
		ui.EndChild()
		ui.Line()
		ui.Space(4)
		p, available := ui.Cursor(), ui.Available()
		ui.Disabled(a.reminders.testing != nil)
		test := ui.Button("发送测试…", 112, ui.Plain)
		ui.EndDisabled()
		ui.Place(ui.Vec{X: p.X + max(120, available.X-204), Y: p.Y})
		cancel := ui.Button("取消", 88, ui.Plain)
		ui.SameLine()
		save := ui.Button("保存设置", 108, ui.Primary)
		if cancel {
			v.close()
			return
		}
		cfg := next.Robot
		cfg.Webhook, cfg.Secret, cfg.Keyword = strings.TrimSpace(cfg.Webhook), strings.TrimSpace(cfg.Secret), strings.TrimSpace(cfg.Keyword)
		if test {
			cfg.Enabled = true
			if err := cfg.Validate(); err != nil {
				v.warn(err.Error())
				return
			}
			v.confirm("发送钉钉测试", "将向填写的钉钉群发送一条不包含任务内容的测试消息。确定发送吗？", func() {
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
				v.warn(err.Error())
				return
			}
			previous := a.state.Settings
			next.CalendarHolidayYears = years
			next.Robot = cfg
			if err := v.update(func(s *tasks.State) error { s.Settings = next; return nil }); err != nil {
				v.warn(err.Error())
				return
			}
			if previous.Robot != cfg {
				a.robotChanged()
			}
			if previous.CalendarHolidaySync != next.CalendarHolidaySync || previous.CalendarHolidayYears != next.CalendarHolidayYears {
				a.tickHolidays(time.Now())
			}
			v.close()
			if cfg.Enabled {
				v.notice("设置已保存 · 钉钉推送已启用")
			} else {
				v.notice("设置已保存 · 钉钉推送未启用")
			}
		}
	})
}

func (v *imguiView) finishRobotTest(err error) {
	if err != nil {
		v.testResult = err.Error()
	} else {
		v.testResult = "测试消息已发送，请查看钉钉群"
	}
}
