// Package winui builds the desktop interface from native Win32 controls.
package winui

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

type hwnd uintptr

type point struct{ X, Y int32 }
type rect struct{ Left, Top, Right, Bottom int32 }

func (r rect) width() int  { return int(r.Right - r.Left) }
func (r rect) height() int { return int(r.Bottom - r.Top) }

type winMessage struct {
	Window         hwnd
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Point          point
	Private        uint32
}

type minMaxInfo struct{ Reserved, MaxSize, MaxPosition, MinTrack, MaxTrack point }

type drawItem struct {
	Type, ControlID, ItemID, Action, State uint32
	Window                                 hwnd
	DC                                     uintptr
	Bounds                                 rect
	Data                                   uintptr
}

type notifyHeader struct {
	From hwnd
	ID   uintptr
	Code int32
}

type itemActivate struct {
	Header                      notifyHeader
	Item, SubItem               int32
	NewState, OldState, Changed uint32
	Action                      point
	ItemData                    uintptr
	Keys                        uint32
}

const (
	wmDestroy         = 0x0002
	wmSize            = 0x0005
	wmSetFocus        = 0x0007
	wmSetRedraw       = 0x000b
	wmClose           = 0x0010
	wmGetMinMax       = 0x0024
	wmDrawItem        = 0x002b
	wmNotify          = 0x004e
	wmSetFont         = 0x0030
	wmNCDestroy       = 0x0082
	wmKeyDown         = 0x0100
	wmKeyUp           = 0x0101
	wmCommand         = 0x0111
	wmTimer           = 0x0113
	wmLButtonUp       = 0x0202
	dmSetDefID        = 0x0401
	wsOverlapped      = 0x00cf0000
	wsCaption         = 0x00c00000
	wsSysMenu         = 0x00080000
	wsPopup           = 0x80000000
	wsChild           = 0x40000000
	wsVisible         = 0x10000000
	wsDisabled        = 0x08000000
	wsTabStop         = 0x00010000
	wsHScroll         = 0x00100000
	wsVScroll         = 0x00200000
	wsClipChildren    = 0x02000000
	wsClipSiblings    = 0x04000000
	wsExClientEdge    = 0x00000200
	wsExTopMost       = 0x00000008
	wsExControlParent = 0x00010000
	bsDefault         = 0x0001
	bsAutoCheckBox    = 0x0003
	bsOwnerDraw       = 0x000b
	ssCenter          = 0x0001
	ssNoPrefix        = 0x0080
	esAutoHScroll     = 0x0080
	esMultiline       = 0x0004
	esAutoVScroll     = 0x0040
	esWantReturn      = 0x1000
	esPassword        = 0x0020
	idOK              = 1
	idCancel          = 2
	mbOK              = 0x0000
	mbYesNo           = 0x0004
	mbWarning         = 0x0030
	mbInfo            = 0x0040
	mbDefaultNo       = 0x0100
	idYes             = 6
)

