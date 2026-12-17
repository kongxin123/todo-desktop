package winui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"todo-desktop/internal/dingtalk"
	"todo-desktop/internal/i18n"
	"todo-desktop/internal/tasks"
	"todo-desktop/internal/theme"
)

const (
	cmdChecklist = 100 + iota
	cmdCalendar
	cmdNew
	cmdCategories
	cmdSettings
	cmdCategoryFilter
	cmdStatusFilter
	cmdPrevious
	cmdNext
	cmdToday
	cmdEdit
	cmdStatus
	cmdDelete
	cmdColors
	cmdView
)

const clockTimer = 1
const mainBodyOffset = epChromeHeight - 16 // Reuse the body layout with an 8px gap below the title bar.

type app struct {
	h     hwnd
	store *tasks.Store
	state tasks.State

	dpi                                            int
	font, strongFont, titleFont, small             uintptr
	disabledBrush                                  uintptr
	buttons                                        map[int]hwnd
	chrome                                         *windowChrome
	subtitle                                       hwnd
	categoryLabel, statusLabel, category, status   hwnd
	heading, month, footer, help, empty            hwnd
	tabRule, calendarCard, calendarRule, tableRule rect
	weekdays                                       [7]hwnd
	dayCells                                       [42]hwnd
	gridDays                                       [42]calendarDay
	categoryIDs                                    []string
	calendar                                       bool
	day, today                                     tasks.Day
	list, header                                   hwnd
	board                                          *categoryBoard
	filling                                        bool
	hoverRow                                       int32
	rows                                           []tasks.Occurrence
	clickSequence, clickTimer                      uintptr
	clicked                                        tasks.Ref
	dialog, alert                                  *dialog
	messageDepth                                   int
	ctx                                            context.Context
	reminders                                      reminderLoop
	holidays                                       *tasks.HolidayCalendar
	holidaySync                                    holidaySyncLoop
	version                                        string // Build identifier from VERSION.
	updates                                        updateLoop
	toast                                          func(title, body string) bool // Windows notification; tests replace it.
	sendRobot                                      func(context.Context, dingtalk.Config, string) error
	tray                                           trayIcon
	startup                                        autoStart
	imgui                                          *imguiView

	languageDir         string
	languages           i18n.Set
	languageIssues      []error
	languageTemplateErr error

	themeDir    string
	presets     []theme.Preset
	themeIssues []error

	// overdueAt is the next deadline that will turn a task overdue while the
	// app stays open, so the views can refresh at that moment.
	overdueAt time.Time

	// The Windows app mode a following install last observed. Nil means it
	// has not been read yet; manual theme selection leaves it unused.
	systemDark    *bool
	systemThemeAt time.Time
}

type LaunchOptions struct {
	Executable, DataDir, LegacyJSON string
	// Version is the build identifier embedded from VERSION, shown in About.
	Version                   string
	CustomDataDir, ShowWindow bool
}

