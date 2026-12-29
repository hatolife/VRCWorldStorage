package favorites

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestBackupsIndependentAndScopedRestore(t *testing.T) {
	root := fixture(t)
	ctx := context.Background()
	s := testNumberedState()
	if err := InitRemoteGroups(root, s, nil); err != nil {
		t.Fatal(err)
	}
	from := filepath.Join(root, "favorites", "VRChat", "01_グループ 1", "sample.url")
	if err := os.WriteFile(from, []byte("[InternetShortcut]\r\nURL="+prefix+a+"\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(root, "展示", b, "B"); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(root, "data", "personal.json")
	if err := os.WriteFile(secret, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "data", "other.txt"), []byte("user file"), 0600); err != nil {
		t.Fatal(err)
	}
	before, _ := Scan(root)
	vr, err := SaveBackup(ctx, root, "VRChat")
	if err != nil || vr.Count != 1 {
		t.Fatal(vr, err)
	}
	full, err := SaveBackup(ctx, root, "Library")
	if err != nil || full.Count != 2 {
		t.Fatal(full, err)
	}
	again, err := SaveBackup(ctx, root, "Library")
	if err != nil || again.Name == full.Name {
		t.Fatal("new archive expected", again, err)
	}
	after, _ := Scan(root)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("export changed state")
	}
	if _, err := os.Stat(statePath(root)); !os.IsNotExist(err) {
		t.Fatal("export touched checkpoints")
	}
	if list, err := ListBackups(root); err != nil || len(list) != 3 {
		t.Fatal(list, err)
	}
	for _, item := range []Backup{vr, full} {
		zipfile, err := zip.OpenReader(filepath.Join(BackupDir(root), item.Name))
		if err != nil {
			t.Fatal(err)
		}
		files := map[string]bool{}
		for _, f := range zipfile.File {
			files[f.Name] = true
		}
		zipfile.Close()
		if files["data/other.txt"] || files["data/personal.json"] != (item.Scope == "Library") || files["data/worlds/"+b+"/world.json"] != (item.Scope == "Library") || !files["favorites/VRChat/01_グループ 1/sample.url"] || !files["manifest.json"] {
			t.Fatal(files)
		}
	}
	to := filepath.Join(root, "favorites", "VRChat", "02_グループ 2", "sample.url")
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "favorites", "Local", "展示"), filepath.Join(root, "favorites", "Local", "音楽")); err != nil {
		t.Fatal(err)
	}
	current, _ := Scan(root)
	if _, err := PlanZIPRestore(ctx, root, "../"+vr.Name, current); err == nil {
		t.Fatal("external path accepted")
	}
	p, err := PlanZIPRestore(ctx, root, vr.Name, current)
	if err != nil || len(p.Diff.Changes) != 1 || p.Diff.Changes[0].ID != a {
		t.Fatal(err, p)
	}
	if _, err := ApplyReviewed(root, p); err != nil {
		t.Fatal(err)
	}
	final, _ := Scan(root)
	if p, err := PlanZIPRestore(ctx, root, full.Name, final); err != nil || len(p.Diff.Changes) != 1 || p.Diff.Changes[0].ID != b {
		t.Fatal(err, p)
	}
	if err := os.WriteFile(filepath.Join(BackupDir(root), again.Name), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := PlanZIPRestore(ctx, root, again.Name, final); err == nil {
		t.Fatal("invalid archive accepted")
	}
}
func TestBackupFailureLeavesNoPartialZIP(t *testing.T) {
	r := fixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := SaveBackup(ctx, r, "Library"); err == nil {
		t.Fatal("cancelled save accepted")
	}
	if _, err := SaveBackup(context.Background(), r, "../Library"); err == nil {
		t.Fatal("unknown scope accepted")
	}
	if items, _ := os.ReadDir(BackupDir(r)); len(items) != 0 {
		t.Fatal("partial archive", items)
	}
}
