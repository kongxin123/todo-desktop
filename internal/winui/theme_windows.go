package winui

import (
	"syscall"
	"unsafe"
)

// Visual reference: Element Plus 2.11.8, Theme Chalk (default light theme).
// https://github.com/element-plus/element-plus/tree/2.11.8/packages/theme-chalk/src
// Only native Win32 controls and GDI are used; no web runtime is involved.
const (
	epWhite           = 0xffffff
	epPrimary         = 0x409eff
	epPrimaryLight3   = 0x79bbff
	epPrimaryLight5   = 0xa0cfff
	epPrimaryLight7   = 0xc6e2ff
	epPrimaryLight8   = 0xd9ecff
	epPrimaryLight9   = 0xecf5ff
	epPrimaryDark2    = 0x337ecc
	epTextPrimary     = 0x303133
	epTextRegular     = 0x606266
	epTextSecondary   = 0x909399
	epTextPlaceholder = 0xa8abb2
	epTextDisabled    = 0xc0c4cc
	epBorder          = 0xdcdfe6
	epBorderLight     = 0xe4e7ed
	epBorderLighter   = 0xebeef5
	epFillLight       = 0xf5f7fa

	epRadius        = 4
	epFontSize      = 14
	epSmallFontSize = 12
	epTitleSize     = 18
	epControlHeight = 32
	epSmallHeight   = 24
	epTabsHeight    = 40
	epOptionHeight  = 34
	epTableHeight   = 40 // 23px text line, 8px padding per side, 1px border
	epInputPadding  = 12
	epPagePadding   = 20
)

const (
	wmPaint             = 0x000f
	wmEraseBackground   = 0x0014
	wmSetText           = 0x000c
	wmEnable            = 0x000a
	wmKillFocus         = 0x0008
	wmMeasureItem       = 0x002c
	wmGetDlgCode        = 0x0087
	wmColorEdit         = 0x0133
	wmColorList         = 0x0134
	wmColorDialog       = 0x0136
	wmColorStatic       = 0x0138
	wmMouseMove         = 0x0200
	wmMouseLeave        = 0x02a3
	wmPrint             = 0x0317
	wmPrintClient       = 0x0318
	wmUpdateUIState     = 0x0128
	wmQueryUIState      = 0x0129
	bmGetState          = 0x00f2
	bmSetState          = 0x00f3
	bmSetCheck          = 0x00f1
	bmSetStyle          = 0x00f4
	bmClick             = 0x00f5
	bsTypeMask          = 0x000f
	dlgcDefPushButton   = 0x0010
	dlgcUndefPushButton = 0x0020
	dlgcButton          = 0x2000
	cbItemHeight        = 0x0153
	cbSetSelection      = 0x014e
	cbShowDropdown      = 0x014f
	cbGetDropped        = 0x0157
	odtListBox          = 2
	odtCombo            = 3
	odtButton           = 4
	odtListView         = 102
	odsSelected         = 0x0001
	odsDisabled         = 0x0004
	odsFocus            = 0x0010
	odsNoFocusRect      = 0x0200
	textMiddle          = 0x0024 // DT_SINGLELINE | DT_VCENTER
	textCenter          = 0x0001
	textRight           = 0x0002
	textEllipsis        = 0x8000
)

var (
	pStockObject     = gdi.NewProc("GetStockObject")
	pCreatePen       = gdi.NewProc("CreatePen")
	pRoundRect       = gdi.NewProc("RoundRect")
	pPolyline        = gdi.NewProc("Polyline")
	pSetBkColor      = gdi.NewProc("SetBkColor")
	pBeginPaint      = user.NewProc("BeginPaint")
	pEndPaint        = user.NewProc("EndPaint")
	pTrackMouse      = user.NewProc("TrackMouseEvent")
	pIsWindowEnabled = user.NewProc("IsWindowEnabled")
	pSetWindowPos    = user.NewProc("SetWindowPos")
	pMapWindowPoints = user.NewProc("MapWindowPoints")
	pSetSubclass     = comctl.NewProc("SetWindowSubclass")
	pRemoveSubclass  = comctl.NewProc("RemoveWindowSubclass")
	pDefaultSubclass = comctl.NewProc("DefSubclassProc")
	childProcs       = make(map[hwnd]func(uint32, uintptr, uintptr) (uintptr, bool))
	childEntry       uintptr
)

func init() { childEntry = syscall.NewCallback(childProc) }

func whiteBrush() uintptr {
	brush, _, _ := pStockObject.Call(0) // WHITE_BRUSH
	return brush
}