func Run(options LaunchOptions) error {
	unlockInstance, err := lockInstance()
	if err != nil || unlockInstance == nil {
		return err
	}
	defer unlockInstance()
	legacy := filepath.Join(options.DataDir, tasks.LegacyName)
	unlockData, err := lockData(legacy)
	if err != nil {
		return err
	}
	defer unlockData()
	if options.LegacyJSON != "" && !strings.EqualFold(legacy, options.LegacyJSON) {
		unlockLegacy, err := lockData(options.LegacyJSON)
		if err != nil {
			return err
		}
		defer unlockLegacy()
	}
	store, err := tasks.Open(filepath.Join(options.DataDir, tasks.DatabaseName), options.LegacyJSON)
	if err != nil {
		return err
	}
	defer store.Close()
	if err := Init(); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startup := autoStart{key: autoStartRegistryKey, executable: options.Executable}
	if options.CustomDataDir {
		startup.dataDir = options.DataDir
	}
	// Earlier releases registered sign-in without the tray argument. Add it
	// so the next sign-in stays in the tray as it now does for new registrations.
	_ = startup.upgrade()
	today := tasks.DayOf(time.Now())
	a := &app{store: store, state: store.Snapshot(), dpi: dpiForSystem(),
		day: today, today: today, ctx: ctx, startup: startup, sendRobot: dingtalk.Send,
		holidays: tasks.OpenHolidayCalendar(options.DataDir, nil), version: options.Version}
	a.readLanguages(options.DataDir)
	a.readThemes(options.DataDir)
	a.overdueAt = a.state.NextOverdueAt(time.Now())
	area := workArea(0)
	x, y, w, h := center(0, min(area.width()-a.px(24), a.imguiPx(1180)), min(area.height()-a.px(50), a.imguiPx(760)))
	a.h, err = createWindow(0, wsOverlapped, windowClass, tr("app.name"), x, y, w, h, 0, 0)
	if err != nil {
		return i18n.Wrap("startup.window", err)
	}
	a.imgui = &imguiView{a: a, footer: tr("app.footer")}
	windowProcs[a.h] = a.imgui.message
	defer func() {
		a.imgui.closeReminder()
		if windowProcs[a.h] != nil {
			pDestroyWindow.Call(uintptr(a.h))
		}
	}()
	if err := a.imgui.setup(); err != nil {
		return err
	}
	if timer, _, err := pSetTimer.Call(uintptr(a.h), clockTimer, 1000, 0); timer == 0 {
		return i18n.Wrap("startup.timer", err)
	}
	// Register the notification icon before showing anything. A normal
	// launch never shows the main window when the tray is usable.
	a.initTray()
	if options.ShowWindow || !a.tray.added && !visible(a.h) {
		a.activate()
	}
	if visible(a.h) {
		pUpdateWindow.Call(uintptr(a.h))
	}
	if err := a.runMessages(); err != nil {
		return err
	}
	return a.imgui.frameErr
}

