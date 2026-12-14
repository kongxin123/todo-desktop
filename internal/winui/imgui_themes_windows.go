package winui

import (
	"os"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
	"todo-desktop/internal/theme"
)

func presetThemeLabel(p theme.Preset) string {
	switch p.ID {
	case "light", "dark":
		return tr("settings.theme." + p.ID)
	}
	if key := "settings.theme.preset." + p.ID; tr(key) != key {
		return tr(key)
	}
	if p.Name != "" {
		return p.Name
	}
	return p.ID
}

func (v *imguiView) drawThemeSettings(next *tasks.Settings) {
	a := v.a
	selected, custom := next.SelectedTheme()
	preset := next.SelectedPreset(a.presets)
	label := presetThemeLabel(preset)
	if custom {
		label = tr("settings.theme.custom", selected.Name)
	}
	ui.Text(tr("settings.theme.label"), ui.TextRegular)
	if ui.Combo("appearance-theme", label, min(360, max(1, ui.Available().X))) {
		for _, p := range a.presets {
			if imguiBoardOption("preset/"+p.ID, presetThemeLabel(p), !custom && p.ID == preset.ID) {
				next.UsePreset(a.presets, p.ID)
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
		v.themeEditor(next, tasks.Theme{Colors: next.EffectiveTheme(a.presets).Colors()})
	}
	ui.SameLine()
	if ui.Button(tr("settings.theme.folder")+"###theme-folder", 0, ui.Plain) {
		v.onFrame(func() {
			if err := os.MkdirAll(a.themeDir, 0700); err != nil {
				v.warn(tr("settings.theme.mkdirError", err))
			} else if !openShellTarget(a.themeDir) {
				v.warn(tr("settings.theme.openError", a.themeDir))
			}
		})
	}
	ui.SameLine()
	if ui.Button(tr("settings.theme.reload")+"###theme-reload", 0, ui.Plain) {
		v.onFrame(a.reloadThemes)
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
	if n := len(a.themeIssues); n != 0 {
		ui.Wrap(tr("settings.theme.invalid", n), ui.TextDanger)
		for _, issue := range a.themeIssues[:min(n, 5)] {
			ui.Wrap(issue.Error(), ui.TextSmall)
		}
	}
	ui.Wrap(tr("settings.theme.save_hint"), ui.TextSmall)
}

type themeField struct {
	key   string
	base  *uint32
	reset uint32
	role  theme.Role
	input rgbField
}

var themeGroupKeys = [...]string{"settings.theme.group.surface", "settings.theme.group.controls", "settings.theme.group.status"}

func (v *imguiView) themeEditor(next *tasks.Settings, original tasks.Theme) {
	draft := original
	c := &draft.Colors
	groups := [len(themeGroupKeys)][]themeField{{
		{key: "settings.theme.background", base: &c.Background, reset: original.Colors.Background},
		{key: "settings.theme.panel", base: &c.Panel, reset: original.Colors.Panel},
		{key: "settings.theme.text", base: &c.Text, reset: original.Colors.Text},
		{key: "settings.theme.accent", base: &c.Accent, reset: original.Colors.Accent},
	}}
	for i, roles := range [len(themeGroupKeys)][]theme.Role{
		{theme.TitleBar, theme.Popup, theme.Field, theme.BodyText, theme.MutedText},
		{theme.Border, theme.Divider, theme.Hover, theme.Selection, theme.Focus, theme.Scrollbar},
		{theme.Success, theme.Overdue, theme.Danger, theme.Today, theme.Holiday, theme.Workday},
	} {
		for _, role := range roles {
			groups[i] = append(groups[i], themeField{key: "settings.theme." + role.Key(), role: role})
		}
	}
	group, preview, focusName := 0, 0, true
	var message string
	title := "settings.theme.new"
	if original.ID != "" {
		title = "settings.theme.edit"
	}
	v.openLocalized(title, ui.Vec{X: 990, Y: 664}, func() {
		p, width := ui.Cursor(), ui.Available().X
		labelWidth := ui.TextWidth(tr("settings.theme.name")) + 10
		ui.Text(tr("settings.theme.name"), ui.TextRegular)
		ui.Place(ui.Vec{X: p.X + labelWidth, Y: p.Y})
		if focusName {
			ui.FocusNext(false)
			focusName = false
		}
		if ui.Input("theme-name", &draft.Name, ui.Vec{X: min(330, max(1, width-labelWidth))}, 0) {
			message = ""
		}
		body := imguiTaskDialogBodySize()
		wide := width >= 745
		left := body
		if wide {
			left.X = width * .53
		}
		if ui.Child("theme-fields", left, 0) {
			if !wide {
				drawThemePreview(theme.Custom(*c).Palette(), &preview)
				ui.Line()
			}
			at := ui.Cursor()
			w := ui.Available().X
			if w >= 355 {
				group = drawImguiTabs(imguiBoardRect{at.X, at.Y, w, epControlHeight}, "color-group/", themeGroupKeys[:], group)
				ui.Place(ui.Vec{X: at.X, Y: at.Y + epControlHeight + 10})
			} else if ui.Combo("color-group", tr(themeGroupKeys[group]), max(1, w)) {
				for i, key := range themeGroupKeys {
					if imguiBoardOption(key, tr(key), i == group) {
						group = i
					}
				}
				ui.EndCombo()
			}
			ui.Wrap(tr("settings.theme.auto_hint"), ui.TextSmall)
			pal := theme.Custom(*c).Palette()
			if drawThemeFields(c, &pal, groups[group]) {
				message = ""
			}
			if issue := themeDraftIssue(*c, groups[:]); issue != "" {
				ui.Wrap(issue, ui.TextDanger)
			} else if message != "" {
				ui.Wrap(message, ui.TextDanger)
			}
		}
		ui.EndChild()
		if wide {
			ui.SameLine()
			if ui.Child("theme-preview", body, ui.ChildBorder|ui.ChildPadding) {
				drawThemePreview(theme.Custom(*c).Palette(), &preview)
				ui.Wrap(tr("settings.theme.preview_hint"), ui.TextSmall)
			}
			ui.EndChild()
		}
		if v.taskDialogFooter(tr("common.cancel"), tr("settings.theme.apply")) && themeDraftIssue(*c, groups[:]) == "" {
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

func drawThemeFields(c *theme.Colors, pal *theme.Palette, fields []themeField) (edited bool) {
	width := ui.Available().X
	columns, gap := 1, float32(12)
	if width >= 355 {
		columns = 2
	}
	fieldWidth := (width - float32(columns-1)*gap) / float32(columns)
	var row ui.Vec
	for i := range fields {
		f := &fields[i]
		if i%columns == 0 {
			row = ui.Cursor()
		}
		x := row.X + float32(i%columns)*(fieldWidth+gap)
		label, resetKey := tr(f.key), "color.picker.original"
		var rgb uint32
		reset := f.reset
		if f.base != nil {
			rgb = *f.base
		} else {
			o := c.Overrides[f.role]
			rgb = o.Or(pal.Color(f.role))
			reset, resetKey = rgb, "color.picker.auto"
			if !o.Set {
				label += " · " + tr("settings.theme.auto")
			}
		}
		ink := ui.TextColor
		if f.input.invalid {
			ink = ui.DangerInk
		}
		imguiBoardRect{x, row.Y, fieldWidth, 22}.text(label, ink, epFontSize, 0)
		ui.Place(ui.Vec{X: x, Y: row.Y + 23})
		change, picked := f.input.draw(f.key, rgb, reset, tr(resetKey), fieldWidth)
		if change == colorUnchanged {
			continue
		}
		edited = true
		if f.base != nil {
			*f.base = picked
		} else if change == colorReset {
			c.Overrides[f.role] = theme.Override{}
		} else {
			c.Overrides[f.role] = theme.Override{RGB: picked, Set: true}
		}
	}
	return edited
}

func themeDraftIssue(c theme.Colors, groups [][]themeField) string {
	for _, fields := range groups {
		for _, f := range fields {
			if f.input.invalid {
				return tr("task.editor.invalidField", tr(f.key), tr("validation.color.hex"))
			}
		}
	}
	if !c.Readable() {
		return tr("validation.theme.contrast")
	}
	return ""
}
