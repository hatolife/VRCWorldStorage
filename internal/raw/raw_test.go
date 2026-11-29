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

func TestConcurrentSaveAndInterruptedStage(t *testing.T) {
	root:=t.TempDir()
	b:=[]byte("{}")
	m:=Manifest{SchemaVersion:1,Source:"vrcx",SnapshotID:"same",Scope:"favorites",Complete:true,AcquiredAt:time.Now(),Files:[]File{Entry("favorites.json",b)}}
	parent:=filepath.Join(root,"data","raw","vrcx")
	if err:=os.MkdirAll(filepath.Join(parent,".staging-interrupted"),0700);err!=nil{t.Fatal(err)}
	if err:=os.WriteFile(filepath.Join(parent,".same.lock"),nil,0600);err!=nil{t.Fatal(err)}
	p:=map[string][]byte{"favorites.json":b}
	if _,err:=Save(root,m,p);err==nil{t.Fatal("ignored stale lock")}
	if err:=os.Remove(filepath.Join(parent,".same.lock"));err!=nil{t.Fatal(err)}
	done:=make(chan error,8)
	for i:=0;i<8;i++{go func(){_,err:=Save(root,m,p);done<-err}()}
	ok:=0
	for i:=0;i<8;i++{if <-done==nil{ok++}}
	if ok!=1{t.Fatalf("successful saves=%d",ok)}
	if _,err:=Verify(filepath.Join(parent,"same"));err!=nil{t.Fatal(err)}
	candidates:=Candidates(root,"vrcx",func(Manifest,map[string][]byte)error{return nil},func(string){})
	if len(candidates)!=1{t.Fatalf("%+v",candidates)}
}
