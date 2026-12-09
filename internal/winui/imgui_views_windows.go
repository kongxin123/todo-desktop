//go:build cgo

package winui

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

type imguiBoardMode uint8

const (
	imguiChecklist imguiBoardMode = iota
	imguiCalendar
	imguiSchedule
)

// imguiBoard caches projections of the current state, not task edits or selection.
type imguiBoard struct {
	month     *imguiBoardMonth
	checklist *imguiBoardChecklist
	schedule  *imguiBoardSchedule
}

type imguiBoardKey struct {
	date     tasks.Day // Start of the displayed range, or today for the checklist.
	filter   tasks.Filter
	revision uint64
}

type imguiBoardMonth struct {
	key   imguiBoardKey
	cells [42]calendarDay
	byDay map[tasks.Day][]tasks.Occurrence
}

type imguiBoardColumn struct {
	id, name string
	rows     []tasks.Occurrence
}

type imguiBoardChecklist struct {
	key     imguiBoardKey
	rows    []tasks.Occurrence
	columns []imguiBoardColumn
}

func (v *imguiView) boardMonth(first time.Time) *imguiBoardMonth {
	key := imguiBoardKey{tasks.DayOf(first), v.filter, v.revision}
	if m := v.board.month; m != nil && m.key == key {
		return m
	}
	m := &imguiBoardMonth{key: key}
	start := first.AddDate(0, 0, -tasks.WeekdayIndex(first))
	var from, to tasks.Day
	for i := range m.cells {
		day := tasks.DayOf(start.AddDate(0, 0, i))
		m.cells[i].date = day
		if day != "" {
			if from == "" {
				from = day
			}
			to = day
		}
	}
	if from != "" {
		m.byDay = v.a.state.OnDates(from, to, v.filter)
	}
	for i := range m.cells {
		cell := &m.cells[i]
		rows := m.byDay[cell.date]
		cell.total, cell.preview = len(rows), rows
		if v.filter.Status == "" {
			// The default preview shows unfinished tasks. The day table still
			// uses the full slice, and an explicit filter can show closed bars.
			for j, row := range rows {
				if row.Status.Closed() {
					cell.preview = rows[:j]
					break
				}
			}
		}
	}
	v.board.month = m
	return m
}

func (v *imguiView) boardChecklist() *imguiBoardChecklist {
	key := imguiBoardKey{v.a.today, v.filter, v.revision}
	if c := v.board.checklist; c != nil && c.key == key {
		return c
	}
	s := v.a.state
	c := &imguiBoardChecklist{key: key, rows: s.Checklist(key.date, key.filter)}
	byCategory := make(map[string][]tasks.Occurrence)
	for _, row := range c.rows {
		id := row.Task.CategoryID
		byCategory[id] = append(byCategory[id], row)
	}
	add := func(id, name string) {
		c.columns = append(c.columns, imguiBoardColumn{id, name, byCategory[id]})
	}
	if key.filter.ByCategory {
		id := key.filter.CategoryID
		add(id, s.CategoryName(id))
	} else {
		for _, category := range s.Categories {
			add(category.ID, category.Name)
		}
		if len(byCategory[""]) > 0 || len(s.Categories) == 0 {
			add("", tasks.DefaultCategoryName)
		}
	}
	v.board.checklist = c
	return c
}

// drawMain fills the task pane to the right of the sidebar and above the footer.
func (v *imguiView) drawMain() {
	origin, room := ui.Cursor(), ui.Available()
	if room.X <= 0 || room.Y < epTabsHeight {
		return
	}
	tabs := imguiBoardRect{origin.X, origin.Y, room.X, epTabsHeight}
	v.drawBoardTabs(tabs)
	filters := imguiBoardRect{origin.X, tabs.y + tabs.h + 17, room.X, epControlHeight}
	if filters.y+filters.h > origin.Y+room.Y {
		return
	}
	v.drawBoardFilters(filters, v.boardCategoryPreview())

	const helpHeight = 18
	help := imguiBoardRect{origin.X, origin.Y + room.Y - helpHeight, room.X, helpHeight}
	y := filters.y + filters.h + 8
	body := imguiBoardRect{origin.X, y, room.X, help.y - 8 - y}
	if body.h <= 0 {
		return
	}
	var count int
	switch v.mode {
	case imguiCalendar:
		count = v.drawBoardCalendar(body)
	case imguiSchedule:
		count = v.drawBoardSchedule(body)
	default:
		count = v.drawBoardChecklist(body)
	}
	v.drawBoardHelp(help, count)
}