func enabled(h hwnd) bool {
	on, _, _ := pIsWindowEnabled.Call(uintptr(h))
	return on != 0
}

func focused(h hwnd) bool {
	current, _, _ := pGetFocus.Call()
	return hwnd(current) == h
}

func visibleFocus(h hwnd) bool {
	return focused(h) && send(h, wmQueryUIState, 0, 0)&1 == 0 // UISF_HIDEFOCUS
}

func invalidatePaint(h hwnd) { pInvalidate.Call(uintptr(h), 0, 0) }

// Unhandled messages continue through the native control or window procedure.
func subclass(h hwnd, f func(uint32, uintptr, uintptr) (uintptr, bool)) bool {
	if h == 0 {
		return false
	}
	if ok, _, _ := pSetSubclass.Call(uintptr(h), childEntry, 1, 0); ok == 0 {
		return false
	}
	childProcs[h] = f
	return true
}

func childProc(h uintptr, m uint32, w, l, id, _ uintptr) uintptr {
	if m == wmNCDestroy {
		delete(childProcs, hwnd(h))
		pRemoveSubclass.Call(h, childEntry, id)
	} else if f := childProcs[hwnd(h)]; f != nil {
		if result, handled := f(m, w, l); handled {
			return result
		}
	}
	result, _, _ := pDefaultSubclass.Call(h, uintptr(m), w, l)
	return result
}

func trackLeave(h hwnd) { trackMouseLeave(h, false) }

func trackMouseLeave(h hwnd, nonclient bool) {
	var track struct {
		Size, Flags uint32
		Window      hwnd
		Time        uint32
	}
	track.Size, track.Flags, track.Window = uint32(unsafe.Sizeof(track)), 2, h // TME_LEAVE
	if nonclient {
		track.Flags |= 0x10 // TME_NONCLIENT
	}
	pTrackMouse.Call(uintptr(unsafe.Pointer(&track)))
}

func paintWindow(h hwnd, draw func(uintptr, rect)) {
	var paint struct {
		DC      uintptr
		Erase   int32
		Bounds  rect
		Restore int32
		Update  int32
		Padding [32]byte
	}
	dc, _, _ := pBeginPaint.Call(uintptr(h), uintptr(unsafe.Pointer(&paint)))
	if dc != 0 && paint.Bounds.width() > 0 && paint.Bounds.height() > 0 {
		r := clientRect(h)
		if !bufferedPaint(dc, paint.Bounds, func(buffer uintptr) { draw(buffer, r) }) {
			draw(dc, r)
		}
	}
	pEndPaint.Call(uintptr(h), uintptr(unsafe.Pointer(&paint)))
}

// Compose the dirty rectangle off-screen, then copy it to the paint DC.
// That DC still clips to the actual update region and visible child windows.
func bufferedPaint(dc uintptr, dirty rect, draw func(uintptr)) bool {
	buffer, _, _ := pCompatibleDC.Call(dc)
	if buffer == 0 {
		return false
	}
	defer pDeleteDC.Call(buffer)
	w, h := uintptr(dirty.width()), uintptr(dirty.height())
	bitmap, _, _ := pCompatibleBitmap.Call(dc, w, h)
	if bitmap == 0 {
		return false
	}
	defer pDeleteObject.Call(bitmap)
	old, _, _ := pSelectObject.Call(buffer, bitmap)
	if old == 0 {
		return false
	}
	defer pSelectObject.Call(buffer, old)
	// Keep all painter coordinates relative to the client, not the bitmap.
	x, y := uintptr(dirty.Left), uintptr(dirty.Top)
	if ok, _, _ := pSetWindowOrg.Call(buffer, x, y, 0); ok == 0 {
		return false
	}
	draw(buffer)
	ok, _, _ := pBitBlt.Call(dc, x, y, w, h, buffer, x, y, 0x00cc0020) // SRCCOPY
	return ok != 0
}

func interceptPaint(h hwnd, msg uint32, w, l uintptr, draw func(uintptr, rect)) (uintptr, bool) {
	switch {
	case msg == wmEraseBackground:
		return 1, true // The painter fills the entire update region itself.
	case msg == wmPaint:
		paintWindow(h, draw)
	case msg == wmPrintClient || (msg == wmPrint && l&4 != 0): // PRF_CLIENT
		if w != 0 {
			draw(w, clientRect(h))
		}
	default:
		return 0, false
	}
	return 0, true
}

