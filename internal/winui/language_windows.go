package winui

import (
	"path/filepath"
	"strconv"
	"sync/atomic"
	"time"

	"todo-desktop/internal/i18n"
	"todo-desktop/internal/tasks"
	"todo-desktop/internal/theme"
)

// Windows runs one UI instance per process. An immutable catalog also lets
// presentation helpers be used without an app (e.g. from native dialogs).
var selectedLanguage atomic.Pointer[i18n.Catalog]

func language() *i18n.Catalog {
	if c := selectedLanguage.Load(); c != nil {
		return c
	}
	return i18n.Default()
}

func tr(key string, args ...any) string { return language().Text(key, args...) }
func trError(err error) string          { return language().Describe(err) }

func (a *app) readLanguages(dataDir string) {
	a.languageDir = filepath.Join(dataDir, i18n.DirectoryName)
	a.languageTemplateErr = i18n.ExportTemplates(a.languageDir)
	a.reloadLanguages()
	selectedLanguage.Store(a.languages.Resolve(a.state.Settings.Language))
}

// readThemes loads data/themes and writes the bundled presets there when the
// folder is missing, so every install has the same editable copies.
func (a *app) readThemes(dataDir string) {
	a.themeDir = filepath.Join(dataDir, theme.DirectoryName)
	_ = theme.WritePresets(a.themeDir)
	a.reloadThemes()
}

func (a *app) reloadThemes() {
	a.presets, a.themeIssues = theme.LoadPresets(a.themeDir)
}

func (a *app) reloadLanguages() {
	a.languages, a.languageIssues = i18n.Load(a.languageDir)
}

func (a *app) applyLanguage() {
	selectedLanguage.Store(a.languages.Resolve(a.state.Settings.Language))
	a.holidaySync.cacheLabel = ""
	a.holidaySync.localizeSummary()
	setText(a.h, tr("app.name"))
	a.updateTrayLabel()
	invalidatePaint(a.h)
}

func statusText(s tasks.Status) string {
	if s == "" {
		return tr("status.all")
	}
	return tr("status." + string(s))
}

func actionText(action tasks.Action) string { return tr("action." + string(action)) }

func blankActionText(action tasks.Action) string {
	if action == tasks.NoAction {
		return tr("action.blankNone")
	}
	return actionText(action)
}

func (a *app) categoryText(id string) string {
	if id == "" {
		return tr("category.uncategorized")
	}
	return a.state.CategoryName(id)
}

func repeatText(task tasks.Task) string {
	if !task.Repeats() {
		return "—"
	}
	key := "repeat." + string(task.Repeat.Unit)
	if task.Repeat.Every == 1 {
		return tr(key + ".single")
	}
	return tr(key+".interval", task.Repeat.Every)
}

func shortWeekday(day int) string { return tr("weekday.short." + strconv.Itoa(day+1)) }
func weekdayText(day int) string  { return tr("weekday.full." + strconv.Itoa(day+1)) }
func monthText(date time.Time) string {
	return tr("calendar.monthHeading", date.Year(), tr("month."+strconv.Itoa(int(date.Month()))))
}

func colorText(color tasks.Color) string {
	key := "color." + color.ID
	if text := tr(key); text != key {
		return text
	}
	return color.Label
}

func colorGroupText(label string) string {
	switch label {
	case "常用色":
		return tr("color.group.standard")
	case "柔和色":
		return tr("color.group.soft")
	case "深色":
		return tr("color.group.dark")
	case "自定义":
		return tr("color.group.custom")
	}
	return label
}
