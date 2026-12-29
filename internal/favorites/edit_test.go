package favorites

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/hatolife/VRCWorldStorage/internal/layout"
)

func TestReviewedEdits(t *testing.T) {
	root := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(layout.Init(root))
	const a = "wrld_00000000-0000-0000-0000-000000000001"
	const b = "wrld_00000000-0000-0000-0000-000000000002"
	names := map[string]string{a: "灯台", b: "海"}
	scanAll := func() State { s, e := Scan(root); must(e); return s }
	do := func(ids []string, dir, folder string) EditPlan {
		p, err := PlanEdit(scanAll(), names, ids, dir, folder)
		must(err)
		result, err := ApplyReviewed(root, p)
		must(err)
		if result.Backup == "" || !reflect.DeepEqual(scanAll(), p.After) {
			t.Fatal("missing backup or wrong state")
		}
		return p
	}
	both := []string{a, b}
	do(both, "Local", "旅行")
	current := scanAll()
	note := filepath.Join(root, "favorites", "Local", "旅行", "memo.md")
	must(os.WriteFile(note, []byte("keep"), 0600))
	file := filepath.Join(root, "favorites", current.Entries[0].Path)
	raw, err := os.ReadFile(file)
	must(err)
	raw = append(raw, []byte("Comment=keep\r\n")...)
	must(os.WriteFile(file, raw, 0600))
	do(both, "Local/旅行", "週末")
	got, err := os.ReadFile(filepath.Join(root, "favorites", scanAll().Entries[0].Path))
	must(err)
	if string(got) != string(raw) {
		t.Fatal("changed user data")
	}
	do(both, "", "")
	if len(scanAll().Entries) != 0 {
		t.Fatal("detach failed")
	}
	undo, err := PlanRestore(root, "previous")
	must(err)
	_, err = ApplyReviewed(root, undo)
	must(err)
	if len(scanAll().Entries) != 2 {
		t.Fatal("restore failed")
	}
	if got, err := os.ReadFile(note); err != nil || string(got) != "keep" {
		t.Fatal("memo lost")
	}
	do(both, "Local", "")
	if _, err = PlanEmptyFolderRemoval(root, scanAll(), "Local/旅行"); err == nil {
		t.Fatal("non-empty folder")
	}
	remove, err := PlanEmptyFolderRemoval(root, scanAll(), "Local/旅行/週末")
	must(err)
	_, err = ApplyReviewed(root, remove)
	must(err)
	if _, err = PlanEmptyFolderRemoval(root, scanAll(), "Local/旅行"); err == nil {
		t.Fatal("memo ignored")
	}
	pending, err := PlanEdit(scanAll(), names, both, "Local/旅行", "")
	must(err)
	must(os.Mkdir(filepath.Join(root, "favorites", "Local", "追加"), 0700))
	if _, err = ApplyReviewed(root, pending); err == nil {
		t.Fatal("accepted external change")
	}
	for _, bad := range []string{"..", "A\\B", "CON", "b.", "旅行", "x/y", "a:b", "\n"} {
		if _, err := PlanEdit(scanAll(), names, nil, "Local", bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	for _, bad := range []string{"../x", "Local/../VRChat", "VRChat", "Local/Fake"} {
		if _, err := PlanEdit(scanAll(), names, both, bad, ""); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if _, err := PlanEdit(scanAll(), names, []string{a, a}, "", ""); err == nil {
		t.Fatal("accepted duplicate")
	}
	if _, err := PlanEdit(scanAll(), names, []string{"unknown"}, "", ""); err == nil {
		t.Fatal("accepted unknown")
	}
}
