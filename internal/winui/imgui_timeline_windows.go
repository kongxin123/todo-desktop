//go:build cgo

package winui

import (
	"fmt"
	"math"
	"strconv"
	"time"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

type timelineZoom uint8

const (
	timelineWeek timelineZoom = iota
	timelineMonth
	timelineQuarter
)

const (
	timelineRowHeight       = float32(38)
	timelineHeaderHeight    = float32(44)
	timelineScrollbarGutter = float32(8)
)

type imguiTimelineDrag struct {
	ref              tasks.Ref
	row              tasks.Occurrence
	kind             timelineDragKind
	pressX, pressY   float32
	barX, barY       float32
	barW, barH       float32
	dayWidth         float32
	clickCanceled    bool
	originalStart    tasks.Day
	originalDeadline tasks.Day
	previewStart     tasks.Day
	previewDeadline  tasks.Day
	delta            int
	moved, double    bool
}

type timelineDragKind uint8

const (
	timelineMove timelineDragKind = iota
	timelineResizeStart
	timelineResizeDeadline
)

type imguiTimelineTaskRow struct {
	categoryID, category string
	task                 tasks.Task
	items                []tasks.TimelineItem
}

type imguiTimelineLine struct {
	categoryID, category string
	taskID               string
	isCategory           bool
}

type imguiBoardTimeline struct {
	key        imguiBoardKey
	from, to   tasks.Day
	items      []tasks.TimelineItem
	categories []imguiTimelineLine
	rows       []imguiTimelineTaskRow
	lines      []imguiTimelineLine
	rowByID    map[string]int
}

func (v *imguiView) boardTimeline(from, to tasks.Day) *imguiBoardTimeline {
	key := imguiBoardKey{from, v.revision}
	if b := v.board.timeline; b != nil && b.key == key && b.from == from && b.to == to {
		return b
	}
	b := &imguiBoardTimeline{key: key, from: from, to: to,
		items: v.a.state.Timeline(from, to, v.filter, time.Now()), rowByID: make(map[string]int)}
	rowsByTask := b.rowByID
	groups := make(map[string]bool)
	categoryName := func(id string) string {
		if id == "" {
			return tr("category.uncategorized")
		}
		return v.a.state.CategoryName(id)
	}
	for _, item := range b.items {
		groups[item.Task.CategoryID] = true
		index, ok := rowsByTask[item.Task.ID]
		if !ok {
			index = len(b.rows)
			rowsByTask[item.Task.ID] = index
			b.rows = append(b.rows, imguiTimelineTaskRow{
				categoryID: item.Task.CategoryID,
				category:   categoryName(item.Task.CategoryID),
				task:       item.Task,
			})
		}
		b.rows[index].items = append(b.rows[index].items, item)
	}
	ordered := make([]string, 0, len(groups))
	seen := make(map[string]bool, len(groups))
	for _, category := range v.a.state.Categories {
		if groups[category.ID] {
			ordered = append(ordered, category.ID)
			seen[category.ID] = true
		}
	}
	if groups[""] {
		ordered = append(ordered, "")
		seen[""] = true
	}
	for _, item := range b.items {
		id := item.Task.CategoryID
		if !seen[id] {
			ordered = append(ordered, id)
			seen[id] = true
		}
	}
	for _, id := range ordered {
		category := imguiTimelineLine{categoryID: id, category: categoryName(id), isCategory: true}
		b.categories = append(b.categories, category)
		b.lines = append(b.lines, category)
		for _, row := range b.rows {
			if row.categoryID == id {
				b.lines = append(b.lines, imguiTimelineLine{
					categoryID: row.categoryID, category: row.category, taskID: row.task.ID})
			}
		}
	}
	v.board.timeline = b
	return b
}

func validTimelineDay(day tasks.Day) bool {
	if day == "" {
		return false
	}
	_, ok := tasks.ParseDay(string(day))
	return ok
}

func (v *imguiView) timelineRange() (tasks.Day, tasks.Day) {
	if v.timelineZoom > timelineQuarter {
		v.timelineZoom = timelineMonth
	}
	if !validTimelineDay(v.timelineStart) {
		v.timelineStart = v.a.today
	}
	d := v.timelineStart.CalendarTime()
	switch v.timelineZoom {
	case timelineWeek:
		v.timelineStart = tasks.DayOf(d.AddDate(0, 0, -tasks.WeekdayIndex(d)))
		to := v.timelineStart.Add(6)
		if to == "" {
			to = tasks.Day("9999-12-31")
		}
		return v.timelineStart, to
	case timelineQuarter:
		month := (int(d.Month())-1)/3*3 + 1
		v.timelineStart = tasks.DayOf(time.Date(d.Year(), time.Month(month), 1, 0, 0, 0, 0, time.UTC))
		return v.timelineStart, tasks.DayOf(v.timelineStart.CalendarTime().AddDate(0, 3, -1))
	default:
		v.timelineStart = tasks.DayOf(time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC))
		return v.timelineStart, tasks.DayOf(v.timelineStart.CalendarTime().AddDate(0, 1, -1))
	}
}