func (v *imguiView) drawSidebar() {
	width := ui.Available().X
	if ui.Button("＋ 新建任务", width, ui.Primary) {
		draft := tasks.Task{Start: v.a.today, CategoryID: v.filter.CategoryID, ColorID: tasks.DefaultColorID}
		if v.mode != imguiChecklist {
			draft.Start = v.a.day
		}
		if v.mode == imguiSchedule {
			draft.Repeat = tasks.Repeat{Unit: tasks.Weekly, Every: 1}
		}
		v.taskEditor(draft)
	}
	if ui.Button("分类管理", width, ui.Plain) {
		v.categoryEditor()
	}
	if ui.Button("设置", width, ui.Plain) {
		v.settingsEditor()
	}
}

func (v *imguiView) setBoardMode(mode imguiBoardMode) {
	if v.mode == mode {
		return
	}
	v.cancelClick()
	v.mode = mode
	if mode == imguiSchedule {
		if v.scheduleStart == "" {
			v.setSchedulePage(v.a.day)
		} else if !v.scheduleIncludes(v.a.day) {
			v.setSchedulePage(v.scheduleStart)
		}
	}
}

func (v *imguiView) drawBoardTabs(r imguiBoardRect) {
	r.bottomRule(epBorderLight)
	gap := min(20, r.w/8)
	width := min(84, (r.w-2*gap)/3)
	for i, label := range [...]string{"任务清单", "任务日历", "周期日程"} {
		mode := imguiBoardMode(i)
		kind := ui.Tab
		if mode == v.mode {
			kind = ui.SelectedTab
		}
		ui.Place(imguiBoardPoint(r.x+float32(i)*(width+gap), r.y+r.h-epControlHeight))
		if ui.Button(label, width, kind) {
			v.setBoardMode(mode)
		}
	}
}

func (v *imguiView) boardCategoryPreview() string {
	const all = "全部分类"
	if !v.filter.ByCategory {
		return all
	}
	if v.filter.CategoryID == "" {
		return tasks.DefaultCategoryName
	}
	for _, c := range v.a.state.Categories {
		if c.ID == v.filter.CategoryID {
			return c.Name
		}
	}
	// A category edit may have removed the selected category.
	v.setBoardCategory(false, "")
	return all
}

func (v *imguiView) setBoardCategory(byCategory bool, id string) {
	if v.filter.ByCategory != byCategory || v.filter.CategoryID != id {
		v.cancelClick()
		v.filter.ByCategory, v.filter.CategoryID = byCategory, id
	}
}

func (v *imguiView) drawBoardFilters(r imguiBoardRect, category string) {
	const labelWidth, gap = 43, 22
	space := r.w - 2*labelWidth - gap
	if space <= 0 {
		return
	}
	categoryWidth := min(166, space*166/(166+139))
	statusWidth := min(139, space-categoryWidth)
	imguiBoardRect{r.x, r.y, labelWidth, r.h}.text("分类", epTextRegular, epFontSize, 0)
	ui.Place(imguiBoardPoint(r.x+labelWidth, r.y))
	if ui.Combo("board-category", category, categoryWidth) {
		if imguiBoardOption("all", "全部分类", !v.filter.ByCategory) {
			v.setBoardCategory(false, "")
		}
		if imguiBoardOption("uncategorized", tasks.DefaultCategoryName, v.filter.ByCategory && v.filter.CategoryID == "") {
			v.setBoardCategory(true, "")
		}
		for _, category := range v.a.state.Categories {
			if imguiBoardOption("category/"+imguiBoardIDs.Replace(category.ID), category.Name, v.filter.ByCategory && v.filter.CategoryID == category.ID) {
				v.setBoardCategory(true, category.ID)
			}
		}
		ui.EndCombo()
	}

	x := r.x + labelWidth + categoryWidth + gap
	imguiBoardRect{x, r.y, labelWidth, r.h}.text("状态", epTextRegular, epFontSize, 0)
	ui.Place(imguiBoardPoint(x+labelWidth, r.y))
	if ui.Combo("board-status", v.filter.Status.Label(), statusWidth) {
		choose := func(status tasks.Status) {
			if imguiBoardOption("status/"+string(status), status.Label(), v.filter.Status == status) && v.filter.Status != status {
				v.cancelClick()
				v.filter.Status = status
			}
		}
		choose("")
		for _, status := range tasks.Statuses {
			choose(status)
		}
		ui.EndCombo()
	}
}

func imguiBoardOption(id, label string, selected bool) bool {
	ui.PushID(id)
	pressed := ui.Option(label, selected)
	ui.PopID()
	return pressed
}

