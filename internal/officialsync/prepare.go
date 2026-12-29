package officialsync

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/archive"
	"github.com/hatolife/VRCWorldStorage/internal/favorites"
	"github.com/hatolife/VRCWorldStorage/internal/raw"
	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/safepath"
	"github.com/hatolife/VRCWorldStorage/internal/syncplan"
	"github.com/hatolife/VRCWorldStorage/internal/vrchatapi"
)

type Result struct{
	Initialized bool
	Baseline string
	PlanPath string
	Operations int
	Warning bool
	Comparison []MembershipChange `json:",omitempty"`
}

type MembershipChange struct{
	ID string `json:"id"`
	From string `json:"from"`
	To string `json:"to"`
}

func BaselinePath(root string)string{return filepath.Join(root,"data","sync","verified-baseline.json")}

// 確認済みの公式原本と現在の分類から計画を作成する。公式側への変更は行わない。
func Prepare(ctx context.Context,root,snapshot string,checkWorld func(context.Context,string)(bool,error))(Result,error){
	return inspect(ctx,root,snapshot,checkWorld,false)
}

// Compare reads the latest complete snapshot even if a remote edit would
// block a write. It does not probe affected worlds or create a write plan.
func Compare(ctx context.Context,root,snapshot string)(Result,error){
	return inspect(ctx,root,snapshot,nil,true)
}

func inspect(ctx context.Context,root,snapshot string,checkWorld func(context.Context,string)(bool,error),compare bool)(Result,error){
	var r Result
	m,p,err:=raw.Load(snapshot)
	if err!=nil{return r,err}
	snap,err:=vrchatapi.DecodeSnapshot(m,p)
	if err!=nil{return r,err}
	r.Baseline=BaselinePath(root)
	dir:=filepath.Dir(r.Baseline)
	if err:=safepath.EnsureDir(dir);err!=nil{return r,err}
	unlock,err:=lock(root)
	if err!=nil{return r,err}
	defer unlock()
	if j,err:=Pending(root);err!=nil{return r,err}else if j!=nil{return r,fmt.Errorf("未完了の同期記録があります。先に再開または復元してください。")}
	base,err:=syncplan.LoadBaseline(r.Baseline)
	if os.IsNotExist(err){
		if err:=initialize(root,snap);err!=nil{return r,err}
		if err:=ctx.Err();err!=nil{return r,err}
		if err:=syncplan.InitializeCapturedBaseline(r.Baseline,snap.State);err!=nil{return r,err}
		base=snap.State
		r.Initialized=true
	}else if err!=nil{return r,err}
	if base.Account!=snap.State.Account{return r,fmt.Errorf("保存済みの同期基準とアカウントが異なります。")}
	if err:=ctx.Err();err!=nil{return r,err}
	if compare&&!r.Initialized&&len(snap.GroupNames)>0{
		if err:=favorites.RefreshGroupNames(root,snap.State,snap.GroupNames);err!=nil{return r,err}
	}
	local,err:=favorites.Scan(root)
	if err!=nil{return r,err}
	desired,err:=syncplan.Desired(local,snap.State)
	if err!=nil{return r,err}
	if compare{
		before:=remote.Membership(snap.State)
		r.Comparison=[]MembershipChange{}
		for _,id:=range syncplan.Affected(snap.State,desired){
			r.Comparison=append(r.Comparison,MembershipChange{id,before[id],desired[id]})
		}
		return r,nil
	}
	if !reflect.DeepEqual(remote.Normalize(base),remote.Normalize(snap.State))&&!reflect.DeepEqual(remote.Membership(snap.State),desired){
		return r,fmt.Errorf("前回の確認後に VRChat 側が変更されたため反映を中止しました。「差分を確認」から最新の所属を確認してください。")
	}
	available:=map[string]bool{}
	for _,id:=range syncplan.Affected(snap.State,desired){
		if err:=ctx.Err();err!=nil{return r,err}
		// 公式の詳細を取得済みなら再要求しない。未取得の変更対象だけ確認する。
		if _,ok:=snap.Worlds[id];ok{available[id]=true;continue}
		if checkWorld==nil{return r,fmt.Errorf("変更対象のワールド取得可否を確認できません。")}
		ok,err:=checkWorld(ctx,id)
		if err!=nil{return r,err}
		available[id]=ok
	}
	plan,err:=syncplan.Build(base,snap.State,desired,available)
	if err!=nil{return r,err}
	now,err:=favorites.Scan(root)
	if err!=nil{return r,err}
	if !reflect.DeepEqual(local,now){return r,fmt.Errorf("計画作成中にローカル分類が変化しました。")}
	if !r.Initialized&&len(snap.GroupNames)>0{
		if err:=favorites.RefreshGroupNames(root,snap.State,snap.GroupNames);err!=nil{return r,err}
		renamed,err:=favorites.Scan(root)
		if err!=nil{return r,err}
		after,err:=syncplan.Desired(renamed,snap.State)
		if err!=nil||!reflect.DeepEqual(after,desired){return r,fmt.Errorf("表示名の更新中に所属が変化しました。")}
	}
	r.PlanPath=filepath.Join(dir,"plan-"+m.SnapshotID+".json")
	if err:=savePlan(r.PlanPath,plan);err!=nil{return r,err}
	r.Operations=len(plan.Operations)
	r.Warning=plan.Warning
	return r,nil
}

