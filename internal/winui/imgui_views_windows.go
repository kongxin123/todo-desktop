//go:build cgo

package winui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
	"todo-desktop/internal/theme"
)

type imguiBoardMode uint8

const (
	imguiChecklist imguiBoardMode = iota
	imguiCalendar
	imguiSchedule
	imguiRepeating
	imguiTimeline
)

type calendarView uint8

const (
	calendarDayView calendarView = iota
	calendarMonthView
	calendarYearView
)

const calendarYearsPerPage = 10

func (view calendarView) labelKey() string {
	return [...]string{"calendar.view.day", "calendar.view.month", "calendar.view.year"}[view]
}

func (view calendarView) adjacentPage(day tasks.Day, dir int) tasks.Day {
	switch view {
	case calendarYearView:
		return shiftDay(day, 0, dir*calendarYearsPerPage)
	case calendarMonthView:
		return shiftDay(day, 0, dir)
	default:
		return shiftDay(day, dir, 0)
	}
}

func calendarFirstYear(year int) int { return year - year%calendarYearsPerPage }

// calendarSlideDuration is how long a calendar page or view transition takes.
const calendarSlideDuration = 200 * time.Millisecond

// calendarSlide is the in-flight horizontal slide between two calendar pages.
// The outgoing page keeps its own view and day so it can still be drawn while
// it leaves the card. A zero dir means no animation is running.
type calendarSlide struct {
	fromView calendarView
	fromDay  tasks.Day
	dir      int // +1 forward (new page enters from the right), -1 backward.
	started  time.Time
}

// calendarSlideDirection chooses the slide direction: moving deeper into the
// calendar (year to month to day) or forward in time enters from the right,
// moving back enters from the left. Zero means the page does not change, so
// selecting another day inside the same month grid does not slide.
func calendarSlideDirection(fromView calendarView, fromDay tasks.Day, toView calendarView, toDay tasks.Day) int {
	if fromDay == "" || toDay == "" || (fromView == toView && fromDay == toDay) {
		return 0
	}
	if toView < fromView {
		return 1
	}
	if toView > fromView {
		return -1
	}
	if calendarPageKey(fromView, fromDay) == calendarPageKey(toView, toDay) {
		return 0
	}
	if toDay > fromDay {
		return 1
	}
	return -1
}

// calendarPageKey identifies the page shown for a day in a view: the month in
// the day grid, the year in the month overview and the decade in the year view.
func calendarPageKey(view calendarView, day tasks.Day) int {
	date := day.CalendarTime()
	switch view {
	case calendarYearView:
		return calendarFirstYear(date.Year())
	case calendarMonthView:
		return date.Year()
	default:
		return date.Year()*12 + int(date.Month())
	}
}

// imguiBoard caches projections of the current state, not task edits or selection.
// The previous month and year stay cached so a slide can draw both pages.
type imguiBoard struct {
	month, previousMonth *imguiBoardMonth
	year, previousYear   *imguiBoardYear
	period               *imguiBoardPeriod
	checklist            *imguiBoardChecklist
	schedule             *imguiBoardSchedule
	series               *imguiBoardSeries
	timeline             *imguiBoardTimeline
	calendarCells        *imguiBoardCalendarCells
}

type imguiBoardYear struct {
	key    imguiBoardKey
	counts [12]int
}

type imguiBoardCalendarCells struct {
	key   imguiBoardKey
	view  calendarView
	cells map[int][]tasks.Occurrence
}

// imguiBoardPeriod is the grouped task list for the selected year (one group
// per month) or selected month (one group per date).
type imguiBoardPeriod struct {
	key    imguiBoardKey
	view   calendarView
	groups []imguiBoardPeriodGroup
	rows   []tasks.Occurrence
}

type imguiBoardPeriodGroup struct {
	label string
	rows  []tasks.Occurrence
}