func (v *imguiView) drawBoardCalendar(r imguiBoardRect) int {
	const gap = 18
	sideWidth := min(324, max(min(232, r.w/3), r.w/4))
	card := imguiBoardRect{r.x, r.y, r.w - sideWidth - gap, r.h}
	side := imguiBoardRect{r.x + r.w - sideWidth, r.y, sideWidth, r.h}
	m := v.drawBoardMonth(card)
	rows := m.byDay[v.a.day]
	v.drawBoardDayTable(side, rows)
	return len(rows)
}

func imguiBoardMonthStart(day tasks.Day) time.Time {
	d := day.CalendarTime()
	return d.AddDate(0, 0, 1-d.Day())
}

func (v *imguiView) setBoardDay(day tasks.Day) {
	if day != "" {
		v.cancelClick()
		v.a.day = day
	}
}

func (v *imguiView) drawBoardMonth(r imguiBoardRect) *imguiBoardMonth {
	first := imguiBoardMonthStart(v.a.day)
	if r.w <= 24 || r.h < epControlHeight+4 {
		return v.boardMonth(first)
	}
	const headerHeight, pad = 37, 12
	r.box(epWhite, epBorderLighter, epRadius)
	imguiBoardRect{r.x + 1, r.y, r.w - 2, headerHeight}.bottomRule(epBorderLighter)

	gap := min(8, (r.w-2*pad)/12)
	width := min(48, (r.w-2*pad-2*gap)/3)
	x := r.x + r.w - pad - 3*width - 2*gap
	for _, button := range [...]struct {
		label string
		day   tasks.Day
	}{
		{"上月", tasks.DayOf(first.AddDate(0, -1, 0))},
		{"今天", v.a.today},
		{"下月", tasks.DayOf(first.AddDate(0, 1, 0))},
	} {
		ui.Place(imguiBoardPoint(x, r.y+2))
		ui.Disabled(button.day == "")
		if ui.Button(button.label, width, ui.Plain) {
			v.setBoardDay(button.day)
		}
		ui.EndDisabled()
		x += width + gap
	}
	first = imguiBoardMonthStart(v.a.day)
	m := v.boardMonth(first)
	labelWidth := r.w - 2*pad - 3*width - 2*gap - 8
	imguiBoardRect{r.x + pad, r.y, labelWidth, headerHeight}.text(fmt.Sprintf("%d 年 %d 月", first.Year(), first.Month()), epTextPrimary, epFontSize, 0)

	grid := imguiBoardRect{r.x + 8, r.y + headerHeight + 25, r.w - 16, r.h - headerHeight - 25 - 8}
	if grid.h <= 0 {
		return m
	}
	cellWidth, cellHeight := grid.w/7, grid.h/6
	for i, label := range weekLabels {
		imguiBoardRect{grid.x + float32(i)*cellWidth, grid.y - 20, cellWidth, 19}.text(label, epTextRegular, epFontSize, .5)
	}
	cellBounds := func(i int) imguiBoardRect {
		return imguiBoardRect{grid.x + float32(i%7)*cellWidth, grid.y + float32(i/7)*cellHeight, cellWidth, cellHeight}
	}
	var hits [42]ui.HitState
	for i, day := range m.cells {
		if day.date == "" {
			continue
		}
		cell := cellBounds(i)
		ui.Place(cell.start())
		hits[i] = ui.Hit("day/"+string(day.date), cell.size())
		if hits[i].Pressed {
			// The entire cell, including each bar, just selects a day.
			v.setBoardDay(day.date)
		}
	}
	for i, day := range m.cells {
		v.drawBoardCell(cellBounds(i), day, first.Month(), hits[i])
	}
	for i := 0; i <= 7; i++ {
		x := grid.x + float32(i)*cellWidth
		ui.Rule(imguiBoardPoint(x, grid.y), imguiBoardPoint(x, grid.y+grid.h), epBorderLighter)
	}
	for i := 0; i <= 6; i++ {
		y := grid.y + float32(i)*cellHeight
		ui.Rule(imguiBoardPoint(grid.x, y), imguiBoardPoint(grid.x+grid.w, y), epBorderLighter)
	}
	// The cache includes adjacent days. Their table can update immediately;
	// the month itself changes on the next frame if an adjacent day was picked.
	return m
}

