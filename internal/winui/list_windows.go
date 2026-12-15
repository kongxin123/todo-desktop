package winui

import (
	"unsafe"

	"todo-desktop/internal/tasks"
)

const (
	lvmDeleteAll      = 0x1009
	lvmGetNext        = 0x100c
	lvmGetItemRect    = 0x100e
	lvmEnsure         = 0x1013
	lvmWidth          = 0x101e
	lvmGetHeader      = 0x101f
	lvmItemState      = 0x102b
	lvmExtended       = 0x1036
	lvmSubItemHit     = 0x1039
	lvmInsertItem     = 0x104d
	lvmInsertColumn   = 0x1061
	lvmItemText       = 0x1074
	lvSelected        = 0x0002
	lvFocused         = 0x0001
	nmClick           = -2
	nmDoubleClick     = -3
	nmReturn          = -4
	nmRightClick      = -5
	lvnItemChanged    = -101
	wmRightButtonDown = 0x0204
)

type listColumn struct {
	Mask                           uint32
	Format, Width                  int32
	Text                           *uint16
	TextMax, SubItem, Image, Order int32
	MinWidth, DefaultWidth, Ideal  int32
}

type listItem struct {
	Mask             uint32
	Item, SubItem    int32
	State, StateMask uint32
	Text             *uint16
	TextMax, Image   int32
	Param            uintptr
	Indent, GroupID  int32
	ColumnCount      uint32
	Columns          *uint32
	ColumnFormats    *int32
	Group            int32
}

type listHitInfo struct {
	Point                point
	Flags                uint32
	Item, SubItem, Group int32
}

var columns = [...]string{"任务", "状态"}

func (a *app) initList() {
	a.list = a.newTaskList(a.h, "", 200, 0x8000, &a.hoverRow) // LVS_NOSORTHEADER
	if a.list == 0 {
		return
	}
	for i, name := range columns {
		col := listColumn{Mask: 0x0006, Width: 80, Text: utf16(name)}
		sendPtr(a.list, lvmInsertColumn, uintptr(i), unsafe.Pointer(&col))
	}
	a.header = hwnd(send(a.list, lvmGetHeader, 0, 0))
	a.styleHeader()
}

func (a *app) newTaskList(parent hwnd, name string, id int, style uint32, hover *int32) hwnd {
	// LVS_REPORT | LVS_SINGLESEL | LVS_SHOWSELALWAYS | LVS_OWNERDRAWFIXED.
	list := control(parent, "SysListView32", name, wsTabStop|wsClipSiblings|0x040d|style, 0, id, a.font)
	if list == 0 {
		return 0
	}
	send(list, lvmExtended, 0, 0x10020) // LVS_EX_DOUBLEBUFFER | LVS_EX_FULLROWSELECT
	tracking := false
	subclass(list, a.scrollSkin(list, false, func(m uint32, w, l uintptr) (uintptr, bool) {
		row := *hover
		switch m {
		case wmMouseMove:
			if !tracking {
				tracking = true
				trackLeave(list)
			}
			pt := point{int32(int16(l)), int32(int16(l >> 16))}
			hit := listHitInfo{Point: pt, Item: -1}
			row = int32(sendPtr(list, lvmSubItemHit, 0, unsafe.Pointer(&hit)))
		case wmMouseLeave:
			tracking, row = false, -1
		case wmRightButtonDown:
			a.cancelClick()
		}
		if row != *hover {
			previous := *hover
			*hover = row
			invalidateRow(list, previous)
			invalidateRow(list, row)
		}
		return 0, false
	}))
	return list
}

func invalidateRow(list hwnd, i int32) {
	if i < 0 {
		return
	}
	var r rect // Left = LVIR_BOUNDS
	if sendPtr(list, lvmGetItemRect, uintptr(i), unsafe.Pointer(&r)) != 0 {
		r.Left, r.Right = 0, clientRect(list).Right
		pInvalidate.Call(uintptr(list), uintptr(unsafe.Pointer(&r)), 0)
	}
}

func (a *app) headerCell(i int) rect {
	var r rect
	sendPtr(a.header, 0x1207, uintptr(i), unsafe.Pointer(&r)) // HDM_GETITEMRECT
	return r
}

