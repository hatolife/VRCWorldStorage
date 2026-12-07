package officialsync

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"

	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
	"github.com/hatolife/VRCWorldStorage/internal/favorites"
	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/safepath"
	"github.com/hatolife/VRCWorldStorage/internal/syncplan"
)

func activePath(root string)string{return filepath.Join(filepath.Dir(BaselinePath(root)),"active-journal.json")}

// 新規計画と実同期・復旧を同一作業ルート内で排他する。
func lock(root string)(func(),error){
	dir:=filepath.Dir(BaselinePath(root))
	if err:=safepath.EnsureDir(dir);err!=nil{return nil,err}
	path:=filepath.Join(dir,".prepare.lock")
	f,err:=os.OpenFile(path,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600)
	if err!=nil{return nil,err}
	if err:=f.Close();err!=nil{os.Remove(path);return nil,err}
	return func(){os.Remove(path)},nil
}

func Pending(root string)(*syncplan.Journal,error){
	j,err:=syncplan.LoadJournal(activePath(root))
	if os.IsNotExist(err){return nil,nil}
	if err!=nil{return nil,err}
	return &j,nil
}

func LoadPlan(path string)(syncplan.Plan,error){
	var p syncplan.Plan
	if err:=safepath.Check(path);err!=nil{return p,err}
	info,err:=os.Lstat(path)
	if err!=nil{return p,err}
	if !info.Mode().IsRegular()||info.Size()>32<<20{return p,fmt.Errorf("同期計画のファイルが不正です。")}
	b,err:=os.ReadFile(path)
	if err!=nil{return p,err}
	d:=json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err:=d.Decode(&p);err!=nil{return p,err}
	if d.Decode(new(any))!=io.EOF{return p,fmt.Errorf("同期計画に余分なデータがあります。")}
	return p,nil
}

// 保存済み計画を実通信なしで検証する。公式側の現在状態・取得可否は実行時に再検証する。
func VerifyLocalPlan(root string,p syncplan.Plan)error{
	available:=map[string]bool{}
	for _,id:=range syncplan.Affected(p.Remote,p.Desired){available[id]=true}
	verified,err:=syncplan.Build(p.Base,p.Remote,p.Desired,available)
	if err!=nil||!reflect.DeepEqual(verified,p){return fmt.Errorf("保存された同期計画の再計算結果が一致しません。")}
	if j,err:=Pending(root);err!=nil{return err}else if j!=nil{return fmt.Errorf("未完了の同期記録があります。先に再開または復元してください。")}
	base,err:=syncplan.LoadBaseline(BaselinePath(root))
	if err!=nil{return err}
	if !reflect.DeepEqual(base,p.Base){return fmt.Errorf("同期基準が計画と一致しません。")}
	return guard(root,p)()
}

// 初期の実機試験は一ワールド、一追加・解除または二操作の移動に限定する。
func SmallPlan(p syncplan.Plan)bool{
	return !p.Warning&&len(p.Operations)>0&&len(p.Operations)<=2&&len(syncplan.Affected(p.Remote,p.Desired))==1
}

func guard(root string,p syncplan.Plan)func()error{
	return func()error{
		state,err:=favorites.Scan(root)
		if err!=nil{return err}
		desired,err:=syncplan.Desired(state,p.Remote)
		if err!=nil{return err}
		if !reflect.DeepEqual(desired,p.Desired){return fmt.Errorf("承認後にローカル分類が変化しました。")}
		return nil
	}
}

type Execution struct{
	Journal string
	Complete bool
	Recovered bool
	Operations int
}

// 承認した計画だけを実行する。中断記録があれば新しい操作は開始しない。
func Apply(ctx context.Context,root string,c remote.Client,p syncplan.Plan,approved bool,report func(string))(Execution,error){
	var r Execution
	if !approved||!SmallPlan(p){return r,fmt.Errorf("一ワールドの実同期に対する明示承認が必要です。")}
	unlock,err:=lock(root)
	if err!=nil{return r,err}
	defer unlock()
	if err:=VerifyLocalPlan(root,p);err!=nil{return r,err}
	r.Journal=activePath(root)
	e:=syncplan.Executor{Client:c,Path:r.Journal,Report:report,Guard:guard(root,p)}
	j,err:=e.Start(ctx,p,false)
	if err!=nil{return r,err}
	return finish(ctx,root,c,j,r)
}

// 中断時の再開・復元は表示済みの記録に対する明示承認後だけ実行する。
func Continue(ctx context.Context,root string,c remote.Client,shown syncplan.Journal,recoverOriginal,approved bool,report func(string))(Execution,error){
	var r Execution
	if !approved{return r,fmt.Errorf("再開または復元の明示承認が必要です。")}
	unlock,err:=lock(root)
	if err!=nil{return r,err}
	defer unlock()
	j,err:=Pending(root)
	if err!=nil{return r,err}
	if j==nil||!reflect.DeepEqual(*j,shown){return r,fmt.Errorf("承認後に同期記録が変化しました。")}
	if len(syncplan.Affected(j.Original,j.Plan.Desired))>1||len(j.Plan.Operations)>2{return r,fmt.Errorf("初期試験の操作範囲を超えています。")}
	r.Journal=activePath(root)
	e:=syncplan.Executor{Client:c,Path:r.Journal,Report:report,Guard:guard(root,j.Plan)}
	var final syncplan.Journal
	if recoverOriginal{final,err=e.Recover(ctx)}else{final,err=e.Resume(ctx)}
	if err!=nil{return r,err}
	return finish(ctx,root,c,final,r)
}

func finish(ctx context.Context,root string,c remote.Client,j syncplan.Journal,r Execution)(Execution,error){
	if !j.Complete{return r,fmt.Errorf("同期が完了していません。")}
	// 完了済みでも基準更新に失敗した場合は active 記録を残す。
	if err:=syncplan.SaveVerifiedBaseline(ctx,c,BaselinePath(root),j.Expected);err!=nil{return r,err}
	id,err:=diagnostic.NewRunID()
	if err!=nil{return r,err}
	archived:=filepath.Join(filepath.Dir(r.Journal),"completed-"+id+".json")
	if err:=safepath.PublishNew(r.Journal,archived);err!=nil{return r,err}
	// Windows の移動と Unix のハードリンクの両方で元の名前を消す。
	if err:=os.Remove(r.Journal);err!=nil&&!os.IsNotExist(err){return r,err}
	r.Journal=archived
	r.Complete=true
	r.Recovered=j.Recovering
	r.Operations=len(j.Plan.Operations)
	return r,nil
}
