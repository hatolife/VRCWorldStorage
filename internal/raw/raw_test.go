package raw

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSnapshot(t *testing.T) {
	root := t.TempDir()
	b := []byte(`{"favorites":[]}`)
	m := Manifest{SchemaVersion:1,Source:"vrcx",SnapshotID:"test-1",AcquiredAt:time.Now(),Scope:"favorites",Complete:true,Files:[]File{Entry("favorites.json",b)}}
	dir,err := Save(root,m,map[string][]byte{"favorites.json":b})
	if err != nil { t.Fatal(err) }
	if _,err := Verify(dir); err != nil { t.Fatal(err) }
	if _,err := Save(root,m,map[string][]byte{"favorites.json":b}); err == nil { t.Fatal("overwrote snapshot") }
	if err := os.WriteFile(filepath.Join(dir,"favorites.json"),[]byte("{}"),0600); err != nil { t.Fatal(err) }
	if _,err := Verify(dir); err == nil { t.Fatal("accepted corrupt data") }
}

func TestRejectUnsafe(t *testing.T) {
	b := []byte("{}")
	m := Manifest{SchemaVersion:1,Source:"vrcx",SnapshotID:"../bad",AcquiredAt:time.Now(),Scope:"favorites",Complete:true,Files:[]File{Entry("favorites.json",b)}}
	if _,err := Save(t.TempDir(),m,map[string][]byte{"favorites.json":b}); err == nil { t.Fatal("accepted traversal") }
	m.SnapshotID = "safe"
	m.Complete = false
	if _,err := Save(t.TempDir(),m,map[string][]byte{"favorites.json":b}); err == nil { t.Fatal("accepted incomplete snapshot") }
}