func (a *app) styleHeader() {
	paint := func(dc uintptr, r rect) {
		fill(dc, r, epWhite, false)
		for i, name := range columns {
			if cell := a.headerCell(i); cell.width() > a.px(16) {
				paintText(dc, name, inset(cell, a.px(epInputPadding), 0), a.strongFont, epTextSecondary, textMiddle|textEllipsis)
			}
		}
		bottomLine(dc, r, a.px(1), epBorderLighter)
	}
	subclass(a.header, func(m uint32, w, l uintptr) (uintptr, bool) {
		if result, ok := interceptPaint(a.header, m, w, l, paint); ok {
			return result, true
		}
		if m == 0x1205 && l != 0 { // HDM_LAYOUT
			result, _, _ := pDefaultSubclass.Call(uintptr(a.header), uintptr(m), w, l)
			if result != 0 {
				layout := readNative[struct{ Bounds, Position uintptr }](l)
				type windowPos struct {
					Window, After       uintptr
					X, Y, Width, Height int32
					Flags               uint32
				}
				pos := readNative[windowPos](layout.Position)
				bounds := readNative[rect](layout.Bounds)
				bounds.Top += int32(a.px(epTableHeight)) - pos.Height
				pos.Height = int32(a.px(epTableHeight))
				writeNative(layout.Position, &pos)
				writeNative(layout.Bounds, &bounds)
			}
			return result, true
		}
		return 0, false
	})
}

func (a *app) dayTaskMeta(t tasks.Task) string {
	label := a.categoryText(t.CategoryID)
	if clock := t.Clock; clock != "" {
		if t.Reminder.Enabled {
			clock += " ⏰"
		}
		label = clock + " · " + label
	}
	if t.Repeats() {
		label += " · " + repeatText(t)
	}
	return label
}

func (a *app) paintRow(item drawItem) {
	if item.ItemID >= uint32(len(a.rows)) {
		return
	}
	row := a.rows[item.ItemID]
	bg := rowBackground(item, a.hoverRow)
	r := item.Bounds
	r.Left, r.Right = 0, clientRect(a.list).Right
	draw := func(dc uintptr) {
		fill(dc, r, bg, false)
		var origin point
		pMapWindowPoints.Call(uintptr(a.header), uintptr(a.list), uintptr(unsafe.Pointer(&origin)), 1)
		p := a.px
		cell := func(i int) rect {
			column := a.headerCell(i)
			return inset(rect{column.Left + origin.X, r.Top, column.Right + origin.X, r.Bottom}, p(epInputPadding), 0)
		}
		title := cell(0)
		meta := title
		title.Top += int32(p(2))
		title.Bottom = title.Top + int32(p(19))
		meta.Top, meta.Bottom = title.Bottom-1, meta.Bottom-int32(p(2))
		size := int32(p(8))
		y := (title.Top + title.Bottom - size) / 2
		roundedBox(dc, rect{title.Left, y, title.Left + size, y + size}, a.state.Color(row.Task.ColorID).RGB, epBorder, p(2))
		title.Left += size + int32(p(6))
		meta.Left = title.Left
		paintText(dc, row.Task.Title, title, a.font, epTextPrimary, textMiddle|textEllipsis)
		paintText(dc, a.dayTaskMeta(row.Task), meta, a.small, epTextSecondary, textMiddle|textEllipsis)
		a.paintStatusTag(dc, cell(1), row.Status, row.Status.Label())
		bottomLine(dc, r, a.px(1), epBorderLighter)
		if item.State&(odsFocus|odsNoFocusRect) == odsFocus && visibleFocus(a.list) {
			focusOutline(dc, inset(r, a.px(2), a.px(2)))
		}
	}
	if !bufferedPaint(item.DC, r, draw) {
		draw(item.DC)
	}
}

func (a *app) paintStatusTag(dc uintptr, cell rect, status tasks.Status, label string) {
	// ElTag light variant: info, primary, success and danger.
	fg, bg, border := uint32(0x909399), uint32(0xf4f4f5), uint32(0xe9e9eb)
	switch status {
	case tasks.Active:
		fg, bg, border = epPrimary, epPrimaryLight9, epPrimaryLight8
	case tasks.Done:
		fg, bg, border = 0x67c23a, 0xf0f9eb, 0xe1f3d8
	case tasks.Canceled, tasks.Overdue:
		fg, bg, border = 0xf56c6c, 0xfef0f0, 0xfde2e2
	}
	size := a.px(epSmallHeight)
	top := (cell.Top + cell.Bottom - int32(size)) / 2
	r := rect{cell.Left, top, min(cell.Right, cell.Left+int32(a.px(18+len([]rune(label))*epSmallFontSize))), top + int32(size)}
	roundedBox(dc, r, bg, border, a.px(epRadius))
	paintText(dc, label, r, a.small, fg, textMiddle|textCenter)
}

