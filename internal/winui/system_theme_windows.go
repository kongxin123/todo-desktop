package winui

import (
	"errors"
	"time"

	"golang.org/x/sys/windows/registry"

	"todo-desktop/internal/tasks"
)

// systemAppThemeKey is the Windows setting behind Settings → Personalization →
// Colors → "Choose your default app mode". Reading it is a local preference
// lookup; nothing leaves the machine.
const systemAppThemeKey = `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`

// readSystemDarkMode reports whether apps are currently in dark mode. A
// missing value (older Windows or a locked-down key) reads as light, which is
// also the default the built-in light theme matches. Tests replace it.
var readSystemDarkMode = readSystemDarkModeRegistry

func readSystemDarkModeRegistry() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, systemAppThemeKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	value, _, err := key.GetIntegerValue("AppsUseLightTheme")
	if errors.Is(err, registry.ErrNotExist) {
		return false
	}
	if err != nil {
		return false
	}
	return value == 0
}

// systemThemePoll is how often a following install rechecks the Windows mode
// while its window is visible. The WM_SETTINGCHANGE message is not reliable
// for every Windows build, so the poll is the dependable path; it is one
// registry read on the existing one-second clock timer.
const systemThemePoll = 2 * time.Second

// darkMode reports the Windows app mode this app should follow. A manual
// selection ignores it, so the value stays false there.
func (a *app) darkMode() bool {
	if a.state.Settings.EffectiveThemeMode() != tasks.ThemeModeSystem {
		return false
	}
	if a.systemDark == nil {
		return readSystemDarkMode()
	}
	return *a.systemDark
}

// tickSystemTheme refreshes the cached Windows mode and repaints when it
// changed. Only following installs read the registry, and only while the
// window is on screen.
func (a *app) tickSystemTheme(now time.Time) {
	if a.state.Settings.EffectiveThemeMode() != tasks.ThemeModeSystem {
		return
	}
	if now.Before(a.systemThemeAt) {
		return
	}
	a.systemThemeAt = now.Add(systemThemePoll)
	dark := readSystemDarkMode()
	if a.systemDark != nil && *a.systemDark == dark {
		return
	}
	a.systemDark = &dark
	if a.imgui != nil && visible(a.h) && !minimized(a.h) {
		invalidatePaint(a.h)
	}
}

// resetSystemThemeCache forces the next tick to read Windows again, so a
// saved theme-mode change shows up immediately rather than after the poll.
func (a *app) resetSystemThemeCache() {
	a.systemDark = nil
	a.systemThemeAt = time.Time{}
}
