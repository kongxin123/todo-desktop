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

	"todo-desktop/internal/theme"
)

type Font uint8

const (
	SystemFont    Font = C.TC_FONT_SYSTEM
	YaHeiFont     Font = C.TC_FONT_YAHEI
	YaHeiBoldFont Font = C.TC_FONT_YAHEI_BOLD
	DengXianFont  Font = C.TC_FONT_DENGXIAN
	SimSunFont    Font = C.TC_FONT_SIMSUN
)

func FontAvailable(font Font) bool { return C.tc_font_available(C.int(font)) != 0 }

type Appearance struct {
	Theme theme.Scheme
	Font  Font
	Scale float32 // DPI and the user's font size multiplier, applied to text and layout.
}

type Surface struct {
	native *C.tc_surface
	scheme theme.Scheme
	colors C.tc_palette
	styled bool
	// Offscreen export state (see BeginExport/EndExport).
	exporting   bool
	exportScale float32
}

func New(window uintptr, eagerRenderer bool) (*Surface, error) {
	var status C.int32_t
	p := C.tc_create(C.uintptr_t(window), cbool(eagerRenderer), &status)
	if p == nil {
		return nil, dxError("初始化", status)
	}
	return &Surface{native: p}, nil
}

func (s *Surface) Close() {
	if s != nil && s.native != nil {
		C.tc_destroy(s.native)
		s.native = nil
	}
}

// ReleaseRenderer frees Direct3D resources without discarding ImGui state.
// The next visible frame recreates the renderer.
func (s *Surface) ReleaseRenderer() {
	if s != nil && s.native != nil {
		C.tc_release_renderer(s.native)
	}
}

func (s *Surface) Message(message uint32, w, l uintptr) (uintptr, bool) {
	r := uintptr(C.tc_message(s.native, C.uint32_t(message), C.uintptr_t(w), C.uintptr_t(l)))
	return r, r != 0
}