func (v *imguiView) drawBoardCell(r imguiBoardRect, cell calendarDay, month time.Month, hit ui.HitState) {
	if cell.date == "" {
		return
	}
	if cell.date == v.a.day || hit.Hovered {
		r.box(epPrimaryLight9, ui.NoColor, 0)
	}
	date := cell.date.CalendarTime()
	ink := uint32(epTextPrimary)
	switch {
	case cell.date == v.a.today:
		ink = epPrimaryDark2
	case date.Month() != month:
		ink = epTextPlaceholder
	}
	pad := min(8, r.w/4)
	x, width := r.x+pad, r.w-2*pad
	title := imguiBoardRect{x, r.y + 3, width, min(17, r.h-3)}
	numberWidth := min(24, width)
	imguiBoardRect{title.x, title.y, numberWidth, title.h}.text(strconv.Itoa(date.Day()), ink, epFontSize, 0)

	const barHeight, pitch = 15, 17
	shown := min(len(cell.preview), max(0, int((r.h-20)/pitch)))
	var summary string
	if more := len(cell.preview) - shown; more > 0 {
		summary = "+" + strconv.Itoa(more)
	} else if len(cell.preview) == 0 && cell.total > 0 {
		summary = strconv.Itoa(cell.total) + " 项"
	}
	if summary != "" {
		imguiBoardRect{title.x + numberWidth + 3, title.y, title.w - numberWidth - 3, title.h}.text(summary, epTextSecondary, epSmallFontSize, 1)
	}
	for i, row := range cell.preview[:shown] {
		bar := imguiBoardRect{x, r.y + 20 + float32(i)*pitch, width, barHeight}
		rgb := v.a.state.Color(row.Task.ColorID).RGB
		ink, edge := calendarBarColors(rgb)
		bar.box(rgb, edge, epRadius)
		bar.inset(4, 0).text(row.Task.Title, ink, epSmallFontSize, 0)
	}
	if hit.Focused {
		r.inset(2, 2).box(ui.NoColor, epPrimary, epRadius)
	}
}

func (v *imguiView) drawBoardDayTable(r imguiBoardRect, rows []tasks.Occurrence) {
	const actionsHeight = 2*epControlHeight + 8
	actionsY := r.y + r.h - actionsHeight
	if r.h >= 33 {
		day := v.a.day
		week := weekLabels[tasks.WeekdayIndex(day.CalendarTime())]
		imguiBoardRect{r.x, r.y + 9, r.w, 24}.text(fmt.Sprintf("%s  星期%s   ·   %d 项", day, week, len(rows)), epTextPrimary, epFontSize, 0)
	}
	list := imguiBoardRect{r.x, r.y + 42, r.w, actionsY - 9 - (r.y + 42)}
	if list.h >= epTableHeight {
		// Reserve a scrollbar gutter so the header and row columns stay aligned.
		titleWidth := max(50, r.w-78-19)
		header := imguiBoardRect{list.x, list.y, list.w, epTableHeight}
		imguiBoardRect{header.x + epInputPadding, header.y, titleWidth - 2*epInputPadding, header.h}.text(columns[0], epTextSecondary, epFontSize, 0)
		imguiBoardRect{header.x + titleWidth + epInputPadding, header.y, header.w - titleWidth - epInputPadding, header.h}.text(columns[1], epTextSecondary, epFontSize, 0)
		header.bottomRule(epBorderLighter)
		v.drawBoardTaskList(imguiBoardRect{list.x, list.y + header.h, list.w, list.h - header.h}, "day-tasks/"+string(v.a.day), rows, titleWidth, false, nil)
		list.bottomRule(epBorderLighter)
	}
	if actionsY >= r.y+33 {
		v.drawBoardActions(imguiBoardRect{r.x, actionsY, r.w, actionsHeight}, rows, true)
	}
}

func (v *imguiView) drawBoardChecklist(r imguiBoardRect) int {
	c := v.boardChecklist()
	count := len(c.rows)
	if r.h >= 43 {
		line := imguiBoardRect{r.x, r.y + 19, r.w, 24}
		line.text(fmt.Sprintf("任务清单   ·   %d 项", count), epTextPrimary, epFontSize, 0)
		if len(c.columns) > 1 {
			hint := "按住任务拖到另一列"
			if len(v.a.state.Categories) > 1 {
				hint = "拖动标题调整分类顺序 · 拖动任务更换分类"
			}
			line.text(hint, epTextSecondary, epSmallFontSize, 1)
		}
	}
	actionsY := r.y + r.h - epControlHeight
	board := imguiBoardRect{r.x, r.y + 47, r.w, actionsY - 10 - (r.y + 47)}
	if board.h > checklistTitleHeight {
		v.drawBoardColumns(board, c.columns)
		board.bottomRule(epBorderLighter)
	}
	if actionsY >= r.y+43 {
		v.drawBoardActions(imguiBoardRect{r.x, actionsY, r.w, epControlHeight}, c.rows, false)
	}
	return count
}

