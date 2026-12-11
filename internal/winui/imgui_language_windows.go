package winui

import (
	"os"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

func (v *imguiView) drawLanguageSettings(next *tasks.Settings) {
	a := v.a
	ui.Text(tr("settings.language"), ui.TextTitle)
	current := a.languages.Lookup(next.Language)
	if ui.Combo("display-language", a.languages.Resolve(next.Language).Name(), min(245, max(1, ui.Available().X))) {
		for _, choice := range a.languages.Choices() {
			if imguiBoardOption("language/"+choice.ID(), choice.Name(), current == choice) {
				next.Language = choice.ID()
			}
		}
		ui.EndCombo()
	}
	if a.languages.Lookup(next.Language) == nil {
		ui.Wrap(tr("settings.language.missing", next.Language), ui.TextMuted)
	}
	if ui.Button(tr("settings.language.folder")+"###language-folder", 0, ui.Plain) {
		v.onFrame(func() {
			if err := os.MkdirAll(a.languageDir, 0700); err != nil {
				v.warn(tr("settings.language.mkdirError", err))
			} else if !openShellTarget(a.languageDir) {
				v.warn(tr("settings.language.openError", a.languageDir))
			}
		})
	}
	ui.SameLine()
	if ui.Button(tr("settings.language.reload")+"###language-reload", 0, ui.Plain) {
		a.reloadLanguages()
	}
	ui.Wrap(tr("settings.language.hint"), ui.TextSmall)
	if a.languageTemplateErr != nil {
		ui.Wrap(tr("settings.language.templateError", a.languageTemplateErr), ui.TextDanger)
	}
	if n := len(a.languageIssues); n != 0 {
		ui.Wrap(tr("settings.language.invalid", n), ui.TextDanger)
		for _, issue := range a.languageIssues[:min(n, 5)] {
			ui.Wrap(issue.Error(), ui.TextSmall)
		}
	}
	ui.Line()
}