func inset(r rect, x, y int) rect {
	dx, dy := int32(x), int32(y)
	return rect{r.Left + dx, r.Top + dy, r.Right - dx, r.Bottom - dy}
}

func roundedBox(dc uintptr, r rect, bg, line uint32, radius int) {
	if r.width() <= 0 || r.height() <= 0 {
		return
	}
	brush, _, _ := pSolidBrush.Call(uintptr(colorRef(bg)))
	pen, _, _ := pCreatePen.Call(0, 1, uintptr(colorRef(line)))
	oldBrush, _, _ := pSelectObject.Call(dc, brush)
	oldPen, _, _ := pSelectObject.Call(dc, pen)
	pRoundRect.Call(dc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right), uintptr(r.Bottom), uintptr(2*radius), uintptr(2*radius))
	pSelectObject.Call(dc, oldPen)
	pSelectObject.Call(dc, oldBrush)
	pDeleteObject.Call(pen)
	pDeleteObject.Call(brush)
}

func stroke(dc uintptr, rgb uint32, points ...point) {
	pen, _, _ := pCreatePen.Call(0, 1, uintptr(colorRef(rgb)))
	old, _, _ := pSelectObject.Call(dc, pen)
	pPolyline.Call(dc, uintptr(unsafe.Pointer(&points[0])), uintptr(len(points)))
	pSelectObject.Call(dc, old)
	pDeleteObject.Call(pen)
}

func bottomLine(dc uintptr, r rect, n int, rgb uint32) {
	r.Top = r.Bottom - int32(n)
	fill(dc, r, rgb, false)
}

func focusOutline(dc uintptr, r rect) {
	fill(dc, r, epPrimary, true)
}

func setControlColor(dc uintptr, fg, bg uint32, transparent bool) {
	pSetTextColor.Call(dc, uintptr(colorRef(fg)))
	pSetBkColor.Call(dc, uintptr(colorRef(bg)))
	mode := uintptr(2) // OPAQUE
	if transparent {
		mode = 1
	}
	pSetBkMode.Call(dc, mode)
}

func paintControl(h hwnd, draw func(uintptr, rect, bool)) {
	subclass(h, controlPainter(h, draw))
}

type controlSkin struct {
	input, surface hwnd
	hovered        bool
	draw           func(uintptr, rect, bool)
}

func (s *controlSkin) paint(m uint32, w, l uintptr) (uintptr, bool) {
	return interceptPaint(s.surface, m, w, l, func(dc uintptr, r rect) { s.draw(dc, r, s.hovered) })
}

func (s *controlSkin) inputChanged(m uint32) {
	switch m {
	case wmMouseMove:
		if !s.hovered {
			s.hovered = true
			trackLeave(s.input)
			invalidatePaint(s.surface)
		}
	case wmMouseLeave:
		s.hovered = false
		invalidatePaint(s.surface)
	case wmSize, wmSetText, wmEnable, wmSetFocus, wmKillFocus, wmUpdateUIState, bmSetState, bmSetCheck, cbSetSelection, cbShowDropdown:
		invalidatePaint(s.surface)
	}
}

func controlPainter(h hwnd, draw func(uintptr, rect, bool)) func(uint32, uintptr, uintptr) (uintptr, bool) {
	s := controlSkin{input: h, surface: h, draw: draw}
	return func(m uint32, w, l uintptr) (uintptr, bool) {
		if result, ok := s.paint(m, w, l); ok {
			return result, true
		}
		s.inputChanged(m)
		return 0, false
	}
}

func ownedButton(parent hwnd, id int, label string, f uintptr, defaultPush bool, draw func(hwnd, uintptr, rect, bool)) hwnd {
	// A normal BUTTON can paint directly on input or enable changes, outside
	// WM_PAINT. Owner draw routes those synchronous draws to our painter too.
	h := control(parent, "BUTTON", label, wsTabStop|bsOwnerDraw, 0, id, f)
	paint := controlPainter(h, func(dc uintptr, r rect, hover bool) { draw(h, dc, r, hover) })
	if !subclass(h, func(m uint32, w, l uintptr) (uintptr, bool) {
		switch m {
		case wmGetDlgCode:
			if defaultPush {
				return dlgcButton | dlgcDefPushButton, true
			}
			return dlgcButton | dlgcUndefPushButton, true
		case bmSetStyle:
			// IsDialogMessage changes the default push button as focus moves.
			// Keep that behavior without allowing it to replace BS_OWNERDRAW.
			switch w & bsTypeMask {
			case 0, bsDefault:
				defaultPush = w&bsTypeMask == bsDefault
				if l != 0 {
					invalidatePaint(h)
				}
			}
			return 0, true
		}
		return paint(m, w, l)
	}) {
		pDestroyWindow.Call(uintptr(h))
		return 0
	}
	return h
}

