package tasks_test

import (
	"path/filepath"
	"testing"

	"todo-desktop/internal/tasks"
)

// The accent setting reserves zero and the DefaultAccent sentinel for "use
// the built-in accent", so a saved black accent must resolve to black while
// an old zero-value setting keeps the built-in blue.
func TestEffectiveAccentReservesZeroAndDefaultForBuiltIn(t *testing.T) {
	for _, test := range []struct {
		accent int
		want   uint32
	}{
		{tasks.DefaultAccent, 0},
		{0, 0},
		{0x010101, 0x010101}, // black is a real accent, saved just above zero
		{0x409eff, 0x409eff},
		{0xffffff, 0xffffff},
	} {
		s := tasks.Settings{Accent: test.accent}
		if got := s.EffectiveAccent(); got != test.want {
			t.Fatalf("EffectiveAccent(%d) = %#x, want %#x", test.accent, got, test.want)
		}
	}
}

func TestStoreRejectsOutOfRangeAccent(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	store := openDB(t, path, "")
	set := func(accent int) error {
		return store.Update(func(s *tasks.State) error { s.Settings.Accent = accent; return nil })
	}
	for _, accent := range []int{tasks.DefaultAccent - 1, 0x1000000, 1 << 30} {
		if err := set(accent); err == nil {
			t.Fatalf("accepted an out-of-range accent %d", accent)
		}
	}
	for _, accent := range []int{tasks.DefaultAccent, 0, 0x010101, 0xffffff} {
		if err := set(accent); err != nil {
			t.Fatalf("rejected a valid accent %d: %v", accent, err)
		}
		if got := store.Snapshot().Settings.Accent; got != accent {
			t.Fatalf("saved accent %d read back as %d", accent, got)
		}
	}
}