func (a *app) runMessages() error {
	for {
		var msg winMessage
		result, _, err := pGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		switch int32(result) {
		case -1:
			return i18n.Wrap("startup.messages", err)
		case 0:
			return nil
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func (a *app) mainKey(msg winMessage) bool {
	if msg.WParam == 0x2e { // Delete acts only in the focused list.
		var rows []tasks.Occurrence
		if a.calendar {
			if msg.Window != a.list {
				return false
			}
			rows = a.rows
		} else {
			column := a.board.lists[msg.Window]
			if column == nil {
				return false
			}
			rows = column.rows
		}
		a.cancelClick()
		if row, ok := listSelection(msg.Window, rows); ok {
			a.deleteTask(row)
		}
		return true
	}
	if msg.WParam != 9 { // Tab
		return false
	}
	child, _, _ := pIsChild.Call(uintptr(a.h), uintptr(msg.Window))
	if child == 0 && msg.Window != a.h {
		return false
	}
	current := msg.Window
	if current == a.h {
		current = 0
	}
	var previous uintptr
	if shift, _, _ := pGetKeyState.Call(0x10); int16(shift) < 0 {
		previous = 1
	}
	if next, _, _ := pNextTab.Call(uintptr(a.h), uintptr(current), previous); next != 0 {
		if column := a.board.lists[hwnd(next)]; column != nil {
			a.board.reveal(column)
		}
		pSetFocus.Call(next)
	}
	return true
}

func (a *app) px(n int) int { return (n*a.dpi + 48) / 96 }

func (a *app) static(text string, style uint32, f uintptr) hwnd {
	return control(a.h, "STATIC", text, ssNoPrefix|style, 0, 0, f)
}

func (a *app) tab(id int, label string) {
	a.buttons[id] = ownedButton(a.h, id, label, a.font, false, func(h hwnd, dc uintptr, r rect, hover bool) {
		active := (id == cmdCalendar) == a.calendar
		fg, line := uint32(epTextPrimary), uint32(epBorderLight)
		if active || hover {
			fg = epPrimary
		}
		if active {
			line = epPrimary
		}
		fill(dc, r, epWhite, false)
		paintText(dc, label, r, a.font, fg, textMiddle|textCenter)
		bottomLine(dc, r, a.px(2), line)
		if visibleFocus(h) {
			focusOutline(dc, inset(r, a.px(2), a.px(3)))
		}
	})
}

func (a *app) build() {
	a.subtitle = a.static("本地任务 · 日历 · 强制提醒", 0, a.small)
	a.tab(cmdChecklist, "任务清单")
	a.tab(cmdCalendar, "任务日历")
	a.buttons[cmdNew] = a.newButton(a.h, cmdNew, "＋ 新建任务", true, false, false)
	a.buttons[cmdCategories] = a.newButton(a.h, cmdCategories, "分类管理", false, false, false)
	a.buttons[cmdColors] = a.newButton(a.h, cmdColors, "颜色管理", false, false, false)
	a.buttons[cmdSettings] = a.newButton(a.h, cmdSettings, "设置", false, false, false)
	a.categoryLabel = a.static("分类", 0, a.font)
	a.category = a.newCombo(a.h, cmdCategoryFilter)
	a.statusLabel = a.static("状态", 0, a.font)
	a.status = a.newCombo(a.h, cmdStatusFilter)
	statuses := []string{"全部状态"}
	for _, s := range tasks.FilterStatuses {
		statuses = append(statuses, s.Label())
	}
	setChoices(a.status, statuses, 0)
	a.rebuildCategories()
	a.buttons[cmdPrevious] = a.newButton(a.h, cmdPrevious, "上月", false, false, true)
	a.buttons[cmdToday] = a.newButton(a.h, cmdToday, "今天", false, false, true)
	a.buttons[cmdNext] = a.newButton(a.h, cmdNext, "下月", false, false, true)
	a.month = a.static("", 0, a.strongFont)
	for i, label := range weekLabels {
		a.weekdays[i] = a.static(label, ssCenter, a.font)
	}
	for i := range a.dayCells {
		a.dayCells[i] = ownedButton(a.h, firstDayID+i, "", a.font, false, func(h hwnd, dc uintptr, r rect, hover bool) {
			a.paintDay(i, h, dc, r, hover)
		})
	}
	a.heading = a.static("", 0, a.strongFont)
	a.initList()
	a.board = a.newCategoryBoard()
	a.empty = a.static("暂无任务", ssCenter, a.font)
	pSetWindowPos.Call(uintptr(a.empty), 0, 0, 0, 0, 0, 0x0013) // HWND_TOP; NOSIZE | NOMOVE | NOACTIVATE
	a.buttons[cmdView] = a.newButton(a.h, cmdView, "查看所选…", false, false, false)
	a.buttons[cmdEdit] = a.newButton(a.h, cmdEdit, "编辑所选…", false, false, false)
	a.buttons[cmdStatus] = a.newButton(a.h, cmdStatus, "设置状态…", false, false, false)
	a.buttons[cmdDelete] = a.newButton(a.h, cmdDelete, "删除所选…", false, false, false)
	a.help = a.static("", 0, a.small)
	footer := "离线可用 · 钉钉推送未启用"
	if a.state.Settings.Robot.Enabled {
		footer = "本机保存任务和配置 · 钉钉推送已启用"
	}
	a.footer = a.static(footer, 0, a.small)
	a.showCalendar(false)
}

func (a *app) layout() {
	if a.list == 0 || minimized(a.h) {
		return
	}
	r := clientRect(a.h)
	w, h := r.width(), r.height()
	p := a.px
	pad := p(epPagePadding)
	y := func(n int) int { return p(n + mainBodyOffset) }
	place := func(h hwnd, x, top, width, height int) { move(h, p(x), y(top), p(width), p(height)) }
	right := w - pad
	for _, action := range [...]struct{ id, width int }{{cmdSettings, 72}, {cmdColors, 96}, {cmdCategories, 96}, {cmdNew, 110}} {
		right -= p(action.width)
		move(a.buttons[action.id], right, y(24), p(action.width), p(epControlHeight))
		right -= p(12)
	}
	move(a.subtitle, pad, y(33), right-pad, p(20))
	const tabsY = 76
	place(a.buttons[cmdChecklist], epPagePadding, tabsY, 84, epTabsHeight)
	place(a.buttons[cmdCalendar], 124, tabsY, 84, epTabsHeight)
	ruleY := y(tabsY) + p(epTabsHeight)
	a.tabRule = rect{int32(pad), int32(ruleY - p(2)), int32(w - pad), int32(ruleY)}
	place(a.categoryLabel, 20, 142, 36, 22)
	place(a.category, 63, 133, 166, 250)
	place(a.statusLabel, 251, 142, 36, 22)
	place(a.status, 294, 133, 139, 234)
	if a.calendar {
		a.layoutCalendar(rect{int32(pad), int32(y(173)), int32(w - pad), int32(h - p(46))})
	} else if a.board != nil {
		width := max(w-2*pad, p(130))
		top, bottom := y(220), max(h-p(89), y(220)+p(110))
		move(a.heading, pad, y(192), width, p(24))
		move(a.board.h, pad, top, width, bottom-top)
		a.tableRule = rect{int32(pad), int32(bottom), int32(pad + width), int32(bottom + p(1))}
		for i, id := range [...]int{cmdView, cmdEdit, cmdStatus, cmdDelete} {
			move(a.buttons[id], pad+p(i*112), h-p(79), p(100), p(epControlHeight))
		}
	}
	move(a.help, pad, h-p(38), w-2*pad, p(18))
	move(a.footer, pad, h-p(20), w-2*pad, p(17))
	invalidatePaint(a.h)
}

func (a *app) paintMain(dc uintptr, r rect) {
	fill(dc, r, epWhite, false)
	a.chrome.paint(dc, r)
	fill(dc, a.tabRule, epBorderLight, false)
	fill(dc, a.tableRule, epBorderLighter, false)
	if a.calendar {
		roundedBox(dc, a.calendarCard, epWhite, epBorderLighter, a.px(epRadius))
		fill(dc, a.calendarRule, epBorderLighter, false)
	}
}

func (a *app) rebuildCategories() {
	old := a.filter().CategoryIDs
	labels := []string{"全部分类", tasks.DefaultCategoryName}
	a.categoryIDs = []string{"", ""}
	selected := 0
	if len(old) == 1 && old[0] == "" {
		selected = 1
	}
	for _, c := range a.state.Categories {
		if len(old) == 1 && old[0] == c.ID {
			selected = len(labels)
		}
		labels = append(labels, c.Name)
		a.categoryIDs = append(a.categoryIDs, c.ID)
	}
	setChoices(a.category, labels, selected)
}

func (a *app) filter() tasks.Filter {
	var f tasks.Filter
	if i := choice(a.category); i > 0 && i < len(a.categoryIDs) {
		f.CategoryIDs = []string{a.categoryIDs[i]}
	}
	if i := choice(a.status); i > 0 && i <= len(tasks.FilterStatuses) {
		f.Statuses = []tasks.Status{tasks.FilterStatuses[i-1]}
	}
	return f
}

func (a *app) showCalendar(calendar bool) {
	a.calendar = calendar
	show(a.empty, false)
	show(a.list, calendar)
	if a.board != nil {
		show(a.board.h, !calendar)
	}
	for _, id := range [...]int{cmdPrevious, cmdNext, cmdToday} {
		show(a.buttons[id], calendar)
	}
	show(a.month, calendar)
	for _, h := range a.weekdays {
		show(h, calendar)
	}
	for _, h := range a.dayCells {
		show(h, calendar)
	}
	invalidatePaint(a.buttons[cmdChecklist])
	invalidatePaint(a.buttons[cmdCalendar])
}

func (a *app) refresh(keep tasks.Ref) {
	if a.imgui != nil {
		if keep.TaskID == "" {
			keep = a.imgui.selected
		}
		a.imgui.refresh(keep)
		return
	}
	if keep.TaskID == "" {
		if row, ok := a.selected(); ok {
			keep = row.Ref()
		}
	}
	a.refreshRows(keep)
}

func (a *app) refreshRows(keep tasks.Ref) {
	a.cancelClick()
	f := a.filter()
	var count int
	if a.calendar {
		a.rows = a.refreshMonth(f)
		count = len(a.rows)
		week := weekLabels[tasks.WeekdayIndex(a.day.CalendarTime())]
		setText(a.heading, fmt.Sprintf("%s  星期%s   ·   %d 项", a.day, week, count))
		a.fillList(keep)
		show(a.empty, count == 0)
	} else {
		rows := a.state.Checklist(a.today, f, time.Now())
		count = len(rows)
		setText(a.heading, fmt.Sprintf("任务清单   ·   %d 项", count))
		a.board.fill(rows, f, keep)
	}
	if count == 0 {
		setText(a.help, "此视图暂无任务。可以新建任务，或更改分类、状态和日期筛选。")
	} else {
		name := func(action tasks.Action) string {
			if action == tasks.NoAction {
				return "仅选择"
			}
			return action.Label()
		}
		setText(a.help, "左键："+name(a.state.Settings.SingleClick)+"    右键："+name(a.state.Settings.RightClick)+
			"    双击："+name(a.state.Settings.DoubleClick)+"    Enter：编辑    Delete：删除")
	}
}

func (a *app) selectionChanged() {
	_, ok := a.selected()
	for _, id := range [...]int{cmdView, cmdEdit, cmdStatus, cmdDelete} {
		enable(a.buttons[id], ok)
	}
}

func (a *app) message(m uint32, w, l uintptr) (uintptr, bool) {
	switch m {
	case a.tray.taskbarCreated:
		if m != 0 {
			// Explorer discarded all icon registrations when it restarted.
			a.tray.added, a.tray.version4 = false, false
			a.restoreTray()
			return 0, true
		}
	case wmTrayIcon:
		a.trayCallback(w, l)
		return 0, true
	case wmActivateInstance:
		a.activate()
		return 0, true
	case wmSize:
		a.layout()
	case wmPaint, wmPrintClient:
		return interceptPaint(a.h, m, w, l, a.paintMain)
	case wmGetMinMax:
		info := readNative[minMaxInfo](l)
		area := workArea(a.h)
		info.MinTrack.X, info.MinTrack.Y = int32(min(a.px(930), area.width())), int32(min(a.px(565), area.height()))
		writeNative(l, &info)
		return 0, true
	case wmColorStatic, wmColorList:
		fg := uint32(epTextRegular)
		switch hwnd(l) {
		case a.heading, a.month:
			fg = epTextPrimary
		case a.subtitle, a.help, a.footer, a.empty:
			fg = epTextSecondary
		}
		setControlColor(w, fg, epWhite, m == wmColorStatic && hwnd(l) != a.empty)
		return whiteBrush(), true
	case wmMeasureItem:
		if a.measure(l) {
			return 1, true
		}
	case wmDrawItem:
		if l != 0 {
			item := readNative[drawItem](l)
			switch item.Type {
			case odtButton:
				paintOwnerButton(item)
				return 1, true
			case odtCombo:
				a.paintOption(item)
				return 1, true
			case odtListView:
				a.paintRow(item)
				return 1, true
			}
		}
	case wmNotify:
		if l != 0 {
			n := readNative[notifyHeader](l)
			if n.From == a.list {
				a.listNotice(n.Code, l)
			}
		}
	case wmCommand:
		if a.dialog == nil && a.alert == nil && a.messageDepth == 0 {
			a.command(int(w&0xffff), int(w>>16&0xffff))
		}
		return 0, true
	case wmTimer:
		if w == clockTimer {
			a.tick(time.Now())
		} else if w == a.clickTimer && w != 0 {
			ref := a.clicked
			a.cancelClick()
			if a.dialog == nil && a.alert == nil && a.messageDepth == 0 {
				a.perform(ref, a.state.Settings.SingleClick)
			}
		}
		return 0, true
	case wmClose:
		if !a.canClose() {
			return 0, true
		}
		if a.addTray() {
			a.cancelClick()
			show(a.h, false)
			return 0, true
		}
		// Without a tray icon, close normally rather than hiding the app.
	case wmDestroy:
		a.removeTray()
		pPostQuit.Call(0)
		return 0, true
	}
	return 0, false
}

func (a *app) command(id, code int) {
	if id == cmdCategoryFilter || id == cmdStatusFilter {
		if code == 1 { // CBN_SELCHANGE
			a.refresh(tasks.Ref{})
		}
		return
	}
	if code != 0 { // BN_CLICKED
		return
	}
	a.cancelClick()
	switch id {
	case cmdChecklist, cmdCalendar:
		calendar := id == cmdCalendar
		if calendar == a.calendar {
			return
		}
		var keep tasks.Ref
		if row, ok := a.selected(); ok {
			keep = row.Ref()
		}
		a.showCalendar(calendar)
		a.layout()
		a.refreshRows(keep)
	case cmdPrevious, cmdNext:
		date := a.day.CalendarTime()
		first := date.AddDate(0, 0, 1-date.Day())
		move := 1
		if id == cmdPrevious {
			move = -1
		}
		if day := tasks.DayOf(first.AddDate(0, move, 0)); day != "" {
			a.day = day
			a.refresh(tasks.Ref{})
		}
	case cmdToday:
		a.day = a.today
		a.refresh(tasks.Ref{})
	case cmdNew:
		start := a.today
		if a.calendar {
			start = a.day
		}
		draft := tasks.Task{Start: start, ColorID: tasks.DefaultColorID}
		if ids := a.filter().CategoryIDs; len(ids) == 1 {
			draft.CategoryID = ids[0]
		}
		a.taskEditor(draft)
	case cmdCategories:
		a.categoryEditor()
	case cmdColors:
		a.colorEditor()
	case cmdSettings:
		a.settingsEditor()
	case cmdView, cmdEdit, cmdStatus, cmdDelete:
		if row, ok := a.selected(); ok {
			switch id {
			case cmdView:
				a.taskViewer(row)
			case cmdEdit:
				a.taskEditor(row.Task)
			case cmdStatus:
				a.statusEditor(row)
			case cmdDelete:
				a.deleteTask(row)
			}
		}
	default:
		if i := id - firstDayID; a.calendar && i >= 0 && i < len(a.gridDays) && a.gridDays[i].date != "" {
			a.day = a.gridDays[i].date
			a.refresh(tasks.Ref{})
		}
	}
}

func (a *app) update(change func(*tasks.State) error) error {
	if err := a.store.Update(change); err != nil {
		return err
	}
	a.state = a.store.Snapshot()
	return nil
}

func (a *app) perform(ref tasks.Ref, action tasks.Action) {
	if action == tasks.NoAction {
		return
	}
	row, ok := a.state.Occurrence(ref, time.Now())
	if !ok {
		return
	}
	switch action {
	case tasks.ViewTask:
		a.taskViewer(row)
	case tasks.EditTask:
		a.taskEditor(row.Task)
	case tasks.FinishTask:
		a.changeStatus(row, row.FinishStatus(), a.h)
	case tasks.ToggleDone:
		status := tasks.Done
		if row.Status == tasks.Done {
			status = tasks.Pending
		}
		a.changeStatus(row, status, a.h)
	case tasks.StartTask:
		a.changeStatus(row, tasks.Active, a.h)
	}
}

func (a *app) changeStatus(row tasks.Occurrence, status tasks.Status, owner hwnd) bool {
	if status == row.StoredStatus() {
		return true
	}
	if err := a.update(func(s *tasks.State) error { return s.SetStatus(row.Ref(), status) }); err != nil {
		a.warn(owner, err.Error())
		return false
	}
	a.refresh(row.Ref())
	a.notice("状态已更新：" + status.Label())
	return true
}

func (a *app) deleteTask(row tasks.Occurrence) {
	body := "确定删除任务「" + row.Task.Title + "」？此操作不可撤销。"
	if row.Task.Repeats() {
		body = "确定删除周期系列「" + row.Task.Title + "」？所有日期及状态记录都会删除。\n如只需跳过某天，请把当天状态设为「已取消」。"
	}
	if !a.confirm(a.h, "确认删除", body) {
		return
	}
	if err := a.update(func(s *tasks.State) error { return s.DeleteTask(row.Task.ID) }); err != nil {
		a.warn(a.h, err.Error())
		return
	}
	a.refresh(tasks.Ref{})
	a.notice("任务已删除")
}

func (a *app) notice(s string) {
	if a.imgui != nil {
		a.imgui.notice(s)
	}
}

func (a *app) confirm(owner hwnd, title, body string) bool {
	return a.prompt(owner, title, body, true)
}

func (a *app) warn(owner hwnd, body string) {
	a.prompt(owner, "任务日程", body, false)
}
