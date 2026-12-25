//go:build cgo

package winui

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"todo-desktop/internal/tasks"
)

func TestTimelineChildPreview(t *testing.T) {
	for _, tc := range []struct {
		name     string
		child    tasks.Subtask
		preview  [2]tasks.Day
		viewport [2]tasks.Day
		want     [2]tasks.Day
		mode     string
	}{
		{name: "inherited", want: [2]tasks.Day{"2026-12-12", "2026-12-22"}},
		{name: "explicit date and clock groups", child: tasks.Subtask{Start: "2026-12-14", Clock: "08:00", Deadline: "2026-12-18", DeadlineClock: "17:00"}, want: [2]tasks.Day{"2026-12-14", "2026-12-18"}},
		{name: "explicit date-only groups", child: tasks.Subtask{Start: "2026-12-14", Deadline: "2026-12-18"}, want: [2]tasks.Day{"2026-12-14", "2026-12-18"}},
		{name: "clock-only groups follow effective schedule", child: tasks.Subtask{Clock: "08:00", DeadlineClock: "17:00"}, want: [2]tasks.Day{"2026-12-12", "2026-12-22"}},
		{name: "explicit start inherited deadline", child: tasks.Subtask{Start: "2026-12-14", Clock: "08:00"}, want: [2]tasks.Day{"2026-12-14", "2026-12-22"}},
		{name: "inherited start explicit deadline", child: tasks.Subtask{Deadline: "2026-12-18", DeadlineClock: "17:00"}, want: [2]tasks.Day{"2026-12-12", "2026-12-18"}},
		{name: "resize start", preview: [2]tasks.Day{"2026-12-14", "2026-12-20"}, want: [2]tasks.Day{"2026-12-14", "2026-12-20"}},
		{name: "move crosses explicit child start", child: tasks.Subtask{Start: "2026-12-11", Deadline: "2026-12-18"}, want: [2]tasks.Day{"2026-12-12", "2026-12-18"}},
		{name: "resize crosses entire child range", child: tasks.Subtask{Start: "2026-12-11", Deadline: "2026-12-12"}, preview: [2]tasks.Day{"2026-12-14", "2026-12-20"}, want: [2]tasks.Day{"2026-12-14", "2026-12-14"}},
		{name: "clamp before viewport filtering", child: tasks.Subtask{Start: "2026-12-11", Deadline: "2026-12-12"}, preview: [2]tasks.Day{"2026-12-14", "2026-12-20"}, viewport: [2]tasks.Day{"2026-12-14", "2026-12-14"}, want: [2]tasks.Day{"2026-12-14", "2026-12-14"}},
		{name: "clamp removes early viewport hit", child: tasks.Subtask{Start: "2026-12-11", Deadline: "2026-12-12"}, preview: [2]tasks.Day{"2026-12-14", "2026-12-20"}, viewport: [2]tasks.Day{"2026-12-11", "2026-12-12"}},
		{name: "resize deadline", preview: [2]tasks.Day{"2026-12-10", "2026-12-24"}, want: [2]tasks.Day{"2026-12-10", "2026-12-24"}},
		{name: "reversed mixed range normalizes", child: tasks.Subtask{Deadline: "2026-12-11"}, want: [2]tasks.Day{"2026-12-12", "2026-12-12"}},
		{name: "start-only preview", preview: [2]tasks.Day{"2026-12-12", ""}, want: [2]tasks.Day{"2026-12-12", "2026-12-12"}},
		{name: "deadline-only preview", preview: [2]tasks.Day{"", "2026-12-22"}, want: [2]tasks.Day{"2026-12-22", "2026-12-22"}},
		{name: "preview enters viewport", viewport: [2]tasks.Day{"2026-12-21", "2026-12-31"}, want: [2]tasks.Day{"2026-12-12", "2026-12-22"}},
		{name: "preview exits viewport", viewport: [2]tasks.Day{"2026-12-01", "2026-12-11"}},
		{name: "undated preview keeps fallback", mode: "undated"},
		{name: "invalid child stays hidden", child: tasks.Subtask{Start: "invalid"}},
		{name: "no drag", mode: "none", want: [2]tasks.Day{"2026-12-10", "2026-12-20"}},
		{name: "unmoved drag", mode: "unmoved", want: [2]tasks.Day{"2026-12-10", "2026-12-20"}},
		{name: "other parent", mode: "other", want: [2]tasks.Day{"2026-12-10", "2026-12-20"}},
		{name: "recurring parent", mode: "recurring"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			child := tc.child
			child.ID, child.Title = "child", "Child"
			child.Statuses = map[tasks.Day]tasks.Status{"": tasks.Done}
			parent := tasks.Task{ID: "parent", Start: "2026-12-10", Clock: "09:00", Deadline: "2026-12-20", DeadlineClock: "18:00", Subtasks: []tasks.Subtask{child}}
			if tc.mode == "recurring" {
				parent.Repeat = tasks.Repeat{Unit: tasks.Daily, Every: 1}
				parent.Deadline, parent.DeadlineClock = "", ""
			}
			state := tasks.State{Tasks: []tasks.Task{parent}}
			from, to := tc.viewport[0], tc.viewport[1]
			if from == "" {
				from, to = "2026-12-01", "2026-12-31"
			}
			row := imguiTimelineTaskRow{task: parent, anchor: tasks.Occurrence{Task: parent, Day: parent.Start, Status: tasks.Pending}, children: make(map[string][]tasks.SubtaskTimelineItem)}
			for _, item := range state.SubtaskTimeline(from, to, tasks.Filter{}, time.Time{}) {
				row.children[item.Subtask.ID] = append(row.children[item.Subtask.ID], item)
				// Use the real occurrence, including resolved status/deadline fields,
				// just as the board does rather than a partially constructed anchor.
				if !parent.Repeats() {
					row.anchor = item.Occurrence
				}
			}
			snapshot := func(value any) string {
				t.Helper()
				data, err := json.Marshal(value)
				if err != nil {
					t.Fatal(err)
				}
				return string(data)
			}
			beforeState, beforeChildren, beforeAnchor := snapshot(state), snapshot(row.children), snapshot(row.anchor)
			drag := &imguiTimelineDrag{ref: row.anchor.Ref(), moved: true, previewStart: tc.preview[0], previewDeadline: tc.preview[1]}
			if tc.preview == ([2]tasks.Day{}) && tc.mode != "undated" {
				drag.previewStart, drag.previewDeadline = "2026-12-12", "2026-12-22"
			}
			switch tc.mode {
			case "none":
				drag = nil
			case "unmoved":
				drag.moved = false
			case "other":
				drag.ref.TaskID = "other"
			}
			got := timelineChildPreview(row, drag, from, to)
			if !reflect.DeepEqual(got.task, row.task) || !reflect.DeepEqual(got.anchor, row.anchor) {
				t.Fatal("preview changed parent or undated fallback occurrence")
			}
			if tc.mode == "recurring" {
				if !reflect.DeepEqual(got.children, row.children) {
					t.Fatal("preview changed recurring occurrences")
				}
			} else if items := got.children[child.ID]; tc.want == ([2]tasks.Day{}) {
				if len(items) != 0 {
					t.Fatalf("expected hidden marker, got %+v", items)
				}
			} else {
				if len(items) != 1 || items[0].Start != tc.want[0] || items[0].End != tc.want[1] {
					t.Fatalf("preview markers = %+v, want %v", items, tc.want)
				}
				if items[0].Ref() != row.anchor.Ref() || !reflect.DeepEqual(items[0].Occurrence, row.anchor) || !reflect.DeepEqual(items[0].Subtask, child) {
					t.Fatal("marker lost original occurrence, status, or child schedule")
				}
			}
			if snapshot(state) != beforeState || snapshot(row.children) != beforeChildren || snapshot(row.anchor) != beforeAnchor {
				t.Fatal("preview mutated persisted state or cached row data")
			}
		})
	}
}