func (v *imguiView) drawBoardColumns(r imguiBoardRect, columns []imguiBoardColumn) {
	dragEnabled := len(columns) > 1 && len(v.modals) == 0 && v.alert == nil
	categoryCount := len(v.a.state.Categories)
	sortEnabled := dragEnabled && !v.filter.ByCategory && categoryCount > 1
	dragRef := v.dragTask
	var source tasks.Occurrence
	var taskDragging bool
	if dragEnabled && dragRef.TaskID != "" {
		source, taskDragging = v.a.state.Occurrence(dragRef)
	}
	ui.Place(r.start())
	if ui.Child("checklist-board", r.size(), ui.ChildHorizontal) {
		start, room := ui.Cursor(), ui.Available()
		const gap, addWidth = 22, 32
		slots := max(1, min(len(columns), 4, int((r.w+gap)/(170+gap))))
		width := (r.w - float32(slots-1)*gap) / float32(slots)
		categoryFrom := -1
		for i, column := range columns {
			x := start.X + float32(i)*(width+gap)
			id := "column/" + imguiBoardIDs.Replace(column.id)
			header := imguiBoardRect{x, start.Y, width, checklistTitleHeight}
			ink := uint32(epTextPrimary)
			if taskDragging && column.id != source.Task.CategoryID {
				bottom := imguiBoardPoint(x+width, start.Y+room.Y)
				drop := ui.DropTarget(ui.TaskDrag, "drop/"+id, header.start(), bottom)
				if drop != ui.NoDrop {
					header.box(epPrimaryLight9, epPrimaryLight8, epRadius)
					ink = epPrimary
				}
				if drop == ui.DropDelivered {
					v.onFrame(func() { v.moveTaskToCategory(dragRef, column.id) })
				}
			}
			if sortEnabled && column.id != "" && v.dragTask.TaskID == "" {
				ui.Place(header.start())
				if ui.DragHandle("sort/"+id, imguiBoardPoint(width-addWidth, header.h), ui.CategoryDrag, "排序："+column.name) {
					v.dragCategory = column.id
					v.cancelClick()
				}
				if v.dragCategory == column.id {
					categoryFrom = i
					header.box(epPrimaryLight9, epPrimaryLight8, epRadius)
					ink = epPrimary
				}
			}
			header.inset(addWidth, 0).text(column.name, ink, 18, .5)
			header.bottomRule(epBorderLight)
			addTask := func() {
				v.taskEditor(tasks.Task{Start: v.a.today, CategoryID: column.id, ColorID: tasks.DefaultColorID})
			}
			ui.PushID(id)
			ui.Place(imguiBoardPoint(x+width-addWidth, start.Y+(checklistTitleHeight-epControlHeight)/2))
			if ui.Button("＋", addWidth, ui.Link) {
				addTask()
			}
			ui.Tip("在「" + column.name + "」新建任务")
			ui.PopID()
			var blankAction func()
			if !v.a.state.Settings.DisableBlankDoubleClick && len(v.modals) == 0 && v.alert == nil {
				blankAction = addTask
			}
			list := imguiBoardRect{x, start.Y + checklistTitleHeight, width, room.Y - checklistTitleHeight}
			v.drawBoardTaskList(list, id, column.rows, 0, dragEnabled, blankAction)
		}
		if categoryFrom >= 0 {
			first := imguiBoardRect{start.X, start.Y, width, room.Y}
			v.drawCategoryDropTargets(r, first, gap, v.dragCategory, categoryFrom, categoryCount)
		}
		if taskDragging || categoryFrom >= 0 {
			ui.DragScrollX(28, 480)
		}
	}
	ui.EndChild()
}

func (v *imguiView) drawCategoryDropTargets(board, first imguiBoardRect, gap float32, id string, from, count int) {
	// Each insertion slot spans the gap and the nearest half of each neighbor.
	// Only defined categories have slots; 未分类, if visible, stays at the end.
	for slot := 0; slot <= count; slot++ {
		if slot == from || slot == from+1 {
			continue // Inserting beside the source would leave the same order.
		}
		x := first.x + float32(slot)*(first.w+gap)
		left, right, marker := x-gap-first.w/2, x+first.w/2, x-gap/2
		if slot == 0 {
			left, marker = x, x
		} else if slot == count {
			right, marker = x-gap/2, x-gap
		}
		drop := ui.DropTarget(ui.CategoryDrag, "category-slot/"+strconv.Itoa(slot), imguiBoardPoint(left, first.y), imguiBoardPoint(right, first.y+first.h))
		if drop == ui.NoDrop {
			continue
		}
		marker = max(board.x+2, min(marker, board.x+board.w-5))
		imguiBoardRect{marker, first.y + 3, 3, checklistTitleHeight - 6}.box(epPrimary, ui.NoColor, 1)
		if drop == ui.DropDelivered {
			position := slot
			if position > from {
				position-- // Removing the source shifts all following slots left.
			}
			v.onFrame(func() {
				if err := v.update(func(s *tasks.State) error { return s.MoveCategory(id, position) }); err != nil {
					v.warn(err.Error())
					return
				}
				v.notice("分类顺序已保存")
			})
		}
		return
	}
}

