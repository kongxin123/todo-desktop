package winui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"todo-desktop/internal/tasks"
)

const firstDayID = 1000

var weekLabels = [...]string{"一", "二", "三", "四", "五", "六", "日"}

type calendarDay struct {
	date    tasks.Day
	total   int
	preview []tasks.Occurrence
	mark    tasks.DayMark
}

func (a *app) layoutCalendar(body rect) {
	p := a.px
	gap := p(18)
	width := body.width()
	sideWidth := min(p(324), max(min(p(232), width/3), width/4))
	sideX := int(body.Right) - sideWidth
	a.calendarCard = body
	a.calendarCard.Right = int32(sideX - gap)
	card := a.calendarCard
	left, top, right, bottom := int(card.Left), int(card.Top), int(card.Right), int(card.Bottom)
	move(a.month, left+p(12), top+p(11), p(147), p(23))
	buttonWidth, buttonGap := p(48), p(8)
	for i, id := range [...]int{cmdPrevious, cmdToday, cmdNext} {
		x := right - p(12) - (3-i)*buttonWidth - (2-i)*buttonGap
		move(a.buttons[id], x, top+p(6), buttonWidth, p(epSmallHeight))
	}
	headerBottom := top + p(37)
	a.calendarRule = rect{card.Left + 1, int32(headerBottom), card.Right - 1, int32(headerBottom + p(1))}
	gridX, gridY := left+p(8), headerBottom+p(25)
	gridWidth := right - p(8) - gridX
	gridHeight := max(6, bottom-p(8)-gridY)
	for i, h := range a.weekdays {
		x := gridX + gridWidth*i/7
		move(h, x, headerBottom+p(5), gridX+gridWidth*(i+1)/7-x, p(19))
	}
	for i, h := range a.dayCells {
		row, col := i/7, i%7
		x, y := gridX+gridWidth*col/7, gridY+gridHeight*row/6
		move(h, x, y, gridX+gridWidth*(col+1)/7-x, gridY+gridHeight*(row+1)/6-y)
	}

	// Keep the day list next to the calendar so even short screens can use
	// the entire available height for the month. The action buttons wrap.
	actionH, actionGap := p(epControlHeight), p(8)
	actionsY := bottom - 2*actionH - actionGap
	for i, id := range [...]int{cmdView, cmdEdit, cmdStatus, cmdDelete} {
		w := (sideWidth - actionGap) / 2
		move(a.buttons[id], sideX+(i%2)*(w+actionGap), actionsY+(i/2)*(actionH+actionGap), w, actionH)
	}
	listY, listBottom := top+p(42), actionsY-p(9)
	listHeight := max(1, listBottom-listY)
	move(a.heading, sideX, top+p(9), sideWidth, p(24))
	move(a.list, sideX, listY, sideWidth, listHeight)
	a.listWidths(sideWidth)
	emptyY := listY + p(epTableHeight) + max(0, (listHeight-p(epTableHeight+20))/2)
	move(a.empty, sideX+(sideWidth-p(136))/2, emptyY, p(136), p(20))
	a.tableRule = rect{int32(sideX), int32(listBottom), body.Right, int32(listBottom + p(1))}
}

func (a *app) refreshMonth(f tasks.Filter) []tasks.Occurrence {
	date := a.day.CalendarTime()
	first := date.AddDate(0, 0, 1-date.Day())
	start := first.AddDate(0, 0, -tasks.WeekdayIndex(first))
	var days [42]tasks.Day
	var from, to tasks.Day
	for i := range days {
		d := tasks.DayOf(start.AddDate(0, 0, i))
		days[i] = d
		if d != "" {
			if from == "" {
				from = d
			}
			to = d
		}
	}
	byDay := a.state.OnDates(from, to, f, time.Now())
	setText(a.month, fmt.Sprintf("%d 年 %d 月", date.Year(), date.Month()))
	enable(a.buttons[cmdPrevious], tasks.DayOf(first.AddDate(0, -1, 0)) != "")
	enable(a.buttons[cmdNext], tasks.DayOf(first.AddDate(0, 1, 0)) != "")
	for i, day := range days {
		rows := byDay[day]
		cell := calendarDay{date: day, total: len(rows), preview: rows, mark: a.holidays.Mark(day)}
		if len(f.Statuses) == 0 {
			// Occurrences are sorted with unfinished tasks first. Finished or
			// canceled tasks remain in the full day list, not the default preview.
			for j, row := range rows {
				if row.Status.Closed() {
					cell.preview = rows[:j]
					break
				}
			}
		}
		a.gridDays[i] = cell
		enable(a.dayCells[i], day != "")
		setText(a.dayCells[i], cell.description())
		invalidatePaint(a.dayCells[i])
	}
	return byDay[a.day]
}