var (
	user   = syscall.NewLazyDLL("user32.dll")
	gdi    = syscall.NewLazyDLL("gdi32.dll")
	kernel = syscall.NewLazyDLL("kernel32.dll")
	comctl = syscall.NewLazyDLL("comctl32.dll")
	ntdll  = syscall.NewLazyDLL("ntdll.dll")

	pModule           = kernel.NewProc("GetModuleHandleW")
	pMoveMemory       = ntdll.NewProc("RtlMoveMemory")
	pRegisterClass    = user.NewProc("RegisterClassExW")
	pDefWindowProc    = user.NewProc("DefWindowProcW")
	pCreateWindow     = user.NewProc("CreateWindowExW")
	pDestroyWindow    = user.NewProc("DestroyWindow")
	pCreateDialog     = user.NewProc("CreateDialogIndirectParamW")
	pIsDialogMessage  = user.NewProc("IsDialogMessageW")
	pWindowRect       = user.NewProc("GetWindowRect")
	pClientRect       = user.NewProc("GetClientRect")
	pMonitor          = user.NewProc("MonitorFromWindow")
	pMonitorInfo      = user.NewProc("GetMonitorInfoW")
	pMetrics          = user.NewProc("GetSystemMetrics")
	pShow             = user.NewProc("ShowWindow")
	pEnable           = user.NewProc("EnableWindow")
	pIsIconic         = user.NewProc("IsIconic")
	pIsVisible        = user.NewProc("IsWindowVisible")
	pSetForeground    = user.NewProc("SetForegroundWindow")
	pSetFocus         = user.NewProc("SetFocus")
	pNextTab          = user.NewProc("GetNextDlgTabItem")
	pGetKeyState      = user.NewProc("GetKeyState")
	pIsChild          = user.NewProc("IsChild")
	pInvalidate       = user.NewProc("InvalidateRect")
	pUpdateWindow     = user.NewProc("UpdateWindow")
	pSend             = user.NewProc("SendMessageW")
	pGetMessage       = user.NewProc("GetMessageW")
	pTranslateMessage = user.NewProc("TranslateMessage")
	pDispatchMessage  = user.NewProc("DispatchMessageW")
	pPostQuit         = user.NewProc("PostQuitMessage")
	pGetWindowText    = user.NewProc("GetWindowTextW")
	pGetTextLength    = user.NewProc("GetWindowTextLengthW")
	pSetWindowText    = user.NewProc("SetWindowTextW")
	pSetTimer         = user.NewProc("SetTimer")
	pKillTimer        = user.NewProc("KillTimer")
	pDoubleClickTime  = user.NewProc("GetDoubleClickTime")
	pLoadCursor       = user.NewProc("LoadCursorW")
	pLoadIcon         = user.NewProc("LoadIconW")
	pMessageBox       = user.NewProc("MessageBoxW")
	pMessageBeep      = user.NewProc("MessageBeep")
	pSetDPIAware      = user.NewProc("SetProcessDPIAware")
	pGetDPI           = user.NewProc("GetDpiForSystem")
	pInitControls     = comctl.NewProc("InitCommonControlsEx")
	pImageListCreate  = comctl.NewProc("ImageList_Create")
	pImageListAdd     = comctl.NewProc("ImageList_AddMasked")
	pImageListDestroy = comctl.NewProc("ImageList_Destroy")
	pGetDC            = user.NewProc("GetDC")
	pReleaseDC        = user.NewProc("ReleaseDC")
	pFillRect         = user.NewProc("FillRect")
	pFrameRect        = user.NewProc("FrameRect")
	pDrawText         = user.NewProc("DrawTextW")
	pCreateFont       = gdi.NewProc("CreateFontW")
	pDeleteObject     = gdi.NewProc("DeleteObject")
	pSelectObject     = gdi.NewProc("SelectObject")
	pSetBkMode        = gdi.NewProc("SetBkMode")
	pSetTextColor     = gdi.NewProc("SetTextColor")
	pSolidBrush       = gdi.NewProc("CreateSolidBrush")
	pCompatibleDC     = gdi.NewProc("CreateCompatibleDC")
	pCompatibleBitmap = gdi.NewProc("CreateCompatibleBitmap")
	pDeleteDC         = gdi.NewProc("DeleteDC")
	pSetWindowOrg     = gdi.NewProc("SetWindowOrgEx")
	pBitBlt           = gdi.NewProc("BitBlt")
)

const windowClass = "GoTaskCalendar.SingleInstance.Main"
const reminderWindowClass = windowClass + ".Reminder"

var (
	instance    uintptr
	windowProcs = make(map[hwnd]func(uint32, uintptr, uintptr) (uintptr, bool))
	windowEntry = syscall.NewCallback(wndProc)
)

func Init() error {
	// The controls are loaded by name. Do not search the working directory
	// or the executable's directory for a replacement system DLL.
	const loadLibrarySearchSystem32 = 0x00000800
	if ok, _, err := kernel.NewProc("SetDefaultDllDirectories").Call(loadLibrarySearchSystem32); ok == 0 {
		return fmt.Errorf("无法设置系统 DLL 搜索目录：%w", err)
	}
	pSetDPIAware.Call()
	instance, _, _ = pModule.Call(0)
	controls := [2]uint32{8, 0x0001} // ICC_LISTVIEW_CLASSES
	if ok, _, err := pInitControls.Call(uintptr(unsafe.Pointer(&controls[0]))); ok == 0 {
		return fmt.Errorf("初始化系统控件失败：%w", err)
	}
	if err := registerAppWindow(windowClass); err != nil {
		return err
	}
	return registerAppWindow(reminderWindowClass)
}

func loadAppIcon() uintptr {
	const appIconResourceID = 1 // RT_GROUP_ICON in winres/winres.json
	if icon, _, _ := pLoadIcon.Call(instance, appIconResourceID); icon != 0 {
		return icon
	}
	icon, _, _ := pLoadIcon.Call(0, 32512) // fallback: system IDI_APPLICATION
	return icon
}

