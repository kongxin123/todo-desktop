package winui

import (
	"testing"
	"time"

	"todo-desktop/internal/tasks"
)

func TestFollowSystemThemeTracksWindowsWithoutRepaintingHiddenWindows(t *testing.T) {
	original := readSystemDarkMode
	t.Cleanup(func() { readSystemDarkMode = original })
	dark := true
	readSystemDarkMode = func() bool { return dark }

	a := &app{state: tasks.DefaultState()}
	a.state.Settings.UseThemeMode(tasks.ThemeModeSystem)
	if got := a.darkMode(); !got {
		t.Fatal("system mode did not report the Windows dark setting")
	}
	now := time.Now()
	a.tickSystemTheme(now)
	if a.systemDark == nil || !*a.systemDark {
		t.Fatal("the first tick did not cache the Windows dark setting")
	}
	// Within the poll interval the cached value is reused, even if Windows changed.
	dark = false
	a.tickSystemTheme(now.Add(time.Second))
	if !*a.systemDark {
		t.Fatal("a tick inside the poll interval reread Windows")
	}
	a.tickSystemTheme(now.Add(systemThemePoll))
	if *a.systemDark {
		t.Fatal("a later tick did not notice the Windows light setting")
	}
	if a.darkMode() {
		t.Fatal("darkMode still reported dark after Windows switched to light")
	}
	// A manual choice never reads or follows Windows.
	a.state.Settings.UseThemeMode(tasks.ThemeModeManual)
	a.resetSystemThemeCache()
	dark = true
	a.tickSystemTheme(time.Now().Add(2 * systemThemePoll))
	if a.systemDark != nil || a.darkMode() {
		t.Fatal("manual theme mode followed the Windows setting")
	}
}
