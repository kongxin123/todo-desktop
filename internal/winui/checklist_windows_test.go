package winui

import (
	"reflect"
	"testing"

	"todo-desktop/internal/tasks"
)

func TestChecklistColumnsAlwaysEndWithUncategorized(t *testing.T) {
	state := tasks.DefaultState()
	ids, names := checklistColumnIDs(state)
	if want := []string{""}; !reflect.DeepEqual(ids, want) || !reflect.DeepEqual(names, []string{tasks.DefaultCategoryName}) {
		t.Fatalf("empty state columns = %v %v, want one %q column", ids, names, tasks.DefaultCategoryName)
	}
	state.Categories = []tasks.Category{{ID: "work", Name: "工作"}, {ID: "life", Name: "生活"}}
	ids, names = checklistColumnIDs(state)
	if want := []string{"work", "life", ""}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("column IDs = %v, want defined order then 未分类 %v", ids, want)
	}
	if want := []string{"工作", "生活", tasks.DefaultCategoryName}; !reflect.DeepEqual(names, want) {
		t.Fatalf("column names = %v, want %v", names, want)
	}
}