func registerAppWindow(name string) error {
	cursor, _, _ := pLoadCursor.Call(0, 32512)
	icon := loadAppIcon()
	type wndClassEx struct {
		Size, Style                        uint32
		Proc                               uintptr
		ClassExtra, WindowExtra            int32
		Instance, Icon, Cursor, Background uintptr
		MenuName, ClassName                *uint16
		SmallIcon                          uintptr
	}
	class := wndClassEx{Proc: windowEntry, Instance: instance, Icon: icon, Cursor: cursor, ClassName: utf16(name)}
	class.Size = uint32(unsafe.Sizeof(class))
	if ok, _, err := pRegisterClass.Call(uintptr(unsafe.Pointer(&class))); ok == 0 {
		return fmt.Errorf("注册应用窗口失败：%w", err)
	}
	return nil
}

func wndProc(h uintptr, m uint32, w, l uintptr) uintptr {
	if proc := windowProcs[hwnd(h)]; proc != nil {
		if m == wmNCDestroy {
			delete(windowProcs, hwnd(h))
		}
		if v, handled := proc(m, w, l); handled {
			return v
		}
	}
	v, _, _ := pDefWindowProc.Call(h, uintptr(m), w, l)
	return v
}

// Win32 passes temporary native memory in several LPARAMs. Copy value-only
// structs while dispatching the message rather than retaining native pointers.
func readNative[T any](address uintptr) T {
	var value T
	pMoveMemory.Call(uintptr(unsafe.Pointer(&value)), address, unsafe.Sizeof(value))
	return value
}

func writeNative[T any](address uintptr, value *T) {
	pMoveMemory.Call(address, uintptr(unsafe.Pointer(value)), unsafe.Sizeof(*value))
}

func utf16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	return p
}

func createWindow(ex, style uint32, class, label string, x, y, w, h int, parent hwnd, id int) (hwnd, error) {
	r, _, err := pCreateWindow.Call(uintptr(ex), uintptr(unsafe.Pointer(utf16(class))), uintptr(unsafe.Pointer(utf16(label))), uintptr(style),
		uintptr(x), uintptr(y), uintptr(w), uintptr(h), uintptr(parent), uintptr(id), instance, 0)
	if r == 0 {
		return 0, err
	}
	return hwnd(r), nil
}

func send(h hwnd, m, w, l uintptr) uintptr {
	r, _, _ := pSend.Call(uintptr(h), m, w, l)
	return r
}

func sendPtr(h hwnd, m, w uintptr, l unsafe.Pointer) uintptr {
	r, _, _ := pSend.Call(uintptr(h), m, w, uintptr(l))
	return r
}

func move(h hwnd, x, y, w, height int) {
	// Let Windows coalesce paints after layout. Don't copy pixels from a
	// child's old position, where another control may already overlap it.
	const flags = 0x0114 // SWP_NOCOPYBITS | SWP_NOACTIVATE | SWP_NOZORDER
	pSetWindowPos.Call(uintptr(h), 0, uintptr(x), uintptr(y), uintptr(w), uintptr(height), flags)
}

func show(h hwnd, visible bool) {
	if visible {
		pShow.Call(uintptr(h), 5) // SW_SHOW
	} else {
		pShow.Call(uintptr(h), 0)
	}
}

func enable(h hwnd, enabled bool) {
	if enabled {
		pEnable.Call(uintptr(h), 1)
	} else {
		pEnable.Call(uintptr(h), 0)
	}
}

func setText(h hwnd, s string) {
	pSetWindowText.Call(uintptr(h), uintptr(unsafe.Pointer(utf16(s))))
}

