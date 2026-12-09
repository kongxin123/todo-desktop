// Package imgui owns a Dear ImGui context and Direct3D 11 surface per HWND.
// Its surface and widget operations must run on the locked Win32 UI thread.
package imgui

/*
#cgo CXXFLAGS: -std=c++17 -DNOMINMAX -DIMGUI_USE_WCHAR32 -DIMGUI_ENABLE_WIN32_DEFAULT_IME_FUNCTIONS -I${SRCDIR}/upstream
#cgo LDFLAGS: -ld3d11 -ldxgi -ld3dcompiler_47 -limm32 -ldwmapi -lgdi32 -luser32
// Set the PE subsystem explicitly: Zig's driver does not forward Go's -mwindows.
#cgo LDFLAGS: -Wl,--subsystem,windows
#include <stdlib.h>
#include "bridge.h"
*/
import "C"

import (
	"fmt"
	"unsafe"
)

type Surface struct{ native *C.tc_surface }

func New(window uintptr, dpi int) (*Surface, error) {
	var status C.int32_t
	p := C.tc_create(C.uintptr_t(window), C.int(dpi), &status)
	if p == nil {
		return nil, dxError("初始化", status)
	}
	return &Surface{p}, nil
}

func (s *Surface) Close() {
	if s != nil && s.native != nil {
		C.tc_destroy(s.native)
		s.native = nil
	}
}

func (s *Surface) Message(message uint32, w, l uintptr) (uintptr, bool) {
	r := uintptr(C.tc_message(s.native, C.uint32_t(message), C.uintptr_t(w), C.uintptr_t(l)))
	return r, r != 0
}

func (s *Surface) Render(draw func()) error {
	status := C.tc_begin_frame(s.native)
	if status < 0 {
		return dxError("开始绘制", status)
	}
	if status == 0 {
		return nil
	}
	draw()
	if status := C.tc_end_frame(s.native); status < 0 {
		return dxError("显示界面", status)
	}
	return nil
}

func dxError(action string, hr C.int32_t) error {
	return fmt.Errorf("%s Dear ImGui / Direct3D 11 失败 (0x%08X)", action, uint32(hr))
}

type Vec struct{ X, Y float32 }

func (p Vec) native() C.tc_vec { return C.tc_vec{x: C.float(p.X), y: C.float(p.Y)} }
func logical(p C.tc_vec) Vec   { return Vec{float32(p.x), float32(p.y)} }

const NoColor uint32 = 0x01000000

type ChildFlags uint8

const (
	ChildBorder ChildFlags = 1 << iota
	ChildHorizontal
	ChildNoScroll
	ChildPadding
)

type TextKind uint8

const (
	TextRegular TextKind = iota
	TextMuted
	TextTitle
	TextSmall
	TextDanger
)

type ButtonKind uint8

const (
	Plain ButtonKind = iota
	Primary
	Danger
	Link
	Tab
	SelectedTab
)

type InputFlags uint8

const (
	InputPassword InputFlags = 1 << iota
	InputMultiline
	InputReadOnly
)

type Key uint8

const (
	Enter Key = iota
	Escape
	Delete
	SpaceKey
)

func cbool(v bool) C.int {
	if v {
		return 1
	}
	return 0
}

func releaseString(p *C.char) { C.free(unsafe.Pointer(p)) }

func Root()                     { C.tc_root() }
func EndRoot()                  { C.tc_end_root() }
func EndModal()                 { C.tc_end_modal() }
func ClosePopup()               { C.tc_close_popup() }
func ClearActive()              { C.tc_clear_active() }
func EndChild()                 { C.tc_end_child() }
func SetScrollX(offset float32) { C.tc_set_scroll_x(C.float(offset)) }
func Available() Vec            { return logical(C.tc_available()) }
func Cursor() Vec               { return logical(C.tc_cursor()) }
func Place(p Vec)               { C.tc_place(p.native()) }
func Space(h float32)           { C.tc_space(C.float(h)) }
func SameLine()                 { C.tc_same_line() }
func Line()                     { C.tc_separator() }
func PopID()                    { C.tc_pop_id() }
func EndDisabled()              { C.tc_end_disabled() }
func EndCombo()                 { C.tc_end_combo() }
func FocusNext(showCursor bool) { C.tc_focus_next(cbool(showCursor)) }
func InputActive() bool         { return C.tc_input_active() != 0 }
func KeyPressed(key Key) bool   { return C.tc_key(C.int(key)) != 0 }
func Disabled(value bool)       { C.tc_disabled(cbool(value)) }

func Modal(id string, size Vec) bool {
	label := C.CString(id)
	defer releaseString(label)
	return C.tc_modal(label, size.native()) != 0
}

func Child(id string, size Vec, flags ChildFlags) bool {
	label := C.CString(id)
	defer releaseString(label)
	return C.tc_child(label, size.native(), C.int(flags)) != 0
}

func PushID(id string) {
	label := C.CString(id)
	defer releaseString(label)
	C.tc_push_id(label)
}

func Text(s string, kind TextKind) { drawText(s, kind, false) }
func Wrap(s string, kind TextKind) { drawText(s, kind, true) }
func drawText(s string, kind TextKind, wrap bool) {
	p := C.CString(s)
	defer releaseString(p)
	C.tc_text(p, C.int(kind), cbool(wrap))
}