func (d calendarDay) description() string {
	if d.date == "" {
		return ""
	}
	// The owner-painted button still has a meaningful native accessibility name.
	var label strings.Builder
	fmt.Fprintf(&label, "%s，%d 项任务", d.date, d.total)
	for _, row := range d.preview[:min(3, len(d.preview))] {
		label.WriteString("，")
		label.WriteString(row.Task.Title)
	}
	return label.String()
}

func (a *app) paintDay(i int, h hwnd, dc uintptr, r rect, hover bool) {
	d, p := a.gridDays[i], a.px
	bg, fg := uint32(epWhite), uint32(epTextPrimary)
	if d.date != "" && (d.date == a.day || hover) {
		bg = epPrimaryLight9
	}
	fill(dc, r, bg, false)
	line := int32(p(1))
	bottomLine(dc, r, int(line), epBorderLighter)
	fill(dc, rect{r.Right - line, r.Top, r.Right, r.Bottom}, epBorderLighter, false)
	if i%7 == 0 {
		fill(dc, rect{r.Left, r.Top, r.Left + line, r.Bottom}, epBorderLighter, false)
	}
	if i < 7 {
		fill(dc, rect{r.Left, r.Top, r.Right, r.Top + line}, epBorderLighter, false)
	}
	if d.date == "" {
		return
	}
	date := d.date.CalendarTime()
	switch {
	case d.date == a.today:
		fg = epPrimaryDark2
	case date.Month() != a.day.CalendarTime().Month():
		fg = epTextPlaceholder
	}
	left, right := r.Left+int32(p(8)), r.Right-int32(p(8))
	heading := rect{left, r.Top + int32(p(3)), right, r.Top + int32(p(20))}
	dayNumber := heading
	dayNumber.Right = min(right, left+int32(p(24)))
	paintText(dc, fmt.Sprint(date.Day()), dayNumber, a.strongFont, fg, textMiddle)
	barHeight, gap := p(15), p(2)
	pitch := barHeight + gap
	room := int(r.Bottom-heading.Bottom) - p(2)
	// The last bar needs no trailing gap.
	shown := min(len(d.preview), max(0, (room+gap)/pitch))
	var summary string
	if more := len(d.preview) - shown; more > 0 {
		summary = fmt.Sprintf("+%d", more)
	} else if len(d.preview) == 0 && d.total > 0 {
		summary = fmt.Sprintf("%d 项", d.total)
	}
	if summary != "" {
		heading.Left = dayNumber.Right + int32(p(3))
		paintText(dc, summary, heading, a.small, epTextSecondary, textRight|textMiddle|textEllipsis)
	}
	for i, row := range d.preview[:shown] {
		top := heading.Bottom + int32(i*pitch)
		bar := rect{left, top, right, top + int32(barHeight)}
		rgb := a.state.Color(row.Task.ColorID).RGB
		ink, edge := calendarBarColors(rgb)
		roundedBox(dc, bar, rgb, edge, p(epRadius))
		paintText(dc, row.Task.Title, inset(bar, p(4), 0), a.small, ink, textMiddle|textEllipsis)
	}
	if visibleFocus(h) {
		focusOutline(dc, inset(r, p(2), p(2)))
	}
}

func calendarBarColors(rgb uint32) (ink, edge uint32) {
	linear := func(channel uint32) float64 {
		s := float64(channel&0xff) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	luminance := 0.2126*linear(rgb>>16) + 0.7152*linear(rgb>>8) + 0.0722*linear(rgb)
	ink, edge = epWhite, rgb
	// Pick the higher WCAG contrast of black and white for any saved RGB.
	if l := luminance + 0.05; l*l >= 1.05*0.05 {
		ink = 0x000000
	}
	if luminance >= 0.8 {
		// Keep an almost-white bar distinct from the cell without changing its fill.
		edge = epBorder
	}
	return
}
