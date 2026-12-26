package i18n_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"todo-desktop/internal/i18n"
)

func TestBuiltinPacksProvideEveryLanguage(t *testing.T) {
	dir := t.TempDir()
	if err := i18n.ExportTemplates(dir); err != nil {
		t.Fatal(err)
	}
	set, problems := i18n.Load(dir)
	if len(problems) != 0 {
		t.Fatalf("exported templates have errors: %v", problems)
	}
	for _, id := range []string{"en", "zh-cn", "zh-tw"} {
		catalog := set.Lookup(id)
		if catalog == nil || !strings.EqualFold(catalog.ID(), id) {
			t.Fatalf("built-in language %q is missing", id)
		}
		if catalog.Text("settings.title") == "settings.title" {
			t.Errorf("built-in language %q has no translations", id)
		}
	}
	if got := set.Resolve("zh-tw"); got.ID() != "zh-tw" {
		t.Errorf("Resolve(zh-tw) = %q, want zh-tw", got.ID())
	}
	if got := set.Lookup("zh-tw").Text("settings.title"); got != "設定" {
		t.Errorf("Traditional Chinese settings title = %q, want 設定", got)
	}
}

func TestTimelineAdaptiveSettingsInEveryBuiltinPack(t *testing.T) {
	set, problems := i18n.Load(t.TempDir())
	if len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
	for _, tc := range []struct {
		locale string
		label  string
	}{
		{"zh-cn", "自适应展示"},
		{"zh-tw", "自適應展示"},
		{"en", "Adaptive display"},
	} {
		catalog := set.Resolve(tc.locale)
		if got := catalog.Text("settings.timeline.adaptive"); got != tc.label {
			t.Errorf("%s adaptive label = %q, want %q", tc.locale, got, tc.label)
		}
		for _, key := range []string{"settings.timeline.title", "settings.timeline.adaptive_hint", "storage.migrate.timelineAdaptive"} {
			if text := catalog.Text(key); text == key || strings.TrimSpace(text) == "" {
				t.Errorf("%s is missing %s", tc.locale, key)
			}
		}
	}
}

func TestExternalPackOverridesBuiltInOfSameLocale(t *testing.T) {
	dir := t.TempDir()
	pack := `{"version":1,"locale":"zh-cn","name":"简体中文（自定义）","messages":{"settings.title":"自定义设置"}}`
	if err := os.WriteFile(filepath.Join(dir, "zh-cn.json"), []byte(pack), 0600); err != nil {
		t.Fatal(err)
	}
	set, problems := i18n.Load(dir)
	if len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
	got := set.Resolve("zh-cn")
	if name := got.Name(); name != "简体中文（自定义）" {
		t.Errorf("external pack did not replace the built-in name: %q", name)
	}
	if text := got.Text("settings.title"); text != "自定义设置" {
		t.Errorf("settings.title = %q, want the edited text", text)
	}
	// A partly translated pack keeps the built-in text of the same language
	// for the messages it leaves out, so a notification or any other message
	// added by a later release still appears in Chinese.
	if text := got.Text("settings.language"); text != "界面语言" {
		t.Errorf("settings.language = %q, want the built-in Simplified Chinese text", text)
	}
	if choices := set.Choices(); len(choices) != 3 || choices[0].ID() != "zh-cn" {
		t.Errorf("the replaced built-in moved in the language list: %v", choices)
	}
}

func TestExternalPackKeepsItsLanguageForMessagesItOmits(t *testing.T) {
	// An installed file from an older release has no notification messages.
	// Those entries must not fall back to English.
	old := `{"version":1,"locale":"zh-tw","name":"繁體中文","messages":{"settings.title":"自訂設定"}}`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "zh-tw.json"), []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	set, problems := i18n.Load(dir)
	if len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
	tw := set.Resolve("zh-tw")
	if got := tw.Text("settings.title"); got != "自訂設定" {
		t.Errorf("edited text = %q", got)
	}
	if got := tw.Text("notifications.title"); got != "通知" {
		t.Errorf("notifications.title = %q, want the built-in Traditional text", got)
	}
	if got := tw.Text("settings.reminders.title"); got != "逾期與提前提醒" {
		t.Errorf("settings.reminders.title = %q", got)
	}
	// A locale with no built-in still falls back to English.
	other := `{"version":1,"locale":"fr","name":"Français","messages":{"settings.title":"Paramètres"}}`
	if err := os.WriteFile(filepath.Join(dir, "fr.json"), []byte(other), 0600); err != nil {
		t.Fatal(err)
	}
	set, problems = i18n.Load(dir)
	if len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
	if got := set.Resolve("fr").Text("notifications.title"); got != "Notifications" {
		t.Errorf("French notifications.title = %q, want the English text", got)
	}
}

func TestEmptySettingUsesTheLoadedDefaultLanguage(t *testing.T) {
	dir := t.TempDir()
	pack := `{"version":1,"locale":"zh-cn","name":"简体中文（自定义）","messages":{"settings.title":"自定义设置"}}`
	if err := os.WriteFile(filepath.Join(dir, "zh-cn.json"), []byte(pack), 0600); err != nil {
		t.Fatal(err)
	}
	set, problems := i18n.Load(dir)
	if len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
	// Databases saved before language selection carry an empty setting. It
	// must resolve to the loaded Simplified Chinese pack, not the embedded one.
	if got := set.Resolve("").Text("settings.title"); got != "自定义设置" {
		t.Errorf("empty setting = %q, want the edited zh-cn text", got)
	}
}

func TestRobotSecretFieldsHaveEyeTooltipsInEveryPack(t *testing.T) {
	set, problems := i18n.Load(t.TempDir())
	if len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
	for _, id := range []string{"zh-cn", "zh-tw", "en"} {
		catalog := set.Resolve(id)
		for _, key := range []string{"settings.robot.reveal", "settings.robot.hide"} {
			text := catalog.Text(key)
			if text == key || strings.TrimSpace(text) == "" {
				t.Errorf("%s is missing %s", id, key)
			}
		}
		if text := catalog.Text("settings.robot.show_secrets"); text != "settings.robot.show_secrets" {
			t.Errorf("%s still defines the removed plaintext switch: %q", id, text)
		}
	}
}

// An installed pack from an earlier release can carry a message whose
// placeholder set changed in this release. The rest of that pack must still
// load, and only that message falls back to the built-in text of its language.
func TestExternalPackKeepsOtherMessagesWhenOneHasOldPlaceholders(t *testing.T) {
	dir := t.TempDir()
	old := `{"version":1,"locale":"zh-cn","name":"简体中文（自定义）","messages":{"settings.title":"自定义设置","board.help.shortcuts":"左键：{1}    右键：{2}    双击：{3}"}}`
	if err := os.WriteFile(filepath.Join(dir, "zh-cn.json"), []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	set, problems := i18n.Load(dir)
	if len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
	zh := set.Resolve("zh-cn")
	if got := zh.Text("settings.title"); got != "自定义设置" {
		t.Fatalf("edited text = %q", got)
	}
	if got := zh.Text("board.help.shortcuts", "a", "b", "c", "d", "e"); !strings.Contains(got, "滚轮单击：d") || !strings.Contains(got, "滚轮双击：e") {
		t.Fatalf("outdated shortcuts text = %q, want built-in text with all five slots", got)
	}
}
