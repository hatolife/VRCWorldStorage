package archive

import (
	"context"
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
	description:="説明"
	now:=time.Now()
	makeSnapshot:=func(s string,when time.Time,w vrcx.World)string{
		t.Helper()
		source,rawSource:="VRCX","vrcx"
		var date *string
		if s=="first"{value:="2026-11-28T00:00:00Z";date=&value}
		if s=="latest"{source,rawSource="VRCX-0","vrcx0"}
		e:=vrcx.Export{SchemaVersion:1,Source:source,FavoriteCount:1,WorldCount:1,Groups:map[string][]vrcx.Membership{"景観":{{WorldID:id,FavoritedAt:date}}},Worlds:map[string]vrcx.World{id:w}}
		if !w.CacheFound{e.MissingCacheCount=1}
		b,err:=json.Marshal(e)
		if err!=nil{t.Fatal(err)}
		m:=raw.Manifest{SchemaVersion:1,Source:rawSource,SnapshotID:s,AcquiredAt:when,Scope:"favorites",Complete:true,Files:[]raw.File{raw.Entry("favorites.json",b)}}
		p,err:=raw.Save(root,m,map[string][]byte{"favorites.json":b})
		if err!=nil{t.Fatal(err)}
		return p
	}
	p:=makeSnapshot("first",now,vrcx.World{CacheFound:true,Name:&name,Description:&description})
	report:=func(string){}
	ctx,cancel:=context.WithCancel(context.Background())
	cancel()
	if _,err:=Import(ctx,root,p,report);err==nil{t.Fatal("accepted cancelled import")}
	r,err:=Import(context.Background(),root,p,report)
	if err!=nil||r.Created!=1{t.Fatalf("%+v %v",r,err)}
	worldDir:=filepath.Join(root,"data","worlds",id)
	memo:=filepath.Join(worldDir,"memo.md")
	if err:=os.WriteFile(memo,[]byte("keep"),0600);err!=nil{t.Fatal(err)}
	r,err=Import(context.Background(),root,p,report)
	if err!=nil||r.Unchanged!=1{t.Fatalf("%+v %v",r,err)}
	p=makeSnapshot("missing",now.Add(time.Hour),vrcx.World{})
	if _,err:=Import(context.Background(),root,p,report);err!=nil{t.Fatal(err)}
	empty:=""
	p=makeSnapshot("latest",now.Add(2*time.Hour),vrcx.World{CacheFound:true,Name:&empty})
	if _,err:=Import(context.Background(),root,p,report);err!=nil{t.Fatal(err)}
	w,err:=read(filepath.Join(worldDir,"world.json"),id)
	if err!=nil||*w.First.Info.Name!=name||*w.Latest.Info.Name!=""||*w.Latest.Info.Description!=description||w.LatestFieldSources["description"].SnapshotID!="first"||w.LatestFieldSources["name"].SnapshotID!="latest"||!w.EverFavorite||w.LatestFieldSources["name"].Source!="vrcx0"||w.LatestFieldSources["description"].Source!="vrcx"||w.FavoritedAt!=nil||w.LastKnownFavoritedAt==nil||*w.LastKnownFavoritedAt!="2026-11-28T00:00:00Z"||w.LastKnownFavoriteSource==nil||w.LastKnownFavoriteSource.SnapshotID!="first"{t.Fatalf("%+v %v",w,err)}
	// 古い原本の再取り込みでは最新情報を巻き戻さない。
	p=makeSnapshot("old",now.Add(-time.Hour),vrcx.World{CacheFound:true,Name:&name})
	if _,err:=Import(context.Background(),root,p,report);err!=nil{t.Fatal(err)}
	w,err=read(filepath.Join(worldDir,"world.json"),id)
	if err!=nil||w.First.Provenance.SnapshotID!="first"||w.Latest.Provenance.SnapshotID!="latest"||!w.FirstSeen.Equal(now.Add(-time.Hour)){t.Fatalf("%+v %v",w,err)}
	// 未知の拡張項目は上書きせず拒否する。
	path:=filepath.Join(worldDir,"world.json")
	data,err:=os.ReadFile(path)
	if err!=nil{t.Fatal(err)}
	var obj map[string]any
	if err:=json.Unmarshal(data,&obj);err!=nil{t.Fatal(err)}
	obj["extension"]=map[string]any{"keep":true}
	data,err=json.Marshal(obj)
	if err!=nil{t.Fatal(err)}
	if err:=os.WriteFile(path,data,0600);err!=nil{t.Fatal(err)}
	if _,err:=Import(context.Background(),root,p,report);err==nil{t.Fatal("accepted unknown extension")}
	after,err:=os.ReadFile(path)
	if err!=nil||string(after)!=string(data){t.Fatal("changed extension")}
	b,err:=os.ReadFile(memo)
	if err!=nil||string(b)!="keep"{t.Fatal("memo changed")}
}
