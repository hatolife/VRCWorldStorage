package favorites

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/remote"
)

func testNumberedState() remote.State {
	return remote.State{Account: "usr_00000000-0000-0000-0000-000000000001", Complete: true, Favorites: []remote.Favorite{}, Groups: []remote.Group{
		{Type: "vrcPlusWorld", Name: "vrcPlusWorlds1", Capacity: 100},
		{Type: "world", Name: "worlds10", Capacity: 100},
		{Type: "world", Name: "worlds2", Capacity: 100},
		{Type: "world", Name: "worlds1", Capacity: 100},
	}}
}
func TestNumberedFoldersFollowPrefixNotCaption(t *testing.T) {
	r := fixture(t)
	s := testNumberedState()
	labels := map[string]string{"world:worlds1": "撮影・散歩", "world:worlds2": "夜/空:?.."}
	if err := InitRemoteGroups(r, s, labels); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(r, "favorites", "VRChat")
	want := []string{"01_撮影・散歩", "02_夜_空__", "03_グループ 10", "04_VRC+ 1"}
	for _, n := range want {
		if _, err := os.Stat(filepath.Join(root, n)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, want[0], "A.url"), []byte("[InternetShortcut]\r\nURL="+prefix+a+"\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Checkpoint(r, time.Now(), true); err != nil {
		t.Fatal(err)
	}
	rename := func(old, new string) {
		t.Helper()
		if err := os.Rename(filepath.Join(root, old), filepath.Join(root, new)); err != nil {
			t.Fatal(err)
		}
	}
	rename(want[0], "02_撮影・散歩")
	if _, err := Scan(r); err == nil {
		t.Fatal("duplicate slot accepted")
	}
	rename(want[1], "01_夜_空__")
	swapped, err := Scan(r)
	if err != nil || swapped.Groups[1].RemoteGroup != "worlds2" || swapped.Groups[1].Path != "VRChat/02_撮影・散歩" || len(swapped.Entries) != 1 {
		t.Fatal(swapped, err)
	}
	if err := RefreshGroupNames(r, s, map[string]string{"world:worlds1": "公式の変更", "world:worlds10": "遠景"}); err != nil {
		t.Fatal(err)
	}
	cur, err := Scan(r)
	if err != nil || cur.Groups[0].Path != "VRChat/01_夜_空__" || cur.Groups[2].Path != "VRChat/03_遠景" {
		t.Fatal(cur, err)
	}
	plan, err := PlanRestore(r, "current")
	if err != nil || len(plan.Diff.Changes) != 1 || filepath.ToSlash(filepath.Dir(plan.Diff.Changes[0].After)) != "VRChat/01_夜_空__" {
		t.Fatal(plan, err)
	}
	if _, err := ApplyReviewed(r, plan); err != nil {
		t.Fatal(err)
	}
	rename("01_夜_空__", "1_夜")
	if _, err := Scan(r); err == nil {
		t.Fatal("bad prefix accepted")
	}
}
