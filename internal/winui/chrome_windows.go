package winui

import "unsafe"

// Element Plus Dialog header: 16px padding, an 18px title and a 48px
// close target with a 16px icon. The main window uses the same header.
const (
	epChromeHeight  = 56
	epChromePadding = 16
	epChromeButton  = 48
)

const (
	frameClose = iota
	frameMaximize
	frameMinimize
)

const (
	firstFrameButton = 900
	wmNCCalcSize     = 0x0083
	wmNCHitTest      = 0x0084
	wmSysCommand     = 0x0112
	scMinimize       = 0xf020
	scMaximize       = 0xf030
	scRestore        = 0xf120

	htClient      = 1
	htCaption     = 2
	htLeft        = 10
	htRight       = 11
	htTop         = 12
	htTopLeft     = 13
	htTopRight    = 14
	htBottom      = 15
	htBottomLeft  = 16
	htBottomRight = 17
)

var (
	pIsZoomed    = user.NewProc("IsZoomed")
	pMonitorRect = user.NewProc("MonitorFromRect")
)

type windowChrome struct {
	a              *app
	h              hwnd
	title          string
	resizable      bool
	zoomed         bool
	edgeX          int32
	edgeY          int32
	buttons        []hwnd
	captionTargets int // ImGui client-side title buttons
}

func (a *app) newWindowChrome(h hwnd, title string, resizable, forced bool) *windowChrome {
	c := &windowChrome{a: a, h: h, title: title, resizable: resizable}
	if resizable {
		x, _, _ := pMetrics.Call(32)       // SM_CXSIZEFRAME
		y, _, _ := pMetrics.Call(33)       // SM_CYSIZEFRAME
		padding, _, _ := pMetrics.Call(92) // SM_CXPADDEDBORDER
		c.edgeX, c.edgeY = int32(x+padding), int32(y+padding)
	}
	if !subclass(h, c.message) {
		return nil
	}
	if !forced {
		labels := []string{"关闭", "最大化", "最小化"}
		if !resizable {
			labels = labels[:1]
		}
		for i, label := range labels {
			button := ownedButton(h, firstFrameButton+i, label, a.font, false, func(b hwnd, dc uintptr, r rect, hover bool) {
				c.paintButton(dc, r, i, b, hover)
			})
			if button == 0 {
				return nil
			}
			c.buttons = append(c.buttons, button)
		}
	}
	// Keep the native window styles, system menu and caption commands. Ask
	// Windows to recalculate the client area without drawing its own caption.
	const frameChanged = 0x0037 // SWP_FRAMECHANGED | NOACTIVATE | NOZORDER | NOMOVE | NOSIZE
	if ok, _, _ := pSetWindowPos.Call(uintptr(h), 0, 0, 0, 0, 0, frameChanged); ok == 0 {
		return nil
	}
	c.layout()
	return c
}

func (c *windowChrome) maximized() bool {
	on, _, _ := pIsZoomed.Call(uintptr(c.h))
	return on != 0
}

func (c *windowChrome) layout() {
	if len(c.buttons) == 0 || minimized(c.h) {
		return
	}
	w, size := clientRect(c.h).width(), c.a.px(epChromeButton)
	for i, button := range c.buttons {
		move(button, w-(i+1)*size, 0, size, size)
	}
	if atMax := c.resizable && c.maximized(); atMax != c.zoomed {
		c.zoomed = atMax
		label := "最大化"
		if atMax {
			label = "还原"
		}
		setText(c.buttons[frameMaximize], label)
	}
}

