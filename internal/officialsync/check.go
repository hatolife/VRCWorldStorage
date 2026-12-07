package officialsync

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"

	"github.com/hatolife/VRCWorldStorage/internal/archive"
	"github.com/hatolife/VRCWorldStorage/internal/favorites"
	"github.com/hatolife/VRCWorldStorage/internal/layout"
	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/syncplan"
	"github.com/hatolife/VRCWorldStorage/internal/vrchatapi"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
)

// 一括試験専用。合成ワールドだけを使用し、ループバック以外へ通信しない。
func Check(ctx context.Context,parent string,recoverOriginal bool)(err error){
	root,err:=os.MkdirTemp(parent,"sync-fixture-")
	if err!=nil{return err}
	if err:=layout.Init(root);err!=nil{return err}
	const id="wrld_00000000-0000-0000-0000-000000000001"
	const fid="fvrt_00000000-0000-0000-0000-000000000001"
	name:="合成同期ワールド"
	initial:=remote.State{Account:"usr_00000000-0000-0000-0000-000000000001",Complete:true,Groups:[]remote.Group{{Type:"world",Name:"worlds1",Capacity:10},{Type:"world",Name:"worlds2",Capacity:10}},Favorites:[]remote.Favorite{{ID:fid,World:id,Group:"world:worlds1"}}}
	snap:=vrchatapi.Snapshot{State:initial,Worlds:map[string]vrcx.World{id:{CacheFound:true,Name:&name}},Unavailable:[]string{}}
	path,err:=vrchatapi.SaveSnapshot(root,"initial",snap)
	if err!=nil{return err}
	if _,err:=archive.Import(ctx,root,path,nil);err!=nil{return err}
	if _,err:=Prepare(ctx,root,path,nil);err!=nil{return err}
	local,err:=favorites.Scan(root)
	if err!=nil{return err}
	if len(local.Entries)!=1||len(local.Groups)!=2{return fmt.Errorf("合成同期の初期分類が不正です。")}
	var destination string
	for _,g:=range local.Groups{if g.RemoteGroup=="worlds2"{destination=g.Path}}
	if destination==""{return fmt.Errorf("合成同期の移動先がありません。")}
	from:=filepath.Join(root,"favorites",filepath.FromSlash(local.Entries[0].Path))
	to:=filepath.Join(root,"favorites",filepath.FromSlash(destination),filepath.Base(from))
	if err:=os.Rename(from,to);err!=nil{return err}
	path,err=vrchatapi.SaveSnapshot(root,"edited",snap)
	if err!=nil{return err}
	prepared,err:=Prepare(ctx,root,path,nil)
	if err!=nil{return err}
	p,err:=LoadPlan(prepared.PlanPath)
	if err!=nil{return err}
	if !SmallPlan(p)||len(p.Operations)!=2{return fmt.Errorf("合成同期の移動計画が不正です。")}
	if err:=VerifyLocalPlan(root,p);err!=nil{return err}
	bad:=p
	bad.Operations=append([]syncplan.Operation{},p.Operations...)
	bad.Operations[0].Group="world:invalid"
	if err:=VerifyLocalPlan(root,bad);err==nil{return fmt.Errorf("改変された同期計画が拒否されませんでした。")}
	if err:=os.Rename(to,from);err!=nil{return err}
	if err:=VerifyLocalPlan(root,p);err==nil{return fmt.Errorf("計画後の分類変更が拒否されませんでした。")}
	if err:=os.Rename(from,to);err!=nil{return err}
	m:=&remote.Mock{State:initial,Worlds:map[string]remote.World{id:{ID:id,Name:name}}}
	server:=httptest.NewServer(m)
	defer server.Close()
	c,err:=remote.NewHTTP(server.URL)
	if err!=nil{return err}
	if _,err:=Apply(ctx,root,c,p,false,nil);err==nil{return fmt.Errorf("未承認の同期が拒否されませんでした。")}
	// 解除成功後の追加を失敗させ、再開・復元に必要な記録が残ることを確認する。
	m.Fault=func(method,path string)int{if method=="POST"{return 503};return 0}
	if _,err:=Apply(ctx,root,c,p,true,nil);err==nil{return fmt.Errorf("合成同期の障害を検出できませんでした。")}
	j,err:=Pending(root)
	if err!=nil{return err}
	if j==nil||!j.Pending||j.Complete||j.Next!=1{return fmt.Errorf("中断記録が不正です。")}
	if err:=VerifyLocalPlan(root,p);err==nil{return fmt.Errorf("中断中の同期計画検証が拒否されませんでした。")}
	if _,err:=Prepare(ctx,root,path,nil);err==nil{return fmt.Errorf("中断中の新規計画が拒否されませんでした。")}
	if _,err:=Continue(ctx,root,c,*j,recoverOriginal,false,nil);err==nil{return fmt.Errorf("未承認の復旧が拒否されませんでした。")}
	m.Fault=nil
	r,err:=Continue(ctx,root,c,*j,recoverOriginal,true,nil)
	if err!=nil{return err}
	if !r.Complete||r.Recovered!=recoverOriginal{return fmt.Errorf("復旧の結果が不正です。")}
	if j,err:=Pending(root);err!=nil{return err}else if j!=nil{return fmt.Errorf("完了済み記録が退避されませんでした。")}
	archived,err:=syncplan.LoadJournal(r.Journal)
	if err!=nil||!archived.Complete{return fmt.Errorf("完了記録を確認できません。")}
	base,err:=syncplan.LoadBaseline(BaselinePath(root))
	if err!=nil{return err}
	want:="world:worlds2"
	if recoverOriginal{want="world:worlds1"}
	if remote.Membership(base)[id]!=want||remote.Membership(m.State)[id]!=want{return fmt.Errorf("基準または公式所属が期待状態と一致しません。")}
	if _,err:=os.Stat(to);err!=nil{return fmt.Errorf("利用者のローカル編集が失われました。")}
	return nil
}