func (v *imguiView) setTimelinePage(day tasks.Day) {
	if !validTimelineDay(day) {
		return
	}
	v.cancelClick()
	v.timelineDrag = nil
	v.timelineStart = day
	v.selected = tasks.Ref{}
	v.timelineScrollX, v.timelineScrollY = 0, 0
	v.timelineScrollReset = true
	v.boardChanged()
}

func (v *imguiView) shiftTimelinePage(direction int) {
	from, _ := v.timelineRange()
	if from == "" {
		return
	}
	months := 0
	days := 0
	switch v.timelineZoom {
	case timelineWeek:
		days = 7 * direction
	case timelineQuarter:
		months = 3 * direction
	default:
		months = direction
	}
	v.setTimelinePage(shiftDay(from, months, 0).Add(days))
}

func (v *imguiView) setTimelineZoom(zoom timelineZoom) {
	if zoom > timelineQuarter || zoom == v.timelineZoom {
		return
	}
	day := v.timelineStart
	if day == "" {
		day = v.a.today
	}
	v.timelineZoom = zoom
	v.setTimelinePage(day)
}

func timelineScrollbars(chartWidth, contentHeight, viewportWidth, viewportHeight, gutter float32) (vertical, horizontal bool) {
	for i := 0; i < 3; i++ {
		vertical = contentHeight > viewportHeight-float32(boolToInt(horizontal))*gutter
		horizontal = chartWidth > viewportWidth-float32(boolToInt(vertical))*gutter
	}
	return vertical, horizontal
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func timelineScrollUpdate(observed, desired ui.Vec, pending bool) (ui.Vec, bool) {
	if !pending {
		return observed, false
	}
	const epsilon = float32(.5)
	if float32(math.Abs(float64(observed.X-desired.X))) <= epsilon && float32(math.Abs(float64(observed.Y-desired.Y))) <= epsilon {
		return observed, false
	}
	return desired, true
}

func timelineItemIsPoint(item tasks.TimelineItem) bool {
	return item.Start == item.End
}

func timelineEndpointVisibility(item tasks.TimelineItem, from, to tasks.Day) (start, deadline bool) {
	validInterval := !item.Task.Repeats() && item.Task.Start != "" && item.Task.Deadline != "" &&
		item.Start != "" && item.End != "" && item.Start <= item.End
	if !validInterval {
		return false, false
	}
	return item.Start >= from, item.End <= to
}

func (v *imguiView) drawBoardTimeline(r imguiBoardRect) int {
	from, to := v.timelineRange()
	board := v.boardTimeline(from, to)
	if v.timelineDrag != nil {
		found := false
		for _, item := range board.items {
			if item.Ref() == v.timelineDrag.ref {
				found = true
				break
			}
		}
		if !found {
			v.timelineDrag = nil
		}
	}
	const titleHeight, controlsHeight, gutter = float32(28), float32(40), float32(12)
	labelWidth := min(float32(232), max(float32(162), r.w*.30))
	plotX := r.x + labelWidth + gutter
	plotWidth := max(float32(0), r.x+r.w-plotX)

	imguiBoardRect{r.x + 2, r.y + 3, labelWidth + 3, titleHeight}.text(tr("timeline.title"), ui.Ink, epFontSize, 0)
	rangeLabel := tr("timeline.range", from, to)
	imguiBoardRect{r.x + labelWidth + 5, r.y + 6, plotWidth - 318, 20}.text(rangeLabel, ui.MutedInk, epSmallFontSize, 0)

	const navWidth, gap = float32(48), float32(6)
	navX := r.x + r.w - 2*navWidth - 78 - 2*gap
	for _, item := range []struct {
		label, tip string
		direction  int
	}{
		{label: "‹###timeline-previous", tip: "timeline.previous", direction: -1},
		{label: tr("common.today") + "###timeline-today", tip: "timeline.today"},
		{label: "›###timeline-next", tip: "timeline.next", direction: 1},
	} {
		width := navWidth
		if item.tip == "timeline.today" {
			width = 78
		}
		ui.Place(imguiBoardPoint(navX, r.y+2))
		if ui.Button(item.label, width, ui.Plain) {
			if item.direction == 0 {
				v.setTimelinePage(v.a.today)
			} else {
				v.shiftTimelinePage(item.direction)
			}
		}
		ui.Tip(tr(item.tip))
		navX += width + gap
	}

	zoomX := plotX
	for _, item := range []struct {
		zoom timelineZoom
		key  string
	}{
		{timelineWeek, "timeline.zoom.week"},
		{timelineMonth, "timeline.zoom.month"},
		{timelineQuarter, "timeline.zoom.quarter"},
	} {
		kind := ui.Plain
		if item.zoom == v.timelineZoom {
			kind = ui.SelectedTab
		}
		width := float32(74)
		if item.zoom == timelineQuarter {
			width = 82
		}
		ui.Place(imguiBoardPoint(zoomX, r.y+controlsHeight))
		if ui.Button(tr(item.key)+"###timeline-zoom/"+strconv.Itoa(int(item.zoom)), width, kind) {
			v.setTimelineZoom(item.zoom)
			from, to = v.timelineRange()
			board = v.boardTimeline(from, to)
		}
		zoomX += width + 6
	}
	imguiBoardRect{zoomX + 8, r.y + controlsHeight + 1, max(float32(0), plotX+plotWidth-zoomX-8), 24}.text(
		tr("timeline.dragHint"), ui.MutedInk, epSmallFontSize, 0)

	axisY := r.y + controlsHeight*2 + 5
	bodyY := axisY + timelineHeaderHeight
	actionsY := r.y + r.h - epControlHeight
	bodyHeight := max(float32(0), actionsY-bodyY)
	if plotWidth <= 0 || bodyHeight <= 0 {
		return len(board.rows)
	}
	nameHead := imguiBoardRect{r.x, axisY, labelWidth, timelineHeaderHeight}
	nameHead.text(tr("timeline.taskColumn"), ui.MutedInk, epSmallFontSize, 0)
	nameHead.bottomRule(ui.Divider)

	days := int(to.CalendarTime().Sub(from.CalendarTime())/(24*time.Hour)) + 1
	dayWidth := v.timelineDayWidth()
	chartWidth := float32(days) * dayWidth
	lineCount := float32(len(board.lines))
	contentHeight := lineCount * timelineRowHeight
	verticalOverflow, horizontalOverflow := timelineScrollbars(
		chartWidth, contentHeight, plotWidth, bodyHeight, timelineScrollbarGutter)
	axisWidth := plotWidth
	if verticalOverflow {
		axisWidth = max(float32(0), axisWidth-timelineScrollbarGutter)
	}
	nameHeight := bodyHeight
	if horizontalOverflow {
		nameHeight = max(float32(0), nameHeight-timelineScrollbarGutter)
	}

	ui.Place(imguiBoardPoint(plotX, axisY))
	if ui.Child("timeline-date-axis", imguiBoardPoint(axisWidth, timelineHeaderHeight), ui.ChildNoScroll) {
		ui.SetScrollX(v.timelineScrollX)
		axisStart := ui.Cursor()
		ui.Content(ui.Vec{X: chartWidth, Y: timelineHeaderHeight})
		v.drawTimelineAxis(imguiBoardRect{axisStart.X, axisStart.Y, chartWidth, timelineHeaderHeight}, from, days, dayWidth)
	}
	ui.EndChild()

	ui.Place(imguiBoardPoint(r.x, bodyY))
	if ui.Child("timeline-names", imguiBoardPoint(labelWidth, nameHeight), ui.ChildNoScroll) {
		ui.SetScrollY(v.timelineScrollY)
		nameStart := ui.Cursor()
		ui.Content(ui.Vec{Y: contentHeight})
		for index, line := range board.lines {
			y := nameStart.Y + float32(index)*timelineRowHeight
			if y+timelineRowHeight < bodyY || y > bodyY+nameHeight {
				continue
			}
			row := imguiBoardRect{r.x, y, labelWidth - 3, timelineRowHeight}
			if line.isCategory {
				row.text(line.category, ui.Ink, epFontSize, 0)
				row.bottomRule(ui.LightBorder)
				continue
			}
			itemIndex := timelineTaskIndex(board, line.taskID)
			if itemIndex < 0 {
				continue
			}
			taskRow := board.rows[itemIndex]
			ref := taskRow.items[0].Ref()
			row.x += 5
			row.w -= 5
			ui.Place(row.start())
			hit := ui.Hit("timeline-name/"+imguiBoardIDs.Replace(line.taskID), row.size())
			nameRow := taskRow.items[0].Occurrence
			if v.selected.TaskID == ref.TaskID {
				for _, item := range taskRow.items {
					if item.Ref() == v.selected {
						nameRow = item.Occurrence
						break
					}
				}
			}
			v.handleBoardRow(nameRow, hit)
			if v.selected.TaskID == ref.TaskID {
				row.box(ui.AccentSoft, ui.NoColor, 3)
			} else if hit.Hovered {
				row.box(ui.HoverFill, ui.NoColor, 3)
			}
			rgb := v.a.state.Color(taskRow.task.ColorID).RGB
			bg := ui.Panel
			if v.selected.TaskID == ref.TaskID {
				bg = ui.AccentSoft
			} else if hit.Hovered {
				bg = ui.HoverFill
			}
			status, mixedStatus := timelineRowStatus(taskRow.items)
			ink := imguiBoardTaskMarker(row.x+7, row.y+14, status, rgb, bg)
			label := row
			label.x += 23
			label.w -= 93
			statusInk := ui.MutedInk
			switch status {
			case tasks.Active:
				statusInk = ui.AccentText
			case tasks.Done:
				statusInk = ui.SuccessInk
			case tasks.Canceled:
				statusInk = ui.DangerInk
			case tasks.Overdue:
				statusInk = ui.OverdueInk
			}
			statusLabel := statusText(status)
			if mixedStatus {
				statusLabel = tr("timeline.mixedStatus")
			}
			imguiBoardRect{row.x + row.w - 72, row.y, 68, row.h}.text(statusLabel, statusInk, epSmallFontSize, 1)
			if !mixedStatus && status == tasks.Done {
				ui.StruckTextAt(label.start(), label.end(), taskRow.task.Title, ui.MutedInk, epFontSize)
			} else {
				label.text(taskRow.task.Title, ink, epFontSize, 0)
			}
			row.bottomRule(ui.LightBorder)
		}
	}
	ui.EndChild()

	ui.Place(imguiBoardPoint(plotX, bodyY))
	if ui.Child("timeline-bars", imguiBoardPoint(plotWidth, bodyHeight), ui.ChildHorizontal) {
		if v.timelineScrollReset {
			ui.SetScrollX(v.timelineScrollX)
			ui.SetScrollY(v.timelineScrollY)
		}
		bodyStart := ui.Cursor()
		ui.Content(ui.Vec{X: chartWidth, Y: contentHeight})
		v.drawTimelineGrid(imguiBoardRect{bodyStart.X, bodyStart.Y, chartWidth, contentHeight}, from, days, dayWidth, len(board.lines))
		dragVisible := false
		for rowIndex, line := range board.lines {
			if line.isCategory {
				continue
			}
			itemIndex := timelineTaskIndex(board, line.taskID)
			if itemIndex < 0 {
				continue
			}
			row := board.rows[itemIndex]
			y := bodyStart.Y + float32(rowIndex)*timelineRowHeight
			if y+timelineRowHeight < bodyY || y > bodyY+bodyHeight {
				continue
			}
			if v.timelineDrag != nil && v.timelineDrag.ref.TaskID == row.task.ID {
				dragVisible = true
			}
			for _, item := range row.items {
				v.drawTimelineItem(imguiBoardRect{bodyStart.X, y, chartWidth, timelineRowHeight}, item, from, dayWidth)
			}
		}
		if v.timelineDrag != nil && !dragVisible {
			v.timelineDrag = nil
		}
		v.finishTimelineDrag()
		board = v.boardTimeline(from, to)
		scroll := ui.Scroll()
		updated, pending := timelineScrollUpdate(scroll, ui.Vec{X: v.timelineScrollX, Y: v.timelineScrollY}, v.timelineScrollReset)
		v.timelineScrollX, v.timelineScrollY = updated.X, updated.Y
		v.timelineScrollReset = pending
	}
	ui.EndChild()
	if len(board.rows) == 0 {
		imguiBoardRect{plotX, bodyY, plotWidth, bodyHeight}.text(tr("timeline.empty"), ui.MutedInk, epFontSize, .5)
	}
	v.drawBoardActions(imguiBoardRect{r.x, actionsY, r.w, epControlHeight}, board.occurrences(), false)
	return len(board.rows)
}

func (v *imguiView) timelineDayWidth() float32 {
	switch v.timelineZoom {
	case timelineWeek:
		return 76
	case timelineQuarter:
		return 16
	default:
		return 32
	}
}

func (board *imguiBoardTimeline) occurrences() []tasks.Occurrence {
	rows := make([]tasks.Occurrence, len(board.items))
	for i, item := range board.items {
		rows[i] = item.Occurrence
	}
	return rows
}

func timelineRowStatus(items []tasks.TimelineItem) (tasks.Status, bool) {
	if len(items) == 0 {
		return tasks.Pending, false
	}
	status := items[0].Status
	for _, item := range items[1:] {
		if item.Status != status {
			return tasks.Pending, true
		}
	}
	return status, false
}

func timelineTaskIndex(board *imguiBoardTimeline, id string) int {
	index, ok := board.rowByID[id]
	if !ok {
		return -1
	}
	return index
}

func (v *imguiView) drawTimelineAxis(r imguiBoardRect, from tasks.Day, days int, dayWidth float32) {
	type axisLabel struct {
		offset int
		text   string
	}
	labels := make([]axisLabel, 0, days)
	for offset := 0; offset < days; offset++ {
		day := from.Add(offset)
		x := r.x + float32(offset)*dayWidth
		t := day.CalendarTime()
		label := ""
		major := false
		switch v.timelineZoom {
		case timelineWeek:
			label = fmt.Sprintf("%02d/%02d  %s", t.Month(), t.Day(), shortWeekday(tasks.WeekdayIndex(t)))
			major = tasks.WeekdayIndex(t) == 0
		case timelineQuarter:
			major = t.Day() == 1 || tasks.WeekdayIndex(t) == 0
			if t.Day() == 1 {
				label = fmt.Sprintf("%02d/%02d", t.Month(), t.Day())
			} else if tasks.WeekdayIndex(t) == 0 {
				label = strconv.Itoa(t.Day())
			}
		default:
			major = t.Day() == 1 || (t.Day()-1)%5 == 0
			if major {
				label = fmt.Sprintf("%02d/%02d", t.Month(), t.Day())
			}
		}
		if major {
			imguiBoardRect{x, r.y, 1, r.h}.box(ui.Divider, ui.NoColor, 0)
		}
		if label != "" {
			labels = append(labels, axisLabel{offset, label})
		}
		if day == v.a.today {
			imguiBoardRect{x, r.y + 22, dayWidth, 19}.box(ui.AccentSoft, ui.NoColor, 3)
			imguiBoardRect{x + 3, r.y + 22, max(float32(0), dayWidth-5), 19}.text(tr("common.today"), ui.AccentText, epSmallFontSize, 0)
		}
	}
	for i, label := range labels {
		width := float32(days-label.offset)*dayWidth - 5
		if i+1 < len(labels) {
			width = float32(labels[i+1].offset-label.offset)*dayWidth - 5
		}
		imguiBoardRect{r.x + float32(label.offset)*dayWidth + 3, r.y + 2, max(dayWidth-5, width), 20}.text(label.text, ui.TextColor, epSmallFontSize, 0)
	}
	r.bottomRule(ui.Divider)
}

func (v *imguiView) drawTimelineGrid(r imguiBoardRect, from tasks.Day, days int, dayWidth float32, rowCount int) {
	for offset := 0; offset <= days; offset++ {
		day := from.Add(offset)
		x := r.x + float32(offset)*dayWidth
		color := ui.LightBorder
		if offset < days {
			t := day.CalendarTime()
			if t.Day() == 1 || (v.timelineZoom == timelineWeek && tasks.WeekdayIndex(t) == 0) {
				color = ui.Divider
			}
		}
		if day == v.a.today {
			color = ui.Accent
		}
		lineWidth := float32(1)
		if day == v.a.today {
			lineWidth = 2
		}
		imguiBoardRect{x, r.y, lineWidth, r.h}.box(color, ui.NoColor, 0)
	}
	for row := 0; row <= rowCount; row++ {
		y := r.y + float32(row)*timelineRowHeight
		imguiBoardRect{r.x, y, r.w, 1}.box(ui.LightBorder, ui.NoColor, 0)
	}
	// The date grid remains recessive; each task bar supplies the visual weight.
}

func (v *imguiView) drawTimelineItem(rowRect imguiBoardRect, item tasks.TimelineItem, from tasks.Day, dayWidth float32) {
	if item.Start == "" || item.End == "" {
		return
	}
	start := item.Start
	if start < from {
		start = from
	}
	last := item.End
	to := from.Add(int(rowRect.w/dayWidth) - 1)
	if last > to {
		last = to
	}
	if last < start {
		return
	}
	x := rowRect.x + float32(start.CalendarTime().Sub(from.CalendarTime())/(24*time.Hour))*dayWidth
	width := float32(last.CalendarTime().Sub(start.CalendarTime())/(24*time.Hour)+1) * dayWidth
	barHeight := float32(18)
	if timelineItemIsPoint(item) {
		width = min(float32(12), dayWidth-2)
		x += (dayWidth - width) / 2
	}
	bar := imguiBoardRect{x + 1, rowRect.y + (rowRect.h-barHeight)/2, max(float32(5), width-2), barHeight}
	ref := item.Ref()
	id := "timeline-bar/" + imguiBoardIDs.Replace(ref.TaskID) + "/" + string(ref.Day)
	ui.Place(imguiBoardPoint(bar.x, rowRect.y))
	hit := ui.Hit(id, ui.Vec{X: bar.w, Y: rowRect.h})
	if hit.Left && !item.Task.Repeats() && v.timelineDrag == nil && len(v.modals) == 0 && v.alert == nil {
		mouseX := ui.MousePos().X
		kind := timelineDragMode(item.Task, mouseX, bar.x, bar.w, from, to)
		double := hit.Double && v.clickRef == ref
		ui.ClearPointerCanceled()
		v.cancelClick()
		v.selected = ref
		v.timelineDrag = &imguiTimelineDrag{
			ref: ref, row: item.Occurrence, kind: kind, pressX: mouseX, pressY: ui.MousePos().Y,
			barX: bar.x, barY: bar.y, barW: bar.w, barH: rowRect.h, dayWidth: dayWidth,
			originalStart: item.Task.Start, originalDeadline: item.Task.Deadline,
			previewStart: item.Task.Start, previewDeadline: item.Task.Deadline, double: double,
		}
	}
	if v.timelineDrag == nil || v.timelineDrag.ref != ref {
		v.handleBoardRow(item.Occurrence, hit)
	}
	color := v.a.state.Color(item.Task.ColorID).RGB
	if v.timelineDrag != nil && v.timelineDrag.ref == ref {
		v.updateTimelineDrag()
		if v.timelineDrag == nil {
			// Window focus loss cancels the gesture; keep drawing the stored bar.
			return
		}
		item.Start, item.End = v.timelineDrag.previewStart, v.timelineDrag.previewDeadline
		if item.Start == "" {
			item.Start = item.End
		}
		if item.End == "" {
			item.End = item.Start
		}
		start, last = item.Start, item.End
		if start < from {
			start = from
		}
		if last > to {
			last = to
		}
		if last < start {
			// Keep the drag active so release can commit the date, but do not
			// paint the stale bar after its preview leaves this page.
			return
		}
		if last >= start {
			bar.x = rowRect.x + float32(start.CalendarTime().Sub(from.CalendarTime())/(24*time.Hour))*dayWidth + 1
			bar.w = max(float32(5), float32(last.CalendarTime().Sub(start.CalendarTime())/(24*time.Hour)+1)*dayWidth-2)
			if item.Start == item.End {
				bar.w = min(float32(12), dayWidth-2)
				bar.x = rowRect.x + float32(start.CalendarTime().Sub(from.CalendarTime())/(24*time.Hour))*dayWidth + (dayWidth-bar.w)/2
			}
		}
		if !v.timelineDrag.moved {
			// Draw the original bar while the pointer is still inside click slop.
			bar.x = x + 1
			bar.w = max(float32(5), width-2)
		}
	}
	fill := color
	if item.Status == tasks.Done {
		fill = blendTimeline(color, ui.ResolvePaint(ui.Panel), .25)
	}
	bar.box(fill, imguiColorEdge(fill, ui.Panel), 4)
	startEndpoint, deadlineEndpoint := timelineEndpointVisibility(item, from, to)
	if startEndpoint {
		imguiBoardRect{bar.x, bar.y + 3, 2, bar.h - 6}.box(ui.Panel, ui.NoColor, 0)
	}
	if deadlineEndpoint {
		imguiBoardRect{bar.x + bar.w - 2, bar.y + 3, 2, bar.h - 6}.box(ui.Panel, ui.NoColor, 0)
	}
	if v.selected == ref {
		bar.inset(-2, -2).box(ui.NoColor, ui.Focus, 5)
	}
	if hit.Hovered || (v.timelineDrag != nil && v.timelineDrag.ref == ref) {
		drag := ""
		if item.Task.Repeats() {
			drag = tr("timeline.repeatHint")
		} else {
			drag = tr("timeline.dragHint")
		}
		ui.Tip(tr("timeline.itemTip", item.Task.Title, item.Start, item.End, statusText(item.Status)) + "\n" + drag)
	}
}

func timelineDragMode(task tasks.Task, mouseX, barX, barWidth float32, from, to tasks.Day) timelineDragKind {
	leftHandle, rightHandle := mouseX <= barX+12, mouseX >= barX+barWidth-12
	validInterval := task.Start != "" && task.Deadline != "" && task.Start <= task.Deadline
	if validInterval && task.Start == task.Deadline && task.Start >= from && task.Deadline <= to {
		if mouseX <= barX+barWidth/2 {
			return timelineResizeStart
		}
		return timelineResizeDeadline
	}
	if leftHandle && validInterval && task.Start >= from {
		return timelineResizeStart
	}
	if rightHandle && validInterval && task.Deadline <= to {
		return timelineResizeDeadline
	}
	return timelineMove
}

func timelineDragOffset(pixels, dayWidth float32) int {
	if dayWidth <= 0 {
		return 0
	}
	return int(pixels/dayWidth + signFloat(pixels)*.5)
}

func blendTimeline(a, b uint32, amount float32) uint32 {
	channel := func(shift uint) uint32 {
		x := float32((a >> shift) & 0xff)
		y := float32((b >> shift) & 0xff)
		return uint32(x + (y-x)*amount + .5)
	}
	return channel(16)<<16 | channel(8)<<8 | channel(0)
}

func (v *imguiView) updateTimelineDrag() {
	drag := v.timelineDrag
	if drag == nil {
		return
	}
	if ui.PointerCanceled() {
		v.timelineDrag = nil
		return
	}
	mouse := ui.MousePos()
	pixels := mouse.X - drag.pressX
	delta := timelineDragOffset(pixels, drag.dayWidth)
	if pixels > ui.MouseClickSlop() || pixels < -ui.MouseClickSlop() ||
		mouse.Y-drag.pressY > ui.MouseClickSlop() || mouse.Y-drag.pressY < -ui.MouseClickSlop() ||
		mouse.X < drag.barX || mouse.X > drag.barX+drag.barW ||
		mouse.Y < drag.barY || mouse.Y > drag.barY+drag.barH {
		drag.clickCanceled = true
	}
	if delta != 0 {
		drag.moved = true
	}
	if !drag.moved {
		return
	}
	drag.delta = delta
	start, deadline := drag.originalStart, drag.originalDeadline
	legacyReversed := start != "" && deadline != "" && deadline < start
	switch drag.kind {
	case timelineMove:
		if start != "" {
			var ok bool
			start, ok = timelineShiftDay(start, drag.delta)
			if !ok {
				return
			}
		}
		if !legacyReversed && deadline != "" {
			var ok bool
			deadline, ok = timelineShiftDay(deadline, drag.delta)
			if !ok {
				return
			}
		}
	case timelineResizeStart:
		base := start
		if base == "" {
			base = deadline
		}
		var ok bool
		start, ok = timelineShiftDay(base, drag.delta)
		if !ok {
			return
		}
		if deadline != "" && start > deadline {
			start = deadline
		}
	case timelineResizeDeadline:
		base := deadline
		if base == "" {
			base = start
		}
		var ok bool
		deadline, ok = timelineShiftDay(base, drag.delta)
		if !ok {
			return
		}
		if start != "" && deadline < start {
			deadline = start
		}
	}
	if legacyReversed {
		// Legacy reversed bounds are drawn at the known start date. Normalize
		// them to a same-day interval after moving so deadline clocks and
		// deadline reminders remain valid instead of being silently discarded.
		deadline = start
	}
	if start != "" && deadline != "" && deadline < start {
		return
	}
	if (drag.originalStart != "" && start == "") || (drag.originalDeadline != "" && deadline == "" && !legacyReversed) {
		return
	}
	drag.previewStart, drag.previewDeadline = start, deadline
}

func timelineShiftDay(day tasks.Day, delta int) (tasks.Day, bool) {
	if day == "" {
		return day, true
	}
	shifted := day.Add(delta)
	return shifted, shifted != ""
}

func signFloat(v float32) float32 {
	if v < 0 {
		return -1
	}
	return 1
}

func (v *imguiView) finishTimelineDrag() {
	drag := v.timelineDrag
	if drag == nil || ui.MouseDown() {
		return
	}
	v.timelineDrag = nil
	if !drag.moved {
		if drag.clickCanceled {
			return
		}
		if drag.double {
			v.perform(drag.ref, v.a.state.Settings.DoubleClick)
		} else {
			v.queueClick(drag.ref)
		}
		return
	}
	start, deadline := drag.previewStart, drag.previewDeadline
	if start == drag.originalStart && deadline == drag.originalDeadline {
		return
	}
	if err := v.update(func(s *tasks.State) error {
		return s.RescheduleTask(drag.ref.TaskID, start, deadline)
	}); err != nil {
		v.warn(trError(err))
		return
	}
	keep := tasks.Ref{TaskID: drag.ref.TaskID, Day: start}
	if start == "" {
		keep.Day = ""
	}
	v.selected = keep
	v.notice(tr("timeline.saved"))
}
