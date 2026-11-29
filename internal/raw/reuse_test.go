package raw

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReuse(t *testing.T){
	parent:=t.TempDir()
	makeBuild:=func(stamp string)string{
		t.Helper()
		sha:="1234567890123456789012345678901234567890"
		id:="v0.0.1."+stamp+"."+sha[:7]
		path:=filepath.Join(parent,"VRCWorldStorage."+id)
		if err:=os.MkdirAll(filepath.Join(path,"_app"),0700);err!=nil{t.Fatal(err)}
		ts,err:=time.ParseInLocation("20060102-150405",stamp,time.FixedZone("JST",9*3600))
		if err!=nil{t.Fatal(err)}
		b,_:=json.Marshal(buildInfo{Version:"v0.0.1",Timestamp:ts,Commit:sha,Identifier:id,OS:"windows",Arch:"amd64"})
		if err:=os.WriteFile(filepath.Join(path,"_app","build-info.json"),b,0600);err!=nil{t.Fatal(err)}
		return path
	}
	old:=makeBuild("20261129-090000")
	newer:=makeBuild("20261129-090100")
	current:=makeBuild("20261129-090200")
	b:=[]byte("{}")
	m:=Manifest{SchemaVersion:1,Source:"vrcx",SnapshotID:"valid",Scope:"favorites",Complete:true,AcquiredAt:time.Now(),Files:[]File{Entry("favorites.json",b)}}
	bad,err:=Save(newer,m,map[string][]byte{"favorites.json":b})
	if err!=nil{t.Fatal(err)}
	if err:=os.WriteFile(filepath.Join(bad,"favorites.json"),[]byte("bad"),0600);err!=nil{t.Fatal(err)}
	from,err:=Save(old,m,map[string][]byte{"favorites.json":b})
	if err!=nil{t.Fatal(err)}
	accept:=func(Manifest,map[string][]byte)error{return nil}
	report:=func(string){}
	ctx,cancel:=context.WithCancel(context.Background())
	cancel()
	if _,err:=Reuse(ctx,current,"","","vrcx",accept,report);err==nil{t.Fatal("accepted cancelled reuse")}
	dir:=filepath.Join(current,"data","raw","vrcx")
	if err:=os.MkdirAll(dir,0700);err!=nil{t.Fatal(err)}
	lock:=filepath.Join(dir,".reuse.lock")
	if err:=os.WriteFile(lock,[]byte("interrupted"),0600);err!=nil{t.Fatal(err)}
	if _,err:=Reuse(context.Background(),current,"","","vrcx",accept,report);err==nil{t.Fatal("accepted stale lock")}
	if err:=os.Remove(lock);err!=nil{t.Fatal(err)}
	stage:=filepath.Join(dir,".staging-interrupted")
	if err:=os.Mkdir(stage,0700);err!=nil{t.Fatal(err)}
	// コピー確定の直前に中断する。
	ctx2,cancel2:=context.WithCancel(context.Background())
	defer cancel2()
	cancelAccept:=func(Manifest,map[string][]byte)error{cancel2();return nil}
	if _,err:=Reuse(ctx2,current,"","","vrcx",cancelAccept,report);err==nil{t.Fatal("accepted interrupted copy")}
	if _,err:=os.Stat(filepath.Join(dir,m.SnapshotID));!os.IsNotExist(err){t.Fatal("published interrupted copy")}
	if _,err:=os.Stat(lock);!os.IsNotExist(err){t.Fatal("lock not released")}
	r,err:=Reuse(context.Background(),current,"","","vrcx",accept,report)
	if err!=nil||!r.Reused||r.From!=from{t.Fatalf("%+v %v",r,err)}
	if _,err:=Verify(from);err!=nil{t.Fatal("source changed",err)}
	got,err:=Verify(r.Path)
	if err!=nil||!got.AcquiredAt.Equal(m.AcquiredAt){t.Fatalf("%+v %v",got,err)}
	r,err=Reuse(context.Background(),current,"","","vrcx",accept,report)
	if err!=nil||r.Reused{t.Fatalf("%+v %v",r,err)}
}