func Tip(s string) {
	p := C.CString(s)
	defer releaseString(p)
	C.tc_tip(p)
}

func Button(label string, width float32, kind ButtonKind) bool {
	p := C.CString(label)
	defer releaseString(p)
	return C.tc_button(p, C.float(width), C.int(kind)) != 0
}

func Combo(id, preview string, width float32) bool {
	p, t := C.CString("##"+id), C.CString(preview)
	defer releaseString(p)
	defer releaseString(t)
	return C.tc_combo(p, t, C.float(width)) != 0
}

func Option(label string, selected bool) bool {
	p := C.CString(label)
	defer releaseString(p)
	return C.tc_option(p, cbool(selected)) != 0
}

func Check(label string, checked *bool) bool {
	p := C.CString(label)
	defer releaseString(p)
	v := cbool(*checked)
	changed := C.tc_check(p, &v) != 0
	*checked = v != 0
	return changed
}

func Input(id string, value *string, size Vec, flags InputFlags) bool {
	return textInput(id, value, size, flags, nil)
}

// InputSubmit edits a single-line field and returns true when Enter submits it.
func InputSubmit(id string, value *string, size Vec) bool {
	var submitted C.int
	textInput(id, value, size, 0, &submitted)
	return submitted != 0
}

func textInput(id string, value *string, size Vec, flags InputFlags, submitted *C.int) bool {
	p, old := C.CString("##"+id), C.CString(*value)
	defer releaseString(p)
	defer releaseString(old)
	changed := C.tc_input(p, old, size.native(), C.int(flags), submitted)
	if changed == nil {
		return false
	}
	defer releaseString(changed)
	*value = C.GoString(changed)
	return true
}

func ColorPicker(id string, rgb *uint32) bool {
	p := C.CString(id)
	defer releaseString(p)
	v := C.uint32_t(*rgb)
	changed := C.tc_color_picker(p, &v) != 0
	*rgb = uint32(v)
	return changed
}

// Left and Double describe presses; Click is a completed left mouse click.
// Pressed also includes keyboard activation.
type HitState struct{ Pressed, Left, Hovered, Active, Right, Double, Focused, Click bool }

func Hit(id string, size Vec) HitState {
	p := C.CString(id)
	defer releaseString(p)
	hit := uint(C.tc_hit(p, size.native()))
	return HitState{hit&1 != 0, hit&2 != 0, hit&4 != 0, hit&8 != 0, hit&16 != 0, hit&32 != 0, hit&64 != 0, hit&128 != 0}
}

// LeftPressCount is the click count of a new left press, or zero this frame.
func LeftPressCount() int { return int(C.tc_left_press_count()) }

// ClickArea reports a completed left click without a drag or keyboard focus.
// It does not change the window's content size.
func ClickArea(id string, from, to Vec) bool {
	p := C.CString(id)
	defer releaseString(p)
	return C.tc_click_area(p, from.native(), to.native()) != 0
}

type DragKind uint8

const (
	TaskDrag     DragKind = C.TC_DRAG_TASK
	CategoryDrag DragKind = C.TC_DRAG_CATEGORY
)

// DragSource is called just after Hit. A true return keeps the current item
// as the source; its application data stays in Go.
func DragSource(kind DragKind, preview string) bool {
	p := C.CString(preview)
	defer releaseString(p)
	return C.tc_drag_source(C.int(kind), p) != 0
}

// DragHandle creates a region that can start a drag without a click action.
func DragHandle(id string, size Vec, kind DragKind, preview string) bool {
	p, title := C.CString(id), C.CString(preview)
	defer releaseString(p)
	defer releaseString(title)
	return C.tc_drag_handle(p, size.native(), C.int(kind), title) != 0
}

func DragActive() bool { return C.tc_drag_active() != 0 }

type DropState int

const (
	NoDrop DropState = iota
	DropHover
	DropDelivered
)

func DropTarget(kind DragKind, id string, from, to Vec) DropState {
	p := C.CString(id)
	defer releaseString(p)
	return DropState(C.tc_drop_target(C.int(kind), p, from.native(), to.native()))
}

func DragScrollX(margin, speed float32) { C.tc_drag_scroll_x(C.float(margin), C.float(speed)) }

func Box(from, to Vec, fill, border uint32, rounding float32) {
	C.tc_box(from.native(), to.native(), C.uint32_t(fill), C.uint32_t(border), C.float(rounding))
}

func Rule(from, to Vec, color uint32) {
	C.tc_rule(from.native(), to.native(), C.uint32_t(color))
}

func TextAt(from, to Vec, text string, color uint32, fontSize, align float32) {
	textAt(from, to, text, color, fontSize, align, false)
}

func StruckTextAt(from, to Vec, text string, color uint32, fontSize float32) {
	textAt(from, to, text, color, fontSize, 0, true)
}

func textAt(from, to Vec, text string, color uint32, fontSize, align float32, strike bool) {
	p := C.CString(text)
	defer releaseString(p)
	C.tc_text_at(from.native(), to.native(), p, C.uint32_t(color), C.float(fontSize), C.float(align), cbool(strike))
}