type imguiBoardKey struct {
	date     tasks.Day // Start of the displayed range, or today for the checklist.
	revision uint64    // Changes with task data or either shared filter.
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
	key := imguiBoardKey{tasks.DayOf(first), v.revision}
	if m := v.board.month; m != nil && m.key == key {
		return m
	}
	if m := v.board.previousMonth; m != nil && m.key == key {
		// Promote the requested month so repeated frames of a backward slide
		// keep both pages cached instead of rebuilding one every frame.
		v.board.previousMonth, v.board.month = v.board.month, m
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
		m.byDay = v.a.state.OnDates(from, to, v.filter, time.Now())
	}
	for i := range m.cells {
		cell := &m.cells[i]
		cell.mark = v.a.holidays.Mark(cell.date)
		rows := m.byDay[cell.date]
		cell.total, cell.preview = len(rows), rows
		if len(v.filter.Statuses) == 0 {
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
	v.board.previousMonth, v.board.month = v.board.month, m
	return m
}

func (v *imguiView) boardChecklist() *imguiBoardChecklist {
	key := imguiBoardKey{v.a.today, v.revision}
	if c := v.board.checklist; c != nil && c.key == key {
		return c
	}
	s := v.a.state
	c := &imguiBoardChecklist{key: key, rows: s.Checklist(key.date, v.filter, time.Now())}
	byCategory := make(map[string][]tasks.Occurrence)
	for _, row := range c.rows {
		id := row.Task.CategoryID
		byCategory[id] = append(byCategory[id], row)
	}
	ids, names := checklistColumnIDs(s)
	for i, id := range ids {
		if !v.filter.MatchesCategory(id) {
			continue
		}
		name := names[i]
		if id == "" {
			name = tr("category.uncategorized")
		}
		c.columns = append(c.columns, imguiBoardColumn{id, name, byCategory[id]})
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
	v.drawBoardFilters(filters)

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
	case imguiRepeating:
		count = v.drawBoardSeries(body)
	case imguiTimeline:
		count = v.drawBoardTimeline(body)
	default:
		count = v.drawBoardChecklist(body)
	}
	v.drawBoardHelp(help, count)
}

func (v *imguiView) drawSidebar() {
	p := ui.Cursor()
	ui.Place(ui.Vec{X: p.X + 4, Y: p.Y + 4})
	if ui.IconButton(tr("action.new-task"), ui.AddIcon) {
		draft := tasks.Task{Start: v.a.today, ColorID: tasks.DefaultColorID}
		if v.mode == imguiTimeline && v.timelineStart != "" {
			draft.Start = v.timelineStart
		}
		if ids := v.filter.CategoryIDs; len(ids) == 1 {
			draft.CategoryID = ids[0]
		}
		if v.mode == imguiCalendar || v.mode == imguiSchedule {
			draft.Start = v.a.day
		}
		if v.mode == imguiSchedule || v.mode == imguiRepeating {
			draft.Repeat = tasks.Repeat{Unit: tasks.Weekly, Every: 1}
		}
		v.taskEditor(tasks.Occurrence{Task: draft})
	}
	ui.Place(ui.Vec{X: p.X + 4, Y: ui.Cursor().Y})
	unread := v.a.state.NotificationUnread()
	badge := ""
	if unread > 0 {
		badge = badgeText(unread)
	}
	if ui.IconButtonBadge(tr("board.notifications"), ui.NotificationIcon, badge) {
		v.notificationPanel()
	}
	settingsAt := ui.Vec{X: p.X + 4, Y: ui.Cursor().Y}
	ui.Place(settingsAt)
	if ui.IconButton(tr("board.settings"), ui.SettingsIcon) {
		v.settingsEditor()
	}
	if v.a.updates.last.release.ReleaseURL != "" {
		ui.Box(ui.Vec{X: settingsAt.X + 23, Y: settingsAt.Y + 3},
			ui.Vec{X: settingsAt.X + 29, Y: settingsAt.Y + 9}, ui.Accent, ui.NoColor, 3)
	}
	ui.Place(ui.Vec{X: p.X + 4, Y: ui.Cursor().Y})
	if ui.IconButton(tr("board.about"), ui.InfoIcon) {
		v.aboutEditor()
	}
}

// badgeText keeps the unread badge readable: above 99 it shows 99+.
func badgeText(n int) string {
	if n > 99 {
		return "99+"
	}
	return strconv.Itoa(n)
}

func (v *imguiView) setBoardMode(mode imguiBoardMode) {
	if v.mode == mode {
		return
	}
	v.cancelClick()
	// Reopening the calendar starts on the day grid, with the same selected date.
	v.calendarView, v.wheelAccum, v.calendarAnim, v.calendarShown = calendarDayView, 0, calendarSlide{}, false
	v.mode = mode
	if mode == imguiTimeline && v.timelineStart == "" {
		v.timelineStart, v.timelinePeriod = v.a.today, timelineMonth
		v.timelineRange()
	}
	if mode == imguiSchedule {
		if v.scheduleStart == "" {
			v.setSchedulePage(v.a.day)
		} else if !v.scheduleIncludes(v.a.day) {
			v.setSchedulePage(v.scheduleStart)
		}
	}
}

func (v *imguiView) drawBoardTabs(r imguiBoardRect) {
	keys := [...]string{"board.tab.checklist", "board.tab.calendar", "board.tab.schedule", "board.tab.series", "board.tab.timeline"}
	v.setBoardMode(imguiBoardMode(drawImguiTabs(r, "tab/", keys[:], int(v.mode))))
}

// drawImguiTabs shares the main window's underlined tab style with dialogs.
func drawImguiTabs(r imguiBoardRect, id string, keys []string, active int) int {
	r.bottomRule(ui.LightBorder)
	n := float32(len(keys))
	gap := min(20, r.w/(2*n+2))
	width := min(126, (r.w-(n-1)*gap)/n)
	selected := active
	for i, key := range keys {
		kind := ui.Tab
		if i == active {
			kind = ui.SelectedTab
		}
		ui.Place(imguiBoardPoint(r.x+float32(i)*(width+gap), r.y+r.h-epControlHeight))
		if ui.Button(tr(key)+"###"+id+strconv.Itoa(i), width, kind) {
			selected = i
		}
	}
	return selected
}

func (v *imguiView) pruneBoardCategories() {
	v.filter.CategoryIDs = slices.DeleteFunc(v.filter.CategoryIDs, func(id string) bool {
		return id != "" && !slices.ContainsFunc(v.a.state.Categories, func(c tasks.Category) bool {
			return c.ID == id
		})
	})
}

func (v *imguiView) drawBoardFilters(r imguiBoardRect) {
	const labelWidth, gap = 72, 16
	space := r.w - 2*labelWidth - gap
	if space <= 0 {
		return
	}
	categoryWidth := min(166, space*166/(166+139))
	statusWidth := min(139, space-categoryWidth)
	categoryIDs, statuses := &v.filter.CategoryIDs, &v.filter.Statuses
	allCategories, allStatuses := tr("board.allCategories"), statusText("")
	changed := false

	imguiBoardRect{r.x, r.y, labelWidth, r.h}.text(tr("board.category"), ui.TextColor, epFontSize, 0)
	ui.Place(imguiBoardPoint(r.x+labelWidth, r.y))
	if ui.Combo("board-category", boardFilterPreview(*categoryIDs, allCategories, v.a.categoryText), categoryWidth) {
		changed = clearBoardFilter(categoryIDs, allCategories)
		changed = toggleBoardFilter(categoryIDs, "", "uncategorized", tr("category.uncategorized")) || changed
		for _, category := range v.a.state.Categories {
			changed = toggleBoardFilter(categoryIDs, category.ID, "category/"+imguiBoardIDs.Replace(category.ID), category.Name) || changed
		}
		ui.EndCombo()
	}

	x := r.x + labelWidth + categoryWidth + gap
	imguiBoardRect{x, r.y, labelWidth, r.h}.text(tr("board.status"), ui.TextColor, epFontSize, 0)
	ui.Place(imguiBoardPoint(x+labelWidth, r.y))
	if ui.Combo("board-status", boardFilterPreview(*statuses, allStatuses, statusText), statusWidth) {
		changed = clearBoardFilter(statuses, allStatuses) || changed
		for _, status := range tasks.FilterStatuses {
			changed = toggleBoardFilter(statuses, status, "status/"+string(status), statusText(status)) || changed
		}
		ui.EndCombo()
	}
	if changed {
		v.boardChanged()
	}
}

func boardFilterPreview[T any](selected []T, all string, label func(T) string) string {
	switch len(selected) {
	case 0:
		return all
	case 1:
		return label(selected[0])
	default:
		return tr("board.filterSelected", len(selected))
	}
}

func clearBoardFilter[T any](selected *[]T, label string) bool {
	all := len(*selected) == 0
	// Keep All actionable even when already selected; choosing it refreshes
	// cached projections after the underlying task snapshot changes.
	changed := boardFilterCheck("all", label, all)
	if changed {
		*selected = nil
	}
	return changed
}

func toggleBoardFilter[T comparable](selected *[]T, value T, id, label string) bool {
	i := slices.Index(*selected, value)
	if !boardFilterCheck(id, label, i >= 0) {
		return false
	}
	if i < 0 {
		*selected = append(*selected, value)
	} else {
		*selected = slices.Delete(*selected, i, i+1)
	}
	return true
}

func boardFilterCheck(id, label string, checked bool) bool {
	ui.PushID(id)
	changed := ui.Check(label, &checked) // Unlike Option, Check leaves the popup open.
	ui.PopID()
	return changed
}

func imguiBoardOption(id, label string, selected bool) bool {
	ui.PushID(id)
	pressed := ui.Option(label, selected)
	ui.PopID()
	return pressed
}

func (v *imguiView) drawBoardCalendar(r imguiBoardRect) int {
	v.calendarShown = true
	const gap, headerHeight = 18, 37
	sideWidth := min(324, max(min(232, r.w/3), r.w/4))
	card := imguiBoardRect{r.x, r.y, r.w - sideWidth - gap, r.h}
	side := imguiBoardRect{r.x + r.w - sideWidth, r.y, sideWidth, r.h}
	if card.w > 24 && card.h >= headerHeight {
		if step := v.boardWheelStep(card); step != 0 {
			v.setBoardDay(v.calendarView.adjacentPage(v.a.day, step))
		}
		card.box(ui.Panel, ui.Divider, epRadius)
		header := imguiBoardRect{card.x, card.y, card.w, headerHeight}
		header.inset(1, 0).bottomRule(ui.Divider)
		v.drawCalendarHeader(header)
	}

	grid := imguiBoardRect{card.x + 8, card.y + headerHeight + 8, card.w - 16, card.h - headerHeight - 16}
	clip := imguiBoardRect{card.x + 1, card.y + headerHeight, card.w - 2, card.h - headerHeight - 1}
	if progress, sliding := v.calendarSlideProgress(); sliding && grid.w > 0 && grid.h > 0 {
		// Draw both pages inside the clipped card: the outgoing page leaves to
		// the left on a forward slide and the incoming page enters from the
		// right. A backward slide mirrors that. The outgoing page is painted
		// only; the incoming page keeps its normal controls and hit testing.
		ui.PushClipRect(clip.start(), clip.end())
		out := v.calendarAnim
		shiftOut := -progress * card.w
		if out.dir < 0 {
			shiftOut = progress * card.w
		}
		ui.PushID("calendar-slide-out")
		v.drawCalendarPage(grid, out.fromView, out.fromDay, shiftOut, false)
		ui.PopID()
		shiftIn := (1 - progress) * card.w
		if out.dir < 0 {
			shiftIn = -shiftIn
		}
		v.drawCalendarPage(grid, v.calendarView, v.a.day, shiftIn, true)
		ui.PopClipRect()
	} else {
		v.calendarAnim = calendarSlide{}
		v.drawCalendarPage(grid, v.calendarView, v.a.day, 0, true)
	}
	if p := v.boardCalendarPeriod(); p != nil {
		v.drawBoardPeriodTable(side, p)
		return len(p.rows)
	}
	rows := v.calendarDayRows(v.calendarView, v.a.day)
	v.drawBoardDayTable(side, rows)
	return len(rows)
}

// boardCalendarPeriod returns only the selected cell's tasks: a year grouped
// by month in year view, or a month grouped by date in month view.
func (v *imguiView) boardCalendarPeriod() *imguiBoardPeriod {
	if v.a.day == "" {
		return nil
	}
	view := v.calendarView
	if view != calendarMonthView && view != calendarYearView {
		return nil
	}
	date := v.a.day.CalendarTime()
	start := time.Date(date.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(1, 0, -1)
	if view == calendarMonthView {
		start = imguiBoardMonthStart(v.a.day)
		end = start.AddDate(0, 1, -1)
	}
	key := imguiBoardKey{tasks.DayOf(start), v.revision}
	if p := v.board.period; p != nil && p.key == key && p.view == view {
		return p
	}
	p := &imguiBoardPeriod{key: key, view: view}
	now := time.Now()
	byDay := v.a.state.OnDates(tasks.DayOf(start), tasks.DayOf(end), v.filter, now)
	days := make([]tasks.Day, 0, len(byDay))
	for day := range byDay {
		days = append(days, day)
	}
	slices.Sort(days)
	groupCount := 12
	if view == calendarMonthView {
		groupCount = end.Day()
	}
	buckets := make([][]tasks.Occurrence, groupCount)
	for _, day := range days {
		d := day.CalendarTime()
		index := int(d.Month() - 1)
		if view == calendarMonthView {
			index = d.Day() - 1
		}
		if index >= 0 && index < len(buckets) {
			buckets[index] = append(buckets[index], byDay[day]...)
		}
	}
	for i := range buckets {
		if len(buckets[i]) == 0 {
			continue
		}
		label := tr("month." + strconv.Itoa(i+1))
		if view == calendarMonthView {
			label = string(tasks.DayOf(start.AddDate(0, 0, i)))
		}
		p.groups = append(p.groups, imguiBoardPeriodGroup{label: label, rows: buckets[i]})
		p.rows = append(p.rows, buckets[i]...)
	}
	v.board.period = p
	return p
}

// drawBoardPeriodTable paints the grouped task list beside the year and month
// views. Group headings separate years or months; rows keep the same columns,
// selection and actions as the day table.
func (v *imguiView) drawBoardPeriodTable(r imguiBoardRect, p *imguiBoardPeriod) {
	const actionsHeight = 2*epControlHeight + 8
	actionsY := r.y + r.h - actionsHeight
	if r.h >= 33 {
		var heading string
		date := v.a.day.CalendarTime()
		switch p.view {
		case calendarYearView:
			heading = tr("calendar.yearHeading", date.Year())
		default:
			heading = monthText(date)
		}
		heading += " · " + tr("board.count", len(p.rows))
		imguiBoardRect{r.x, r.y + 9, r.w, 24}.text(heading, ui.Ink, epFontSize, 0)
	}
	list := imguiBoardRect{r.x, r.y + 42, r.w, actionsY - 9 - (r.y + 42)}
	if list.h >= epTableHeight {
		// Reserve a scrollbar gutter so the header and row columns stay aligned.
		titleWidth := max(50, r.w-78-19)
		header := imguiBoardRect{list.x, list.y, list.w, epTableHeight}
		imguiBoardRect{header.x + epInputPadding, header.y, titleWidth - 2*epInputPadding, header.h}.text(tr("calendar.dayTitle"), ui.MutedInk, epFontSize, 0)
		imguiBoardRect{header.x + titleWidth + epInputPadding, header.y, header.w - titleWidth - epInputPadding, header.h}.text(tr("board.status"), ui.MutedInk, epFontSize, 0)
		header.bottomRule(ui.Divider)
		v.drawBoardPeriodList(imguiBoardRect{list.x, list.y + header.h, list.w, list.h - header.h}, p, titleWidth)
		list.bottomRule(ui.Divider)
	}
	if actionsY >= r.y+33 {
		v.drawBoardActions(imguiBoardRect{r.x, actionsY, r.w, actionsHeight}, p.rows, true)
	}
}

// drawBoardPeriodList draws group headings and the task rows under each.
func (v *imguiView) drawBoardPeriodList(r imguiBoardRect, p *imguiBoardPeriod, titleWidth float32) {
	if r.w <= 0 || r.h <= 0 {
		return
	}
	ui.Place(r.start())
	if ui.Child("period-tasks/"+p.view.labelKey(), r.size(), 0) {
		start := ui.Cursor()
		width := ui.Available().X
		height := float32(checklistRowHeight)
		const headingHeight = 28
		y := start.Y
		for _, group := range p.groups {
			heading := imguiBoardRect{start.X, y, width, headingHeight}
			if heading.y+heading.h > r.y && heading.y < r.y+r.h {
				heading.inset(epInputPadding, 0).text(group.label+" · "+tr("board.count", len(group.rows)), ui.MutedInk, epSmallFontSize, 0)
				heading.bottomRule(ui.Divider)
			}
			y += headingHeight
			for _, row := range group.rows {
				if width <= 0 {
					break
				}
				line := imguiBoardRect{start.X, y, width, height}
				ui.Place(line.start())
				ref := row.Ref()
				hit := ui.Hit("period-task/"+imguiBoardIDs.Replace(ref.TaskID)+"/"+string(ref.Day), line.size())
				if v.dragTask.TaskID == "" && v.dragCategory == "" {
					v.handleBoardRow(row, hit)
				}
				if line.y+line.h <= r.y || line.y >= r.y+r.h {
					y += height
					continue
				}
				v.paintBoardRow(line, row, ref, hit, titleWidth)
				y += height
			}
		}
		if len(p.rows) == 0 {
			r.text(tr("board.empty"), ui.MutedInk, epFontSize, .5)
		}
	}
	ui.EndChild()
}

// calendarSlideProgress returns the eased 0..1 progress of the running slide,
// or false when no slide is in flight or it has finished.
func (v *imguiView) calendarSlideProgress() (float32, bool) {
	a := v.calendarAnim
	if a.dir == 0 || a.started.IsZero() {
		return 1, false
	}
	elapsed := time.Since(a.started)
	if elapsed >= calendarSlideDuration {
		return 1, false
	}
	if elapsed < 0 {
		elapsed = 0
	}
	t := float64(elapsed) / float64(calendarSlideDuration)
	// Cubic ease-out: fast start, gentle settle.
	t = 1 - (1-t)*(1-t)*(1-t)
	return float32(t), true
}

// drawCalendarPage paints one page of the calendar card, shifted horizontally
// by dx logical pixels. interactive is false for the outgoing page of a
// slide, which is painted only and must not react to the pointer.
func (v *imguiView) drawCalendarPage(grid imguiBoardRect, view calendarView, day tasks.Day, dx float32, interactive bool) {
	if day == "" {
		return
	}
	grid.x += dx
	date := day.CalendarTime()
	switch view {
	case calendarYearView:
		v.drawCalendarYears(grid, date, interactive)
	case calendarMonthView:
		v.drawCalendarMonths(grid, date, interactive)
	default:
		m := v.boardMonth(imguiBoardMonthStart(day))
		grid.y += 17 // Make room for the weekday header above the day cells.
		grid.h -= 17
		v.drawMonthGrid(grid, m, date.Month(), day, interactive)
	}
}

func (v *imguiView) boardCalendarCells(view calendarView, date time.Time) *imguiBoardCalendarCells {
	start := time.Date(date.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(1, 0, -1)
	if view == calendarYearView {
		start = time.Date(calendarFirstYear(date.Year()), time.January, 1, 0, 0, 0, 0, time.UTC)
		end = start.AddDate(calendarYearsPerPage, 0, -1)
	}
	key := imguiBoardKey{tasks.DayOf(start), v.revision}
	if c := v.board.calendarCells; c != nil && c.key == key && c.view == view {
		return c
	}
	c := &imguiBoardCalendarCells{key: key, view: view, cells: make(map[int][]tasks.Occurrence)}
	byDay := v.a.state.OnDates(tasks.DayOf(start), tasks.DayOf(end), v.filter, time.Now())
	for day, rows := range byDay {
		date := day.CalendarTime()
		index := int(date.Month())
		if view == calendarYearView {
			index = date.Year()
		}
		c.cells[index] = append(c.cells[index], rows...)
	}
	for index := range c.cells {
		slices.SortFunc(c.cells[index], func(a, b tasks.Occurrence) int {
			if a.Day < b.Day {
				return -1
			}
			if a.Day > b.Day {
				return 1
			}
			return strings.Compare(a.Task.Title, b.Task.Title)
		})
	}
	v.board.calendarCells = c
	return c
}

func calendarPeriodCellDay(view calendarView, selected tasks.Day, cell int) tasks.Day {
	if selected == "" {
		return ""
	}
	d := selected.CalendarTime()
	if view == calendarYearView {
		return shiftDay(selected, 0, cell-d.Year())
	}
	return shiftDay(selected, cell-int(d.Month()), 0)
}

func (v *imguiView) calendarPeriodCellRows(view calendarView, date time.Time, cell int) []tasks.Occurrence {
	rows := v.boardCalendarCells(view, date).cells[cell]
	if len(v.filter.Statuses) != 0 {
		return rows
	}
	for i, row := range rows {
		if row.Status.Closed() {
			return rows[:i]
		}
	}
	return rows
}

func (v *imguiView) calendarDayRows(view calendarView, day tasks.Day) []tasks.Occurrence {
	if day == "" {
		return nil
	}
	if view == calendarDayView {
		m := v.boardMonth(imguiBoardMonthStart(day))
		if rows, ok := m.byDay[day]; ok {
			return rows
		}
	}
	return v.a.state.OnDate(day, v.filter, time.Now())
}

func imguiBoardMonthStart(day tasks.Day) time.Time {
	d := day.CalendarTime()
	return d.AddDate(0, 0, 1-d.Day())
}

func (v *imguiView) setBoardDay(day tasks.Day) {
	if day != "" {
		view := v.calendarView
		v.startCalendarSlide(v.mode, view, v.a.day, view, day)
		v.cancelClick()
		v.a.day = day
	}
}

// startCalendarSlide begins a slide from the current page to the next one.
// A new transition during an in-flight slide starts from the page already
// selected (v.a.day), so rapid arrow clicks keep advancing from the latest
// page instead of the stale outgoing one. mode is the target board mode.
func (v *imguiView) startCalendarSlide(mode imguiBoardMode, fromView calendarView, fromDay tasks.Day, toView calendarView, toDay tasks.Day) {
	if mode != imguiCalendar || !v.calendarShown || len(v.modals) != 0 || v.alert != nil || fromDay == "" || toDay == "" {
		return
	}
	dir := calendarSlideDirection(fromView, fromDay, toView, toDay)
	if dir == 0 {
		return
	}
	v.calendarAnim = calendarSlide{fromView: fromView, fromDay: fromDay, dir: dir, started: time.Now()}
	if v.a.h != 0 {
		v.main.scheduleFrames()
	}
}

func (v *imguiView) showCalendarView(view calendarView, day tasks.Day) {
	if day == "" {
		return
	}
	fromView, fromDay := v.calendarView, v.a.day
	v.calendarView, v.wheelAccum = view, 0
	v.cancelClick()
	v.a.day = day
	v.startCalendarSlide(imguiCalendar, fromView, fromDay, view, day)
}

func (v *imguiView) goToCalendarToday() {
	v.showCalendarView(calendarDayView, v.a.today)
}

func (v *imguiView) chooseCalendarYear(year int) {
	v.showCalendarView(calendarMonthView, shiftDay(v.a.day, 0, year-v.a.day.CalendarTime().Year()))
}

func (v *imguiView) chooseCalendarMonth(month time.Month) {
	v.showCalendarView(calendarDayView, shiftDay(v.a.day, int(month-v.a.day.CalendarTime().Month()), 0))
}

type calendarDatePart struct {
	view  calendarView
	label string
	width float32
}

func calendarHeaderDateParts(date time.Time) [3]calendarDatePart {
	return [3]calendarDatePart{
		{calendarYearView, tr("calendar.yearHeading", date.Year()), 64},
		{calendarMonthView, tr("month." + strconv.Itoa(int(date.Month()))), 84},
		{calendarDayView, tr("calendar.dayHeading", date.Day()), 44},
	}
}

func (v *imguiView) drawCalendarDate(r imguiBoardRect) {
	if r.w <= 0 {
		return
	}
	const gap = 4
	date := v.a.day.CalendarTime()
	parts := calendarHeaderDateParts(date)
	widthScale := min(1, r.w/(parts[0].width+parts[1].width+parts[2].width+2*gap))
	x := r.x
	for _, part := range parts {
		kind := ui.Link
		if part.view == v.calendarView {
			kind = ui.SelectedTab
		}
		key := part.view.labelKey()
		ui.Place(imguiBoardPoint(x, r.y+2))
		if ui.Button(part.label+"###calendar-date/"+key, part.width*widthScale, kind) {
			v.showCalendarView(part.view, v.a.day)
		}
		ui.Tip(tr(key))
		x += (part.width + gap) * widthScale
	}
	if v.calendarView == calendarYearView {
		first := calendarFirstYear(date.Year())
		imguiBoardRect{x + 8, r.y, r.x + r.w - x - 8, r.h}.text(
			tr("calendar.decadeHeading", first, first+calendarYearsPerPage-1), ui.MutedInk, epSmallFontSize, 0)
	}
}

func (v *imguiView) drawCalendarHeader(r imguiBoardRect) {
	const pad = 12
	room := r.w - 2*pad
	gap := min(8, room/24)
	arrowWidth, todayWidth := min(34, room/9), min(66, room/5)
	navX := r.x + r.w - pad - (2*arrowWidth + todayWidth + 2*gap)
	buttonY := r.y + 2

	previousTip, nextTip := "calendar.previous", "calendar.next"
	switch v.calendarView {
	case calendarYearView:
		previousTip, nextTip = "calendar.previousDecade", "calendar.nextDecade"
	case calendarMonthView:
		previousTip, nextTip = "calendar.previousYear", "calendar.nextYear"
	}
	pageButton := func(x float32, label, tip string, dir int) {
		day := v.calendarView.adjacentPage(v.a.day, dir)
		ui.Place(imguiBoardPoint(x, buttonY))
		ui.Disabled(day == "")
		if ui.Button(label, arrowWidth, ui.Plain) {
			v.wheelAccum = 0
			v.setBoardDay(day)
		}
		ui.EndDisabled()
		ui.Tip(tr(tip))
	}
	pageButton(navX, "‹###calendar-previous", previousTip, -1)

	ui.Place(imguiBoardPoint(navX+arrowWidth+gap, buttonY))
	ui.Disabled(v.a.today == "")
	if ui.Button(tr("common.today")+"###calendar-today", todayWidth, ui.Plain) {
		v.goToCalendarToday()
	}
	ui.EndDisabled()

	pageButton(navX+arrowWidth+todayWidth+2*gap, "›###calendar-next", nextTip, 1)

	v.drawCalendarDate(imguiBoardRect{r.x + pad, r.y, navX - gap - r.x - pad, r.h})
}

// drawMonthGrid paints the 7×6 cells of one month and its weekday header.
// selected is the highlighted date: the current day on the active page, or
// the same page's own date while an outgoing page slides away.
func (v *imguiView) drawMonthGrid(grid imguiBoardRect, m *imguiBoardMonth, month time.Month, selected tasks.Day, interactive bool) {
	if grid.w <= 0 || grid.h <= 0 {
		return
	}
	cellWidth, cellHeight := grid.w/7, grid.h/6
	for i := range weekLabels {
		label := shortWeekday(i)
		imguiBoardRect{grid.x + float32(i)*cellWidth, grid.y - 20, cellWidth, 19}.text(label, ui.TextColor, epFontSize, .5)
	}
	cellBounds := func(i int) imguiBoardRect {
		return imguiBoardRect{grid.x + float32(i%7)*cellWidth, grid.y + float32(i/7)*cellHeight, cellWidth, cellHeight}
	}
	var hits [42]ui.HitState
	if interactive {
		for i, day := range m.cells {
			if day.date == "" {
				continue
			}
			cell := cellBounds(i)
			ui.Place(cell.start())
			hits[i] = ui.Hit("calendar-day/"+string(day.date), cell.size())
			if hits[i].Pressed {
				// The entire cell, including each bar, just selects a day.
				v.setBoardDay(day.date)
			}
		}
	} else {
		// The outgoing page still shows its hover highlight when the pointer
		// rests over a cell, without registering any hit targets.
		pos := ui.MousePos()
		for i, day := range m.cells {
			if day.date != "" && cellBounds(i).contains(pos) {
				hits[i].Hovered = true
			}
		}
	}
	for i, day := range m.cells {
		v.drawBoardCell(cellBounds(i), day, month, selected, hits[i])
	}
	for i := 0; i <= 7; i++ {
		x := grid.x + float32(i)*cellWidth
		ui.Rule(imguiBoardPoint(x, grid.y), imguiBoardPoint(x, grid.y+grid.h), ui.Divider)
	}
	for i := 0; i <= 6; i++ {
		y := grid.y + float32(i)*cellHeight
		ui.Rule(imguiBoardPoint(grid.x, y), imguiBoardPoint(grid.x+grid.w, y), ui.Divider)
	}
}

// boardWheelStep pages forward on a downward scroll and backward on an
// upward scroll. A partial trackpad notch must reach one unit to turn a page.
func (v *imguiView) boardWheelStep(area imguiBoardRect) int {
	if !v.a.state.Settings.CalendarWheel || len(v.modals) != 0 || v.alert != nil || !area.contains(ui.MousePos()) {
		v.wheelAccum = 0
		return 0
	}
	v.wheelAccum += ui.PageWheel()
	if v.wheelAccum <= -1 {
		v.wheelAccum = 0
		return 1
	}
	if v.wheelAccum >= 1 {
		v.wheelAccum = 0
		return -1
	}
	return 0
}

// shiftDay moves day by whole months or years, keeping the day number when
// that date exists and clamping to the last day of a shorter month
// (e.g. 31 January + 1 month = 28/29 February). An empty day stays empty.
func shiftDay(day tasks.Day, months, years int) tasks.Day {
	if day == "" {
		return ""
	}
	from := day.CalendarTime()
	target := from.AddDate(years, months, 0)
	if target.Day() != from.Day() {
		// AddDate normalized into the next month; step back to its last day.
		target = time.Date(target.Year(), target.Month(), 0, 0, 0, 0, 0, time.UTC)
	}
	return tasks.DayOf(target)
}

func (v *imguiView) drawCalendarYears(grid imguiBoardRect, date time.Time, interactive bool) {
	first := calendarFirstYear(date.Year())
	drawCalendarPeriods(grid, 5, calendarYearsPerPage/5, func(i int, cell imguiBoardRect) {
		year := first + i
		selected := year == date.Year()
		hit := calendarPeriodHit(cell, "calendar-year/"+strconv.Itoa(year), selected, interactive)
		v.handleCalendarPeriodCell(hit, "year/"+strconv.Itoa(year),
			func() { v.setBoardDay(calendarPeriodCellDay(calendarYearView, v.a.day, year)) },
			func() { v.chooseCalendarYear(year) })
		ink := ui.Ink
		if selected {
			ink = ui.AccentText
		}
		cell.inset(4, 0).text(tr("calendar.yearHeading", year), ink, epFontSize, .5)
		v.drawCalendarPeriodTasks(cell, v.calendarPeriodCellRows(calendarYearView, date, year))
	})
}

func (v *imguiView) drawCalendarMonths(grid imguiBoardRect, date time.Time, interactive bool) {
	counts := v.yearMonthCounts(date.Year())
	drawCalendarPeriods(grid, 4, 3, func(i int, cell imguiBoardRect) {
		month := time.Date(date.Year(), time.Month(i+1), 1, 0, 0, 0, 0, time.UTC)
		hit := calendarPeriodHit(cell, "calendar-month/"+month.Format("2006-01"), month.Month() == date.Month(), interactive)
		v.handleCalendarPeriodCell(hit, "month/"+month.Format("2006-01"),
			func() { v.setBoardDay(calendarPeriodCellDay(calendarMonthView, v.a.day, i+1)) },
			func() { v.chooseCalendarMonth(month.Month()) })
		imguiBoardRect{cell.x + 8, cell.y + 6, cell.w - 16, 20}.text(tr("month."+strconv.Itoa(i+1)), ui.Ink, epFontSize, 0)
		if v.a.state.Settings.CalendarLunar {
			mark := v.a.holidays.Mark(tasks.DayOf(month))
			if mark.Lunar != "" {
				imguiBoardRect{cell.x + 8, cell.y + 26, cell.w - 16, 17}.text(lunarText(mark, true), ui.MutedInk, epSmallFontSize, 0)
			}
		}
		if count := counts[i]; count > 0 {
			imguiBoardRect{cell.x + 8, cell.y + cell.h - 25, cell.w - 16, 19}.text(tr("board.count", count), ui.MutedInk, epSmallFontSize, 1)
		}
		v.drawCalendarPeriodTasks(cell, v.calendarPeriodCellRows(calendarMonthView, date, i+1))
	})
}

func (v *imguiView) handleCalendarPeriodCell(hit ui.HitState, id string, single, double func()) {
	if !hit.Left && !hit.Click {
		return
	}
	ref := tasks.Ref{TaskID: "calendar-cell/" + id}
	if hit.Left && hit.Double && v.clickRef == ref {
		v.doubleRef = ref
	}
	if !hit.Click {
		return
	}
	second := v.doubleRef == ref
	if second {
		v.cancelClick()
		double()
		return
	}
	v.queueSingleClick(single)
	v.clickRef = ref
}

func calendarPeriodHit(cell imguiBoardRect, id string, selected bool, interactive bool) ui.HitState {
	if !interactive {
		if cell.contains(ui.MousePos()) {
			cell.box(ui.AccentSoft, ui.NoColor, epRadius)
		}
		return ui.HitState{}
	}
	ui.Place(cell.start())
	hit := ui.Hit(id, cell.size())
	if selected || hit.Hovered {
		cell.box(ui.AccentSoft, ui.NoColor, epRadius)
	}
	if hit.Focused && hit.NavVisible {
		cell.box(ui.NoColor, ui.Accent, epRadius)
	}
	return hit
}

func (v *imguiView) drawCalendarPeriodTasks(cell imguiBoardRect, rows []tasks.Occurrence) {
	const barHeight, pitch = 15, 17
	if len(rows) == 0 {
		return
	}
	x, width := cell.x+8, cell.w-16
	// Leave room for the month label and optional lunar preview.
	top := cell.y + 46
	shown := min(len(rows), max(0, int((cell.y+cell.h-top-18)/pitch)))
	for i, row := range rows[:shown] {
		bar := imguiBoardRect{x, top + float32(i)*pitch, width, barHeight}
		rgb := v.a.state.Color(row.Task.ColorID).RGB
		barInk, _ := calendarBarColors(rgb)
		bar.box(rgb, imguiColorEdge(rgb, ui.Panel), epRadius)
		bar.inset(4, 0).text(row.Task.Title, barInk, epSmallFontSize, 0)
	}
	if more := len(rows) - shown; more > 0 {
		imguiBoardRect{x, top + float32(shown)*pitch, width, barHeight}.text("+"+strconv.Itoa(more), ui.MutedInk, epSmallFontSize, 1)
	}
}

func drawCalendarPeriods(grid imguiBoardRect, columns, rows int, draw func(int, imguiBoardRect)) {
	cellWidth, cellHeight := grid.w/float32(columns), grid.h/float32(rows)
	if cellWidth <= 8 || cellHeight <= 8 {
		return
	}
	for i := range columns * rows {
		cell := imguiBoardRect{grid.x + float32(i%columns)*cellWidth, grid.y + float32(i/columns)*cellHeight, cellWidth, cellHeight}
		draw(i, cell.inset(4, 4))
	}
	for i := 1; i < columns; i++ {
		x := grid.x + float32(i)*cellWidth
		ui.Rule(imguiBoardPoint(x, grid.y), imguiBoardPoint(x, grid.y+grid.h), ui.Divider)
	}
	for i := 1; i < rows; i++ {
		y := grid.y + float32(i)*cellHeight
		ui.Rule(imguiBoardPoint(grid.x, y), imguiBoardPoint(grid.x+grid.w, y), ui.Divider)
	}
}

// yearMonthCounts counts matching occurrences per month of the given year.
// One range query covers the year instead of twelve single-day lookups, and
// the result is cached per year, filter and data revision.
func (v *imguiView) yearMonthCounts(year int) [12]int {
	key := imguiBoardKey{tasks.DayOf(time.Date(year, time.January, 1, 0, 0, 0, 0, time.Local)), v.revision}
	if y := v.board.year; y != nil && y.key == key {
		return y.counts
	}
	if y := v.board.previousYear; y != nil && y.key == key {
		v.board.previousYear, v.board.year = v.board.year, y
		return y.counts
	}
	y := &imguiBoardYear{key: key}
	from := key.date
	to := tasks.DayOf(time.Date(year, time.December, 31, 0, 0, 0, 0, time.Local))
	for day, n := range v.a.state.DayCounts(from, to, v.filter, time.Now()) {
		y.counts[day.CalendarTime().Month()-1] += n
	}
	v.board.previousYear, v.board.year = v.board.year, y
	return y.counts
}

// calendarMarkHeight is the lunar/festival line height under the day number.
const calendarMarkHeight = 15

func (v *imguiView) drawBoardCell(r imguiBoardRect, cell calendarDay, month time.Month, selected tasks.Day, hit ui.HitState) {
	if cell.date == "" {
		return
	}
	switch {
	case cell.date == selected:
		r.box(ui.AccentSoft, ui.NoColor, 0)
	case hit.Hovered:
		r.box(ui.HoverFill, ui.NoColor, 0)
	}
	date := cell.date.CalendarTime()
	ink := ui.Ink
	switch {
	case cell.date == v.a.today:
		ink = ui.TodayInk
	case date.Month() != month:
		ink = ui.FaintInk
	}
	settings := v.a.state.Settings
	mark := cell.mark
	showMark := settings.CalendarLunar || settings.CalendarFestival || settings.CalendarWorkday
	markLine := float32(0)
	if showMark {
		markLine = calendarMarkHeight
	}
	pad := min(8, r.w/4)
	x, width := r.x+pad, r.w-2*pad
	title := imguiBoardRect{x, r.y + 3, width, min(17, r.h-3)}
	numberWidth := min(24, width)
	imguiBoardRect{title.x, title.y, numberWidth, title.h}.text(strconv.Itoa(date.Day()), ink, epFontSize, 0)
	if showMark {
		v.drawCalendarMark(imguiBoardRect{title.x, title.y + title.h - 2, width, markLine}, mark, ink, settings)
	}

	const barHeight, pitch = 15, 17
	top := title.y + title.h + markLine
	shown := min(len(cell.preview), max(0, int((r.y+r.h-top-2)/pitch)))
	var summary string
	if more := len(cell.preview) - shown; more > 0 {
		summary = "+" + strconv.Itoa(more)
	} else if len(cell.preview) == 0 && cell.total > 0 {
		summary = tr("board.count", cell.total)
	}
	if summary != "" {
		imguiBoardRect{title.x + numberWidth + 3, title.y, title.w - numberWidth - 3, title.h}.text(summary, ui.MutedInk, epSmallFontSize, 1)
	}
	for i, row := range cell.preview[:shown] {
		bar := imguiBoardRect{x, top + float32(i)*pitch, width, barHeight}
		rgb := v.a.state.Color(row.Task.ColorID).RGB
		barInk, _ := calendarBarColors(rgb)
		surface := ui.Panel
		if cell.date == selected {
			surface = ui.AccentSoft
		} else if hit.Hovered {
			surface = ui.HoverFill
		}
		bar.box(rgb, imguiColorEdge(rgb, surface), epRadius)
		bar.inset(4, 0).text(row.Task.Title, barInk, epSmallFontSize, 0)
	}
	if hit.Focused && hit.NavVisible {
		r.inset(2, 2).box(ui.NoColor, ui.Focus, epRadius)
	}
}

// drawCalendarMark draws the lunar date, festival or solar term, and the
// work/rest badge. Festivals and holidays take the place of the lunar date so
// a cell never grows a second text line.
func (v *imguiView) drawCalendarMark(r imguiBoardRect, mark tasks.DayMark, dayInk uint32, settings tasks.Settings) {
	if r.w <= 0 || r.h <= 0 {
		return
	}
	label := ""
	festival := settings.CalendarFestival && mark.Festival != ""
	switch {
	case festival:
		label = festivalText(mark.Festival)
	case settings.CalendarLunar:
		label = lunarText(mark, true)
	case settings.CalendarFestival && mark.Holiday != "":
		label = festivalText(mark.Holiday)
	}
	// Only statutory arrangements get a badge. A plain weekend needs none.
	if settings.CalendarWorkday && mark.Holiday != "" {
		text := tr("calendar.rest")
		ink, bg, edge := ui.HolidayInk, ui.HolidaySoft, ui.HolidayEdge
		if mark.Workday == tasks.WorkdayShift {
			text = tr("calendar.work")
			ink, bg, edge = ui.WorkdayInk, ui.WorkdaySoft, ui.WorkdayEdge
		}
		badgeWidth := float32(16)
		if len([]rune(text)) > 1 {
			badgeWidth = min(34, r.w)
		}
		badge := imguiBoardRect{r.x + r.w - badgeWidth, r.y + 1, badgeWidth, r.h - 2}
		badge.box(bg, edge, 2)
		badge.text(text, ink, epSmallFontSize, .5)
		r.w -= badgeWidth + 2
	}
	if label == "" || r.w <= 0 {
		return
	}
	ink := ui.MutedInk
	if festival || mark.Holiday != "" {
		ink = ui.HolidayInk
	} else if dayInk == ui.FaintInk {
		ink = ui.FaintInk
	}
	r.text(label, ink, epSmallFontSize, 0)
}

func (v *imguiView) drawBoardDayTable(r imguiBoardRect, rows []tasks.Occurrence) {
	const actionsHeight = 2*epControlHeight + 8
	actionsY := r.y + r.h - actionsHeight
	if r.h >= 33 {
		day := v.a.day
		week := weekdayText(tasks.WeekdayIndex(day.CalendarTime()))
		heading := tr("calendar.dayHeading", day, week) + " · " + tr("board.count", len(rows))
		mark := v.a.holidays.Mark(day)
		if mark.Lunar != "" || mark.Festival != "" {
			// Show the lunar date and festival next to the date so the day
			// table matches what the month cells display.
			extra := lunarText(mark, false)
			if mark.Festival != "" {
				extra = festivalText(mark.Festival)
				if mark.Lunar != "" {
					extra += " · " + lunarText(mark, false)
				}
			}
			heading += " · " + extra
		}
		if mark.Holiday != "" && v.a.state.Settings.CalendarWorkday {
			if mark.Workday == tasks.WorkdayShift {
				heading += " · " + tr("calendar.shift")
			} else {
				heading += " · " + tr("calendar.holidayRest", festivalText(mark.Holiday))
			}
		}
		imguiBoardRect{r.x, r.y + 9, r.w, 24}.text(heading, ui.Ink, epFontSize, 0)
	}
	list := imguiBoardRect{r.x, r.y + 42, r.w, actionsY - 9 - (r.y + 42)}
	if list.h >= epTableHeight {
		// Reserve a scrollbar gutter so the header and row columns stay aligned.
		titleWidth := max(50, r.w-78-19)
		header := imguiBoardRect{list.x, list.y, list.w, epTableHeight}
		imguiBoardRect{header.x + epInputPadding, header.y, titleWidth - 2*epInputPadding, header.h}.text(tr("calendar.dayTitle"), ui.MutedInk, epFontSize, 0)
		imguiBoardRect{header.x + titleWidth + epInputPadding, header.y, header.w - titleWidth - epInputPadding, header.h}.text(tr("board.status"), ui.MutedInk, epFontSize, 0)
		header.bottomRule(ui.Divider)
		v.drawBoardTaskList(imguiBoardRect{list.x, list.y + header.h, list.w, list.h - header.h}, "day-tasks/"+string(v.a.day), "", rows, titleWidth, false, nil, nil, false)
		list.bottomRule(ui.Divider)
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
		line.text(tr("board.checklistHeading", tr("board.count", count)), ui.Ink, epFontSize, 0)
		sortWidth := v.drawChecklistSort(line)
		if count > 1 {
			hint := tr("board.dragOrder")
			if len(c.columns) > 1 && len(v.a.state.Categories) > 1 {
				hint = tr("board.dragOrderAndLists")
			}
			imguiBoardRect{line.x, line.y, max(0, line.w-sortWidth), line.h}.text(hint, ui.MutedInk, epSmallFontSize, 1)
		}
	}
	actionsY := r.y + r.h - epControlHeight
	board := imguiBoardRect{r.x, r.y + 47, r.w, actionsY - 10 - (r.y + 47)}
	if board.h > checklistTitleHeight {
		v.drawBoardColumns(board, c.columns)
		board.bottomRule(ui.Divider)
	}
	if actionsY >= r.y+43 {
		v.drawBoardActions(imguiBoardRect{r.x, actionsY, r.w, epControlHeight}, c.rows, false)
	}
	return count
}

// drawChecklistSort puts the checklist sort selector at the right end of the
// heading row. Choosing a mode saves it immediately so every view refreshes.
// It returns the width reserved from the right edge of the row.
func (v *imguiView) drawChecklistSort(line imguiBoardRect) float32 {
	const labelWidth, comboWidth, gap, pad = 32, 104, 8, 12
	total := float32(labelWidth + comboWidth + gap + pad)
	if line.w < 520 {
		return 0
	}
	x := line.x + line.w - total
	imguiBoardRect{x, line.y, labelWidth, line.h}.text(tr("board.sort"), ui.MutedInk, epSmallFontSize, 0)
	// Align the 32-high combo with the 24-high heading line.
	ui.Place(imguiBoardPoint(x+labelWidth+gap, line.y-4))
	current := v.a.state.Settings.TaskSort
	if ui.Combo("checklist-sort", tr("board.sort."+taskSortKey(current)), comboWidth) {
		selected := current
		for _, mode := range tasks.TaskSorts {
			if imguiBoardOption("sort/"+taskSortKey(mode), tr("board.sort."+taskSortKey(mode)), mode == current) {
				selected = mode
			}
		}
		ui.EndCombo()
		if selected != current {
			v.setTaskSort(selected)
		}
	}
	ui.Tip(tr("board.sortTip", tr("board.sort."+taskSortKey(current))))
	return total
}

// reorderTask saves the displayed order and selects manual sorting in the same
// transaction, so automatic sort modes cannot undo a successful drop.
func (v *imguiView) reorderTask(id, before, after string) {
	if err := v.update(func(s *tasks.State) error {
		return s.MoveChecklistTask(id, before, after, v.a.today, time.Now())
	}); err != nil {
		v.warn(trError(err))
		return
	}
	v.notice(tr("board.savedTaskOrder"))
}

func taskSortKey(mode tasks.TaskSort) string {
	switch mode {
	case tasks.TaskSortManual:
		return "manual"
	case tasks.TaskSortTitle:
		return "title"
	case tasks.TaskSortStatus:
		return "status"
	default:
		return "default"
	}
}

// setTaskSort saves the checklist sort mode and refreshes the board.
func (v *imguiView) setTaskSort(mode tasks.TaskSort) {
	if err := v.update(func(s *tasks.State) error { s.Settings.TaskSort = mode; return nil }); err != nil {
		v.warn(trError(err))
		return
	}
	v.notice(tr("board.sort.saved", tr("board.sort."+taskSortKey(mode))))
}

// toggleTaskPinned flips the pinned flag of a task.
func (v *imguiView) toggleTaskPinned(row tasks.Occurrence) {
	pinned := !row.Task.Pinned
	if err := v.update(func(s *tasks.State) error { return s.SetTaskPinned(row.Task.ID, pinned) }); err != nil {
		v.warn(trError(err))
		return
	}
	if pinned {
		v.notice(tr("board.pinned", row.Task.Title))
	} else {
		v.notice(tr("board.unpinned", row.Task.Title))
	}
}

func (v *imguiView) drawBoardColumns(r imguiBoardRect, columns []imguiBoardColumn) {
	dragEnabled := len(v.modals) == 0 && v.alert == nil
	crossCategory := len(columns) > 1
	categoryCount := len(v.a.state.Categories)
	sortEnabled := dragEnabled && len(v.filter.CategoryIDs) == 0 && categoryCount > 1
	dragRef := v.dragTask
	var source tasks.Occurrence
	var taskDragging bool
	if dragEnabled && dragRef.TaskID != "" {
		source, taskDragging = v.a.state.Occurrence(dragRef, time.Now())
	}
	ui.Place(r.start())
	var resizerStart ui.Vec
	var resizerWidths []float32
	const columnGap = 22
	if ui.Child("checklist-board", r.size(), ui.ChildHorizontal) {
		start, room := ui.Cursor(), ui.Available()
		const gap, addWidth = columnGap, 32
		resizerStart = start
		// Columns use their saved width when one exists. Otherwise the visible
		// columns share the board evenly, so the default layout is unchanged.
		widths := v.columnWidths(columns, r.w, gap)
		resizerWidths = widths
		categoryFrom := -1
		// The divider between columns is the resize handle; its offset from
		// the left edge accumulates the widths in front of it.
		dividerX := start.X
		for i, column := range columns {
			width := widths[i]
			x := dividerX
			dividerX += width + gap
			id := "column/" + imguiBoardIDs.Replace(column.id)
			header := imguiBoardRect{x, start.Y, width, checklistTitleHeight}
			ink := ui.Ink
			if crossCategory && taskDragging && column.id != source.Task.CategoryID {
				bottom := imguiBoardPoint(x+width, start.Y+room.Y)
				drop := ui.DropTarget(ui.TaskDrag, "drop/"+id, header.start(), bottom)
				if drop != ui.NoDrop {
					header.box(ui.AccentSoft, ui.AccentEdge, epRadius)
					ink = ui.Accent
				}
				if drop == ui.DropDelivered {
					v.onFrame(func() { v.moveTaskToCategory(dragRef, column.id) })
				}
			}
			if sortEnabled && column.id != "" && v.dragTask.TaskID == "" {
				ui.Place(header.start())
				if ui.DragHandle("sort/"+id, imguiBoardPoint(width-addWidth, header.h), ui.CategoryDrag, tr("board.sortTip", column.name)) {
					v.dragCategory = column.id
					v.cancelClick()
				}
				if v.dragCategory == column.id {
					categoryFrom = i
					header.box(ui.AccentSoft, ui.AccentEdge, epRadius)
					ink = ui.Accent
				}
			}
			header.inset(addWidth, 0).text(column.name, ink, 18, .5)
			header.bottomRule(ui.LightBorder)
			addTask := func() {
				v.taskEditor(tasks.Occurrence{Task: tasks.Task{Start: v.a.today, CategoryID: column.id, ColorID: tasks.DefaultColorID}})
			}
			ui.PushID(id)
			ui.Place(imguiBoardPoint(x+width-addWidth, start.Y+(checklistTitleHeight-epControlHeight)/2))
			if ui.Button("＋", addWidth, ui.Link) {
				addTask()
			}
			ui.Tip(tr("board.newInList", column.name))
			ui.PopID()
			var blankClick, blankDouble func()
			if len(v.modals) == 0 && v.alert == nil {
				blankAction := func(action tasks.Action) func() {
					switch action {
					case tasks.BlankNewTask:
						return addTask
					case tasks.ClearSelection:
						return func() { v.selected = tasks.Ref{} }
					}
					return nil
				}
				settings := v.a.state.Settings
				blankClick, blankDouble = blankAction(settings.BlankClick), blankAction(settings.BlankDoubleClick)
			}
			list := imguiBoardRect{x, start.Y + checklistTitleHeight, width, room.Y - checklistTitleHeight}
			v.drawBoardTaskList(list, id, column.id, column.rows, 0, dragEnabled, blankClick, blankDouble, dragEnabled)
		}
		if categoryFrom >= 0 {
			// The first column's width is enough: drop slots span every gap.
			first := imguiBoardRect{start.X, start.Y, widths[0], room.Y}
			v.drawCategoryDropTargets(r, first, gap, v.dragCategory, categoryFrom, categoryCount, widths)
		}
		if taskDragging || categoryFrom >= 0 || v.columnResize != nil {
			ui.DragScrollX(28, 480)
		}
	}
	// Divider handles are placed after the columns so they sit above the list
	// children and can be grabbed anywhere along the board height.
	if v.dragCategory == "" && v.dragTask.TaskID == "" && len(resizerWidths) > 0 {
		v.drawColumnResizers(resizerStart, r, columns, resizerWidths, columnGap)
	}
	ui.EndChild()
}

// columnWidths returns each visible column's width. A saved width wins; the
// rest share what is left of the board, keeping the configured minimum number
// of columns in view and scrolling the others into view. An in-progress resize
// overrides its own column so the width follows the pointer live.
func (v *imguiView) columnWidths(columns []imguiBoardColumn, boardWidth, gap float32) []float32 {
	saved := make(map[string]int, len(columns))
	for id, width := range v.a.state.Settings.ColumnWidths {
		saved[id] = width
	}
	if v.columnResize != nil {
		saved[v.columnResize.category] = v.columnResize.current
	}
	ids := make([]string, len(columns))
	for i, column := range columns {
		ids[i] = column.id
	}
	return tasks.ChecklistColumnWidths(saved, ids, boardWidth, gap, v.a.state.Settings.EffectiveChecklistMinColumns())
}

// drawColumnResizers puts a grab area in every gap between columns. While the
// button is held the width follows the pointer; on release it is saved for
// that category. The drag lives in the view, so it keeps working when the
// pointer leaves the narrow gap.
func (v *imguiView) drawColumnResizers(start ui.Vec, board imguiBoardRect, columns []imguiBoardColumn, widths []float32, gap float32) {
	height := max(1, board.h)
	x := start.X
	for i := 0; i < len(columns)-1; i++ {
		x += widths[i]
		divider := x + gap/2
		// A 14px grab strip centered on the divider. It overlaps each
		// neighbor's edge slightly so the pointer does not need pixel aim.
		handle := imguiBoardRect{divider - 7, start.Y, 14, height}
		v.dividers = append(v.dividers, struct{ x0, x1, y0, y1 float32 }{
			handle.x, handle.x + handle.w, handle.y, handle.y + handle.h,
		})
		ui.Place(handle.start())
		hit := ui.Hit("column-resize/"+strconv.Itoa(i), ui.Vec{X: handle.w, Y: handle.h})
		active := v.columnResize != nil && v.columnResize.category == columns[i].id
		over := handle.contains(ui.MousePos())
		if hit.Hovered || active || over {
			imguiBoardRect{divider - 1, start.Y, 2, height}.box(ui.Accent, ui.NoColor, 1)
		}
		if hit.Left && v.columnResize == nil && len(v.modals) == 0 && v.alert == nil {
			v.cancelClick()
			v.columnResize = &imguiColumnResize{
				category: columns[i].id,
				startX:   ui.MousePos().X,
				width:    int(widths[i] + .5),
				current:  int(widths[i] + .5),
			}
		}
		x += gap
	}
	if v.columnResize == nil {
		return
	}
	resize := v.columnResize
	if ui.MouseDown() {
		delta := ui.MousePos().X - resize.startX
		resize.current = min(tasks.MaxColumnWidth, max(tasks.MinColumnWidth, resize.width+int(delta+.5)))
		return
	}
	// Release: commit the width for this category and clear the live drag.
	width := resize.current
	v.columnResize = nil
	if err := v.update(func(s *tasks.State) error {
		if s.Settings.ColumnWidths == nil {
			s.Settings.ColumnWidths = make(map[string]int)
		}
		s.Settings.ColumnWidths[resize.category] = width
		return nil
	}); err != nil {
		v.warn(trError(err))
		return
	}
	v.notice(tr("board.savedWidth"))
}

func (v *imguiView) drawCategoryDropTargets(board, first imguiBoardRect, gap float32, id string, from, count int, widths []float32) {
	// Each insertion slot spans the gap and the nearest half of each neighbor.
	// Only defined categories have slots; 未分类, if visible, stays at the end.
	x := first.x
	for slot := 0; slot <= count; slot++ {
		if slot == from || slot == from+1 {
			// Inserting beside the source would leave the same order.
			if slot < len(widths) {
				x += widths[slot] + gap
			}
			continue
		}
		left, right, marker := x-gap-first.w/2, x+first.w/2, x-gap/2
		if slot == 0 {
			left, marker = x, x
		} else if slot == count {
			right, marker = x-gap/2, x-gap
		}
		drop := ui.DropTarget(ui.CategoryDrag, "category-slot/"+strconv.Itoa(slot), imguiBoardPoint(left, first.y), imguiBoardPoint(right, first.y+first.h))
		if drop == ui.NoDrop {
			if slot < len(widths) {
				x += widths[slot] + gap
			}
			continue
		}
		marker = max(board.x+2, min(marker, board.x+board.w-5))
		imguiBoardRect{marker, first.y + 3, 3, checklistTitleHeight - 6}.box(ui.Accent, ui.NoColor, 1)
		if drop == ui.DropDelivered {
			position := slot
			if position > from {
				position-- // Removing the source shifts all following slots left.
			}
			v.onFrame(func() {
				if err := v.update(func(s *tasks.State) error { return s.MoveCategory(id, position) }); err != nil {
					v.warn(trError(err))
					return
				}
				v.notice(tr("board.savedOrder"))
			})
		}
		return
	}
}

// titleWidth is nonzero for the month calendar's day table, zero for a ruled column.
// blankClick and blankDouble are only set for checklist columns; either may be
// nil when its gesture is configured to do nothing.
func (v *imguiView) drawBoardTaskList(r imguiBoardRect, id, categoryID string, rows []tasks.Occurrence, titleWidth float32, dragEnabled bool, blankClick, blankDouble func(), reorder bool) {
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
		// A dragged row can drop before or after another row of the same column
		// and pinned group in any sort mode. Other columns keep their own drop
		// targets for moving a task to another category.
		var dragSource tasks.Occurrence
		dragInColumn := false
		if reorder && v.dragTask.TaskID != "" {
			dragSource, dragInColumn = v.a.state.Occurrence(v.dragTask, time.Now())
			dragInColumn = dragInColumn && dragSource.Task.CategoryID == categoryID
		}
		if titleWidth == 0 {
			for y := start.Y + float32(len(rows))*height; y+height <= r.y+r.h; y += height {
				imguiBoardRect{start.X, y, width, height}.bottomRule(ui.Divider)
			}
		} else if len(rows) == 0 {
			r.text(tr("board.empty"), ui.MutedInk, epFontSize, .5)
		}
		for i, row := range rows {
			if width <= 0 {
				break
			}
			line := imguiBoardRect{start.X, start.Y + float32(i)*height, width, height}
			ui.Place(line.start())
			ref := row.Ref()
			hit := ui.Hit("task/"+imguiBoardIDs.Replace(ref.TaskID)+"/"+string(ref.Day), line.size())
			if dragEnabled && v.dragCategory == "" && hit.Active && ui.DragSource(ui.TaskDrag, tr("board.dragTip", row.Task.Title)) {
				v.dragTask = ref
				v.cancelClick()
			}
			var orderMark imguiBoardRect
			if dragInColumn && row.Task.ID != dragSource.Task.ID && row.Task.Pinned == dragSource.Task.Pinned {
				dragID, targetID := dragSource.Task.ID, row.Task.ID
				key := imguiBoardIDs.Replace(targetID) + "/" + string(ref.Day)
				drop := ui.DropTarget(ui.TaskDrag, "order/"+id+"/"+key, imguiBoardPoint(line.x, line.y), imguiBoardPoint(line.x+width, line.y+height))
				if drop != ui.NoDrop {
					// The half of the row under the pointer decides whether the
					// dragged task lands before or after this row.
					before := ui.MousePos().Y < line.y+height/2
					if before {
						orderMark = imguiBoardRect{line.x, line.y, line.w, 2}
					} else {
						orderMark = imguiBoardRect{line.x, line.y + line.h - 2, line.w, 2}
					}
					if drop == ui.DropDelivered {
						if before {
							v.onFrame(func() { v.reorderTask(dragID, targetID, "") })
						} else {
							v.onFrame(func() { v.reorderTask(dragID, "", targetID) })
						}
					}
				}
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
			// Paint after the opaque row background so the insertion line stays visible.
			orderMark.box(ui.Accent, ui.NoColor, 0)
		}
		// The empty space below the final row is also an append target. Keep
		// pinned and unpinned groups separate, just like the row targets above.
		if dragInColumn && len(rows) > 0 {
			last := rows[len(rows)-1]
			y := start.Y + float32(len(rows))*height
			if last.Task.ID != dragSource.Task.ID && last.Task.Pinned == dragSource.Task.Pinned && y < r.y+r.h {
				drop := ui.DropTarget(ui.TaskDrag, "order-tail/"+id, imguiBoardPoint(start.X, y), imguiBoardPoint(start.X+width, r.y+r.h))
				if drop != ui.NoDrop {
					imguiBoardRect{start.X, y, width, 2}.box(ui.Accent, ui.NoColor, 0)
				}
				if drop == ui.DropDelivered {
					v.onFrame(func() { v.reorderTask(dragSource.Task.ID, "", last.Task.ID) })
				}
			}
		}
		if (blankClick != nil || blankDouble != nil) && v.dragTask.TaskID == "" && v.dragCategory == "" {
			y := max(r.y, start.Y+float32(len(rows))*height)
			if width > 0 && y < r.y+r.h && ui.ClickArea("##blank", imguiBoardPoint(start.X, y), imguiBoardPoint(start.X+width, r.y+r.h)) {
				if v.blankDouble == id {
					if blankDouble != nil {
						blankDouble()
					}
				} else if v.queueSingleClick(func() {
					if blankClick != nil {
						blankClick()
					}
				}) {
					// Also remember the area when only the double-click gesture
					// is configured, so the second press can still reach it.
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
	case hit.Middle:
		// The wheel button acts on press: a double-click cancels the pending
		// single-click timer and runs only the double-click action.
		selectRow()
		if hit.MiddleDouble {
			v.perform(ref, settings.WheelDoubleClick)
		} else {
			v.queueMiddleClick(ref)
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
	bg := ui.Panel
	switch {
	case ref == v.selected:
		bg = ui.AccentSoft
	case hit.Hovered:
		bg = ui.HoverFill
	}
	r.box(bg, ui.NoColor, 0)
	rgb := v.a.state.Color(row.Task.ColorID).RGB
	if titleWidth != 0 {
		title := imguiBoardRect{r.x + epInputPadding, r.y + 2, titleWidth - 2*epInputPadding, 19}
		// A solid 10px chip, centered on the title line. The old 8px square
		// kept a light gray frame, which shrank and washed out the color.
		swatch := imguiBoardRect{title.x, title.y + (title.h-10)/2, 10, 10}
		swatch.box(rgb, imguiColorEdge(rgb, bg), 2)
		title.x, title.w = title.x+14, title.w-14
		title.text(row.Task.Title, ui.Ink, epFontSize, 0)
		meta := v.a.dayTaskMeta(row.Task)
		if v.mode == imguiCalendar && v.calendarView != calendarDayView && row.Day != "" {
			// Year and month lists span many days, so every row carries its date.
			meta = string(row.Day) + " · " + meta
		}
		imguiBoardRect{title.x, title.y + title.h - 1, title.w, r.h - title.h - 3}.text(meta, ui.MutedInk, epSmallFontSize, 0)
		imguiBoardStatusTag(imguiBoardRect{r.x + titleWidth + epInputPadding, r.y, r.w - titleWidth - epInputPadding, r.h}, row.Status)
	} else {
		edge := imguiColorEdge(rgb, bg)
		if edge == ui.NoColor {
			edge = rgb
		}
		if v.mode == imguiSchedule {
			imguiBoardScheduleRow(r, row, edge, bg)
			if hit.Hovered {
				clock, fromReminder := row.Task.ScheduleClock()
				label := string(row.Day) + " " + clock
				if fromReminder {
					label = tr("board.reminderClockSuffix", label)
				}
				ui.Tip(row.Task.Title + "\n" + label + " · " + statusText(row.Status))
			}
		} else {
			imguiBoardChecklistRow(r, row, edge, bg)
			if row.Task.Pinned {
				// A narrow accent bar marks a pinned row in every sort mode.
				imguiBoardRect{r.x, r.y + 3, 3, r.h - 6}.box(ui.Accent, ui.NoColor, 1)
			}
			if hit.Hovered {
				tip := row.Task.Title + "\n" + imguiTaskDialogTime(row)
				if row.Task.Deadline != "" {
					tip += "\n" + tr("board.deadlineTip", row.Task.Deadline)
					if row.Task.DeadlineClock != "" {
						tip += " " + row.Task.DeadlineClock
					}
				}
				if row.Task.Pinned {
					tip += "\n" + tr("board.pinnedMark")
				}
				ui.Tip(tip + " · " + statusText(row.Status))
			}
		}
	}
	r.bottomRule(ui.Divider)
	if hit.Focused && hit.NavVisible {
		r.inset(2, 2).box(ui.NoColor, ui.Focus, epRadius)
	}
}

func imguiColorSwatch(r imguiBoardRect, rgb uint32, radius float32) {
	r.box(rgb, imguiColorEdge(rgb, ui.Panel), radius)
}

// Keep the task's literal fill and outline it only if it blends into its
// actual background (including a selected or hovered row).
func imguiColorEdge(rgb, surface uint32) uint32 {
	bg := ui.ResolvePaint(surface)
	if theme.Contrast(rgb, bg) >= 1.7 {
		return ui.NoColor
	}
	ink := ui.ResolvePaint(ui.MutedInk)
	if min(theme.Contrast(ink, bg), theme.Contrast(ink, rgb)) >= 3 {
		return ink
	}
	light := min(theme.Contrast(0xffffff, bg), theme.Contrast(0xffffff, rgb))
	dark := min(theme.Contrast(0, bg), theme.Contrast(0, rgb))
	if light > dark {
		return 0xffffff
	}
	return 0
}

func imguiBoardTaskMarker(x, y float32, status tasks.Status, edge, bg uint32) uint32 {
	if status == tasks.Overdue {
		edge = ui.OverdueInk
	}
	imguiBoardRect{x, y, 10, 10}.box(bg, edge, 5)
	at := func(dx, dy float32) ui.Vec { return imguiBoardPoint(x+dx, y+dy) }
	switch status {
	case tasks.Active:
		imguiBoardRect{x + 3, y + 3, 4, 4}.box(ui.Accent, ui.NoColor, 2)
	case tasks.Overdue:
		imguiBoardRect{x + 3, y + 3, 4, 4}.box(ui.OverdueInk, ui.NoColor, 2)
	case tasks.Done:
		ui.Rule(at(2, 5), at(4, 7), ui.MutedInk)
		ui.Rule(at(4, 7), at(8, 3), ui.MutedInk)
	case tasks.Canceled:
		ui.Rule(at(2, 5), at(8, 5), ui.MutedInk)
	}
	if status.Closed() {
		return ui.MutedInk
	}
	return ui.TextColor
}

func imguiBoardChecklistRow(r imguiBoardRect, row tasks.Occurrence, rgb, bg uint32) {
	ink := imguiBoardTaskMarker(r.x+8, r.y+(r.h-10)/2, row.Status, rgb, bg)
	label := imguiBoardRect{r.x + 25, r.y, r.w - 33, r.h}
	if row.Task.Repeats() && row.Day != "" && label.w >= 137 {
		imguiBoardRect{label.x + label.w - 70, label.y, 70, label.h}.text(string(row.Day), ui.MutedInk, epSmallFontSize, 0)
		label.w -= 76
	} else if row.Task.Deadline != "" && label.w >= 157 {
		// One-off tasks show their deadline where series show the next date.
		// An overdue open task turns the date red.
		deadlineInk := ui.MutedInk
		if row.Status == tasks.Overdue {
			deadlineInk = ui.OverdueInk
		}
		imguiBoardRect{label.x + label.w - 90, label.y, 90, label.h}.text(tr("board.deadlineShort", row.Task.Deadline), deadlineInk, epSmallFontSize, 0)
		label.w -= 96
	}
	if done, total := row.SubtaskProgress(); total > 0 {
		progress := fmt.Sprintf("%d/%d", done, total)
		width := float32(max(30, len(progress)*7+4))
		imguiBoardRect{label.x + label.w - width, label.y, width, label.h}.text(progress, ui.MutedInk, epSmallFontSize, 1)
		label.w -= width + 6
	}
	if row.Status == tasks.Done {
		ui.StruckTextAt(label.start(), label.end(), row.Task.Title, ink, epFontSize)
	} else {
		label.text(row.Task.Title, ink, epFontSize, 0)
	}
}

func imguiBoardStatusTag(r imguiBoardRect, status tasks.Status) {
	ink, bg, edge := ui.MutedInk, ui.HoverFill, ui.LightBorder
	switch status {
	case tasks.Active:
		ink, bg, edge = ui.AccentText, ui.AccentSoft, ui.AccentEdge
	case tasks.Done:
		ink, bg, edge = ui.SuccessInk, ui.SuccessSoft, ui.SuccessEdge
	case tasks.Canceled:
		ink, bg, edge = ui.DangerInk, ui.DangerSoft, ui.DangerEdge
	case tasks.Overdue:
		ink, bg, edge = ui.OverdueInk, ui.DangerSoft, ui.DangerEdge
	}
	label := statusText(status)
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
		{tr("board.action.view"), func() { v.taskViewer(row) }},
		{tr("board.action.edit"), func() { v.taskEditor(row) }},
		{tr("board.action.status"), func() { v.statusEditor(row) }},
		{tr("board.action.delete"), func() { v.deleteTask(row) }},
	}
	if v.mode == imguiChecklist || v.mode == imguiRepeating || v.mode == imguiTimeline {
		items = append(items, action{tr("board.action.move"), func() { v.moveTask(row) }})
		if len(row.Task.Subtasks) > 0 {
			items = append(items, action{tr("board.action.subtasks"), func() { v.subtaskChecklist(row.Ref()) }})
		}
	}
	if v.mode == imguiChecklist {
		pinKey := "board.action.pin"
		if row.Task.Pinned {
			pinKey = "board.action.unpin"
		}
		items = append(items, action{tr(pinKey), func() { v.toggleTaskPinned(row) }})
	}
	if v.mode == imguiRepeating {
		items[1].label = tr("board.action.editSeries")
		items[3].label = tr("board.action.deleteSeries")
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
		if ui.Button(item.label+"###task-action/"+strconv.Itoa(i), width, ui.Plain) && ok {
			v.cancelClick()
			item.run()
		}
	}
	ui.EndDisabled()
}

func (v *imguiView) drawBoardHelp(r imguiBoardRect, count int) {
	help := tr("board.help.empty")
	if count == 0 && v.mode == imguiSchedule {
		help = tr("board.help.emptySchedule")
	}
	if count == 0 && v.mode == imguiRepeating {
		help = tr("board.help.emptySeries")
	}
	if v.mode == imguiTimeline {
		help = tr("timeline.interactionHelp")
	}
	if count != 0 {
		name := func(action tasks.Action) string {
			if action == tasks.NoAction {
				return tr("board.help.selectOnly")
			}
			return actionText(action)
		}
		s := v.a.state.Settings
		shortcuts := tr("board.help.shortcuts", name(s.SingleClick), name(s.RightClick), name(s.DoubleClick), name(s.WheelClick), name(s.WheelDoubleClick))
		if v.mode == imguiTimeline {
			help += " · " + shortcuts
		} else {
			help = shortcuts
		}
	}
	r.text(help, ui.MutedInk, epSmallFontSize, 0)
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

func (r imguiBoardRect) contains(p ui.Vec) bool {
	return p.X >= r.x && p.X < r.x+r.w && p.Y >= r.y && p.Y < r.y+r.h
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
