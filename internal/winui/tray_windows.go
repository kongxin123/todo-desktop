package winui

import (
	"syscall"
	unicodeUTF16 "unicode/utf16"
	"unsafe"
)

const (
	wmTrayIcon = 0x8002 // WM_APP + 2
	trayIconID = 1

	nimAdd        = 0
	nimModify     = 1
	nimDelete     = 2
	nimSetFocus   = 3
	nimSetVersion = 4
	nifMessage    = 0x01
	nifIcon       = 0x02
	nifTip        = 0x04
	nifInfo       = 0x10
	nifShowTip    = 0x80
	niifWarning   = 0x02
	niifNoSound   = 0x10 // The reminder alert already rings; don't ring twice.
	ninSelect     = 0x0400
	ninKeySelect  = 0x0401
	// NIN_BALLOONUSERCLICK is WM_USER + 5. Windows shows these balloons as
	// notifications in the notification center on Windows 10 and 11.
	ninBalloonUserClick = 0x0405
	wmContextMenu       = 0x007b
	wmRButtonUp         = 0x0205

	trayOpen = 1
	trayExit = 2
)

var (
	shell               = syscall.NewLazyDLL("shell32.dll")
	pNotifyIcon         = shell.NewProc("Shell_NotifyIconW")
	pRegisterMessage    = user.NewProc("RegisterWindowMessageW")
	pCreatePopupMenu    = user.NewProc("CreatePopupMenu")
	pDestroyMenu        = user.NewProc("DestroyMenu")
	pAppendMenu         = user.NewProc("AppendMenuW")
	pSetMenuDefaultItem = user.NewProc("SetMenuDefaultItem")
	pTrackPopupMenu     = user.NewProc("TrackPopupMenu")
	pGetCursorPos       = user.NewProc("GetCursorPos")
	pLastActivePopup    = user.NewProc("GetLastActivePopup")
)

// NOTIFYICONDATAW, including the unused balloon and GUID fields so the Shell
// sees the native structure size on both 32-bit and 64-bit Windows.
type notifyIconData struct {
	Size                uint32
	Window              hwnd
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, StateMask    uint32
	Info                [256]uint16
	Version             uint32
	InfoTitle           [64]uint16
	InfoFlags           uint32
	GUID                [16]byte
	BalloonIcon         uintptr
}

type trayIcon struct {
	taskbarCreated  uint32
	added, version4 bool
	unavailable     bool
}

func (a *app) initTray() {
	m, _, _ := pRegisterMessage.Call(uintptr(unsafe.Pointer(utf16("TaskbarCreated"))))
	a.tray.taskbarCreated = uint32(m)
	a.restoreTray()
}

func (a *app) restoreTray() {
	if !a.addTray() {
		a.tray.unavailable = true
		a.notice(tr("tray.unavailable"))
		if !visible(a.h) {
			// Don't strand a hidden window if Explorer can't recreate its icon.
			pShow.Call(uintptr(a.h), 8) // SW_SHOWNA
		}
	}
}

func (a *app) trayData() notifyIconData {
	return notifyIconData{Size: uint32(unsafe.Sizeof(notifyIconData{})), Window: a.h, ID: trayIconID}
}

func (a *app) addTray() bool {
	if a.tray.added {
		return true
	}
	data := a.trayData()
	data.Flags, data.Callback = nifMessage|nifIcon|nifTip|nifShowTip, wmTrayIcon
	data.Icon = loadAppIcon()
	if data.Icon == 0 {
		return false
	}
	copy(data.Tip[:], toastText(tr("app.name"), len(data.Tip)))
	if ok, _, _ := pNotifyIcon.Call(nimAdd, uintptr(unsafe.Pointer(&data))); ok == 0 {
		return false
	}
	a.tray.added = true
	data.Version = 4 // NOTIFYICON_VERSION_4
	ok, _, _ := pNotifyIcon.Call(nimSetVersion, uintptr(unsafe.Pointer(&data)))
	a.tray.version4 = ok != 0
	if a.tray.unavailable {
		a.tray.unavailable = false
		a.notice(tr("tray.ready"))
	}
	return true
}

// toastText converts s to UTF-16 for a NOTIFYICONDATAW text field, keeping the
// last slot for the terminator and not splitting a surrogate pair.
func toastText(s string, size int) []uint16 {
	wide := unicodeUTF16.Encode([]rune(s))
	limit := size - 1
	if len(wide) > limit {
		wide = wide[:limit]
		if unicodeUTF16.IsSurrogate(rune(wide[len(wide)-1])) && wide[len(wide)-1] >= 0xD800 && wide[len(wide)-1] <= 0xDBFF {
			wide = wide[:len(wide)-1]
		}
	}
	return wide
}

