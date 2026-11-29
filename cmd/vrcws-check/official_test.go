package main

import (
	"context"
	"testing"
	"path/filepath"
	"os"

	"github.com/hatolife/VRCWorldStorage/internal/archive"
	"github.com/hatolife/VRCWorldStorage/internal/favorites"
	"github.com/hatolife/VRCWorldStorage/internal/layout"
	"github.com/hatolife/VRCWorldStorage/internal/officialsync"
	"github.com/hatolife/VRCWorldStorage/internal/syncplan"
	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/vrchatapi"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
)

func TestOfficialImport(t *testing.T){
	root:=t.TempDir()
	if err:=layout.Init(root);err!=nil{t.Fatal(err)}
	const id1="wrld_00000000-0000-0000-0000-000000000001"
	const id2="wrld_00000000-0000-0000-0000-000000000002"
	name:="合成ワールド"
	state:=remote.State{Account:"usr_00000000-0000-0000-0000-000000000001",Complete:true,Groups:[]remote.Group{{Type:"world",Name:"worlds1",Capacity:100}},Favorites:[]remote.Favorite{{ID:"fvrt_00000000-0000-0000-0000-000000000001",World:id1,Group:"world:worlds1"},{ID:"fvrt_00000000-0000-0000-0000-000000000002",World:id2,Group:"world:worlds1"}}}
	snap:=vrchatapi.Snapshot{State:state,Worlds:map[string]vrcx.World{id1:{CacheFound:true,Name:&name}},Unavailable:[]string{id2}}
	path,err:=vrchatapi.SaveSnapshot(root,"test",snap)
	if err!=nil{t.Fatal(err)}
	r,err:=archive.Import(context.Background(),root,path,nil)
	if err!=nil||r.Created!=2||r.MissingCache!=1{t.Fatal(r,err)}
	if _,err:=favorites.Add(root,"Test",id1,name);err!=nil{t.Fatal(err)}
	memo:=filepath.Join(root,"favorites","Local","Test","memo.txt")
	if err:=os.WriteFile(memo,[]byte("keep"),0600);err!=nil{t.Fatal(err)}
	s:=suite{library:root}
	prepared,err:=officialsync.Prepare(context.Background(),root,path,nil)
	if err!=nil{t.Fatal(err)}
	if err:=s.verifyOfficial(snap,prepared);err!=nil{t.Fatal(err)}
	if b,err:=os.ReadFile(memo);err!=nil||string(b)!="keep"{t.Fatal("memo changed",err)}
	w,err:=archive.List(root)
	if err!=nil||len(w)!=2{t.Fatal(w,err)}
	// 公式分類から一件を Local へ移し、再取得しても編集が消えないことを確認する。
	st,err:=favorites.Scan(root)
	if err!=nil{t.Fatal(err)}
	for _,e:=range st.Entries{if e.ID==id1{if err:=os.Rename(filepath.Join(root,"favorites",filepath.FromSlash(e.Path)),filepath.Join(root,"favorites","Local","Test","moved.url"));err!=nil{t.Fatal(err)}}}
	path2,err:=vrchatapi.SaveSnapshot(root,"second",snap)
	if err!=nil{t.Fatal(err)}
	prepared,err=officialsync.Prepare(context.Background(),root,path2,nil)
	if err!=nil||prepared.Initialized||prepared.Operations!=1{t.Fatal(prepared,err)}
	base,err:=syncplan.LoadBaseline(prepared.Baseline)
	if err!=nil||len(base.Favorites)!=2{t.Fatal(base,err)}
	if _,err:=os.Stat(filepath.Join(root,"favorites","Local","Test","moved.url"));err!=nil{t.Fatal(err)}
}