func text(h hwnd) string {
	n, _, _ := pGetTextLength.Call(uintptr(h))
	if n == 0 {
		return ""
	}
	b := make([]uint16, n+1)
	pGetWindowText.Call(uintptr(h), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return syscall.UTF16ToString(b)
}

func invalid(h hwnd) { pInvalidate.Call(uintptr(h), 0, 1) }

func clientRect(h hwnd) rect {
	var r rect
	pClientRect.Call(uintptr(h), uintptr(unsafe.Pointer(&r)))
	return r
}

func windowRect(h hwnd) rect {
	var r rect
	pWindowRect.Call(uintptr(h), uintptr(unsafe.Pointer(&r)))
	return r
}

func minimized(h hwnd) bool {
	r, _, _ := pIsIconic.Call(uintptr(h))
	return r != 0
}

func visible(h hwnd) bool {
	r, _, _ := pIsVisible.Call(uintptr(h))
	return r != 0
}

func workArea(h hwnd) rect {
	mon, _, _ := pMonitor.Call(uintptr(h), 2) // MONITOR_DEFAULTTONEAREST
	return monitorWorkArea(mon)
}

func monitorWorkArea(mon uintptr) rect {
	type monitorInfo struct {
		Size          uint32
		Monitor, Work rect
		Flags         uint32
	}
	var info monitorInfo
	info.Size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := pMonitorInfo.Call(mon, uintptr(unsafe.Pointer(&info))); ok != 0 {
		return info.Work
	}
	w, _, _ := pMetrics.Call(0)
	ht, _, _ := pMetrics.Call(1)
	return rect{Right: int32(w), Bottom: int32(ht)}
}

// Width and height include the app-drawn title bar.
func center(owner hwnd, w, h int) (int, int, int, int) {
	area := workArea(owner)
	anchor := area
	if owner != 0 && !minimized(owner) {
		anchor = windowRect(owner)
	}
	x := int(anchor.Left) + (anchor.width()-w)/2
	y := int(anchor.Top) + (anchor.height()-h)/2
	return max(int(area.Left), min(x, int(area.Right)-w)), max(int(area.Top), min(y, int(area.Bottom)-h)), w, h
}

func message(owner hwnd, title, body string, flags uintptr) int {
	ret, _, _ := pMessageBox.Call(uintptr(owner), uintptr(unsafe.Pointer(utf16(body))), uintptr(unsafe.Pointer(utf16(title))), flags)
	return int(ret)
}

func ShowStartupError(err error) {
	message(0, tr("app.startupError", tr("app.name")), trError(err), mbOK|mbWarning)
}

func font(dpi, pixels, weight int) uintptr {
	h, _, _ := pCreateFont.Call(uintptr(-(dpi*pixels+48)/96), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(utf16("Microsoft YaHei"))))
	return h
}

func dpiForSystem() int {
	if err := pGetDPI.Find(); err == nil {
		if n, _, _ := pGetDPI.Call(); n != 0 {
			return int(n)
		}
	}
	return 96
}

func control(parent hwnd, class, caption string, style, ex uint32, id int, font uintptr) hwnd {
	h, _ := createWindow(ex, wsChild|wsVisible|style, class, caption, 0, 0, 0, 0, parent, id)
	if font != 0 {
		send(h, wmSetFont, font, 0)
	}
	return h
}

func combo(parent hwnd, id int, f uintptr) hwnd {
	return control(parent, "COMBOBOX", "", wsTabStop|wsVScroll|0x0003, 0, id, f) // CBS_DROPDOWNLIST
}

func setChoices(h hwnd, choices []string, selected int) {
	send(h, 0x014b, 0, 0) // CB_RESETCONTENT
	for _, label := range choices {
		sendPtr(h, 0x0143, 0, unsafe.Pointer(utf16(label))) // CB_ADDSTRING
	}
	send(h, 0x014e, uintptr(selected), 0) // CB_SETCURSEL
}

func choice(h hwnd) int { return int(send(h, 0x0147, 0, 0)) }

func checked(h hwnd) bool { return send(h, 0x00f0, 0, 0) == 1 }

func setChecked(h hwnd, check bool) {
	var state uintptr
	if check {
		state = 1
	}
	send(h, 0x00f1, state, 0)
}

func fill(dc uintptr, r rect, rgb uint32, border bool) {
	brush, _, _ := pSolidBrush.Call(uintptr(colorRef(rgb)))
	if border {
		pFrameRect.Call(dc, uintptr(unsafe.Pointer(&r)), brush)
	} else {
		pFillRect.Call(dc, uintptr(unsafe.Pointer(&r)), brush)
	}
	pDeleteObject.Call(brush)
}

func colorRef(rgb uint32) uint32 { return (rgb&0xff)<<16 | (rgb & 0xff00) | (rgb>>16)&0xff }

func paintText(dc uintptr, s string, r rect, f uintptr, rgb uint32, flags uintptr) {
	old, _, _ := pSelectObject.Call(dc, f)
	pSetTextColor.Call(dc, uintptr(colorRef(rgb)))
	pSetBkMode.Call(dc, 1) // TRANSPARENT
	pDrawText.Call(dc, uintptr(unsafe.Pointer(utf16(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags|0x0800)
	pSelectObject.Call(dc, old)
}
