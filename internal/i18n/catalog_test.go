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
	// Missing keys still fall back to the built-in English text.
	if text := got.Text("settings.language"); text == "settings.language" || text == "" {
		t.Errorf("missing key did not fall back: %q", text)
	}
	if choices := set.Choices(); len(choices) != 3 || choices[0].ID() != "zh-cn" {
		t.Errorf("the replaced built-in moved in the language list: %v", choices)
	}
}
