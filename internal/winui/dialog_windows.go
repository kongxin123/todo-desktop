package winui

import (
	"syscall"
	"unsafe"
)

type fieldFrame struct {
	window hwnd
	bounds rect
	hover  bool
}

type dialog struct {
	a         *app
	h, owner  hwnd
	chrome    *windowChrome
	focusBack hwnd
	forced    bool
	modal     bool
	hints     map[hwnd]bool
	fields    []*fieldFrame
	onCommand func(id, code int)
}

var (
	dialogs     = make(map[hwnd]*dialog)
	dialogEntry = syscall.NewCallback(dialogProc)
	pGetFocus   = user.NewProc("GetFocus")
)

func dialogProc(h uintptr, m uint32, w, l uintptr) uintptr {
	d := dialogs[hwnd(h)]
	if d == nil {
		return 0
	}
	switch m {
	case wmPaint, wmPrintClient:
		interceptPaint(d.h, m, w, l, d.paintFields)
		return 1
	case wmColorDialog, wmColorEdit, wmColorStatic, wmColorList:
		return d.controlColor(m, w, hwnd(l))
	case wmMeasureItem:
		if d.a.measure(l) {
			return 1
		}
	case wmDrawItem:
		if l != 0 {
			item := readNative[drawItem](l)
			if item.Type == odtButton {
				paintOwnerButton(item)
				return 1
			}
			if item.Type == odtCombo || item.Type == odtListBox {
				d.a.paintOption(item)
				return 1
			}
		}
	case wmCommand:
		if !enabled(d.h) {
			return 1
		}
		id, code := int(w&0xffff), int(w>>16&0xffff)
		if id == idCancel {
			if !d.forced {
				d.close()
			}
		} else if d.onCommand != nil {
			d.onCommand(id, code)
		}
		return 1
	case wmClose:
		if !d.forced && enabled(d.h) {
			d.close()
		}
		return 1
	case wmNCDestroy:
		delete(dialogs, d.h)
	}
	return 0
}

func dialogTemplate(title string, style, ex uint32) []uint16 {
	// Packed 18-byte DLGTEMPLATE header followed by the menu, class and title.
	template := []uint16{uint16(style), uint16(style >> 16), uint16(ex), uint16(ex >> 16), 0, 0, 0, 0, 0, 0, 0}
	caption, _ := syscall.UTF16FromString(title)
	return append(template, caption...)
}

func (a *app) openDialog(title string, w, h int, forced bool) *dialog {
	owner := a.h
	if forced && a.dialog != nil {
		owner = a.dialog.h
	}
	nativeOwner := owner
	style, ex := uint32(wsPopup|wsCaption|wsClipChildren|0x0080), uint32(0x00000001) // DS_MODALFRAME, WS_EX_DLGMODALFRAME
	if forced {
		ex |= wsExTopMost
		if minimized(owner) || !visible(owner) {
			// A reminder must appear by itself if the main window is minimized
			// or hidden in the tray, without showing the main window.
			nativeOwner = 0
		}
	} else {
		style |= wsSysMenu
	}
	template := dialogTemplate(title, style, ex)
	focus, _, _ := pGetFocus.Call()
	handle, _, _ := pCreateDialog.Call(instance, uintptr(unsafe.Pointer(&template[0])), uintptr(nativeOwner), dialogEntry, 0)
	if handle == 0 {
		if forced {
			a.notice("无法打开强制提醒窗口，将在稍后重试")
		} else {
			a.warn(owner, "无法打开 Windows 对话框")
		}
		return nil
	}
	d := &dialog{a: a, h: hwnd(handle), owner: owner, focusBack: hwnd(focus), forced: forced, hints: make(map[hwnd]bool)}
	dialogs[d.h] = d
	d.chrome = a.newWindowChrome(d.h, title, false, forced)
	if d.chrome == nil {
		pDestroyWindow.Call(handle)
		if forced {
			a.notice("无法打开强制提醒窗口，将在稍后重试")
		} else {
			a.warn(owner, "无法创建对话框标题栏")
		}
		return nil
	}
	if forced {
		a.alert = d
	} else {
		a.dialog = d
	}
	x, y, width, height := center(owner, a.px(w), a.px(h+epChromeHeight))
	move(d.h, x, y, width, height)
	return d
}

func (d *dialog) show(focus hwnd, defaultID int) {
	if defaultID != 0 {
		send(d.h, dmSetDefID, uintptr(defaultID), 0)
	}
	enable(d.owner, false)
	show(d.h, true)
	pSetForeground.Call(uintptr(d.h))
	if focus != 0 {
		pSetFocus.Call(uintptr(focus))
	}
}

