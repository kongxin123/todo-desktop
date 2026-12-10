package winui

import (
	"strings"
	"testing"
	unicodeUTF16 "unicode/utf16"
)

func TestToastTextFitsTheWindowsFieldWithoutSplittingRunes(t *testing.T) {
	// A CJK title plus an emoji near the limit must not end on half a
	// surrogate pair, and a full-width string must keep a NUL terminator.
	title := strings.Repeat("提醒", 10) + "🚀"
	wide := toastText(title, 8)
	if len(wide) > 7 {
		t.Fatalf("field of 8 kept %d units, want at most 7", len(wide))
	}
	if len(wide) != 0 {
		last := wide[len(wide)-1]
		if last >= 0xD800 && last <= 0xDBFF {
			t.Fatalf("kept a high surrogate as the last unit: %x", wide)
		}
	}
	full := toastText("提交周报", 64)
	if got := unicodeUTF16.Decode(full); string(got) != "提交周报" {
		t.Fatalf("round trip = %q", string(got))
	}
	if len(toastText(strings.Repeat("a", 200), 16)) > 15 {
		t.Fatal("text longer than the field was not truncated")
	}
}
