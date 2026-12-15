package winui

import (
	"unsafe"

	"todo-desktop/internal/tasks"
)

const (
	checklistID          = 201
	checklistTitleHeight = 36
	checklistRowHeight   = 26
	wmHScroll            = 0x0114
)

var (
	pSetScrollInfo = user.NewProc("SetScrollInfo")
	pGetScrollInfo = user.NewProc("GetScrollInfo")
)

type scrollInfo struct {
	Size, Mask   uint32
	Min, Max     int32
	Page         uint32
	Pos, Tracked int32
}

type categoryColumn struct {
	id, name  string
	list      hwnd
	rows      []tasks.Occurrence
	hover     int32
	itemWidth int
}

type categoryBoard struct {
	a                            *app
	h                            hwnd
	columns                      []*categoryColumn
	lists                        map[hwnd]*categoryColumn
	active                       *categoryColumn
	filling, arranging           bool
	width, stride, offset, limit int
}

func (a *app) newCategoryBoard() *categoryBoard {
	// The host scrolls horizontally. Its native list children can each scroll
	// vertically and remain in the main window's keyboard tab order.
	h, err := createWindow(wsExControlParent, wsChild|wsClipChildren|wsClipSiblings|wsHScroll,
		windowClass, "", 0, 0, 1, 1, a.h, checklistID)
	if err != nil {
		return nil
	}
	b := &categoryBoard{a: a, h: h, lists: make(map[hwnd]*categoryColumn)}
	windowProcs[h] = b.message
	subclass(h, a.scrollSkin(h, false, nil))
	return b
}

func (b *categoryBoard) selected() (tasks.Occurrence, bool) {
	if b.active == nil {
		return tasks.Occurrence{}, false
	}
	return listSelection(b.active.list, b.active.rows)
}

// checklistColumnIDs lists the columns shown for 全部分类. Defined categories
// keep their saved order; 未分类 stays last and is always present, so tasks can
// be dragged back to it or created there even when it currently has none.
func checklistColumnIDs(state tasks.State) (ids, names []string) {
	ids, names = make([]string, 0, len(state.Categories)+1), make([]string, 0, len(state.Categories)+1)
	for _, category := range state.Categories {
		ids, names = append(ids, category.ID), append(names, category.Name)
	}
	return append(ids, ""), append(names, tasks.DefaultCategoryName)
}

func (b *categoryBoard) fill(rows []tasks.Occurrence, filter tasks.Filter, keep tasks.Ref) {
	b.filling = true
	b.active = nil
	byCategory := make(map[string][]tasks.Occurrence)
	for _, row := range rows {
		id := row.Task.CategoryID
		byCategory[id] = append(byCategory[id], row)
	}
	previous := make(map[string]*categoryColumn, len(b.columns))
	for _, column := range b.columns {
		previous[column.id] = column
	}
	b.columns = b.columns[:0]
	var keptItem uintptr
	add := func(id, name string) {
		column := previous[id]
		if column == nil {
			column = &categoryColumn{id: id, name: name, hover: -1}
			column.list = b.a.newTaskList(b.h, name, 0, 0x4000, &column.hover) // LVS_NOCOLUMNHEADER
			if column.list == 0 {
				b.a.notice("无法显示分类「" + name + "」，任务数据未修改。")
				return
			}
			col := listColumn{Mask: 0x0002, Width: 1} // LVCF_WIDTH
			sendPtr(column.list, lvmInsertColumn, 0, unsafe.Pointer(&col))
			b.lists[column.list] = column
		} else if column.name != name {
			column.name = name
			setText(column.list, name)
		}
		delete(previous, id)
		b.columns = append(b.columns, column)
		list := column.list
		send(list, wmSetRedraw, 0, 0)
		column.hover, column.rows = -1, column.rows[:0]
		send(list, lvmDeleteAll, 0, 0)
		for _, row := range byCategory[id] {
			item := listItem{Mask: 1, Item: int32(len(column.rows)), Text: utf16(row.Task.Title)}
			pos := sendPtr(list, lvmInsertItem, 0, unsafe.Pointer(&item))
			if int32(pos) >= 0 {
				column.rows = append(column.rows, row)
				if row.Ref() == keep {
					b.active, keptItem = column, pos
					selectListItem(list, pos, lvSelected|lvFocused)
				}
			}
		}
		send(list, wmSetRedraw, 1, 0)
		show(list, len(column.rows) != 0)
		if len(column.rows) != 0 {
			invalid(list) // ListView must also clear the space below a shortened list.
		}
	}
	ids, names := checklistColumnIDs(b.a.state)
	for i, id := range ids {
		if filter.MatchesCategory(id) {
			add(id, names[i])
		}
	}
	for _, column := range previous {
		delete(b.lists, column.list)
		pDestroyWindow.Call(uintptr(column.list))
	}
	// Tab traversal follows the child Z-order, including after a filter reuses
	// one list but recreates the lists that should come before it.
	var after uintptr // HWND_TOP
	for _, column := range b.columns {
		const flags = 0x001b // SWP_NOSIZE | SWP_NOMOVE | SWP_NOREDRAW | SWP_NOACTIVATE
		pSetWindowPos.Call(uintptr(column.list), after, 0, 0, 0, 0, flags)
		after = uintptr(column.list)
	}
	b.layout()
	if b.active != nil {
		b.reveal(b.active)
		send(b.active.list, lvmEnsure, keptItem, 0)
	}
	b.filling = false
	b.a.selectionChanged()
}