func (d *dialog) close() {
	if d.modal {
		pEndDialog.Call(uintptr(d.h), idCancel)
		return
	}
	if d.forced {
		d.a.alert = nil
	} else {
		d.a.dialog = nil
	}
	enable(d.owner, true)
	pDestroyWindow.Call(uintptr(d.h))
	if visible(d.owner) && !minimized(d.owner) {
		pSetForeground.Call(uintptr(d.owner))
		if child, _, _ := pIsChild.Call(uintptr(d.owner), uintptr(d.focusBack)); child != 0 {
			pSetFocus.Call(uintptr(d.focusBack))
		}
	}
}

func (d *dialog) place(h hwnd, x, y, w, height int) hwnd {
	p := d.a.px
	move(h, p(x), p(y+epChromeHeight), p(w), p(height))
	return h
}

func (d *dialog) label(s string, x, y, w, height int) hwnd {
	return d.place(control(d.h, "STATIC", s, ssNoPrefix, 0, 0, d.a.font), x, y, w, height)
}

func (d *dialog) heading(s string, x, y, w, height int) hwnd {
	return d.place(control(d.h, "STATIC", s, ssNoPrefix, 0, 0, d.a.strongFont), x, y, w, height)
}

func (d *dialog) hint(s string, x, y, w, height int) hwnd {
	h := d.place(control(d.h, "STATIC", s, ssNoPrefix, 0, 0, d.a.small), x, y, w, height)
	d.hints[h] = true
	return h
}

func (d *dialog) button(id int, s string, x, y, w int) hwnd {
	return d.place(d.a.newButton(d.h, id, s, id == idOK, id == idOK, false), x, y, w, epControlHeight)
}

func (d *dialog) check(id int, s string, x, y, w int, on bool) hwnd {
	return d.place(d.a.newCheck(d.h, id, s, on), x, y, w, 26)
}

func (d *dialog) edit(id int, s string, x, y, w, height int, style uint32, limit int) hwnd {
	if style&esMultiline == 0 {
		height = epControlHeight
	}
	const paddingY = 6
	h := d.place(control(d.h, "EDIT", s, wsTabStop|style, 0, id, d.a.font), x+epInputPadding, y+paddingY, w-2*epInputPadding, height-2*paddingY)
	d.frame(h, x, y, w, height, style&wsVScroll != 0)
	send(h, 0x00c5, uintptr(limit), 0) // EM_SETLIMITTEXT, in UTF-16 code units
	return h
}

func (d *dialog) choices(id int, labels []string, selected, x, y, w int) hwnd {
	h := d.place(d.a.newCombo(d.h, id), x, y, w, 206)
	setChoices(h, labels, selected)
	return h
}

func (d *dialog) optionsList(id, x, y, w, height int) hwnd {
	// LBS_NOTIFY | LBS_OWNERDRAWFIXED | LBS_HASSTRINGS | LBS_NOINTEGRALHEIGHT
	h := d.place(control(d.h, "LISTBOX", "", wsVScroll|wsTabStop|0x0151, 0, id, d.a.font), x+1, y+1, w-2, height-2)
	d.frame(h, x, y, w, height, true)
	return h
}

func (d *dialog) frame(h hwnd, x, y, w, height int, scroll bool) {
	p := d.a.px
	y += epChromeHeight
	f := &fieldFrame{window: h, bounds: rect{int32(p(x)), int32(p(y)), int32(p(x + w)), int32(p(y + height))}}
	d.fields = append(d.fields, f)
	hook := func(m uint32, w, l uintptr) (uintptr, bool) {
		switch m {
		case wmMouseMove:
			if !f.hover {
				f.hover = true
				trackLeave(h)
				invalidatePaint(d.h)
			}
		case wmMouseLeave:
			f.hover = false
			invalidatePaint(d.h)
		case wmSetFocus, wmKillFocus, wmEnable:
			invalidatePaint(d.h)
		}
		return 0, false
	}
	if scroll {
		hook = d.a.scrollSkin(h, false, hook)
	}
	subclass(h, hook)
}

func (d *dialog) paintFields(dc uintptr, r rect) {
	fill(dc, r, epWhite, false)
	d.chrome.paint(dc, r)
	for _, f := range d.fields {
		bg, line := inputColors(enabled(f.window), focused(f.window), f.hover)
		roundedBox(dc, f.bounds, bg, line, d.a.px(epRadius))
	}
}

func (d *dialog) controlColor(msg uint32, dc uintptr, h hwnd) uintptr {
	if msg == wmColorStatic && !enabled(h) {
		for _, f := range d.fields {
			if f.window == h {
				setControlColor(dc, epTextPlaceholder, epFillLight, false)
				return d.a.disabledBrush
			}
		}
	}
	fg := uint32(epTextRegular)
	if d.hints[h] {
		fg = epTextSecondary
	}
	setControlColor(dc, fg, epWhite, msg == wmColorStatic)
	return whiteBrush()
}
