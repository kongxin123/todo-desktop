//go:build cgo

package winui

import (
	"fmt"
	"strings"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

type imguiBoardSeries struct {
	key   imguiBoardKey
	items []tasks.Series
}

const (
	seriesHeaderHeight = 30
	seriesRowHeight    = 50
	seriesGutter       = 16 // Reserve room for the list's vertical scrollbar.
)

func (v *imguiView) boardSeries() *imguiBoardSeries {
	key := imguiBoardKey{v.a.today, v.filter, v.revision}
	if s := v.board.series; s != nil && s.key == key {
		return s
	}
	s := &imguiBoardSeries{key: key, items: v.a.state.SeriesList(key.date, key.filter)}
	v.board.series = s
	return s
}

func (v *imguiView) drawBoardSeries(r imguiBoardRect) int {
	s := v.boardSeries()
	count := len(s.items)
	if r.h >= 43 {
		line := imguiBoardRect{r.x, r.y + 19, r.w, 24}
		line.text(fmt.Sprintf("重复任务   ·   %d 个系列", count), ui.Ink, epFontSize, 0)
		line.text("按系列汇总；点选后可查看、编辑或删除整个系列", ui.MutedInk, epSmallFontSize, 1)
	}
	actionsY := r.y + r.h - epControlHeight
	header := imguiBoardRect{r.x, r.y + 47, r.w, seriesHeaderHeight}
	list := imguiBoardRect{r.x, header.y + header.h, r.w, actionsY - 10 - (header.y + header.h)}
	if list.h > 0 {
		v.drawSeriesHeader(header)
		v.drawSeriesList(list, s.items)
		list.bottomRule(ui.Divider)
	}
	if actionsY >= r.y+43 {
		v.drawSeriesActions(imguiBoardRect{r.x, actionsY, r.w, epControlHeight}, s.items)
	}
	return count
}

// imguiSeriesColumns splits the row width between the series table columns.
// Narrow windows drop the optional columns, keeping the title readable.
type imguiSeriesColumns struct {
	title, rule, next, done, status, gap float32
}

func imguiSeriesColumnsFor(width float32) imguiSeriesColumns {
	const gap = 14
	c := imguiSeriesColumns{gap: gap, status: 74, next: 116, done: 88, rule: 150}
	c.title = width - c.status - c.next - c.done - c.rule - 4*gap
	if c.title < 150 {
		c.title += c.rule + gap
		c.rule = 0
	}
	if c.title < 150 {
		c.title += c.done + gap
		c.done = 0
	}
	if c.title < 120 {
		c.next = 84
		c.title = width - c.status - c.next - 2*gap
	}
	return c
}

func (c imguiSeriesColumns) rects(r imguiBoardRect) (title, rule, next, done, status imguiBoardRect) {
	column := func(width float32) imguiBoardRect {
		rect := imguiBoardRect{r.x, r.y, width, r.h}
		r.x += width + c.gap
		return rect
	}
	title = column(c.title)
	if c.rule > 0 {
		rule = column(c.rule)
	}
	next = column(c.next)
	if c.done > 0 {
		done = column(c.done)
	}
	status = imguiBoardRect{r.x, r.y, c.status, r.h}
	return
}

func (v *imguiView) drawSeriesHeader(r imguiBoardRect) {
	c := imguiSeriesColumnsFor(r.w - seriesGutter)
	title, rule, next, done, status := c.rects(r)
	for _, column := range [...]struct {
		rect  imguiBoardRect
		label string
	}{
		{title, "任务"}, {rule, "重复规则"}, {next, "下次日期"}, {done, "完成情况"}, {status, "状态"},
	} {
		if column.rect.w > 0 {
			column.rect.text(column.label, ui.MutedInk, epFontSize, 0)
		}
	}
	r.bottomRule(ui.Divider)
}

func (v *imguiView) drawSeriesList(r imguiBoardRect, items []tasks.Series) {
	if r.w <= 0 || r.h <= 0 {
		return
	}
	ui.Place(r.start())
	if ui.Child("series-list", r.size(), 0) {
		start := ui.Cursor()
		width := min(r.w-seriesGutter, ui.Available().X)
		columns := imguiSeriesColumnsFor(r.w - seriesGutter)
		if len(items) == 0 {
			r.text("暂无重复任务", ui.MutedInk, epFontSize, .5)
		}
		for y := start.Y + float32(len(items))*seriesRowHeight; y+seriesRowHeight <= r.y+r.h; y += seriesRowHeight {
			imguiBoardRect{start.X, y, width, seriesRowHeight}.bottomRule(ui.Divider)
		}
		for i, item := range items {
			if width <= 0 {
				break
			}
			line := imguiBoardRect{start.X, start.Y + float32(i)*seriesRowHeight, width, seriesRowHeight}
			ui.Place(line.start())
			hit := ui.Hit("series/"+imguiBoardIDs.Replace(item.Task.ID), line.size())
			if v.dragTask.TaskID == "" && v.dragCategory == "" {
				v.handleBoardRow(tasks.Occurrence{Task: item.Task, Day: item.Day, Status: item.Status}, hit)
			}
			if line.y+line.h <= r.y || line.y >= r.y+r.h {
				continue
			}
			v.paintSeriesRow(line, item, hit, columns)
		}
	}
	ui.EndChild()
}

func imguiSeriesRule(t tasks.Task) string {
	label := t.RepeatLabel()
	if t.Repeat.Unit == tasks.Weekly {
		var days []string
		for i, name := range weekLabels {
			if t.Repeat.Weekdays&(1<<i) != 0 {
				days = append(days, name)
			}
		}
		if len(days) == 0 {
			days = append(days, weekLabels[tasks.WeekdayIndex(t.Start.CalendarTime())])
		}
		label += " · 周" + strings.Join(days, "、")
	}
	if t.Clock != "" {
		label = t.Clock + " · " + label
	}
	return label
}

func (v *imguiView) paintSeriesRow(r imguiBoardRect, item tasks.Series, hit ui.HitState, c imguiSeriesColumns) {
	bg := ui.Panel
	switch {
	case v.selected.TaskID == item.Task.ID:
		bg = ui.AccentSoft
	case hit.Hovered:
		bg = ui.HoverFill
	}
	r.box(bg, ui.NoColor, 0)
	title, rule, next, done, status := c.rects(r)
	rgb := v.a.state.Color(item.Task.ColorID).RGB
	// A solid 10px chip centered on the title line, like the day table.
	imguiColorSwatch(imguiBoardRect{title.x, title.y + 9, 10, 10}, rgb, 2)
	imguiBoardRect{title.x + 14, title.y + 4, title.w - 14, 20}.text(item.Task.Title, ui.Ink, epFontSize, 0)
	meta := v.a.state.CategoryName(item.Task.CategoryID)
	if item.Task.Clock != "" {
		meta = item.Task.Clock + " · " + meta
	}
	imguiBoardRect{title.x + 14, title.y + 25, title.w - 14, 18}.text(meta, ui.MutedInk, epSmallFontSize, 0)
	if rule.w > 0 {
		imguiBoardRect{rule.x, rule.y + 4, rule.w, 20}.text(imguiSeriesRule(item.Task), ui.TextColor, epSmallFontSize, 0)
		until := "无限期"
		if item.Task.Repeat.Until != "" {
			until = "至 " + string(item.Task.Repeat.Until)
		}
		imguiBoardRect{rule.x, rule.y + 25, rule.w, 18}.text(until, ui.MutedInk, epSmallFontSize, 0)
	}
	if item.Ended {
		imguiBoardRect{next.x, next.y + 4, next.w, 20}.text("已结束", ui.MutedInk, epFontSize, 0)
		imguiBoardRect{next.x, next.y + 25, next.w, 18}.text(string(item.Day), ui.FaintInk, epSmallFontSize, 0)
	} else {
		imguiBoardRect{next.x, next.y + 4, next.w, 20}.text(string(item.Day), ui.Ink, epFontSize, 0)
		week := "周" + weekLabels[tasks.WeekdayIndex(item.Day.CalendarTime())]
		if item.Day == v.a.today {
			week = "今天"
		}
		imguiBoardRect{next.x, next.y + 25, next.w, 18}.text(week, ui.MutedInk, epSmallFontSize, 0)
	}
	if done.w > 0 {
		imguiBoardRect{done.x, done.y + 4, done.w, 20}.text(fmt.Sprintf("%d 次完成", item.Done), ui.TextColor, epSmallFontSize, 0)
		imguiBoardRect{done.x, done.y + 25, done.w, 18}.text(fmt.Sprintf("%d 条记录", item.History), ui.MutedInk, epSmallFontSize, 0)
	}
	imguiBoardStatusTag(status, item.Status)
	r.bottomRule(ui.Divider)
	if hit.Focused && hit.NavVisible {
		r.inset(2, 2).box(ui.NoColor, ui.Accent, epRadius)
	}
	if hit.Hovered {
		state := "下次 " + string(item.Day)
		if item.Ended {
			state = "已结束 · 最后 " + string(item.Day)
		}
		ui.Tip(fmt.Sprintf("%s\n%s · %s\n%s · 完成 %d 次 / 记录 %d 条",
			item.Task.Title, imguiSeriesRule(item.Task), item.Task.RepeatLabel(), state, item.Done, item.History))
	}
}

func (v *imguiView) seriesSelection(items []tasks.Series) (tasks.Series, bool) {
	if v.selected.TaskID != "" {
		for _, item := range items {
			if item.Task.ID == v.selected.TaskID {
				return item, true
			}
		}
		v.selected = tasks.Ref{}
		v.cancelClick()
	}
	return tasks.Series{}, false
}

func (v *imguiView) drawSeriesActions(r imguiBoardRect, items []tasks.Series) {
	item, ok := v.seriesSelection(items)
	row := tasks.Occurrence{Task: item.Task, Day: item.Day, Status: item.Status}
	type action struct {
		label string
		run   func()
	}
	actions := []action{
		{"查看所选…", func() { v.taskViewer(row) }},
		{"编辑系列…", func() { v.taskEditor(item.Task) }},
		{"设置状态…", func() { v.statusEditor(row) }},
		{"删除系列…", func() { v.deleteTask(row) }},
		{"移到清单…", func() { v.moveTask(row) }},
	}
	if len(item.Task.Subtasks) > 0 {
		actions = append(actions, action{"子任务…", func() { v.subtaskChecklist(row.Ref()) }})
	}
	perRow := len(actions)
	gap := min(12, r.w/float32(3*perRow))
	width := min(100, (r.w-float32(perRow-1)*gap)/float32(perRow))
	ui.Disabled(!ok)
	for i, item := range actions {
		ui.Place(imguiBoardPoint(r.x+float32(i)*(width+gap), r.y))
		if ui.Button(item.label, width, ui.Plain) && ok {
			v.cancelClick()
			item.run()
		}
	}
	ui.EndDisabled()
}