func (a *app) fillList(keep tasks.Ref) {
	a.filling, a.hoverRow = true, -1
	send(a.list, wmSetRedraw, 0, 0)
	send(a.list, lvmDeleteAll, 0, 0)
	for i, row := range a.rows {
		item := listItem{Mask: 1, Item: int32(i), Text: utf16(row.Task.Title)}
		pos := sendPtr(a.list, lvmInsertItem, 0, unsafe.Pointer(&item))
		if int32(pos) < 0 {
			continue
		}
		status := listItem{SubItem: 1, Text: utf16(row.Status.Label())}
		sendPtr(a.list, lvmItemText, pos, unsafe.Pointer(&status))
		if row.Ref() == keep {
			item := listItem{State: lvSelected | lvFocused, StateMask: lvSelected | lvFocused}
			sendPtr(a.list, lvmItemState, pos, unsafe.Pointer(&item))
			send(a.list, lvmEnsure, pos, 0)
		}
	}
	send(a.list, wmSetRedraw, 1, 0)
	invalid(a.list)
	a.filling = false
	a.selectionChanged()
}

func (a *app) listWidths(width int) {
	status := a.px(78)
	title := max(a.px(50), width-status-a.px(19)) // Leave room for the vertical scrollbar.
	send(a.list, lvmWidth, 0, uintptr(title))
	send(a.list, lvmWidth, 1, uintptr(status))
}

func rowBackground(item drawItem, hover int32) uint32 {
	if item.State&odsSelected != 0 {
		return epPrimaryLight9
	}
	if int32(item.ItemID) == hover {
		return epFillLight
	}
	return epWhite
}

func selectListItem(list hwnd, index uintptr, state uint32) {
	item := listItem{State: state, StateMask: lvSelected | lvFocused}
	sendPtr(list, lvmItemState, index, unsafe.Pointer(&item))
}

func listSelection(list hwnd, rows []tasks.Occurrence) (tasks.Occurrence, bool) {
	row := int32(send(list, lvmGetNext, ^uintptr(0), lvSelected))
	if row < 0 || int(row) >= len(rows) {
		return tasks.Occurrence{}, false
	}
	return rows[row], true
}

func (a *app) selected() (tasks.Occurrence, bool) {
	if a.calendar {
		return listSelection(a.list, a.rows)
	}
	return a.board.selected()
}

func (a *app) listNotice(code int32, l uintptr) {
	if a.filling || !a.calendar {
		return
	}
	if code == lvnItemChanged {
		a.selectionChanged()
		return
	}
	a.listActivate(a.list, a.rows, code, l)
}

func (a *app) listActivate(list hwnd, rows []tasks.Occurrence, code int32, l uintptr) {
	if a.dialog != nil || a.alert != nil || a.messageDepth != 0 {
		return
	}
	if code == nmReturn {
		a.cancelClick()
		if row, ok := listSelection(list, rows); ok {
			a.perform(row.Ref(), tasks.EditTask)
		}
		return
	}
	if code != nmClick && code != nmDoubleClick && code != nmRightClick {
		return
	}
	activate := readNative[itemActivate](l)
	hit := listHitInfo{Point: activate.Action, Item: -1}
	i := int32(sendPtr(list, lvmSubItemHit, 0, unsafe.Pointer(&hit)))
	if i < 0 {
		i = activate.Item
	}
	a.cancelClick()
	if i < 0 || int(i) >= len(rows) {
		return
	}
	ref := rows[i].Ref()
	switch code {
	case nmRightClick:
		a.perform(ref, a.state.Settings.RightClick)
		return
	case nmDoubleClick:
		a.perform(ref, a.state.Settings.DoubleClick)
		return
	}
	if a.state.Settings.SingleClick == tasks.NoAction {
		return
	}
	// A single action must not run if a double click follows. Use a new ID
	// because a WM_TIMER for a killed timer may still be in the message queue.
	a.clickSequence++
	delay, _, _ := pDoubleClickTime.Call()
	if timer, _, _ := pSetTimer.Call(uintptr(a.h), a.clickSequence, delay+25, 0); timer != 0 {
		a.clickTimer, a.clicked = timer, ref
	}
}

func (a *app) cancelClick() {
	if a.clickTimer != 0 {
		pKillTimer.Call(uintptr(a.h), a.clickTimer)
		a.clickTimer, a.clicked = 0, tasks.Ref{}
	}
}
