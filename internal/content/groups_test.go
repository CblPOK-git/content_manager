package content

import (
	"reflect"
	"testing"
)

func TestLoadGroups(t *testing.T) {
	got, err := loadGroups(testRoot)
	if err != nil {
		t.Fatalf("loadGroups: %v", err)
	}
	banned := "banned"
	want := map[int64]Group{
		-100: {Name: "Тестовая группа", ScreenName: "test_group", Type: "group"},
		-200: {Name: "Закрытая", ScreenName: "club200", Type: "page", Deactivated: &banned},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("loadGroups =\n%+v\nwant\n%+v", got, want)
	}
}

func TestLoadGroupsMissingFile(t *testing.T) {
	if _, err := loadGroups(t.TempDir()); err == nil {
		t.Error("want error when there is no groups.json")
	}
}