func paintOwnerButton(item drawItem) {
	draw := func(dc uintptr) { send(item.Window, wmPrintClient, dc, 0) }
	if item.Bounds.width() > 0 && item.Bounds.height() > 0 && !bufferedPaint(item.DC, item.Bounds, draw) {
		draw(item.DC)
	}
}

func (a *app) newButton(parent hwnd, id int, label string, primary, defaultPush, small bool) hwnd {
	f := a.font
	if small {
		f = a.small
	}
	return ownedButton(parent, id, label, f, defaultPush, func(h hwnd, dc uintptr, r rect, hover bool) {
		bg, border, fg := uint32(epWhite), uint32(epBorder), uint32(epTextRegular)
		pressed := send(h, bmGetState, 0, 0)&4 != 0 // BST_PUSHED
		if primary {
			bg, border, fg = epPrimary, epPrimary, epWhite
			switch {
			case !enabled(h):
				bg, border = epPrimaryLight5, epPrimaryLight5
			case pressed:
				bg, border = epPrimaryDark2, epPrimaryDark2
			case hover:
				bg, border = epPrimaryLight3, epPrimaryLight3
			}
		} else {
			switch {
			case !enabled(h):
				border, fg = epBorderLight, epTextDisabled
			case pressed:
				bg, border, fg = epPrimaryLight9, epPrimary, epPrimary
			case hover:
				bg, border, fg = epPrimaryLight9, epPrimaryLight7, epPrimary
			}
		}
		fill(dc, r, epWhite, false)
		roundedBox(dc, r, bg, border, a.px(epRadius))
		paintText(dc, text(h), inset(r, a.px(4), 0), f, fg, textMiddle|textCenter|textEllipsis)
		if visibleFocus(h) {
			ring := inset(r, a.px(3), a.px(3))
			if primary {
				fill(dc, ring, epWhite, true)
			} else {
				focusOutline(dc, ring)
			}
		}
	})
}

func inputColors(on, focus, hover bool) (bg uint32, border uint32) {
	switch {
	case !on:
		return epFillLight, epBorderLight
	case focus:
		return epWhite, epPrimary
	case hover:
		return epWhite, epTextDisabled
	default:
		return epWhite, epBorder
	}
}

func (a *app) newCombo(parent hwnd, id int) hwnd {
	// CBS_DROPDOWNLIST | CBS_OWNERDRAWFIXED | CBS_HASSTRINGS
	h := control(parent, "COMBOBOX", "", wsTabStop|wsVScroll|0x0213, 0, id, a.font)
	send(h, cbItemHeight, ^uintptr(0), uintptr(a.px(epControlHeight)-6))
	send(h, cbItemHeight, 0, uintptr(a.px(epOptionHeight)))
	paintControl(h, func(dc uintptr, r rect, hover bool) {
		on, open := enabled(h), send(h, cbGetDropped, 0, 0) != 0
		bg, border := inputColors(on, open || focused(h), hover)
		fg := uint32(epTextRegular)
		if !on {
			fg = epTextPlaceholder
		}
		fill(dc, r, epWhite, false)
		roundedBox(dc, r, bg, border, a.px(epRadius))
		label := r
		label.Left += int32(a.px(epInputPadding))
		label.Right -= int32(a.px(32))
		caption := optionText(h, int32(choice(h)), true)
		paintText(dc, caption, label, a.font, fg, textMiddle|textEllipsis)
		x, y := r.Right-int32(a.px(17)), (r.Top+r.Bottom)/2
		dx, dy := int32(a.px(4)), int32(a.px(2))
		if open {
			dy = -dy
		}
		stroke(dc, epTextPlaceholder, point{x - dx, y - dy}, point{x, y + dy}, point{x + dx, y - dy})
	})
	if popup := comboPopup(h); popup != 0 {
		subclass(popup, a.scrollSkin(popup, true, func(m uint32, w, l uintptr) (uintptr, bool) {
			if m == 0x0018 { // WM_SHOWWINDOW
				invalidatePaint(h) // Repaint the expanded/collapsed arrow.
			}
			return 0, false
		}))
	}
	return h
}