func initialize(root string,snap vrchatapi.Snapshot)error{
	before,err:=favorites.Scan(root)
	if err!=nil{return err}
	if len(before.Groups)!=0{return fmt.Errorf("公式分類は存在しますが同期基準がありません。自動上書きは行いません。")}
	worlds,err:=archive.List(root)
	if err!=nil{return err}
	names:=map[string]remote.World{}
	for _,w:=range worlds{
		title:=""
		if w.Latest!=nil&&w.Latest.Info.Name!=nil{title=*w.Latest.Info.Name}
		names[w.ID]=remote.World{ID:w.ID,Name:title}
	}
	expected:=map[string]bool{}
	for _,e:=range before.Entries{expected[e.ID]=true}
	for id:=range remote.Membership(snap.State){
		if _,ok:=names[id];!ok{return fmt.Errorf("公式ワールドの正本がありません。")}
		expected[id]=true
	}
	// 初回公式取り込みでのみ原本優先の移動を許可する。
	if err:=favorites.InitRemoteGroups(root,snap.State,snap.GroupNames);err!=nil{return err}
	if _,err:=favorites.Checkpoint(root,time.Now(),true);err!=nil{return err}
	if _,err:=favorites.ImportRemote(root,remote.Snapshot{State:snap.State,Worlds:names,Unavailable:snap.Unavailable},true,true,true);err!=nil{return err}
	after,err:=favorites.Scan(root)
	if err!=nil{return err}
	if len(after.Entries)!=len(expected){return fmt.Errorf("公式・補助分類の和集合が一致しません。")}
	for _,e:=range after.Entries{if !expected[e.ID]{return fmt.Errorf("未取得のワールドが分類されています。")}}
	desired,err:=syncplan.Desired(after,snap.State)
	if err!=nil{return err}
	if !reflect.DeepEqual(desired,remote.Membership(snap.State)){return fmt.Errorf("初期公式分類が原本と一致しません。")}
	return nil
}

func savePlan(path string,plan syncplan.Plan)error{
	b,err:=json.MarshalIndent(plan,"","\t")
	if err!=nil{return err}
	f,err:=os.CreateTemp(filepath.Dir(path),".plan-")
	if err!=nil{return err}
	defer os.Remove(f.Name())
	if _,err:=f.Write(append(b,'\n'));err!=nil{f.Close();return err}
	if err:=f.Sync();err!=nil{f.Close();return err}
	if err:=f.Close();err!=nil{return err}
	if err:=safepath.Check(filepath.Dir(path));err!=nil{return err}
	return safepath.PublishNew(f.Name(),path)
}
