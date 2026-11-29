package archive

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/raw"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
)

func TestImport(t *testing.T){
	root:=t.TempDir()
	id:="wrld_00000000-0000-0000-0000-000000000001"
	name:="星空"
	now:=time.Now()
	makeSnapshot:=func(s string,when time.Time,w vrcx.World)string{
		t.Helper()
		e:=vrcx.Export{SchemaVersion:1,Source:"VRCX",FavoriteCount:1,WorldCount:1,Groups:map[string][]vrcx.Membership{"景観":{{WorldID:id}}},Worlds:map[string]vrcx.World{id:w}}
		if !w.CacheFound{e.MissingCacheCount=1}
		b,err:=json.Marshal(e)
		if err!=nil{t.Fatal(err)}
		m:=raw.Manifest{SchemaVersion:1,Source:"vrcx",SnapshotID:s,AcquiredAt:when,Scope:"favorites",Complete:true,Files:[]raw.File{raw.Entry("favorites.json",b)}}
		p,err:=raw.Save(root,m,map[string][]byte{"favorites.json":b})
		if err!=nil{t.Fatal(err)}
		return p
	}
	p:=makeSnapshot("first",now,vrcx.World{CacheFound:true,Name:&name})
	report:=func(string){}
	r,err:=Import(root,p,report)
	if err!=nil||r.Created!=1{t.Fatalf("%+v %v",r,err)}
	worldDir:=filepath.Join(root,"data","worlds",id)
	memo:=filepath.Join(worldDir,"memo.md")
	if err:=os.WriteFile(memo,[]byte("keep"),0600);err!=nil{t.Fatal(err)}
	r,err=Import(root,p,report)
	if err!=nil||r.Unchanged!=1{t.Fatalf("%+v %v",r,err)}
	p=makeSnapshot("missing",now.Add(time.Hour),vrcx.World{})
	if _,err:=Import(root,p,report);err!=nil{t.Fatal(err)}
	empty:=""
	p=makeSnapshot("latest",now.Add(2*time.Hour),vrcx.World{CacheFound:true,Name:&empty})
	if _,err:=Import(root,p,report);err!=nil{t.Fatal(err)}
	w,err:=read(filepath.Join(worldDir,"world.json"),id)
	if err!=nil||*w.First.Info.Name!=name||*w.Latest.Info.Name!=""||!w.EverFavorite{t.Fatalf("%+v %v",w,err)}
	b,err:=os.ReadFile(memo)
	if err!=nil||string(b)!="keep"{t.Fatal("memo changed")}
}
