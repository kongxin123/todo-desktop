package i18n

import (
	"errors"
	"os"
	"path/filepath"
)

// ExportTemplates writes missing copies of the built-in packs without replacing
// existing files. Load ignores the templates subdirectory.
func ExportTemplates(languageDir string) error {
	dir := filepath.Join(languageDir, "templates")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	for _, pack := range []struct {
		name string
		data []byte
	}{
		{"en.json", embeddedEnglish},
		{"zh-cn.json", embeddedChinese},
		{"zh-tw.json", embeddedTaiwanese},
	} {
		if err := writeTemplate(filepath.Join(dir, pack.name), pack.data); err != nil {
			return err
		}
	}
	return nil
}

func writeTemplate(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}
