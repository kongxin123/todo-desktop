package tasks_test

import (
	"fmt"
	"math"
	"testing"

	"todo-desktop/internal/tasks"
)

func columnSum(widths []float32, gap float32) float32 {
	total := gap * float32(len(widths)-1)
	for _, width := range widths {
		total += width
	}
	return total
}

func TestColumnWidthsFitEveryCategoryWhenPossible(t *testing.T) {
	ids := []string{"a", "b", "c"}
	for _, board := range []float32{900, 1200} {
		widths := tasks.ChecklistColumnWidths(nil, ids, board, 22, tasks.DefaultChecklistMinColumns)
		if sum := columnSum(widths, 22); sum > board+.5 {
			t.Fatalf("board %.0f: columns take %.1f and would scroll", board, sum)
		}
		if widths[0] != widths[1] || widths[1] != widths[2] {
			t.Fatalf("unsaved columns should share equally: %v", widths)
		}
	}
}

func TestColumnWidthsKeepSavedWidthsAndShareTheRest(t *testing.T) {
	widths := tasks.ChecklistColumnWidths(map[string]int{"a": 320, "": 180}, []string{"a", "b", ""}, 1000, 22, 3)
	if widths[0] != 320 || widths[2] != 180 {
		t.Fatalf("saved widths were not kept: %v", widths)
	}
	if want := float32(1000 - 320 - 180 - 2*22); widths[1] != want {
		t.Fatalf("unsaved column = %.1f, want the remaining %.1f", widths[1], want)
	}
}

func TestColumnWidthsKeepTheMinimumColumnsInView(t *testing.T) {
	for _, minVisible := range []int{1, 3, 6} {
		ids := make([]string, 10)
		for i := range ids {
			ids[i] = fmt.Sprintf("c%d", i)
		}
		board := float32(900)
		widths := tasks.ChecklistColumnWidths(nil, ids, board, 22, minVisible)
		visible := 0
		for used := float32(0); visible < len(widths); visible++ {
			next := widths[visible]
			if visible > 0 {
				next += 22
			}
			if used+next > board+1 { // allow for sub-pixel rounding of equal shares
				break
			}
			used += next
		}
		if visible < minVisible {
			t.Fatalf("minVisible %d: only %d columns fit (width %.1f): %v", minVisible, visible, widths[0], widths)
		}
		if widths[0] < tasks.MinColumnWidth {
			t.Fatalf("minVisible %d: columns narrower than %d: %.1f", minVisible, tasks.MinColumnWidth, widths[0])
		}
	}
}

func TestColumnWidthsScrollWithoutWideningBeyondTheMinimum(t *testing.T) {
	// Fewer minimum columns than categories: the rest must be reachable by
	// scrolling rather than squeezed below the readable minimum width.
	ids := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"}
	widths := tasks.ChecklistColumnWidths(nil, ids, 900, 22, 1)
	if widths[0] < tasks.MinColumnWidth {
		t.Fatalf("column %.1f is below the minimum %d", widths[0], tasks.MinColumnWidth)
	}
	if sum := columnSum(widths, 22); sum <= 900 {
		t.Fatalf("expected the board to scroll; columns total %.1f", sum)
	}
	if math.Abs(float64(widths[0]-widths[9])) > .01 {
		t.Fatalf("unsaved columns should stay equal: %v", widths)
	}
}
