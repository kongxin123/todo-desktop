package winui

import (
	"slices"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
	"todo-desktop/internal/theme"
)

var builtInThemeLabels = [2]string{"settings.theme.light", "settings.theme.dark"}

func (v *imguiView) drawThemeSettings(next *tasks.Settings) {
	selected, custom := next.SelectedTheme()
	label := tr(builtInThemeLabels[0])
	if custom {
		label = tr("settings.theme.custom", selected.Name)
	} else if next.DarkMode {
		label = tr(builtInThemeLabels[1])
	}
	ui.Text(tr("settings.theme.label"), ui.TextRegular)
	if ui.Combo("appearance-theme", label, min(360, max(1, ui.Available().X))) {
		for i, key := range builtInThemeLabels {
			dark := i == 1
			if imguiBoardOption(key, tr(key), !custom && next.DarkMode == dark) {
				next.UseBuiltInTheme(dark)
			}
		}
		for _, t := range next.CustomThemes {
			if imguiBoardOption("custom/"+t.ID, tr("settings.theme.custom", t.Name), next.ThemeID == t.ID) {
				next.ThemeID = t.ID
			}
		}
		ui.EndCombo()
	}
	selected, custom = next.SelectedTheme()
	if ui.Button(tr("settings.theme.new")+"###theme-new", 0, ui.Plain) {
		v.themeEditor(next, tasks.Theme{Colors: next.EffectiveTheme().Colors()})
	}
	if custom {
		if ui.Available().X >= 360 {
			ui.SameLine()
		}
		if ui.Button(tr("settings.theme.edit")+"###theme-edit", 0, ui.Plain) {
			v.themeEditor(next, selected)
		}
		ui.SameLine()
		if ui.Button(tr("settings.theme.delete")+"###theme-delete", 0, ui.Danger) {
			v.confirm(tr("settings.theme.delete"), tr("settings.theme.delete_confirm", selected.Name), func() {
				if err := next.DeleteTheme(selected.ID); err != nil {
					v.warn(trError(err))
				}
			})
		}
	}
	drawThemePreview(next.EffectiveTheme())
	ui.Wrap(tr("settings.theme.save_hint"), ui.TextSmall)
}

var themeColorLabels = [4]string{
	"settings.theme.background", "settings.theme.panel", "settings.theme.text", "settings.theme.accent",
}

func (v *imguiView) themeEditor(next *tasks.Settings, original tasks.Theme) {
	draft := original
	colors := [4]*uint32{&draft.Colors.Background, &draft.Colors.Panel, &draft.Colors.Text, &draft.Colors.Accent}
	var hex [len(colors)]string
	for i, value := range colors {
		hex[i] = imguiTaskDialogHex(*value)
	}
	role := 0
	focusName := true
	var message string
	title := "settings.theme.new"
	if original.ID != "" {
		title = "settings.theme.edit"
	}
	v.openLocalized(title, ui.Vec{X: 630, Y: 590}, func() {
		var valid [len(colors)]bool
		if ui.Child("theme-fields", imguiTaskDialogBodySize(), 0) {
			ui.Text(tr("settings.theme.name"), ui.TextRegular)
			if focusName {
				ui.FocusNext(false)
				focusName = false
			}
			if ui.Input("theme-name", &draft.Name, ui.Vec{}, 0) {
				message = ""
			}
			width := ui.Available().X
			columns, gap := 1, float32(12)
			if width >= 375 {
				columns = 2
			}
			field := (width - float32(columns-1)*gap) / float32(columns)
			var row ui.Vec
			for i, key := range themeColorLabels {
				if i%columns == 0 {
					row = ui.Cursor()
				}
				x := row.X + float32(i%columns)*(field+gap)
				ui.Place(ui.Vec{X: x, Y: row.Y})
				ui.Text(tr(key), ui.TextRegular)
				ui.Place(ui.Vec{X: x, Y: row.Y + 23})
				if ui.Input(key, &hex[i], ui.Vec{X: field}, 0) {
					message = ""
				}
				if value, err := tasks.ParseColorHex(hex[i]); err == nil {
					*colors[i], valid[i] = value, true
				}
			}
			switch {
			case slices.Contains(valid[:], false):
				ui.Wrap(tr("validation.color.hex"), ui.TextDanger)
			case !draft.Colors.Readable():
				ui.Wrap(tr("validation.theme.contrast"), ui.TextDanger)
			case message != "":
				ui.Wrap(message, ui.TextDanger)
			}
			ui.Text(tr("settings.theme.picker"), ui.TextRegular)
			if ui.Combo("theme-picker-role", tr(themeColorLabels[role]), min(240, max(1, ui.Available().X))) {
				for i, key := range themeColorLabels {
					if imguiBoardOption(key, tr(key), role == i) {
						role = i
					}
				}
				ui.EndCombo()
			}
			if ui.ColorPicker(themeColorLabels[role], colors[role]) {
				hex[role], valid[role], message = imguiTaskDialogHex(*colors[role]), true, ""
			}
			if width >= 440 {
				ui.SameLine()
			}
			drawThemePreview(theme.Custom(draft.Colors))
		}
		ui.EndChild()
		if v.taskDialogFooter(tr("common.cancel"), tr("settings.theme.apply")) && !slices.Contains(valid[:], false) && draft.Colors.Readable() {
			id, err := next.PutTheme(draft)
			if err != nil {
				message = trError(err)
				return
			}
			next.ThemeID = id
			v.close()
		}
	})
}

// Use the same resolved paints as the actual window. The preview is only a
// sample; changing the settings draft does not recolor other windows yet.
func drawThemePreview(s theme.Scheme) {
	at, width := ui.Cursor(), min(360, ui.Available().X)
	if width < 56 {
		return
	}
	p := s.Palette()
	pos := func(x, y float32) ui.Vec { return ui.Vec{X: at.X + x, Y: at.Y + y} }
	ui.Box(at, pos(width, 80), p.Background, ui.Border, 4)
	ui.Box(pos(7, 7), pos(width-7, 73), p.Panel, p.Border, 4)
	ui.TextAt(pos(16, 11), pos(width-14, 38), tr("settings.theme.preview"), p.Text, 14, 0)
	buttonWidth := min(132, width-32)
	ui.Box(pos(16, 39), pos(16+buttonWidth, 66), p.AccentFill, p.Accent, 4)
	ui.TextAt(pos(20, 39), pos(12+buttonWidth, 66), tr("settings.theme.sample_button"), p.OnAccent, 14, .5)
	ui.Space(80)
}
