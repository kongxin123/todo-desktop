package winui

import (
	"syscall"
	"unsafe"
)

var (
	pDialogBox  = user.NewProc("DialogBoxIndirectParamW")
	pEndDialog  = user.NewProc("EndDialog")
	promptEntry = syscall.NewCallback(promptProc)

	// DialogBox synchronously consumes this initializer on the locked UI
	// thread. Pass no Go pointers in the dialog message parameters.
	initPrompt func(hwnd) uintptr
)

func promptProc(h uintptr, m uint32, w, l uintptr) uintptr {
	if m != 0x0110 { // WM_INITDIALOG
		return dialogProc(h, m, w, l)
	}
	start := initPrompt
	initPrompt = nil
	if start == nil {
		pEndDialog.Call(h, ^uintptr(0))
		return 0
	}
	return start(hwnd(h))
}

func (a *app) prompt(owner hwnd, title, body string, confirm bool) bool {
	a.cancelClick()
	a.messageDepth++
	defer func() { a.messageDepth-- }()

	previous := initPrompt
	initPrompt = func(h hwnd) uintptr { return a.buildPrompt(h, owner, title, body, confirm) }
	template := dialogTemplate(title, wsPopup|wsCaption|wsSysMenu|wsClipChildren|0x0080, 1)
	result, _, _ := pDialogBox.Call(instance, uintptr(unsafe.Pointer(&template[0])), uintptr(owner), promptEntry, 0)
	initPrompt = previous
	if int32(result) != -1 {
		return int(result) == idOK
	}
	// If the application cannot allocate a dialog or its controls, keep a
	// legible error and the safe default on a destructive confirmation.
	if confirm {
		return message(owner, title, body, mbYesNo|mbWarning|mbDefaultNo) == idYes
	}
	message(owner, title, body, mbOK|mbWarning)
	return false
}

func (a *app) buildPrompt(h, owner hwnd, title, body string, confirm bool) uintptr {
	d := &dialog{a: a, h: h, modal: true}
	dialogs[h] = d
	d.chrome = a.newWindowChrome(h, title, false, false)
	if d.chrome == nil {
		pEndDialog.Call(uintptr(h), ^uintptr(0))
		return 0
	}

	// Element Plus MessageBox: 420px wide, a 24px WarningFilled icon,
	// a 12px content gap and right-aligned standard action buttons.
	const pad, iconSize, gap, buttonWidth = 16, 24, 12, 80
	const bodyX = pad + iconSize + gap
	p, area := a.px, workArea(owner)
	width := min(420, max(250, area.width()*96/a.dpi-2*pad))
	bodyW := width - bodyX - pad
	bounds := rect{Right: int32(p(bodyW))}
	dc, _, _ := pGetDC.Call(uintptr(h))
	const measureWrap = 0x0010 | 0x0400 | 0x0800 | 0x2000 // DT_WORDBREAK | DT_CALCRECT | DT_NOPREFIX | DT_EDITCONTROL
	if dc != 0 {
		old, _, _ := pSelectObject.Call(dc, a.font)
		pDrawText.Call(dc, uintptr(unsafe.Pointer(utf16(body))), ^uintptr(0), uintptr(unsafe.Pointer(&bounds)), measureWrap)
		pSelectObject.Call(dc, old)
		pReleaseDC.Call(uintptr(h), dc)
	}
	textHeight := (bounds.height()*96+a.dpi-1)/a.dpi + 3
	maxContent := max(iconSize, area.height()*96/a.dpi-epChromeHeight-epControlHeight-4*pad-gap)
	content := min(maxContent, max(iconSize, textHeight))
	buttonsY := content + gap*2

	x, y, w, height := center(owner, p(width), p(epChromeHeight+buttonsY+epControlHeight+pad))
	move(h, x, y, w, height)
	icon := d.place(control(h, "STATIC", "", 0, 0, 0, a.font), pad, gap+(content-iconSize)/2, iconSize, iconSize)
	paintControl(icon, func(dc uintptr, r rect, _ bool) {
		const warning = 0xe6a23c
		fill(dc, r, epWhite, false)
		roundedBox(dc, inset(r, p(1), p(1)), warning, warning, p(12))
		fill(dc, rect{int32(p(11)), int32(p(6)), int32(p(13)), int32(p(13))}, epWhite, false)
		roundedBox(dc, rect{int32(p(11)), int32(p(15)), int32(p(13)), int32(p(17))}, epWhite, epWhite, p(1))
	})
	var label hwnd
	if textHeight > maxContent {
		style := uint32(wsTabStop | wsVScroll | esReadOnly | esMultiline | esAutoVScroll)
		label = d.place(control(h, "EDIT", body, style, 0, 0, a.font), bodyX, gap, bodyW, content)
		subclass(label, a.scrollSkin(label, false, nil))
	} else {
		message := control(h, "STATIC", body, ssNoPrefix|0x2000, 0, 0, a.font) // SS_EDITCONTROL
		label = d.place(message, bodyX, gap+(content-textHeight)/2, bodyW, textHeight)
	}
	var cancel hwnd
	if confirm {
		cancel = d.place(a.newButton(h, idCancel, "取消", false, true, false), width-pad-buttonWidth*2-gap, buttonsY, buttonWidth, epControlHeight)
	}
	ok := d.place(a.newButton(h, idOK, "确定", true, !confirm, false), width-pad-buttonWidth, buttonsY, buttonWidth, epControlHeight)
	if label == 0 || ok == 0 || confirm && cancel == 0 {
		pEndDialog.Call(uintptr(h), ^uintptr(0))
		return 0
	}
	d.onCommand = func(id, code int) {
		if id == idOK && code == 0 {
			pEndDialog.Call(uintptr(h), idOK)
		}
	}
	focus, defaultID := ok, idOK
	if confirm {
		focus, defaultID = cancel, idCancel
	}
	send(h, dmSetDefID, uintptr(defaultID), 0)
	pSetFocus.Call(uintptr(focus))
	return 0 // WM_INITDIALOG: keep the explicit focus.
}