// titleWidth is nonzero for the month calendar's day table, zero for a ruled column.
// blankAction is only set for checklist columns with blank-area creation enabled.
func (v *imguiView) drawBoardTaskList(r imguiBoardRect, id string, rows []tasks.Occurrence, titleWidth float32, dragEnabled bool, blankAction func()) {
	if r.w <= 0 || r.h <= 0 {
		return
	}
	ui.Place(r.start())
	if ui.Child(id, r.size(), 0) {
		start := ui.Cursor()
		width := ui.Available().X
		height := float32(checklistRowHeight)
		if titleWidth != 0 {
			height = epTableHeight
		}
		if titleWidth == 0 {
			for y := start.Y + float32(len(rows))*height; y+height <= r.y+r.h; y += height {
				imguiBoardRect{start.X, y, width, height}.bottomRule(epBorderLighter)
			}
		} else if len(rows) == 0 {
			r.text("暂无任务", epTextSecondary, epFontSize, .5)
		}
		for i, row := range rows {
			if width <= 0 {
				break
			}
			line := imguiBoardRect{start.X, start.Y + float32(i)*height, width, height}
			ui.Place(line.start())
			ref := row.Ref()
			hit := ui.Hit("task/"+imguiBoardIDs.Replace(ref.TaskID)+"/"+string(ref.Day), line.size())
			if dragEnabled && v.dragCategory == "" && hit.Active && ui.DragSource(ui.TaskDrag, "移动："+row.Task.Title) {
				v.dragTask = ref
				v.cancelClick()
			}
			if v.dragTask.TaskID == "" && v.dragCategory == "" {
				v.handleBoardRow(row, hit)
			}
			// Register each hit for keyboard navigation and scroll extents, but
			// don't issue custom paint calls for vertically clipped rows.
			if line.y+line.h <= r.y || line.y >= r.y+r.h {
				continue
			}
			v.paintBoardRow(line, row, ref, hit, titleWidth)
		}
		if blankAction != nil && v.dragTask.TaskID == "" && v.dragCategory == "" {
			y := max(r.y, start.Y+float32(len(rows))*height)
			if width > 0 && y < r.y+r.h && ui.ClickArea("##blank", imguiBoardPoint(start.X, y), imguiBoardPoint(start.X+width, r.y+r.h)) {
				if v.blankDouble == id {
					blankAction()
				} else if v.queueSingleClick(blankAction) {
					v.blankClick = id
				}
			}
		}
	}
	ui.EndChild()
}

func (v *imguiView) handleBoardRow(row tasks.Occurrence, hit ui.HitState) {
	ref := row.Ref()
	selectRow := func() {
		v.selected = ref
		v.cancelClick()
		if v.mode == imguiSchedule {
			v.a.day = ref.Day
		}
	}
	settings := v.a.state.Settings
	switch {
	case hit.Right:
		selectRow()
		v.perform(ref, settings.RightClick)
	case hit.Left:
		// Select on press, but don't start the click timer until release.
		// A long press can still become a drag, including the second press
		// of what first looked like a double-click.
		second := hit.Double && v.clickRef == ref
		selectRow()
		if second {
			v.doubleRef = ref
		}
	case hit.Click:
		second := v.doubleRef == ref
		selectRow()
		if second {
			v.perform(ref, settings.DoubleClick)
		} else {
			v.queueClick(ref)
		}
	case hit.Focused && !hit.Active && !ui.InputActive():
		switch {
		case ui.KeyPressed(ui.Enter):
			selectRow()
			v.perform(ref, tasks.EditTask)
		case ui.KeyPressed(ui.Delete):
			selectRow()
			v.deleteTask(row)
		case ui.KeyPressed(ui.SpaceKey):
			selectRow()
		}
	}
}

