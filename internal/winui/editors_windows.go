package winui

import (
	"slices"
	"strconv"
	"strings"
	"unsafe"

	"todo-desktop/internal/dingtalk"
	"todo-desktop/internal/tasks"
)

func (a *app) taskEditor(original tasks.Task) {
	title := "新建任务"
	if original.ID != "" {
		title = "编辑任务"
		if original.Repeats() {
			title = "编辑周期系列"
		}
	}
	const width, right = 662, 642
	d := a.openDialog(title, width, 573, false)
	if d == nil {
		return
	}
	const (
		titleID = 301 + iota
		categoryID
		colorID
		dateID
		clockID
		repeatID
		everyID
		untilID
		reminderID
		leadID
		notesID
		firstWeekID
	)
	const deadlineID, deadlineClockID = 327, 328
	const deadlineTodayID = 329
	const colorGroupID, colorSwatchID = 319, 320
	const labelWidth = 96 // Leave space between the label controls and the field frames at x=122.
	d.label("任务名称", 20, 21, labelWidth, 24)
	name := d.edit(titleID, original.Title, 122, 16, right-122, 27, esAutoHScroll, 240)
	categories, categoryIDs := []string{tasks.DefaultCategoryName}, []string{""}
	for _, c := range a.state.Categories {
		categories, categoryIDs = append(categories, c.Name), append(categoryIDs, c.ID)
	}
	d.label("所属分类", 20, 62, labelWidth, 24)
	category := d.choices(categoryID, categories, max(0, slices.Index(categoryIDs, original.CategoryID)), 122, 57, 161)
	d.label("颜色", 308, 62, 42, 24)
	groups := a.state.ColorGroups()
	groupLabels := make([]string, len(groups))
	initialGroup, initialColor := 0, 0
	originalColorID := a.state.Color(original.ColorID).ID
	for i, group := range groups {
		groupLabels[i] = group.Label
		if j := slices.IndexFunc(group.Colors, func(c tasks.Color) bool { return c.ID == originalColorID }); j >= 0 {
			initialGroup, initialColor = i, j
		}
	}
	group := d.choices(colorGroupID, groupLabels, initialGroup, 352, 57, 96)
	color := d.choices(colorID, nil, -1, 456, 57, 156)
	send(color, 0x0160, uintptr(a.px(260)), 0) // CB_SETDROPPEDWIDTH, room for longer names
	preview := d.colorSwatch(colorSwatchID, 620, 62, 22, 22)
	var options []tasks.Color
	selectedColor := func() tasks.Color {
		if i := choice(color); i >= 0 && i < len(options) {
			return options[i]
		}
		return a.state.Color(tasks.DefaultColorID)
	}
	setColorOptions := func(selected int) {
		i := choice(group)
		if i < 0 || i >= len(groups) {
			i = 0
		}
		options = groups[i].Colors
		labels := make([]string, len(options))
		for i, c := range options {
			labels[i] = c.Label
		}
		setChoices(color, labels, selected)
		preview(selectedColor().RGB, true)
	}
	setColorOptions(initialColor)
	d.label("起始日期", 20, 103, labelWidth, 23)
	start := d.edit(dateID, string(original.Start), 122, 98, 161, 27, esAutoHScroll, 10)
	d.label("时间", 308, 103, 72, 23)
	clock := d.edit(clockID, original.Clock, 384, 98, 168, 27, esAutoHScroll, 5)
	d.hint("日期 YYYY-MM-DD，时间 HH:MM；无日期时只在清单显示。", 122, 131, right-122, 21)
	units := []tasks.RepeatUnit{tasks.NoRepeat, tasks.Daily, tasks.Weekly, tasks.Monthly, tasks.Yearly}
	d.label("重复规则", 20, 169, labelWidth, 24)
	repeat := d.choices(repeatID, []string{"不重复", "按天", "按周", "按月", "按年"}, max(0, slices.Index(units, original.Repeat.Unit)), 122, 164, 161)
	d.label("间隔", 308, 169, 68, 24)
	every := d.edit(everyID, strconv.Itoa(max(1, original.Repeat.Every)), 384, 164, 70, 27, esAutoHScroll, 4)
	unitLabel := d.label("", 462, 169, 88, 24)
	d.label("每周指定", 20, 209, labelWidth, 24)
	var weekdays [7]hwnd
	for i, day := range weekLabels {
		weekdays[i] = d.check(firstWeekID+i, day, 122+i*55, 204, 50, original.Repeat.Weekdays&(1<<i) != 0)
	}
	d.label("重复结束日", 20, 245, labelWidth, 24)
	until := d.edit(untilID, string(original.Repeat.Until), 122, 240, 161, 27, esAutoHScroll, 10)
	d.hint("留空则不截止。未选星期时，按起始日的星期重复。", 295, 244, right-295, 34)
	d.label("强制提醒", 20, 291, labelWidth, 24)
	reminder := d.check(reminderID, "置顶弹窗并响铃", 122, 285, 175, original.Reminder.Enabled)
	d.label("提前", 308, 291, 68, 24)
	lead := d.edit(leadID, strconv.Itoa(original.Reminder.LeadMinutes), 384, 285, 70, 27, esAutoHScroll, 5)
	d.label("分钟", 462, 291, 80, 24)
	d.hint("0 表示到点提醒。请保持应用运行；确认提醒不会把任务标成完成。", 122, 318, right-122, 21)
	d.label("截止日期", 20, 345, labelWidth, 24)
	deadline := d.edit(deadlineID, string(original.Deadline), 122, 340, 161, 27, esAutoHScroll, 10)
	d.button(deadlineTodayID, "今天", 288, 340, 64)
	d.label("截止时间", 360, 345, 72, 24)
	deadlineClock := d.edit(deadlineClockID, original.DeadlineClock, 436, 340, 116, 27, esAutoHScroll, 5)
	d.hint("截止时间可留空，表示截止当天结束；留空时截止提醒按当天 09:00 计算。", 122, 373, right-122, 21)
	d.label("备注", 20, 405, labelWidth, 24)
	notes := d.edit(notesID, original.Notes, 122, 400, right-122, 79, wsVScroll|esMultiline|esAutoVScroll|esWantReturn, 8000)
	if original.Repeats() && original.ID != "" {
		d.hint("此处编辑整个系列；只修改当天的状态，请用主窗口的「设置状态…」。", 20, 486, right-20, 22)
	}
	d.button(idCancel, "取消", right-202, 517, 94)
	d.button(idOK, "保存", right-96, 517, 96)

	updateFields := func() {
		i := max(0, choice(repeat))
		enable(every, i > 0)
		enable(until, i > 0)
		for _, h := range weekdays {
			enable(h, i == 2)
		}
		setText(unitLabel, []string{"", "天", "周", "月", "年"}[i])
		enable(lead, checked(reminder))
	}
	updateFields()
	d.onCommand = func(id, code int) {
		switch {
		case id == colorGroupID && code == 1: // CBN_SELCHANGE
			setColorOptions(0)
			return
		case id == colorID && code == 1:
			preview(selectedColor().RGB, true)
			return
		case id == repeatID && code == 1 || id == reminderID && code == 0:
			updateFields()
			return
		case id == deadlineTodayID && code == 0:
			setText(deadline, string(a.today))
			return
		case id != idOK || code != 0:
			return
		}
		draft := original
		draft.Title, draft.Notes = text(name), text(notes)
		draft.CategoryID = categoryIDs[max(0, choice(category))]
		draft.ColorID = selectedColor().ID
		draft.Start = tasks.Day(strings.TrimSpace(text(start)))
		draft.Clock = strings.TrimSpace(text(clock))
		draft.Repeat = tasks.Repeat{Unit: units[max(0, choice(repeat))]}
		if draft.Repeats() {
			interval, err := strconv.Atoi(strings.TrimSpace(text(every)))
			if err != nil {
				a.warn(d.h, "请输入整数形式的重复间隔")
				return
			}
			draft.Repeat.Every, draft.Repeat.Until = interval, tasks.Day(strings.TrimSpace(text(until)))
			if draft.Repeat.Unit == tasks.Weekly {
				for i, h := range weekdays {
					if checked(h) {
						draft.Repeat.Weekdays |= 1 << i
					}
				}
			}
		}
		draft.Reminder = tasks.ReminderOptions{Enabled: checked(reminder)}
		if draft.Reminder.Enabled {
			leadMinutes, err := strconv.Atoi(strings.TrimSpace(text(lead)))
			if err != nil {
				a.warn(d.h, "请输入整数形式的提前分钟数（到点提醒请填 0）")
				return
			}
			draft.Reminder.LeadMinutes = leadMinutes
		}
		draft.Deadline = tasks.Day(strings.TrimSpace(text(deadline)))
		draft.DeadlineClock = strings.TrimSpace(text(deadlineClock))
		if draft.Repeats() {
			draft.Deadline, draft.DeadlineClock = "", ""
		}
		// Keep an existing deadline-anchored reminder when its deadline survives;
		// this fallback editor has no trigger-mode selector.
		if original.Reminder.Anchor == tasks.ReminderAnchorDeadline && draft.Reminder.Enabled &&
			draft.Deadline == original.Deadline && draft.Deadline != "" {
			draft.Reminder.Anchor = tasks.ReminderAnchorDeadline
			if draft.Reminder.LeadMinutes == 0 {
				draft.Reminder.LeadMinutes = original.Reminder.LeadMinutes
			}
		}
		if len(original.History) > 0 && (original.Repeat != draft.Repeat || original.Start != draft.Start) &&
			!a.confirm(d.h, "修改周期系列", "不再匹配新规则的日期将移除原有状态记录。确定保存吗？") {
			return
		}
		if err := a.update(func(s *tasks.State) error { return s.PutTask(draft) }); err != nil {
			a.warn(d.h, err.Error())
			return
		}
		if draft.ID == "" {
			draft = a.state.Tasks[len(a.state.Tasks)-1]
		}
		day := draft.Start
		if draft.Repeats() && a.calendar && draft.NextDate(a.day) == a.day {
			day = a.day
		} else if draft.Repeats() && !a.calendar {
			if day = draft.NextDate(a.today); day == "" {
				day = draft.PrevDate(a.today)
			}
		} else if draft.Repeats() {
			day = draft.NextDate(draft.Start)
		}
		if a.calendar {
			if day == "" {
				a.showCalendar(false)
				a.layout()
			} else {
				a.day = day
			}
		}
		d.close()
		a.refresh(tasks.Ref{TaskID: draft.ID, Day: day})
		a.notice("任务已保存")
	}
	d.show(name, idOK)
}

