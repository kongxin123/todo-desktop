//go:build cgo

package winui

import (
	"math"

	ui "todo-desktop/internal/imgui"
)

const (
	pickerRadius    = 2 // Two neighboring values on either side of the selection.
	pickerRowHeight = 32
	pickerLabelH    = 24
)

type pickerWheel struct {
	wheelRest  float32
	press      ui.Vec
	pressIndex int
	tracking   bool
	dragged    bool
}

// A wheel is one focusable control. A drag moves the current option by the
// distance from the press, while a click on a visible row picks it directly.
func (w *pickerWheel) pick(r imguiBoardRect, hit ui.HitState, index, count int) (int, bool) {
	wheel, keyStep := ui.PickerInput()
	if hit.Left && hit.Active {
		*w = pickerWheel{press: ui.MousePos(), pressIndex: index, tracking: true}
	}
	if w.tracking {
		held := hit.Active && ui.MouseDown()
		w.tracking = held
		if held || hit.Click {
			pos := ui.MousePos()
			dx, dy := pos.X-w.press.X, pos.Y-w.press.Y
			const slop = 5 // Logical pixels; leave small pointer motion as a click.
			w.dragged = w.dragged || dx*dx+dy*dy >= slop*slop
			if w.dragged {
				next := min(count-1, max(0, w.pressIndex-int(math.Round(float64(dy)/pickerRowHeight))))
				return next, next != index
			}
			if hit.Click {
				next := index + int((pos.Y-r.y)/pickerRowHeight) - pickerRadius
				if next >= 0 && next < count {
					return next, true
				}
			}
		}
		return index, false
	}

	if !hit.Hovered || keyStep != 0 {
		w.wheelRest = 0
	}
	w.wheelRest += wheel
	steps := int(w.wheelRest)
	w.wheelRest -= float32(steps)
	next := min(count-1, max(0, index+steps+keyStep))
	return next, next != index
}

type pickerWheels struct {
	bounds imguiBoardRect
	width  float32
}

func beginPickerWheels(columns int) pickerWheels {
	p, width := ui.Cursor(), max(1, ui.Available().X)
	r := imguiBoardRect{p.X, p.Y + pickerLabelH, width, (2*pickerRadius + 1) * pickerRowHeight}
	band := imguiBoardRect{r.x, r.y + pickerRadius*pickerRowHeight, r.w, pickerRowHeight}
	band.box(ui.AccentFill, ui.NoColor, epRadius)
	return pickerWheels{r, width / float32(columns)}
}

func (g pickerWheels) column(w *pickerWheel, col int, id, label string, index, count int, text func(int) string) (int, bool) {
	r := imguiBoardRect{g.bounds.x + float32(col)*g.width, g.bounds.y, g.width, g.bounds.h}
	imguiBoardRect{r.x, r.y - pickerLabelH, r.w, pickerLabelH}.text(label, ui.MutedInk, epSmallFontSize, .5)
	ui.Place(r.start())
	hit := ui.Hit(id, r.size())
	index, picked := w.pick(r, hit, index, count)
	hoverRow := -1
	if hit.Hovered && !w.tracking && !picked {
		hoverRow = int((ui.MousePos().Y - r.y) / pickerRowHeight)
	}
	for i := range 2*pickerRadius + 1 {
		option := index + i - pickerRadius
		if option < 0 || option >= count {
			continue
		}
		row := imguiBoardRect{r.x, r.y + float32(i)*pickerRowHeight, r.w, pickerRowHeight}
		ink, size := ui.MutedInk, float32(epFontSize)
		switch {
		case i == pickerRadius:
			ink, size = ui.OnAccent, epTitleSize
			if hit.Focused && hit.NavVisible {
				row.inset(2, 2).box(ui.NoColor, ui.OnAccent, epRadius)
			}
		case i == hoverRow:
			row.inset(2, 2).box(ui.HoverFill, ui.NoColor, epRadius)
			ink = ui.Ink
		}
		row.text(text(option), ink, size, .5)
	}
	return index, picked
}

func (v *imguiView) pickerDialogApply(enter bool) bool {
	p := ui.Cursor()
	p.X += max(0, ui.Available().X-184)
	ui.Place(p)
	cancel := ui.Button(tr("common.cancel")+"###picker-cancel", 88, ui.Plain)
	ui.SameLine()
	apply := ui.Button(tr("common.confirm")+"###picker-confirm", 88, ui.Primary)
	if cancel {
		v.close()
		return false
	}
	return apply || enter
}