func (b *categoryBoard) layout() {
	if b.arranging {
		return
	}
	b.arranging = true
	defer func() { b.arranging = false }()
	p := b.a.px
	viewport := max(1, clientRect(b.h).width())
	gap := p(22)
	slots := max(1, min(4, (viewport+gap)/(p(170)+gap)))
	b.width = (viewport - (slots-1)*gap) / slots
	b.stride = b.width + gap
	content := max(0, len(b.columns)*b.stride-gap)
	b.limit = max(0, content-viewport)
	b.offset = min(b.limit, max(0, b.offset))
	bar := scrollInfo{Mask: 7, Max: int32(max(0, content-1)), Page: uint32(viewport), Pos: int32(b.offset)} // SIF_RANGE | SIF_PAGE | SIF_POS
	bar.Size = uint32(unsafe.Sizeof(bar))
	pSetScrollInfo.Call(uintptr(b.h), 0, uintptr(unsafe.Pointer(&bar)), 1) // SB_HORZ
	top := p(checklistTitleHeight)
	height := max(1, clientRect(b.h).height()-top)
	for i, column := range b.columns {
		if len(column.rows) == 0 {
			continue
		}
		move(column.list, i*b.stride-b.offset, top, b.width, height)
		width := max(1, clientRect(column.list).width())
		if column.itemWidth != width {
			column.itemWidth = width
			send(column.list, lvmWidth, 0, uintptr(width))
		}
	}
	invalidatePaint(b.h)
}

func (b *categoryBoard) scroll(offset int) {
	offset = min(b.limit, max(0, offset))
	if offset != b.offset {
		b.offset = offset
		b.layout()
	}
}

func (b *categoryBoard) reveal(column *categoryColumn) {
	for i, c := range b.columns {
		if c == column {
			left := i * b.stride
			if left < b.offset {
				b.scroll(left)
			} else if right := left + b.width - clientRect(b.h).width(); right > b.offset {
				b.scroll(right)
			}
			return
		}
	}
}

func (b *categoryBoard) message(m uint32, w, l uintptr) (uintptr, bool) {
	switch m {
	case wmSize:
		b.layout()
	case wmPaint, wmPrintClient, wmEraseBackground:
		return interceptPaint(b.h, m, w, l, b.paint)
	case wmHScroll:
		if l != 0 { // Only handle the board's own horizontal scrollbar.
			break
		}
		switch w & 0xffff {
		case 0: // SB_LINELEFT
			b.scroll(b.offset - b.stride)
		case 1: // SB_LINERIGHT
			b.scroll(b.offset + b.stride)
		case 2: // SB_PAGELEFT
			b.scroll(b.offset - clientRect(b.h).width())
		case 3: // SB_PAGERIGHT
			b.scroll(b.offset + clientRect(b.h).width())
		case 4, 5: // SB_THUMBPOSITION, SB_THUMBTRACK
			bar := scrollInfo{Mask: 0x10} // SIF_TRACKPOS, not the truncated high word of WPARAM.
			bar.Size = uint32(unsafe.Sizeof(bar))
			if ok, _, _ := pGetScrollInfo.Call(uintptr(b.h), 0, uintptr(unsafe.Pointer(&bar))); ok != 0 {
				b.scroll(int(bar.Tracked))
			}
		case 6: // SB_LEFT
			b.scroll(0)
		case 7: // SB_RIGHT
			b.scroll(b.limit)
		}
		return 0, true
	case wmMeasureItem:
		if l != 0 {
			item := readNative[measureItem](l)
			if item.Type == odtListView {
				item.Height = uint32(b.a.px(checklistRowHeight))
				writeNative(l, &item)
				return 1, true
			}
		}
	case wmDrawItem:
		if l != 0 {
			item := readNative[drawItem](l)
			if column := b.lists[item.Window]; item.Type == odtListView && column != nil {
				b.paintRow(column, item)
				return 1, true
			}
		}
	case wmNotify:
		if l == 0 || b.filling || b.a.calendar {
			break
		}
		n := readNative[notifyHeader](l)
		if column := b.lists[n.From]; column != nil {
			if n.Code == lvnItemChanged {
				if _, ok := listSelection(column.list, column.rows); ok {
					previous := b.active
					b.active = column
					if previous != nil && previous != column {
						selectListItem(previous.list, ^uintptr(0), 0)
					}
				} else if b.active == column {
					b.active = nil
				}
				b.a.selectionChanged()
			} else {
				b.a.listActivate(column.list, column.rows, n.Code, l)
			}
		}
	}
	return 0, false
}