func optionText(h hwnd, idx int32, combo bool) string {
	if idx < 0 {
		return ""
	}
	getText, getLength := uintptr(0x0189), uintptr(0x018a) // LB_GETTEXT, LB_GETTEXTLEN
	if combo {
		getText, getLength = 0x0148, 0x0149 // CB_GETLBTEXT, CB_GETLBTEXTLEN
	}
	length := int32(send(h, getLength, uintptr(idx), 0))
	if length <= 0 {
		return ""
	}
	b := make([]uint16, int(length)+1)
	sendPtr(h, getText, uintptr(idx), unsafe.Pointer(&b[0]))
	return syscall.UTF16ToString(b)
}

type measureItem struct {
	Type, ControlID, ItemID, Width, Height uint32
	Data                                   uintptr
}

func (a *app) measure(address uintptr) bool {
	if address == 0 {
		return false
	}
	item := readNative[measureItem](address)
	switch item.Type {
	case odtCombo, odtListBox:
		item.Height = uint32(a.px(epOptionHeight))
	case odtListView:
		item.Height = uint32(a.px(epTableHeight))
	default:
		return false
	}
	writeNative(address, &item)
	return true
}

func (a *app) paintOption(item drawItem) {
	bg, fg, f := uint32(epWhite), uint32(epTextRegular), a.font
	if item.State&odsSelected != 0 {
		bg, fg, f = epFillLight, epPrimary, a.strongFont
	}
	if item.State&odsDisabled != 0 {
		fg = epTextDisabled
	}
	fill(item.DC, item.Bounds, bg, false)
	label := inset(item.Bounds, a.px(epInputPadding), 0)
	paintText(item.DC, optionText(item.Window, int32(item.ItemID), item.Type == odtCombo), label, f, fg, textMiddle|textEllipsis)
	if item.State&(odsFocus|odsNoFocusRect) == odsFocus {
		focusOutline(item.DC, inset(item.Bounds, 2, 2))
	}
}

func (a *app) newCheck(parent hwnd, id int, label string, on bool) hwnd {
	h := control(parent, "BUTTON", label, wsTabStop|bsAutoCheckBox|wsClipChildren, 0, id, a.font)
	if h == 0 {
		return 0
	}
	setChecked(h, on)
	draw := func(dc uintptr, r rect, hover bool) {
		fill(dc, r, epWhite, false)
		sz, cy := int32(a.px(14)), (r.Top+r.Bottom)/2
		box := rect{r.Left, cy - sz/2, r.Left + sz, cy - sz/2 + sz}
		isChecked := checked(h)
		bg, border, fg := uint32(epWhite), uint32(epBorder), uint32(epTextRegular)
		switch {
		case !enabled(h):
			bg, border, fg = epFillLight, epBorderLight, epTextDisabled
		case isChecked:
			bg, border, fg = epPrimary, epPrimary, epPrimary
		case hover:
			border = epPrimary
		}
		roundedBox(dc, box, bg, border, a.px(2))
		if isChecked {
			ink := uint32(epWhite)
			if !enabled(h) {
				ink = epTextDisabled
			}
			p := func(x, y int) point { return point{box.Left + int32(a.px(x)), box.Top + int32(a.px(y))} }
			stroke(dc, ink, p(4, 7), p(6, 9), p(10, 4))
		}
		r.Left = box.Right + int32(a.px(8))
		paintText(dc, text(h), r, a.font, fg, textMiddle|textEllipsis)
		if visibleFocus(h) {
			focusOutline(dc, inset(r, 0, a.px(2)))
		}
	}

	// BS_OWNERDRAW and BS_AUTOCHECKBOX are mutually exclusive. Clip the
	// native drawing with a disabled child (mouse input goes to its parent),
	// preserving the native checkbox state, keyboard input and MSAA role.
	surface := control(h, "STATIC", "", wsDisabled, 0, 0, 0)
	s := controlSkin{input: h, surface: surface, draw: draw}
	if subclass(surface, s.paint) && subclass(h, func(m uint32, w, l uintptr) (uintptr, bool) {
		switch m {
		case wmSize:
			r := clientRect(h)
			move(surface, 0, 0, r.width(), r.height())
		case wmLButtonUp, wmKeyUp, bmClick:
			invalidatePaint(surface) // Native autocheck state can change on release.
		case wmPrintClient:
			return s.paint(m, w, l)
		}
		s.inputChanged(m)
		return 0, false
	}) {
		return h
	}
	pDestroyWindow.Call(uintptr(surface))
	paintControl(h, draw)
	return h
}
