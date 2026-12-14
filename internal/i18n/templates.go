package i18n

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
)

var builtInTemplates = map[string][]byte{
	"en.json":    embeddedEnglish,
	"zh-cn.json": embeddedChinese,
	"zh-tw.json": embeddedTaiwanese,
}

// BuiltInTemplates returns independent copies of the complete built-in JSON packs.
func BuiltInTemplates() map[string][]byte {
	files := make(map[string][]byte, len(builtInTemplates))
	for name, data := range builtInTemplates {
		files[name] = bytes.Clone(data)
	}
	return files
}

// ExportTemplates writes missing copies of the built-in packs directly into
// languageDir without replacing existing files. The three built-in locales
// therefore live in the same folder as user packs, and editing one takes
// effect after Rescan.
func ExportTemplates(languageDir string) error {
	if err := os.MkdirAll(languageDir, 0700); err != nil {
		return err
	}
	for name, data := range builtInTemplates {
		if err := writeTemplate(filepath.Join(languageDir, name), data); err != nil {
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