func (b *categoryBoard) paint(dc uintptr, r rect) {
	fill(dc, r, epWhite, false)
	top, rowHeight := int32(b.a.px(checklistTitleHeight)), int32(b.a.px(checklistRowHeight))
	for i, column := range b.columns {
		left := int32(i*b.stride - b.offset)
		if left >= r.Right {
			break
		}
		right := left + int32(b.width)
		if right <= r.Left {
			continue
		}
		heading := rect{left, 0, right, top}
		paintText(dc, column.name, inset(heading, b.a.px(6), 0), b.a.strongFont, epTextPrimary, textCenter|textMiddle|textEllipsis)
		if len(column.rows) == 0 {
			line := rect{left, top, right, top + rowHeight}
			paintText(dc, "暂无任务", inset(line, b.a.px(8), 0), b.a.small, epTextPlaceholder, textMiddle)
			bottomLine(dc, line, b.a.px(1), epBorderLighter)
		}
	}
}

func (b *categoryBoard) paintRow(column *categoryColumn, item drawItem) {
	if item.ItemID >= uint32(len(column.rows)) {
		return
	}
	row, p := column.rows[item.ItemID], b.a.px
	r := item.Bounds
	r.Left, r.Right = 0, clientRect(column.list).Right
	bg := rowBackground(item, column.hover)
	draw := func(dc uintptr) {
		fill(dc, r, bg, false)
		x, y, size := int32(p(8)), (r.Top+r.Bottom-int32(p(10)))/2, int32(p(10))
		ink := b.a.state.Color(row.Task.ColorID).RGB
		edge := ink
		if edge == epWhite {
			edge = epBorder
		}
		roundedBox(dc, rect{x, y, x + size, y + size}, bg, edge, p(5))
		at := func(dx, dy int) point { return point{x + int32(p(dx)), y + int32(p(dy))} }
		fg := uint32(epTextRegular)
		switch row.Status {
		case tasks.Active:
			dot := rect{x + int32(p(3)), y + int32(p(3)), x + int32(p(7)), y + int32(p(7))}
			roundedBox(dc, dot, epPrimary, epPrimary, p(2))
		case tasks.Done:
			stroke(dc, epTextSecondary, at(2, 5), at(4, 7), at(8, 3))
			fg = epTextSecondary
		case tasks.Canceled:
			stroke(dc, epTextSecondary, at(2, 5), at(8, 5))
			fg = epTextSecondary
		case tasks.Overdue:
			dot := rect{x + int32(p(3)), y + int32(p(3)), x + int32(p(7)), y + int32(p(7))}
			roundedBox(dc, dot, 0xf56c6c, 0xf56c6c, p(2))
		}
		label := rect{x + size + int32(p(7)), r.Top, r.Right - int32(p(8)), r.Bottom}
		if row.Task.Repeats() && row.Day != "" && label.width() >= p(137) {
			date := label
			date.Left = date.Right - int32(p(70))
			paintText(dc, string(row.Day), date, b.a.small, epTextSecondary, textMiddle|textEllipsis)
			label.Right = date.Left - int32(p(6))
		}
		paintText(dc, row.Task.Title, label, b.a.font, fg, textMiddle|textEllipsis)
		bottomLine(dc, r, p(1), epBorderLighter)
		if item.State&(odsFocus|odsNoFocusRect) == odsFocus && visibleFocus(column.list) {
			focusOutline(dc, inset(r, p(2), p(2)))
		}
	}
	if !bufferedPaint(item.DC, r, draw) {
		draw(item.DC)
	}
}
