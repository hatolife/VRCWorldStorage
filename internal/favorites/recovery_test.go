package favorites

import (
	"os"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func TestGenerationsRestore(t *testing.T){
	root:=fixture(t)
	at:=time.Date(2026,11,29,0,0,0,0,time.UTC)
	p,err:=Add(root,"",a,"first")
	if err!=nil{t.Fatal(err)}
	if _,err:=Checkpoint(root,at,false);err!=nil{t.Fatal(err)}
	q,err:=Add(root,"新規",b,"second")
	if err!=nil{t.Fatal(err)}
	if _,err:=Checkpoint(root,at.Add(time.Hour),false);err!=nil{t.Fatal(err)}
	if _,err:=Checkpoint(root,at.Add(24*time.Hour),false);err!=nil{t.Fatal(err)}
	g,_,err:=LoadGenerations(root)
	if err!=nil||g.Previous==nil||len(g.Previous.State.Entries)!=1||g.Daily==nil||len(g.Daily.State.Entries)!=2{t.Fatal(g,err)}
	memo:=filepath.Join(filepath.Dir(q),"memo.md")
	if err:=os.WriteFile(memo,[]byte("keep"),0600);err!=nil{t.Fatal(err)}
	preview,err:=Restore(root,"previous",false)
	if err!=nil||len(preview.Diff.Changes)!=1{t.Fatal(preview,err)}
	if _,err:=os.Stat(q);err!=nil{t.Fatal("preview modified data")}
	result,err:=Restore(root,"previous",true)
	if err!=nil||result.Backup==""||len(result.RetainedDirectories)!=1{t.Fatal(result,err)}
	if _,err:=os.Stat(p);err!=nil{t.Fatal(err)}
	if _,err:=os.Stat(q);!os.IsNotExist(err){t.Fatal("shortcut not removed")}
	if b,err:=os.ReadFile(memo);err!=nil||string(b)!="keep"{t.Fatal("memo lost")}
	if _,err:=os.Stat(filepath.Join(result.Backup,"backup.json"));err!=nil{t.Fatal(err)}
	if _,err:=Restore(root,"current",true);err!=nil{t.Fatal(err)}
	if _,err:=os.Stat(q);err!=nil{t.Fatal(err)}
}

func TestCheckpointStopsAbnormal(t *testing.T){
	root:=fixture(t)
	p,err:=Add(root,"",a,"first")
	if err!=nil{t.Fatal(err)}
	at:=time.Now()
	if _,err:=Checkpoint(root,at,false);err!=nil{t.Fatal(err)}
	if err:=os.Remove(p);err!=nil{t.Fatal(err)}
	if d,err:=Checkpoint(root,at.Add(time.Second),false);err==nil||!d.Warning{t.Fatal("missing warning")}
	g,_,err:=LoadGenerations(root)
	if err!=nil||len(g.Current.State.Entries)!=1{t.Fatal("normal state lost",err)}
	if _,err:=Restore(root,"current",true);err!=nil{t.Fatal(err)}
	if _,err:=os.Stat(p);err!=nil{t.Fatal(err)}
}


func TestRestoreMissingDirectory(t *testing.T){
	root:=fixture(t)
	p,err:=Add(root,"category",a,"first")
	if err!=nil{t.Fatal(err)}
	if _,err:=Checkpoint(root,time.Now(),false);err!=nil{t.Fatal(err)}
	if err:=os.RemoveAll(filepath.Join(root,"favorites","Local"));err!=nil{t.Fatal(err)}
	if _,err:=Scan(root);err==nil{t.Fatal("missing area accepted")}
	if _,err:=Restore(root,"current",false);err!=nil{t.Fatal(err)}
	if _,err:=os.Stat(p);!os.IsNotExist(err){t.Fatal("preview wrote files")}
	if _,err:=Restore(root,"current",true);err!=nil{t.Fatal(err)}
	if _,err:=os.Stat(p);err!=nil{t.Fatal(err)}
	if _,err:=Scan(root);err!=nil{t.Fatal(err)}
}


func TestRestoreInterrupted(t *testing.T){
	root:=fixture(t)
	p,err:=Add(root,"one",a,"first")
	if err!=nil{t.Fatal(err)}
	original,err:=Scan(root)
	if err!=nil{t.Fatal(err)}
	if _,err:=Checkpoint(root,time.Now(),false);err!=nil{t.Fatal(err)}
	target:=original
	target.Entries=append([]Entry{},original.Entries...)
	target.Entries[0].Path="Local/one/renamed.url"
	result,err:=applyStateWithFault(root,original,target,true,func()error{return fmt.Errorf("injected interruption")})
	if err==nil||result.Backup==""{t.Fatal(result,err)}
	if _,err:=os.Stat(filepath.Join(result.Backup,"backup.json"));err!=nil{t.Fatal(err)}
	if _,err:=os.Stat(p);!os.IsNotExist(err){t.Fatal("fault did not follow removal")}
	if _,err:=Restore(root,"current",true);err!=nil{t.Fatal(err)}
	if _,err:=os.Stat(p);err!=nil{t.Fatal(err)}
}