func (a *app) categoryEditor() {
	d := a.openDialog("分类管理", 489, 286, false)
	if d == nil {
		return
	}
	const (
		listID   = 341
		nameID   = 342
		addID    = 343
		renameID = 344
		deleteID = 345
	)
	d.heading("已有分类", 20, 18, 185, 24)
	list := d.optionsList(listID, 20, 47, 175, 198)
	d.heading("分类名称", 214, 18, 250, 24)
	name := d.edit(nameID, "", 214, 47, 253, 27, esAutoHScroll, 64)
	d.button(addID, "新增", 214, 89, 79)
	rename := d.button(renameID, "重命名", 301, 89, 79)
	remove := d.button(deleteID, "删除…", 388, 89, 79)
	d.hint("删除分类会将关联任务移到「未分类」，任务本身不会删除。", 214, 137, 253, 55)
	d.button(idCancel, "关闭", 373, 234, 94)
	selected := func() (tasks.Category, bool) {
		i := int32(send(list, 0x0188, 0, 0)) - 1 // LB_GETCURSEL, first item is unclassified
		if i >= 0 && int(i) < len(a.state.Categories) {
			return a.state.Categories[i], true
		}
		return tasks.Category{}, false
	}
	syncName := func() {
		c, ok := selected()
		setText(name, c.Name)
		enable(rename, ok)
		enable(remove, ok)
	}
	fillCategories := func(selectedID string) {
		send(list, 0x0184, 0, 0) // LB_RESETCONTENT
		sendPtr(list, 0x0180, 0, unsafe.Pointer(utf16(tasks.DefaultCategoryName)))
		iSelect := 0
		for i, c := range a.state.Categories {
			sendPtr(list, 0x0180, 0, unsafe.Pointer(utf16(c.Name)))
			if c.ID == selectedID {
				iSelect = i + 1
			}
		}
		send(list, 0x0186, uintptr(iSelect), 0) // LB_SETCURSEL
		syncName()
	}
	fillCategories("")
	d.onCommand = func(id, code int) {
		if id == listID && code == 1 { // LBN_SELCHANGE
			syncName()
			return
		}
		if code != 0 {
			return
		}
		var nextID string
		var err error
		c, ok := selected()
		switch id {
		case addID:
			err = a.update(func(s *tasks.State) error { return s.PutCategory("", text(name)) })
			if err == nil {
				nextID = a.state.Categories[len(a.state.Categories)-1].ID
			}
		case renameID:
			if !ok {
				return
			}
			nextID = c.ID
			err = a.update(func(s *tasks.State) error { return s.PutCategory(nextID, text(name)) })
		case deleteID:
			if !ok || !a.confirm(d.h, "删除分类", "确定删除分类「"+c.Name+"」？关联任务会移到「未分类」。") {
				return
			}
			err = a.update(func(s *tasks.State) error { return s.DeleteCategory(c.ID) })
		default:
			return
		}
		if err != nil {
			a.warn(d.h, err.Error())
			return
		}
		fillCategories(nextID)
		a.rebuildCategories()
		a.refresh(tasks.Ref{})
		a.notice("分类已更新")
	}
	d.show(name, 0)
}

