package winui

import "unsafe"

const (
	wmNCPaint      = 0x0085
	wmNCMouseMove  = 0x00a0
	wmNCMouseLeave = 0x02a2
	wmVScroll      = 0x0115
	htHScroll      = 6
	htVScroll      = 7
)

var (
	pScrollBarInfo = user.NewProc("GetScrollBarInfo")
	pGetWindowDC   = user.NewProc("GetWindowDC")
	pComboBoxInfo  = user.NewProc("GetComboBoxInfo")
)

type scrollBarInfo struct {
	Size                             uint32
	Bounds                           rect
	Line, ThumbTop, ThumbEnd, unused int32
	State                            [6]uint32
}

func nativeScrollBar(h hwnd, vertical bool, window rect) (scrollBarInfo, bool) {
	objectID := -6 // OBJID_HSCROLL
	if vertical {
		objectID = -5 // OBJID_VSCROLL
	}
	bar := scrollBarInfo{Size: uint32(unsafe.Sizeof(scrollBarInfo{}))}
	ok, _, _ := pScrollBarInfo.Call(uintptr(h), uintptr(objectID), uintptr(unsafe.Pointer(&bar)))
	if ok == 0 || bar.State[0]&0x18000 != 0 { // STATE_SYSTEM_INVISIBLE | STATE_SYSTEM_OFFSCREEN
		return bar, false
	}
	bar.Bounds.Left -= window.Left
	bar.Bounds.Right -= window.Left
	bar.Bounds.Top -= window.Top
	bar.Bounds.Bottom -= window.Top
	return bar, bar.Bounds.width() > 0 && bar.Bounds.height() > 0
}

func (a *app) paintScrollBar(dc uintptr, bar scrollBarInfo, vertical, hot bool) {
	r := bar.Bounds
	p := a.px
	thumb := r
	if vertical {
		thumb.Right -= int32(p(2))
		thumb.Left = max(r.Left, thumb.Right-int32(p(6)))
		thumb.Top, thumb.Bottom = r.Top+bar.ThumbTop, min(r.Bottom, r.Top+bar.ThumbEnd)
	} else {
		thumb.Bottom -= int32(p(2))
		thumb.Top = max(r.Top, thumb.Bottom-int32(p(6)))
		thumb.Left, thumb.Right = r.Left+bar.ThumbTop, min(r.Right, r.Left+bar.ThumbEnd)
	}
	// Theme Chalk ElScrollbar: text-color-secondary at .3/.5 opacity over
	// the white surface, 6px wide with 2px inset; no painted track or arrows.
	ink := uint32(0xdedfe0)
	if hot || bar.State[3]&8 != 0 { // STATE_SYSTEM_PRESSED
		ink = 0xc8c9cc
	}
	draw := func(target uintptr) {
		fill(target, r, epWhite, false)
		if bar.ThumbTop >= 0 && bar.State[3]&0x18001 == 0 {
			roundedBox(target, thumb, ink, ink, p(epRadius))
		}
	}
	if !bufferedPaint(dc, r, draw) {
		draw(dc)
	}
}

// Keep the native scroll range, hit testing, wheel, keyboard and thumb drag.
// Only the nonclient ink is replaced; the host and each native control still
// lays out and scrolls its own content.
func (a *app) scrollSkin(h hwnd, popup bool, next func(uint32, uintptr, uintptr) (uintptr, bool)) func(uint32, uintptr, uintptr) (uintptr, bool) {
	var hot uintptr
	paint := func(dc uintptr) {
		window := windowRect(h)
		v, hasV := nativeScrollBar(h, true, window)
		x, hasX := nativeScrollBar(h, false, window)
		if hasV {
			a.paintScrollBar(dc, v, true, hot == htVScroll)
		}
		if hasX {
			a.paintScrollBar(dc, x, false, hot == htHScroll)
		}
		if hasV && hasX {
			fill(dc, rect{v.Bounds.Left, x.Bounds.Top, v.Bounds.Right, x.Bounds.Bottom}, epWhite, false)
		}
		if popup {
			fill(dc, rect{Right: int32(window.width()), Bottom: int32(window.height())}, epBorderLight, true)
		}
	}
	paintWindowFrame := func() {
		if visible(h) {
			if dc, _, _ := pGetWindowDC.Call(uintptr(h)); dc != 0 {
				paint(dc)
				pReleaseDC.Call(uintptr(h), dc)
			}
		}
	}
	return func(m uint32, w, l uintptr) (result uintptr, handled bool) {
		if m == wmNCPaint {
			paintWindowFrame()
			return 0, true
		}
		if next != nil {
			result, handled = next(m, w, l)
		}
		var repaint bool
		switch m {
		case wmNCMouseMove:
			if w != htVScroll && w != htHScroll {
				hot = 0
			} else if hot != w {
				hot = w
				trackMouseLeave(h, true)
			}
			repaint = true
		case wmNCMouseLeave:
			hot = 0
			repaint = true
		case wmPaint, wmHScroll, wmVScroll, wmKeyDown, wmSetFocus, wmKillFocus,
			0x020a, 0x020e, // WM_MOUSEWHEEL, WM_MOUSEHWHEEL
			0x00a1, 0x00a2, // WM_NCLBUTTONDOWN, WM_NCLBUTTONUP
			0x1014: // LVM_SCROLL
			repaint = true
		case wmPrint:
			if w != 0 && l&2 != 0 { // PRF_NONCLIENT
				if !handled {
					result, _, _ = pDefaultSubclass.Call(uintptr(h), uintptr(m), w, l&^2)
				}
				paint(w)
				return result, true
			}
		}
		if !repaint {
			return result, handled
		}
		if !handled {
			result, _, _ = pDefaultSubclass.Call(uintptr(h), uintptr(m), w, l)
		}
		paintWindowFrame()
		return result, true
	}
}

func comboPopup(h hwnd) hwnd {
	var info struct {
		Size              uint32
		Item, Button      rect
		ButtonState       uint32
		Combo, Edit, List hwnd
	}
	info.Size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := pComboBoxInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&info))); ok == 0 {
		return 0
	}
	return info.List
}