// showToast posts a Windows notification through the tray icon, so it appears
// in the notification center. It returns false when the tray is unavailable;
// the in-app alert is still shown in that case.
func (a *app) showToast(title, body string) bool {
	if a.h == 0 || !a.addTray() {
		return false
	}
	data := a.trayData()
	data.Flags, data.InfoFlags = nifInfo, niifWarning|niifNoSound
	copy(data.InfoTitle[:], toastText(title, len(data.InfoTitle)))
	copy(data.Info[:], toastText(body, len(data.Info)))
	ok, _, _ := pNotifyIcon.Call(nimModify, uintptr(unsafe.Pointer(&data)))
	return ok != 0
}

func (a *app) updateTrayLabel() {
	if a.tray.added {
		data := a.trayData()
		data.Flags = nifTip | nifShowTip
		copy(data.Tip[:], toastText(tr("app.name"), len(data.Tip)))
		pNotifyIcon.Call(nimModify, uintptr(unsafe.Pointer(&data)))
	}
}

func (a *app) removeTray() {
	if a.tray.added {
		data := a.trayData()
		pNotifyIcon.Call(nimDelete, uintptr(unsafe.Pointer(&data)))
		a.tray.added, a.tray.version4 = false, false
	}
}

func (a *app) trayCallback(w, l uintptr) {
	if !a.tray.added {
		return
	}
	if a.tray.version4 {
		if uint16(l>>16) != trayIconID {
			return
		}
		switch uint16(l) {
		case ninSelect, ninKeySelect, wmLButtonUp, ninBalloonUserClick:
			a.activate()
		case wmContextMenu:
			a.trayMenu(point{int32(int16(w)), int32(int16(w >> 16))})
		}
		return
	}
	if w != trayIconID {
		return
	}
	switch l {
	case wmLButtonUp, ninBalloonUserClick:
		a.activate()
	case wmRButtonUp:
		var cursor point
		if ok, _, _ := pGetCursorPos.Call(uintptr(unsafe.Pointer(&cursor))); ok != 0 {
			a.trayMenu(cursor)
		}
	}
}

func (a *app) activeWindow() hwnd {
	h := a.h
	if a.imgui != nil && a.imgui.alert != nil {
		h = a.imgui.alert.h
	}
	if a.messageDepth > 0 {
		if popup, _, _ := pLastActivePopup.Call(uintptr(h)); visible(hwnd(popup)) {
			h = hwnd(popup)
		}
	}
	return h
}

func (a *app) activate() {
	if minimized(a.h) {
		pShow.Call(uintptr(a.h), 9) // SW_RESTORE
	} else if !visible(a.h) {
		show(a.h, true)
	}
	pSetForeground.Call(uintptr(a.activeWindow()))
}

func (a *app) canClose() bool {
	return a.messageDepth == 0 && a.imgui.alert == nil && len(a.imgui.modals) == 0
}

func (a *app) trayMenu(anchor point) {
	if a.messageDepth > 0 {
		return
	}
	menu, _, _ := pCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer pDestroyMenu.Call(menu)
	pAppendMenu.Call(menu, 0, trayOpen, uintptr(unsafe.Pointer(utf16(tr("tray.open", tr("app.name"))))))
	pAppendMenu.Call(menu, 0x0800, 0, 0) // MF_SEPARATOR
	var exitFlags uintptr
	if !a.canClose() {
		exitFlags = 1 // MF_GRAYED: keep edits and unacknowledged reminders open
	}
	pAppendMenu.Call(menu, exitFlags, trayExit, uintptr(unsafe.Pointer(utf16(tr("tray.exit")))))
	pSetMenuDefaultItem.Call(menu, trayOpen, 0)

	owner := uintptr(a.activeWindow())
	pSetForeground.Call(owner)
	a.messageDepth++
	const flags = 0x0100 | 0x0080 | 0x0002 // TPM_RETURNCMD | TPM_NONOTIFY | TPM_RIGHTBUTTON
	picked, _, _ := pTrackPopupMenu.Call(menu, flags, uintptr(anchor.X), uintptr(anchor.Y), 0, owner, 0)
	a.messageDepth--
	pPostMessage.Call(owner, 0, 0, 0) // WM_NULL, so subsequent menus dismiss correctly
	switch picked {
	case trayOpen:
		a.activate()
	case trayExit:
		if a.canClose() {
			pDestroyWindow.Call(uintptr(a.h))
		}
	case 0:
		data := a.trayData()
		pNotifyIcon.Call(nimSetFocus, uintptr(unsafe.Pointer(&data)))
	}
}
