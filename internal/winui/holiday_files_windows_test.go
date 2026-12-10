package winui

import (
	"slices"
	"testing"
	unicodeUTF16 "unicode/utf16"
)

func TestHolidayFilePickerHandlesSingleAndMultiplePaths(t *testing.T) {
	const dir = `C:\班休资料\年度 公告`
	for _, tt := range []struct {
		name, names string
		separator   string
		want        []string
	}{
		{"single", "2028.json\x00", `\`, []string{dir + `\2028.json`}},
		{"multiple", "2028.json\x00下一年.json\x00\x00", "\x00", []string{dir + `\2028.json`, dir + `\下一年.json`}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			prefix := dir + tt.separator
			buffer := unicodeUTF16.Encode([]rune(prefix + tt.names))
			if got, err := selectedHolidayFilePaths(buffer, len(unicodeUTF16.Encode([]rune(prefix)))); err != nil || !slices.Equal(got, tt.want) {
				t.Fatalf("paths = %v, err = %v; want %v", got, err, tt.want)
			}
		})
	}
}