func (s *Surface) Render(appearance Appearance, draw func()) error {
	if !s.styled || s.scheme != appearance.Theme {
		s.scheme, s.styled = appearance.Theme, true
		s.colors = nativePalette(s.scheme.Palette())
	}
	// The native surface copies the paint values; it never retains a Go pointer.
	status := C.tc_begin_frame(s.native, cbool(s.scheme.Dark), C.int(appearance.Font), C.float(appearance.Scale), &s.colors)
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

func nativePalette(p theme.Palette) C.tc_palette {
	return C.tc_palette{
		paint: [C.TC_PAINT_END - C.TC_PANEL]C.uint32_t{
			Panel - Panel: C.uint32_t(p.Panel), Ink - Panel: C.uint32_t(p.Ink), TextColor - Panel: C.uint32_t(p.Text),
			MutedInk - Panel: C.uint32_t(p.Muted), FaintInk - Panel: C.uint32_t(p.Faint),
			Border - Panel: C.uint32_t(p.Border), LightBorder - Panel: C.uint32_t(p.LightBorder),
			Divider - Panel: C.uint32_t(p.Divider), HoverFill - Panel: C.uint32_t(p.Hover),
			Accent - Panel: C.uint32_t(p.Accent), AccentText - Panel: C.uint32_t(p.AccentText),
			AccentSoft - Panel: C.uint32_t(p.AccentSoft), AccentEdge - Panel: C.uint32_t(p.AccentEdge),
			AccentFill - Panel: C.uint32_t(p.AccentFill), OnAccent - Panel: C.uint32_t(p.OnAccent),
			SuccessInk - Panel: C.uint32_t(p.Success), SuccessSoft - Panel: C.uint32_t(p.SuccessSoft), SuccessEdge - Panel: C.uint32_t(p.SuccessEdge),
			DangerInk - Panel: C.uint32_t(p.Danger), DangerSoft - Panel: C.uint32_t(p.DangerSoft), DangerEdge - Panel: C.uint32_t(p.DangerEdge),
			TitleBar - Panel: C.uint32_t(p.TitleBar), TitleInk - Panel: C.uint32_t(p.TitleInk),
			Field - Panel: C.uint32_t(p.Field), Focus - Panel: C.uint32_t(p.Focus),
			TodayInk - Panel: C.uint32_t(p.Today), OverdueInk - Panel: C.uint32_t(p.Overdue),
			HolidayInk - Panel: C.uint32_t(p.Holiday), HolidaySoft - Panel: C.uint32_t(p.HolidaySoft), HolidayEdge - Panel: C.uint32_t(p.HolidayEdge),
			WorkdayInk - Panel: C.uint32_t(p.Workday), WorkdaySoft - Panel: C.uint32_t(p.WorkdaySoft), WorkdayEdge - Panel: C.uint32_t(p.WorkdayEdge),
		},
		canvas: C.uint32_t(p.Background), popup: C.uint32_t(p.Popup), field_ink: C.uint32_t(p.FieldInk),
		field_selection: C.uint32_t(p.FieldSelection), pressed: C.uint32_t(p.Pressed),
		accent_hover: C.uint32_t(p.AccentHover), accent_pressed: C.uint32_t(p.AccentPressed),
		danger_fill: C.uint32_t(p.DangerFill), on_danger: C.uint32_t(p.OnDanger), danger_hover: C.uint32_t(p.DangerHover), danger_pressed: C.uint32_t(p.DangerPressed),
		scrollbar: C.uint32_t(p.Scrollbar), scrollbar_hover: C.uint32_t(p.ScrollbarHover), scrollbar_active: C.uint32_t(p.ScrollbarActive),
	}
}

func dxError(action string, hr C.int32_t) error {
	return fmt.Errorf("%s Dear ImGui / Direct3D 11 失败 (0x%08X)", action, uint32(hr))
}

type Vec struct{ X, Y float32 }

func (p Vec) native() C.tc_vec { return C.tc_vec{x: C.float(p.X), y: C.float(p.Y)} }
func logical(p C.tc_vec) Vec   { return Vec{float32(p.x), float32(p.y)} }

// Theme paint roles follow the current surface. Values from 0 to 0xFFFFFF
// are literal RGB colors and are not changed by the theme.
const (
	NoColor     uint32 = C.TC_NO_COLOR
	Panel       uint32 = C.TC_PANEL
	Ink         uint32 = C.TC_INK
	TextColor   uint32 = C.TC_TEXT
	MutedInk    uint32 = C.TC_MUTED
	FaintInk    uint32 = C.TC_FAINT
	Border      uint32 = C.TC_BORDER
	LightBorder uint32 = C.TC_LIGHT_BORDER
	Divider     uint32 = C.TC_DIVIDER
	HoverFill   uint32 = C.TC_FILL
	Accent      uint32 = C.TC_ACCENT
	AccentText  uint32 = C.TC_ACCENT_TEXT
	AccentSoft  uint32 = C.TC_ACCENT_SOFT
	AccentEdge  uint32 = C.TC_ACCENT_EDGE
	AccentFill  uint32 = C.TC_ACCENT_FILL
	OnAccent    uint32 = C.TC_ON_ACCENT
	SuccessInk  uint32 = C.TC_SUCCESS
	SuccessSoft uint32 = C.TC_SUCCESS_SOFT
	SuccessEdge uint32 = C.TC_SUCCESS_EDGE
	DangerInk   uint32 = C.TC_DANGER
	DangerSoft  uint32 = C.TC_DANGER_SOFT
	DangerEdge  uint32 = C.TC_DANGER_EDGE
	TitleBar    uint32 = C.TC_TITLE_BAR
	TitleInk    uint32 = C.TC_TITLE_INK
	Field       uint32 = C.TC_FIELD
	Focus       uint32 = C.TC_FOCUS
	TodayInk    uint32 = C.TC_TODAY
	OverdueInk  uint32 = C.TC_OVERDUE
	HolidayInk  uint32 = C.TC_HOLIDAY
	HolidaySoft uint32 = C.TC_HOLIDAY_SOFT
	HolidayEdge uint32 = C.TC_HOLIDAY_EDGE
	WorkdayInk  uint32 = C.TC_WORKDAY_INK
	WorkdaySoft uint32 = C.TC_WORKDAY_SOFT
	WorkdayEdge uint32 = C.TC_WORKDAY_EDGE
)

type ChildFlags uint8

const (
	ChildBorder ChildFlags = 1 << iota
	ChildHorizontal
	ChildNoScroll
	ChildPadding
	// ChildManualWheel keeps scrollbars, but leaves wheel routing to the caller.
	ChildManualWheel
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
	// InputWordWrap wraps long lines in a multi-line field instead of
	// scrolling horizontally. Bit 3 is reserved for inputFormLines.
	InputWordWrap InputFlags = 1 << 4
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
func SetScrollY(offset float32) { C.tc_set_scroll_y(C.float(offset)) }
func Scroll() Vec               { return logical(C.tc_scroll()) }
func Content(size Vec)          { C.tc_content(size.native()) }
func MarkPointerCanceled()      { C.tc_mark_pointer_canceled() }
func ClearPointerCanceled()     { C.tc_clear_pointer_canceled() }
func PointerCanceled() bool     { return C.tc_pointer_canceled() != 0 }

// SetNextScroll sets the next window or child's scroll offset in logical units.
// Call before Child to apply it in the same frame; a negative axis is unchanged.
func SetNextScroll(offset Vec) { C.tc_set_next_scroll(offset.native()) }

// SetNextContentSize declares the next window or child's scrollable content size
// in logical units, excluding padding. A zero axis keeps automatic measurement.
// Call before Child so scrolling and resize use the declared size at Begin.
// ImGui may defer a new child's scrollbar visibility by one frame; Viewport
// always reports the actual current size.
func SetNextContentSize(size Vec) { C.tc_set_next_content_size(size.native()) }

// Viewport returns the current window's inner size in logical units, excluding
// decorations and visible scrollbars. It includes padding and does not change
// with the cursor or scroll offset, unlike Available.
func Viewport() Vec { return logical(C.tc_viewport()) }

// ScrollbarSize returns the actual style scrollbar size in logical units,
// including any physical-pixel rounding applied by the current UI scale.
func ScrollbarSize() float32 { return float32(C.tc_scrollbar_size()) }

// QuantizedPixels returns a non-negative logical layout size in the same
// scaled pixel units Dear ImGui uses when deciding whether content overflows.
func QuantizedPixels(logical float32) int { return int(C.tc_quantized_pixels(C.float(logical))) }

// PushClipRect restricts drawing and hit-testing to a logical rectangle until
// the matching PopClipRect.
func PushClipRect(from, to Vec) { C.tc_push_clip_rect(from.native(), to.native()) }
func PopClipRect()              { C.tc_pop_clip_rect() }
func Available() Vec            { return logical(C.tc_available()) }
func Cursor() Vec               { return logical(C.tc_cursor()) }

// MousePos is the cursor position in logical UI coordinates.
func MousePos() Vec { return logical(C.tc_mouse_pos()) }

// MouseClickSlop is how far the pointer may move and still double-click.
func MouseClickSlop() float32   { return float32(C.tc_mouse_click_slop()) }
func MouseDown() bool           { return C.tc_mouse_down() != 0 }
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

// ModalBackdropClicked reports a completed left click on the dimmed area of
// the current modal. Call it between Modal and EndModal.
func ModalBackdropClicked() bool { return C.tc_modal_backdrop_clicked() != 0 }

// ModalEscape leaves an Escape handled by a nested popup to that popup alone.
func ModalEscape() bool { return C.tc_modal_escape() != 0 }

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

// TextWidth measures regular text in logical UI units with the active font.
func TextWidth(s string) float32 {
	p := C.CString(s)
	defer releaseString(p)
	return float32(C.tc_text_width(p))
}

// TextSize measures unwrapped text at the same logical font size used by TextAt.
func TextSize(s string, fontSize float32) Vec {
	p := C.CString(s)
	defer releaseString(p)
	return logical(C.tc_text_size(p, C.float(fontSize)))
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

type Icon uint8

const (
	AddIcon          Icon = C.TC_ICON_ADD
	SettingsIcon     Icon = C.TC_ICON_SETTINGS
	InfoIcon         Icon = C.TC_ICON_INFO
	NotificationIcon Icon = C.TC_ICON_BELL
)

// IconButton draws a 32×32 button with a text tooltip and keyboard focus.
func IconButton(label string, icon Icon) bool {
	p := C.CString(label)
	defer releaseString(p)
	return C.tc_icon_button(p, C.int(icon)) != 0
}

// IconButtonBadge is IconButton with a count badge in the button's top-right
// corner; an empty badge draws the plain button.
func IconButtonBadge(label string, icon Icon, badge string) bool {
	p, b := C.CString(label), C.CString(badge)
	defer releaseString(p)
	defer releaseString(b)
	return C.tc_icon_button_badge(p, C.int(icon), b) != 0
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
	return textInput(id, "", value, size, flags, nil)
}

// PasswordInput edits a secret field. Text stays masked like a password input
// until revealed is true; an eye button inside the field's right edge toggles
// revealed when clicked, and tip is that button's tooltip for the action it
// performs now.
func PasswordInput(id string, value *string, revealed *bool, tip string) bool {
	p, old, hint := C.CString("##"+id), C.CString(*value), C.CString(tip)
	defer releaseString(p)
	defer releaseString(old)
	defer releaseString(hint)
	var toggled C.int
	changed := C.tc_password_input(p, old, Vec{}.native(), cbool(*revealed), hint, &toggled)
	if toggled != 0 {
		*revealed = !*revealed
	}
	if changed == nil {
		return false
	}
	defer releaseString(changed)
	*value = C.GoString(changed)
	return true
}

// InputSubmit edits a single-line field and returns true when Enter submits it.
func InputSubmit(id string, value *string, size Vec) bool {
	var submitted C.int
	textInput(id, "", value, size, 0, &submitted)
	return submitted != 0
}

// InputSubmitLines is a multi-line field that still submits on plain Enter;
// Alt+Enter inserts a line break at the caret. A short height keeps it on one
// line until a break is added. hint is shown while the field is empty.
func InputSubmitLines(id, hint string, value *string, size Vec) bool {
	var submitted C.int
	textInput(id, hint, value, size, InputMultiline, &submitted)
	return submitted != 0
}

// TextLinesHeight returns the logical height a word-wrapped multi-line input
// needs for text at the given logical width, including its frame padding.
func TextLinesHeight(text string, width float32) float32 {
	p := C.CString(text)
	defer releaseString(p)
	return float32(C.tc_text_lines_height(p, C.float(width)))
}

// InputLines is a multi-line field where Enter and Alt+Enter both insert a
// line break, e.g. a name inside a form submitted by its own button.
func InputLines(id string, value *string, size Vec) {
	textInput(id, "", value, size, InputMultiline|inputFormLines, nil)
}

// inputFormLines marks a multi-line field whose Enter key always adds a line.
const inputFormLines InputFlags = 1 << 3

func textInput(id, hint string, value *string, size Vec, flags InputFlags, submitted *C.int) bool {
	p, h, old := C.CString("##"+id), C.CString(hint), C.CString(*value)
	defer releaseString(p)
	defer releaseString(h)
	defer releaseString(old)
	changed := C.tc_input(p, h, old, size.native(), C.int(flags), submitted)
	if changed == nil {
		return false
	}
	defer releaseString(changed)
	*value = C.GoString(changed)
	return true
}

// ColorPopup draws a swatch trigger. Call EndColorPopup if it opens.
func ColorPopup(id, label string, rgb uint32, width, desiredHeight float32) bool {
	p, text := C.CString(id), C.CString(label)
	defer releaseString(p)
	defer releaseString(text)
	return C.tc_color_popup(p, text, C.uint32_t(rgb), C.float(width), C.float(desiredHeight)) != 0
}

func EndColorPopup() { C.tc_end_color_popup() }

func ColorSwatch(id string, rgb uint32, size float32, selected bool) bool {
	p := C.CString(id)
	defer releaseString(p)
	return C.tc_color_swatch(p, C.uint32_t(rgb), C.float(size), cbool(selected)) != 0
}

func ColorGradient(id string, rgb *uint32, width float32) bool {
	p := C.CString(id)
	defer releaseString(p)
	v := C.uint32_t(*rgb)
	changed := C.tc_color_gradient(p, &v, C.float(width)) != 0
	*rgb = uint32(v)
	return changed
}

// ResolvePaint returns an actual RGB value for a role or literal color.
func ResolvePaint(paint uint32) uint32 {
	if paint <= 0xffffff {
		return paint
	}
	return uint32(C.tc_resolve_paint(C.uint32_t(paint)))
}

// Left and Double describe presses; Click is a completed left mouse click.
// Middle and MiddleDouble describe the wheel button (middle button) on the
// same item. Pressed also includes keyboard activation. Focused means the item
// holds keyboard focus, which survives mouse clicks; NavVisible says whether
// the keyboard/gamepad cursor is currently drawn. Draw focus rings only when
// both are true, so a clicked row does not keep a stray outline.
type HitState struct {
	Pressed, Left, Hovered, Active, Right, Double, Focused, Click, NavVisible bool
	Middle, MiddleDouble                                                      bool
}

func Hit(id string, size Vec) HitState {
	p := C.CString(id)
	defer releaseString(p)
	hit := uint(C.tc_hit(p, size.native()))
	return HitState{
		Pressed: hit&1 != 0, Left: hit&2 != 0, Hovered: hit&4 != 0, Active: hit&8 != 0,
		Right: hit&16 != 0, Double: hit&32 != 0, Focused: hit&64 != 0, Click: hit&128 != 0,
		NavVisible:   hit&256 != 0,
		Middle:       hit&512 != 0,
		MiddleDouble: hit&1024 != 0,
	}
}

// LeftPressCount is the click count of a new left press, or zero this frame.
func LeftPressCount() int { return int(C.tc_left_press_count()) }

// PageWheel is this frame's unused vertical wheel delta over this window and
// its children, positive when scrolling up.
func PageWheel() float32 { return float32(C.tc_page_wheel()) }

// WheelInput contains raw, unswapped wheel deltas and ImGui-equivalent logical
// scroll steps. Ctrl/Shift routing is owned by the timeline, not by ImGui.
type WheelInput struct {
	Delta, Step Vec
	Ctrl, Shift bool
}

// TimelineWheel reserves raw wheel input over the visible date rectangle when
// the enclosing window is hovered and no popup or text editor blocks it. Use a
// ChildManualWheel body so NewFrame cannot also scroll or swap its axes.
func TimelineWheel(min, max, viewport Vec) WheelInput {
	input := C.tc_timeline_wheel_input(min.native(), max.native(), viewport.native())
	return WheelInput{Delta: logical(input.delta), Step: logical(input.step), Ctrl: input.ctrl != 0, Shift: input.shift != 0}
}

// PickerInput reserves the vertical wheel while the last item is hovered and
// the up/down keys while it is focused. Positive deltas select later options.
func PickerInput() (wheel float32, keyStep int) {
	var step C.int
	wheel = float32(C.tc_picker_input(&step))
	return wheel, int(step)
}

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

// WrappedTextHeight measures word-wrapped text at a logical width and font size.
func WrappedTextHeight(text string, width, fontSize float32) float32 {
	p := C.CString(text)
	defer releaseString(p)
	return float32(C.tc_wrapped_text_height(p, C.float(width), C.float(fontSize)))
}

// WrappedTextAt draws word-wrapped text from the top-left of the logical bounds,
// preserving explicit line breaks and clipping without ellipsis.
func WrappedTextAt(from, to Vec, text string, color uint32, fontSize float32) {
	p := C.CString(text)
	defer releaseString(p)
	C.tc_wrapped_text_at(from.native(), to.native(), p, C.uint32_t(color), C.float(fontSize))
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
