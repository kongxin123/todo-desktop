package i18n_test

import (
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
