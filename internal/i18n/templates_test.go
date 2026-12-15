package i18n_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"todo-desktop/internal/i18n"
)

func TestExportTemplatesWritesBuiltInPacks(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "languages")
	if err := i18n.ExportTemplates(dir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"en.json", "zh-cn.json", "zh-tw.json"} {
		want, err := os.ReadFile(filepath.Join("packs", name))
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s is not a complete copy of the built-in pack", name)
		}
	}
	// The exported folder must load cleanly and keep the built-in order.
	set, problems := i18n.Load(dir)
	if len(problems) != 0 {
		t.Fatalf("exported packs have errors: %v", problems)
	}
	if got := set.Choices(); len(got) != 3 {
		t.Fatalf("loaded %d languages, want 3", len(got))
	}
}

func TestExportTemplatesPreservesEditsAndFillsMissingFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "languages")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "en.json")
	edited := []byte("translation in progress\n")
	if err := os.WriteFile(path, edited, 0600); err != nil {
		t.Fatal(err)
	}
	if err := i18n.ExportTemplates(dir); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, edited) {
		t.Error("export overwrote an existing pack")
	}
	for _, name := range []string{"zh-cn.json", "zh-tw.json"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("missing pack was not restored: %v", err)
		}
	}
}

func TestExportTemplatesRefreshesAnUnchangedOlderPack(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "languages")
	if err := i18n.ExportTemplates(dir); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "zh-cn.json")
	current, err := os.ReadFile(filepath.Join("packs", "zh-cn.json"))
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a pack written by an earlier release: the same text, minus the
	// messages that release did not have.
	var pack struct {
		Version  int               `json:"version"`
		Locale   string            `json:"locale"`
		Name     string            `json:"name"`
		Messages map[string]string `json:"messages"`
	}
	if err := json.Unmarshal(current, &pack); err != nil {
		t.Fatal(err)
	}
	delete(pack.Messages, "notifications.title")
	delete(pack.Messages, "settings.reminders.title")
	older, err := json.MarshalIndent(pack, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(older, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	if err := i18n.ExportTemplates(dir); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, current) {
		t.Error("a complete, unchanged copy of an older built-in pack was not refreshed")
	}
	set, problems := i18n.Load(dir)
	if len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
	if text := set.Resolve("zh-cn").Text("notifications.title"); text != "通知" {
		t.Errorf("notifications.title = %q after refresh", text)
	}
}

func TestExportTemplatesKeepsAnEditedCopyOfAnOlderPack(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "languages")
	if err := i18n.ExportTemplates(dir); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "zh-tw.json")
	current, err := os.ReadFile(filepath.Join("packs", "zh-tw.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pack struct {
		Version  int               `json:"version"`
		Locale   string            `json:"locale"`
		Name     string            `json:"name"`
		Messages map[string]string `json:"messages"`
	}
	if err := json.Unmarshal(current, &pack); err != nil {
		t.Fatal(err)
	}
	delete(pack.Messages, "notifications.title")
	pack.Messages["settings.title"] = "我的設定"
	edited, err := json.MarshalIndent(pack, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(edited, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	if err := i18n.ExportTemplates(dir); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, append(edited, '\n')) {
		t.Error("export replaced a pack containing an edited translation")
	}
}