func (v *imguiView) paintBoardRow(r imguiBoardRect, row tasks.Occurrence, ref tasks.Ref, hit ui.HitState, titleWidth float32) {
	bg := uint32(epWhite)
	switch {
	case ref == v.selected:
		bg = epPrimaryLight9
	case hit.Hovered:
		bg = epFillLight
	}
	r.box(bg, ui.NoColor, 0)
	rgb := v.a.state.Color(row.Task.ColorID).RGB
	if titleWidth != 0 {
		title := imguiBoardRect{r.x + epInputPadding, r.y + 2, titleWidth - 2*epInputPadding, 19}
		imguiBoardRect{title.x, title.y + (title.h-8)/2, 8, 8}.box(rgb, epBorder, 2)
		title.x, title.w = title.x+14, title.w-14
		title.text(row.Task.Title, epTextPrimary, epFontSize, 0)
		imguiBoardRect{title.x, title.y + title.h - 1, title.w, r.h - title.h - 3}.text(v.a.dayTaskMeta(row.Task), epTextSecondary, epSmallFontSize, 0)
		imguiBoardStatusTag(imguiBoardRect{r.x + titleWidth + epInputPadding, r.y, r.w - titleWidth - epInputPadding, r.h}, row.Status)
	} else if v.mode == imguiSchedule {
		imguiBoardScheduleRow(r, row, rgb, bg)
		if hit.Hovered {
			ui.Tip(row.Task.Title + "\n" + string(row.Day) + " " + row.Task.Clock + " · " + row.Status.Label())
		}
	} else {
		imguiBoardChecklistRow(r, row, rgb, bg)
		if hit.Hovered {
			ui.Tip(row.Task.Title + "\n" + imguiTaskDialogTime(row) + " · " + row.Status.Label())
		}
	}
	r.bottomRule(epBorderLighter)
	if hit.Focused {
		r.inset(2, 2).box(ui.NoColor, epPrimary, epRadius)
	}
}

func imguiBoardTaskMarker(x, y float32, status tasks.Status, rgb, bg uint32) uint32 {
	edge := rgb
	if edge == epWhite {
		edge = epBorder
	}
	imguiBoardRect{x, y, 10, 10}.box(bg, edge, 5)
	at := func(dx, dy float32) ui.Vec { return imguiBoardPoint(x+dx, y+dy) }
	switch status {
	case tasks.Active:
		imguiBoardRect{x + 3, y + 3, 4, 4}.box(epPrimary, ui.NoColor, 2)
	case tasks.Done:
		ui.Rule(at(2, 5), at(4, 7), epTextSecondary)
		ui.Rule(at(4, 7), at(8, 3), epTextSecondary)
	case tasks.Canceled:
		ui.Rule(at(2, 5), at(8, 5), epTextSecondary)
	}
	if status.Closed() {
		return epTextSecondary
	}
	return epTextRegular
}

func imguiBoardChecklistRow(r imguiBoardRect, row tasks.Occurrence, rgb, bg uint32) {
	ink := imguiBoardTaskMarker(r.x+8, r.y+(r.h-10)/2, row.Status, rgb, bg)
	label := imguiBoardRect{r.x + 25, r.y, r.w - 33, r.h}
	if row.Task.Repeats() && row.Day != "" && label.w >= 137 {
		imguiBoardRect{label.x + label.w - 70, label.y, 70, label.h}.text(string(row.Day), epTextSecondary, epSmallFontSize, 0)
		label.w -= 76
	}
	if done, total := row.SubtaskProgress(); total > 0 {
		progress := fmt.Sprintf("%d/%d", done, total)
		width := float32(max(30, len(progress)*7+4))
		imguiBoardRect{label.x + label.w - width, label.y, width, label.h}.text(progress, epTextSecondary, epSmallFontSize, 1)
		label.w -= width + 6
	}
	if row.Status == tasks.Done {
		ui.StruckTextAt(label.start(), label.end(), row.Task.Title, ink, epFontSize)
	} else {
		label.text(row.Task.Title, ink, epFontSize, 0)
	}
}

func imguiBoardStatusTag(r imguiBoardRect, status tasks.Status) {
	ink, bg, edge := uint32(epTextSecondary), uint32(0xf4f4f5), uint32(0xe9e9eb)
	switch status {
	case tasks.Active:
		ink, bg, edge = epPrimary, epPrimaryLight9, epPrimaryLight8
	case tasks.Done:
		ink, bg, edge = 0x67c23a, 0xf0f9eb, 0xe1f3d8
	case tasks.Canceled:
		ink, bg, edge = 0xf56c6c, 0xfef0f0, 0xfde2e2
	}
	label := status.Label()
	tag := imguiBoardRect{r.x, r.y + (r.h-epSmallHeight)/2, min(r.w, float32(18+utf8.RuneCountInString(label)*epSmallFontSize)), epSmallHeight}
	tag.box(bg, edge, epRadius)
	tag.text(label, ink, epSmallFontSize, .5)
}

