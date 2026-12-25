//go:build cgo

package winui

import (
	"testing"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
	"todo-desktop/internal/theme"
)

func TestTimelineChildScheduleUsesRecessiveParentTintAcrossThemes(t *testing.T) {
	panels := []uint32{0, 0xffffff, 0x777777, 0xfff7e9, 0x0f2634}
	parents := []uint32{0, 0xffffff, 0x777777, 0x337ecc, 0xa1c6ff}
	for _, preset := range theme.BuiltInPresets() {
		p := preset.Scheme.Palette()
		panels = append(panels, p.Panel)
		parents = append(parents, p.Accent, p.Muted)
	}
	for _, color := range tasks.Colors {
		parents = append(parents, color.RGB)
	}
	for _, panel := range panels {
		for _, parent := range parents {
			for _, parentFill := range []uint32{parent, blendTimeline(parent, panel, .25)} {
				child, edge := timelineChildSchedulePaint(parentFill, panel)
				if edge != ui.NoColor {
					t.Fatalf("child background must not introduce an outline: %#x", edge)
				}
				if ratio := theme.Contrast(child, panel); ratio > 2 {
					t.Fatalf("child #%06x on panel #%06x is heavier than a quiet background: contrast %.2f", child, panel, ratio)
				}
				// A child keeps its parent's hue by moving each channel toward the
				// actual theme surface, never toward a synthetic black/white edge.
				for _, shift := range []uint{0, 8, 16} {
					got, surface, source := int(child>>shift&255), int(panel>>shift&255), int(parentFill>>shift&255)
					if got < min(surface, source) || got > max(surface, source) {
						t.Fatalf("child #%06x left the parent #%06x / surface #%06x color family", child, parentFill, panel)
					}
					if max(got-surface, surface-got) > 48 {
						t.Fatalf("child #%06x is too far from surface #%06x", child, panel)
					}
				}
			}
		}
	}
}

func TestTimelineChildClosedTextRemainsReadableOnCardAndHover(t *testing.T) {
	for _, preset := range theme.BuiltInPresets() {
		p := preset.Scheme.Palette()
		for _, fill := range []uint32{p.Panel, p.Hover, 0x777777} {
			for _, status := range []tasks.Status{tasks.Pending, tasks.Active, tasks.Done, tasks.Canceled} {
				ink := timelineChildTextInk(status, fill, p.Ink, p.Muted)
				if ratio := theme.Contrast(ink, fill); ratio < 4.5 {
					t.Errorf("child status %s text #%06x on #%06x has contrast %.2f < 4.5", status, ink, fill, ratio)
				}
			}
		}
	}
	const panel, ink, muted = uint32(0xffffff), uint32(0x303133), uint32(0x909399)
	closed := timelineChildTextInk(tasks.Done, panel, ink, muted)
	if closed == ink || closed == muted {
		t.Fatalf("closed child should use a readable subdued shade, got #%06x", closed)
	}
}

func TestTimelineChildSchedulePaintUsesEachChildOccurrenceStatus(t *testing.T) {
	const from = tasks.Day("2026-12-21")
	child := tasks.Subtask{ID: "child", Statuses: map[tasks.Day]tasks.Status{from: tasks.Done, from.Add(1): tasks.Canceled}}
	parent := tasks.Task{ID: "parent", Start: from, Repeat: tasks.Repeat{Unit: tasks.Daily, Every: 1}, Subtasks: []tasks.Subtask{child}}
	const color, panel = uint32(0x64748b), uint32(0xffffff)
	pendingFill, pendingEdge := timelineChildSchedulePaint(color, panel)
	closedFill, closedEdge := timelineChildSchedulePaint(blendTimeline(color, panel, .25), panel)
	if pendingFill == closedFill {
		t.Fatal("fixture must distinguish closed child marks from pending ones")
	}
	for _, parentStatus := range []tasks.Status{tasks.Pending, tasks.Done} {
		for index := 0; index < 3; index++ {
			item := tasks.SubtaskTimelineItem{Occurrence: tasks.Occurrence{Task: parent, Day: from.Add(index), Status: parentStatus}, Subtask: child}
			fill, edge := timelineChildOccurrencePaint(item, color, panel)
			wantFill, wantEdge := pendingFill, pendingEdge
			if index < 2 {
				wantFill, wantEdge = closedFill, closedEdge
			}
			if fill != wantFill || edge != wantEdge {
				t.Errorf("day %s parent %s: child paint #%06x/%#x, want #%06x/%#x", item.Day, parentStatus, fill, edge, wantFill, wantEdge)
			}
		}
	}
}

func TestTimelineChildScheduleIsAnInsetDateBlockNotAnUnderline(t *testing.T) {
	const from, to = tasks.Day("2026-12-01"), tasks.Day("2026-12-31")
	for _, dayWidth := range []float32{1.2, 32, 76} {
		for _, bounds := range [][2]tasks.Day{
			{from, from}, {from.Add(9), from.Add(10)}, {from.Add(20), to},
			{"2026-11-25", from.Add(3)}, {to.Add(-2), "2027-01-08"},
		} {
			row := imguiBoardRect{40, 80, 31 * dayWidth, 32}
			bar, ok := timelineBarRect(row, tasks.TimelineItem{Start: bounds[0], End: bounds[1]}, from, to, dayWidth)
			if !ok {
				t.Fatal("fixture must have a visible schedule")
			}
			mark := timelineChildScheduleMarkRect(bar)
			if mark.x != bar.x || mark.w != bar.w || mark.y != row.y+4 || mark.h != row.h-8 {
				t.Fatalf("child dates must stay in a rounded inset chip, never a separate bottom rule: bar=%+v mark=%+v", bar, mark)
			}
		}
	}
}
