package i18n_test

import (
	"bytes"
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
		got, err := os.ReadFile(filepath.Join(dir, "templates", name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s is not a complete copy of the built-in pack", name)
		}
	}
}

func TestExportTemplatesPreservesEditsAndFillsMissingFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "languages")
	templates := filepath.Join(dir, "templates")
	if err := os.MkdirAll(templates, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(templates, "en.json")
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
		t.Error("export overwrote an existing template")
	}
	for _, name := range []string{"zh-cn.json", "zh-tw.json"} {
		if _, err := os.Stat(filepath.Join(templates, name)); err != nil {
			t.Errorf("missing template was not restored: %v", err)
		}
	}
}