func (v *imguiView) boardSelection(rows []tasks.Occurrence) (tasks.Occurrence, bool) {
	if v.selected.TaskID != "" {
		for _, row := range rows {
			if row.Ref() == v.selected {
				return row, true
			}
		}
		v.selected = tasks.Ref{}
		v.cancelClick()
	}
	return tasks.Occurrence{}, false
}

func (v *imguiView) drawBoardActions(r imguiBoardRect, rows []tasks.Occurrence, wrap bool) {
	row, ok := v.boardSelection(rows)
	type action struct {
		label string
		run   func()
	}
	items := []action{
		{"查看所选…", func() { v.taskViewer(row) }},
		{"编辑所选…", func() { v.taskEditor(row.Task) }},
		{"设置状态…", func() { v.statusEditor(row) }},
		{"删除所选…", func() { v.deleteTask(row) }},
	}
	if v.mode == imguiChecklist {
		items = append(items, action{"移到清单…", func() { v.moveTask(row) }})
		if len(row.Task.Subtasks) > 0 {
			items = append(items, action{"子任务…", func() { v.subtaskChecklist(row.Ref()) }})
		}
	}
	perRow := len(items)
	gap := min(12, r.w/float32(3*perRow))
	width := min(100, (r.w-float32(perRow-1)*gap)/float32(perRow))
	if wrap {
		perRow = 2
		gap = min(8, r.w/4)
		width = (r.w - gap) / 2
	}
	ui.Disabled(!ok)
	for i, item := range items {
		ui.Place(imguiBoardPoint(r.x+float32(i%perRow)*(width+gap), r.y+float32(i/perRow)*(epControlHeight+8)))
		if ui.Button(item.label, width, ui.Plain) && ok {
			v.cancelClick()
			item.run()
		}
	}
	ui.EndDisabled()
}

func (v *imguiView) drawBoardHelp(r imguiBoardRect, count int) {
	help := "此视图暂无任务。可以新建任务，或更改分类、状态和日期筛选。"
	if count == 0 && v.mode == imguiSchedule {
		help = "当前日期范围内没有符合筛选条件的定时周期任务。可翻页、调整筛选，或新建周期任务。"
	}
	if count != 0 {
		name := func(action tasks.Action) string {
			if action == tasks.NoAction {
				return "仅选择"
			}
			return action.Label()
		}
		s := v.a.state.Settings
		help = "左键：" + name(s.SingleClick) + "    右键：" + name(s.RightClick) +
			"    双击：" + name(s.DoubleClick) + "    Enter：编辑    Delete：删除"
	}
	r.text(help, epTextSecondary, epSmallFontSize, 0)
}

// Imported IDs are opaque; keep ImGui's ### syntax and C-string terminator out
// of IDs. Display titles, category names and row indices never identify rows.
var imguiBoardIDs = strings.NewReplacer("%", "%25", "#", "%23", "\x00", "%00")

type imguiBoardRect struct{ x, y, w, h float32 }

func imguiBoardPoint(x, y float32) ui.Vec { return ui.Vec{X: x, Y: y} }
func (r imguiBoardRect) start() ui.Vec    { return imguiBoardPoint(r.x, r.y) }
func (r imguiBoardRect) end() ui.Vec      { return imguiBoardPoint(r.x+r.w, r.y+r.h) }
func (r imguiBoardRect) size() ui.Vec     { return imguiBoardPoint(r.w, r.h) }

func (r imguiBoardRect) inset(x, y float32) imguiBoardRect {
	return imguiBoardRect{r.x + x, r.y + y, r.w - 2*x, r.h - 2*y}
}

func (r imguiBoardRect) text(s string, color uint32, fontSize, align float32) {
	if r.w > 0 && r.h > 0 {
		ui.TextAt(r.start(), r.end(), s, color, fontSize, align)
	}
}

func (r imguiBoardRect) box(fill, border uint32, rounding float32) {
	if r.w > 0 && r.h > 0 {
		ui.Box(r.start(), r.end(), fill, border, rounding)
	}
}

func (r imguiBoardRect) bottomRule(color uint32) {
	if r.w > 0 && r.h > 0 {
		y := r.y + r.h - 1
		ui.Rule(imguiBoardPoint(r.x, y), imguiBoardPoint(r.x+r.w, y), color)
	}
}
