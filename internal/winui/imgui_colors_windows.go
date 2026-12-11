package winui

import (
	"strconv"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

// Palette groups and ten shade columns follow the Vue Color Picker demo.
var pickerThemeColors = [...]uint32{0x000000, 0xffffff, 0xeeece1, 0x1e497b, 0x4e81bb, 0xe2534d, 0x9aba60, 0x8165a0, 0x47acc5, 0xf9974c}
var pickerStandardColors = [...]uint32{0xc21401, 0xff1e02, 0xffc12a, 0xffff3a, 0x90cf5b, 0x00af57, 0x00afee, 0x0071be, 0x00215f, 0x72349d}

var pickerShades = func() [5][10]uint32 {
	var shades [5][10]uint32
	for row := range shades {
		for col, rgb := range pickerThemeColors {
			// Light to dark, keeping the hue of each column.
			amount := [...]int{80, 55, 30, 25, 50}[row]
			target := 255
			if row >= 3 || rgb == 0xffffff {
				target = 0
			}
			if rgb == 0 {
				target, amount = 255, 80-row*15
			}
			if rgb == 0xffffff {
				amount = 5 + row*11
			}
			var shade uint32
			for _, shift := range [...]uint{16, 8, 0} {
				channel := int(rgb>>shift) & 255
				shade |= uint32((channel*(100-amount)+target*amount+50)/100) << shift
			}
			shades[row][col] = shade
		}
	}
	return shades
}()

type colorEdit uint8

const (
	colorUnchanged colorEdit = iota
	colorPicked
	colorReset
)

// RGB fields keep incomplete HEX input without changing the last valid color.
// The popup, input and caller all share that same color, not separate drafts.
type rgbField struct {
	hex                  string
	shown                uint32
	ready, invalid, more bool
}

func (f *rgbField) show(rgb uint32) {
	f.hex, f.shown, f.ready, f.invalid = colorHex(rgb), rgb, true, false
}

func (f *rgbField) draw(id string, rgb, reset uint32, resetLabel string, width float32) (colorEdit, uint32) {
	ui.PushID(id)
	defer ui.PopID()
	if !f.ready || f.shown != rgb {
		f.show(rgb)
	}
	width = min(width, ui.Available().X)
	right := ui.Cursor().X + width
	edit, picked := colorUnchanged, rgb
	if ui.ColorPopup("picker", "", rgb, min(48, max(1, width-75)), 286) {
		popupWidth := ui.Available().X
		closePopup := pickerHeader(rgb, resetLabel)
		if closePopup {
			edit, picked = colorReset, reset
		}
		ui.Line()
		toggle := "color.picker.more"
		if f.more {
			toggle = "color.picker.fewer"
			if !closePopup && ui.ColorGradient("##gradient", &picked, min(207, popupWidth)) {
				edit = colorPicked
			}
		} else {
			ui.Text(tr("color.picker.theme"), ui.TextSmall)
			chip := max(3, min(20, (popupWidth-27)/10))
			row := func(key string, colors []uint32) {
				ui.PushID(key)
				for i, color := range colors {
					if i > 0 {
						ui.SameLine()
					}
					if ui.ColorSwatch(strconv.Itoa(i), color, chip, color == rgb) {
						edit, picked, closePopup = colorPicked, color, true
					}
					ui.Tip(colorHex(color))
				}
				ui.PopID()
			}
			row("theme", pickerThemeColors[:])
			for i, shades := range pickerShades {
				row("shade/"+strconv.Itoa(i), shades[:])
			}
			ui.Text(tr("color.picker.standard"), ui.TextSmall)
			row("standard", pickerStandardColors[:])
		}
		ui.Line()
		if ui.Button(tr(toggle)+"###more-colors", popupWidth, ui.Link) {
			f.more = !f.more
		}
		if closePopup {
			ui.ClosePopup()
			f.more = false
		}
		ui.EndColorPopup()
	} else {
		f.more = false
	}
	ui.SameLine()
	changed := ui.Input("hex", &f.hex, ui.Vec{X: max(1, right-ui.Cursor().X)}, 0)
	if edit != colorUnchanged {
		f.show(picked)
	} else if changed {
		if value, err := tasks.ParseColorHex(f.hex); err == nil {
			f.shown, f.invalid = value, false
			edit, picked = colorPicked, value
		} else {
			f.invalid = true
		}
	}
	return edit, picked
}

func pickerHeader(rgb uint32, reset string) bool {
	at, width := ui.Cursor(), ui.Available().X
	button := min(width*.72, ui.TextWidth(reset)+16)
	imguiBoardRect{at.X, at.Y, max(1, width-button-7), 32}.box(rgb, ui.Border, 4)
	ui.Place(ui.Vec{X: at.X + width - button, Y: at.Y})
	return ui.Button(reset+"###reset-color", button, ui.Plain)
}

// Task assignment keeps the existing preset/custom IDs, while using the same
// swatch popup, default row and keyboard focus as the RGB editors.
func (v *imguiView) drawTaskColorPicker(id *string, width float32) {
	s := v.a.state
	current := s.Color(*id)
	if !ui.ColorPopup("task-color", colorText(current), current.RGB, width, 306) {
		return
	}
	selected, manage := "", false
	if pickerHeader(current.RGB, tr("color.picker.default")) {
		selected = tasks.DefaultColorID
	}
	ui.Line()
	const columns = 6
	chip := max(3, min(28, (ui.Available().X-3*(columns-1))/columns))
	for _, group := range s.ColorGroups() {
		ui.Text(colorGroupText(group.Label), ui.TextSmall)
		for i, c := range group.Colors {
			if i%columns != 0 {
				ui.SameLine()
			}
			if ui.ColorSwatch(c.ID, c.RGB, chip, c.ID == current.ID) {
				selected = c.ID
			}
			ui.Tip(colorText(c) + " · " + colorHex(c.RGB))
		}
	}
	ui.Line()
	manage = ui.Button(tr("task.color.manage")+"###manage-colors", ui.Available().X, ui.Link)
	if selected != "" || manage {
		ui.ClosePopup()
	}
	ui.EndColorPopup()
	if selected != "" {
		*id = selected
	}
	if manage {
		v.colorEditor()
	}
}