func (c *windowChrome) message(m uint32, w, l uintptr) (uintptr, bool) {
	switch m {
	case wmNCCalcSize:
		if c.resizable && c.maximized() && l != 0 {
			// Maximized frame bounds extend beyond the monitor work area. Keep
			// the client and its buttons inside it (and clear of the taskbar).
			mon, _, _ := pMonitorRect.Call(l, 2) // MONITOR_DEFAULTTONEAREST
			area, bounds := monitorWorkArea(mon), readNative[rect](l)
			bounds.Left, bounds.Top = max(bounds.Left, area.Left), max(bounds.Top, area.Top)
			bounds.Right, bounds.Bottom = min(bounds.Right, area.Right), min(bounds.Bottom, area.Bottom)
			writeNative(l, &bounds)
		}
		return 0, true
	case wmNCHitTest:
		return c.hitTest(l), true
	case wmEraseBackground:
		// Both the main window and dialogs paint their own backgrounds.
		return 1, true
	case wmSize:
		c.layout()
	case wmCommand:
		i := int(w&0xffff) - firstFrameButton
		if i < 0 || i >= len(c.buttons) || w>>16&0xffff != 0 || hwnd(l) != c.buttons[i] {
			break
		}
		if enabled(c.h) {
			switch i {
			case frameClose:
				send(c.h, wmClose, 0, 0)
			case frameMinimize:
				send(c.h, wmSysCommand, scMinimize, 0)
			case frameMaximize:
				command := uintptr(scMaximize)
				if c.maximized() {
					command = scRestore
				}
				send(c.h, wmSysCommand, command, 0)
			}
		}
		return 0, true
	}
	return 0, false
}

func (c *windowChrome) hitTest(l uintptr) uintptr {
	// The packed screen coordinates can be negative on a secondary monitor.
	pt := point{int32(int16(l)), int32(int16(l >> 16))}
	if c.resizable && !c.maximized() {
		r := windowRect(c.h)
		left, right := pt.X < r.Left+c.edgeX, pt.X >= r.Right-c.edgeX
		top, bottom := pt.Y < r.Top+c.edgeY, pt.Y >= r.Bottom-c.edgeY
		switch {
		case top && left:
			return htTopLeft
		case top && right:
			return htTopRight
		case bottom && left:
			return htBottomLeft
		case bottom && right:
			return htBottomRight
		case left:
			return htLeft
		case right:
			return htRight
		case top:
			return htTop
		case bottom:
			return htBottom
		}
	}
	pMapWindowPoints.Call(0, uintptr(c.h), uintptr(unsafe.Pointer(&pt)), 1)
	if pt.Y >= 0 && pt.Y < int32(c.a.px(epChromeHeight)) {
		buttonLeft := clientRect(c.h).Right - int32(max(c.captionTargets, len(c.buttons))*c.a.px(epChromeButton))
		if pt.X < buttonLeft || pt.Y >= int32(c.a.px(epChromeButton)) {
			return htCaption
		}
	}
	return htClient
}

func (c *windowChrome) paint(dc uintptr, r rect) {
	if c == nil {
		return
	}
	p := c.a.px
	r.Bottom = min(r.Bottom, int32(p(epChromeHeight)))
	r.Left += int32(p(epChromePadding))
	r.Right -= int32(len(c.buttons)*p(epChromeButton) + p(epChromePadding))
	paintText(dc, c.title, r, c.a.titleFont, epTextPrimary, textMiddle|textEllipsis)
}

func (c *windowChrome) paintButton(dc uintptr, r rect, i int, h hwnd, hover bool) {
	focus := visibleFocus(h)
	fg := uint32(epTextSecondary)
	if hover || focus {
		fg = epPrimary
	}
	fill(dc, r, epWhite, false)
	cx, cy := (r.Left+r.Right)/2, (r.Top+r.Bottom)/2
	p := c.a.px
	at := func(x, y int) point { return point{cx + int32(p(x+8)-p(8)), cy + int32(p(y+8)-p(8))} }
	switch {
	case i == frameClose:
		stroke(dc, fg, at(-5, -5), at(5, 5))
		stroke(dc, fg, at(5, -5), at(-5, 5))
	case i == frameMinimize:
		stroke(dc, fg, at(-6, 0), at(6, 0))
	case c.zoomed:
		// Restore: overlapping window outlines.
		stroke(dc, fg, at(-2, -4), at(-2, -6), at(6, -6), at(6, 2), at(4, 2))
		stroke(dc, fg, at(-5, -3), at(3, -3), at(3, 5), at(-5, 5), at(-5, -3))
	default:
		// Element Plus FullScreen icon's four corners.
		stroke(dc, fg, at(-6, -2), at(-6, -6), at(-2, -6))
		stroke(dc, fg, at(2, -6), at(6, -6), at(6, -2))
		stroke(dc, fg, at(6, 2), at(6, 6), at(2, 6))
		stroke(dc, fg, at(-2, 6), at(-6, 6), at(-6, 2))
	}
	if focus {
		focusOutline(dc, inset(r, c.a.px(5), c.a.px(5)))
	}
}
