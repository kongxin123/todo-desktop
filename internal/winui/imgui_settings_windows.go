package winui

import (
	"strconv"
	"strings"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

func (v *imguiView) settingsEditor() {
	a := v.a
	next := a.state.Settings
	var registered, currentPath bool
	var startupErr error
	readStartup := func() { registered, currentPath, startupErr = a.startup.status() }
	readStartup()
	modalID := v.modalID + 1
	v.testResult = ""
	v.open("设置", ui.Vec{X: 620, Y: 578}, func() {
		if ui.Child("settings-fields", ui.Vec{Y: max(1, ui.Available().Y-56)}, 0) {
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
			createOnBlank := !next.DisableBlankDoubleClick
			if ui.Check("单击或双击任务列空白处新建任务", &createOnBlank) {
				next.DisableBlankDoubleClick = !createOnBlank
			}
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
				ui.Wrap("已登记：登录后进入托盘。是否运行以 Windows「启动应用」设置为准。", ui.TextSmall)
			default:
				ui.Wrap("未登记启动项。勾选后将在登录 Windows 时进入托盘。", ui.TextSmall)
			}
			ui.Line()
			if ui.Button("颜色管理", 112, ui.Plain) {
				v.colorEditor()
			}
			ui.SameLine()
			ui.Text("新增、编辑或删除任务的自定义颜色", ui.TextSmall)
			ui.Line()
			ui.Text("钉钉群机器人", ui.TextTitle)
			ui.Check("对开启强制提醒的任务自动推送", &next.Robot.Enabled)
			for i, field := range [...]struct {
				label string
				val   *string
				flags ui.InputFlags
			}{{"Webhook", &next.Robot.Webhook, ui.InputPassword}, {"加签密钥（可选）", &next.Robot.Secret, ui.InputPassword}, {"关键词（可选）", &next.Robot.Keyword, 0}} {
				p := ui.Cursor()
				ui.TextAt(p, ui.Vec{X: p.X + 123, Y: p.Y + 32}, field.label, epTextRegular, 14, 0)
				ui.Place(ui.Vec{X: p.X + 128, Y: p.Y})
				ui.Input("##robot/"+strconv.Itoa(i), field.val, ui.Vec{}, field.flags)
			}
			ui.Wrap("仅支持钉钉官方 Webhook。推送包含任务标题和时间，不包含备注。凭据存于本机。", ui.TextSmall)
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
			previous := a.state.Settings.Robot
			next.Robot = cfg
			if err := v.update(func(s *tasks.State) error { s.Settings = next; return nil }); err != nil {
				v.warn(err.Error())
				return
			}
			if previous != cfg {
				a.robotChanged()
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