func (a *app) statusEditor(row tasks.Occurrence) {
	d := a.openDialog("设置任务状态", 444, 165, false)
	if d == nil {
		return
	}
	caption := row.Task.Title
	if row.Day != "" {
		caption = string(row.Day) + "  ·  " + caption
	}
	d.place(control(d.h, "STATIC", caption, ssNoPrefix|0x4000, 0, 0, a.font), 20, 19, 403, 25)
	d.label("状态", 20, 62, 86, 25)
	labels := make([]string, 0, len(tasks.Statuses))
	for _, s := range tasks.Statuses {
		labels = append(labels, s.Label())
	}
	status := d.choices(366, labels, max(0, slices.Index(tasks.Statuses[:], row.StoredStatus())), 108, 57, 211)
	d.button(idCancel, "取消", 224, 109, 94)
	d.button(idOK, "保存", 330, 109, 94)
	d.onCommand = func(id, code int) {
		if id == idOK && code == 0 && a.changeStatus(row, tasks.Statuses[max(0, choice(status))], d.h) {
			d.close()
		}
	}
	d.show(status, idOK)
}

func (a *app) settingsEditor() {
	d := a.openDialog("设置", 600, 499, false)
	if d == nil {
		return
	}
	const (
		singleID = 381 + iota
		doubleID
		robotID
		webhookID
		secretID
		keywordID
		testID
		rightID
		startupID
	)
	current := a.state.Settings
	d.heading("列表鼠标动作", 20, 19, 365, 24)
	actions := make([]string, 0, len(tasks.Actions))
	for _, action := range tasks.Actions {
		actions = append(actions, action.Label())
	}
	gesture := func(id int, label string, action tasks.Action, x int) hwnd {
		d.label(label, x, 52, 174, 22)
		return d.choices(id, actions, max(0, slices.Index(tasks.Actions[:], action)), x, 76, 175)
	}
	single := gesture(singleID, "左键单击", current.SingleClick, 20)
	right := gesture(rightID, "右键单击", current.RightClick, 212)
	double := gesture(doubleID, "左键双击", current.DoubleClick, 404)
	d.hint("左键单击会等待系统的双击间隔；右键动作立即执行。", 20, 117, 557, 23)
	startup := d.check(startupID, "开机自启（即时保存）", 20, 144, 559, false)
	startupHint := d.hint("", 20, 174, 558, 26)
	var registered, currentPath bool
	var startupErr error
	refreshStartup := func() {
		registered, currentPath, startupErr = a.startup.status()
		setChecked(startup, registered)
		enable(startup, startupErr == nil)
		switch {
		case startupErr != nil:
			setText(startupHint, "无法读取 Windows 启动项，暂不能更改。")
		case registered && !currentPath:
			setText(startupHint, "启动项指向其他位置。先取消，再勾选可更新为当前程序。")
		case registered:
			setText(startupHint, "已登记：登录后进入托盘；双击程序会显示窗口。是否启动以 Windows「启动应用」设置为准。")
		default:
			setText(startupHint, "未登记启动项。勾选后在登录 Windows 时启动并进入托盘；双击程序会显示窗口。")
		}
	}
	refreshStartup()
	d.heading("钉钉群机器人", 20, 207, 420, 24)
	robot := d.check(robotID, "对开启强制提醒的任务自动推送", 20, 235, 559, current.Robot.Enabled)
	d.label("Webhook", 20, 278, 105, 24)
	webhook := d.edit(webhookID, current.Robot.Webhook, 132, 273, 447, 27, esAutoHScroll|esPassword, 2048)
	d.label("加签密钥（可选）", 20, 316, 112, 24)
	secret := d.edit(secretID, current.Robot.Secret, 132, 311, 447, 27, esAutoHScroll|esPassword, 512)
	d.label("关键词（可选）", 20, 354, 111, 24)
	keyword := d.edit(keywordID, current.Robot.Keyword, 132, 349, 447, 27, esAutoHScroll, 128)
	d.hint("仅支持钉钉官方 Webhook。推送包含任务名称和时间，不包含备注。凭据存于本机。", 20, 389, 560, 33)
	test := d.button(testID, "发送测试…", 20, 442, 105)
	result := d.hint("", 137, 435, 227, 49)
	d.button(idCancel, "取消", 379, 442, 94)
	d.button(idOK, "保存设置", 485, 442, 94)
	d.onCommand = func(id, code int) {
		if id == startupID && code == 0 && startupErr == nil {
			if want := checked(startup); want != registered {
				err := a.startup.set(want)
				refreshStartup()
				if err != nil {
					a.warn(d.h, err.Error())
				}
			}
			return
		}
		if (id != idOK && id != testID) || code != 0 {
			return
		}
		cfg := dingtalk.Config{Enabled: checked(robot), Webhook: strings.TrimSpace(text(webhook)),
			Secret: strings.TrimSpace(text(secret)), Keyword: strings.TrimSpace(text(keyword))}
		if id == testID {
			if a.reminders.testing != nil {
				setText(result, tr("settings.robot.test_busy"))
				return
			}
			testCfg := cfg
			testCfg.Enabled = true
			if err := testCfg.Validate(); err != nil {
				a.warn(d.h, trError(err))
				return
			}
			if a.confirm(d.h, tr("settings.robot.test_title"), tr("settings.robot.test_confirm")) {
				a.testRobot(d, test, result, testCfg)
			}
			return
		}
		next := a.state.Settings
		next.SingleClick = tasks.Actions[max(0, choice(single))]
		next.RightClick = tasks.Actions[max(0, choice(right))]
		next.DoubleClick = tasks.Actions[max(0, choice(double))]
		next.Robot = cfg
		if err := a.update(func(s *tasks.State) error { s.Settings = next; return nil }); err != nil {
			a.warn(d.h, err.Error())
			return
		}
		if current.Robot != next.Robot {
			a.robotChanged()
		}
		d.close()
		a.refresh(tasks.Ref{})
		if cfg.Enabled {
			a.notice("设置已保存 · 钉钉推送已启用")
		} else {
			a.notice("设置已保存 · 钉钉推送未启用")
		}
	}
	d.show(single, idOK)
}
