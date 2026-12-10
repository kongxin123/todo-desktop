package winui

import (
	"unsafe"
)

// The checklist's column dividers use a sideways resize pointer. Setting it
// from inside Dear ImGui does not stick because each column is its own child
// window and ImGui replaces the cursor on hover, so the main window answers
// WM_SETCURSOR itself.
const (
	wmSetCursor = 0x0020
	idcSizeWE   = 32644
)

var (
	pScreenToClient = user.NewProc("ScreenToClient")
	pSetCursor      = user.NewProc("SetCursor")
)

// dividerSpans holds each column divider's grab strip in client pixels at the
// current UI scale. Only the checklist drawn in the latest frame contributes.
type dividerSpans []struct{ x0, x1, y0, y1 float32 }

func (d dividerSpans) covers(x, y float32) bool {
	for _, span := range d {
		if x >= span.x0 && x <= span.x1 && y >= span.y0 && y <= span.y1 {
			return true
		}
	}
	return false
}

// handleSetCursor returns true when it chose the pointer itself. It reads the
// pointer with GetCursorPos because child windows forward WM_SETCURSOR with
// coordinates relative to themselves.
func (v *imguiView) handleSetCursor() bool {
	a := v.a
	if a == nil {
		return false
	}
	var p point
	if ok, _, _ := pGetCursorPos.Call(uintptr(unsafe.Pointer(&p))); ok == 0 {
		return false
	}
	pScreenToClient.Call(uintptr(a.h), uintptr(unsafe.Pointer(&p)))
	scale := a.imguiScale()
	if !v.dividers.covers(float32(p.X)/scale, float32(p.Y)/scale) {
		return false
	}
	cursor, _, _ := pLoadCursor.Call(0, idcSizeWE)
	pSetCursor.Call(cursor)
	return true
}
