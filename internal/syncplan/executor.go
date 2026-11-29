package syncplan

import (
	"bytes"
	"context"
	"errors"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/safepath"
)

type Journal struct{
	SchemaVersion int `json:"schemaVersion"`
	Original remote.State `json:"original"`
	Plan Plan `json:"plan"`
	Expected remote.State `json:"expected"`
	Next int `json:"next"`
	Pending bool `json:"pending"`
	Complete bool `json:"complete"`
	Recovering bool `json:"recovering"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type Executor struct{
	Client remote.Client
	Path string
	Report func(string)
	Guard func()error
}

func(e Executor)log(s string){if e.Report!=nil{e.Report(s)}}

func(e Executor)lock()(func(),error){
	if err:=safepath.EnsureDir(filepath.Dir(e.Path));err!=nil{return nil,err}
	p:=e.Path+".lock"
	f,err:=os.OpenFile(p,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600)
	if err!=nil{return nil,err}
	if err:=f.Close();err!=nil{os.Remove(p);return nil,err}
	return func(){os.Remove(p)},nil
}

func readJournal(path string)(Journal,[]byte,error){
	var j Journal
	if err:=safepath.Check(path);err!=nil{return j,nil,err}
	info,err:=os.Lstat(path)
	if err!=nil{return j,nil,err}
	if !info.Mode().IsRegular()||info.Size()>32<<20{return j,nil,fmt.Errorf("invalid journal file")}
	f,err:=os.Open(path)
	if err!=nil{return j,nil,err}
	defer f.Close()
	b,err:=io.ReadAll(io.LimitReader(f,(32<<20)+1))
	if err!=nil{return j,nil,err}
	if len(b)>32<<20{return j,nil,fmt.Errorf("journal too large")}
	d:=json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err:=d.Decode(&j);err!=nil{return j,nil,err}
	if d.Decode(new(any))!=io.EOF{return j,nil,fmt.Errorf("trailing journal data")}
	if err:=validateJournal(j);err!=nil{return j,nil,err}
	return j,b,nil
}

func validateJournal(j Journal)error{
	if j.SchemaVersion!=1||j.UpdatedAt.IsZero()||j.Next<0||j.Next>len(j.Plan.Operations)||j.Pending&&j.Next==len(j.Plan.Operations)||j.Complete&&(j.Pending||j.Next!=len(j.Plan.Operations)){return fmt.Errorf("invalid journal progress")}
	if err:=remote.Validate(j.Original);err!=nil{return err}
	if err:=remote.Validate(j.Expected);err!=nil{return err}
	if j.Original.Account!=j.Expected.Account||!reflect.DeepEqual(remote.Normalize(j.Original).Groups,remote.Normalize(j.Expected).Groups){return fmt.Errorf("journal account mismatch")}
	available:=map[string]bool{}
	for _,id:=range Affected(j.Plan.Remote,j.Plan.Desired){available[id]=true}
	p,err:=Build(j.Plan.Base,j.Plan.Remote,j.Plan.Desired,available)
	if err!=nil||!reflect.DeepEqual(p,j.Plan){return fmt.Errorf("invalid journal plan")}
	if p.Remote.Account!=j.Expected.Account||!reflect.DeepEqual(p.Remote.Groups,remote.Normalize(j.Expected).Groups){return fmt.Errorf("journal plan account mismatch")}
	if !j.Recovering&&!reflect.DeepEqual(j.Original,p.Remote){return fmt.Errorf("journal origin mismatch")}
	if j.Recovering&&!reflect.DeepEqual(p.Desired,remote.Membership(j.Original)){return fmt.Errorf("invalid recovery target")}
	m:=remote.Membership(p.Remote)
	unchanged:=map[string]string{}
	for _,f:=range p.Remote.Favorites{unchanged[f.World]=f.ID}
	for _,op:=range p.Operations[:j.Next]{
		delete(unchanged,op.World)
		if op.Kind=="delete"{delete(m,op.World)}else{m[op.World]=op.Group}
	}
	if !reflect.DeepEqual(m,remote.Membership(j.Expected)){return fmt.Errorf("journal state does not match operations")}
	for _,f:=range j.Expected.Favorites{if id:=unchanged[f.World];id!=""&&id!=f.ID{return fmt.Errorf("unexpected favorite record in journal")}}
	return nil
}

func(e Executor)save(j *Journal,old *[]byte)error{
	j.UpdatedAt=time.Now().UTC()
	if err:=validateJournal(*j);err!=nil{return err}
	b,err:=json.MarshalIndent(j,"","\t")
	if err!=nil{return err}
	b=append(b,'\n')
	tmp,err:=os.CreateTemp(filepath.Dir(e.Path),".journal-")
	if err!=nil{return err}
	defer os.Remove(tmp.Name())
	if _,err:=tmp.Write(b);err!=nil{tmp.Close();return err}
	if err:=tmp.Sync();err!=nil{tmp.Close();return err}
	if err:=tmp.Close();err!=nil{return err}
	if err:=safepath.Check(filepath.Dir(e.Path));err!=nil{return err}
	if *old==nil{
		if err:=safepath.PublishNew(tmp.Name(),e.Path);err!=nil{return err}
	}else{
		_,current,err:=readJournal(e.Path)
		if err!=nil{return err}
		if !bytes.Equal(current,*old){return fmt.Errorf("journal changed")}
		if err:=os.Rename(tmp.Name(),e.Path);err!=nil{return err}
	}
	*old=b
	return nil
}

func(e Executor)available(ctx context.Context,r remote.State,desired map[string]string)(map[string]bool,error){
	out:=map[string]bool{}
	for _,id:=range Affected(r,desired){
		w,err:=e.Client.World(ctx,id)
		if err!=nil{return nil,fmt.Errorf("world availability check %s: %w",id,err)}
		if w.ID!=id{return nil,fmt.Errorf("world ID mismatch")}
		out[id]=true
	}
	return out,nil
}

func(e Executor)read(ctx context.Context)(remote.State,error){
	s,err:=e.Client.Read(ctx)
	if err!=nil{return s,err}
	if err:=remote.Validate(s);err!=nil{return s,err}
	return remote.Normalize(s),nil
}

// 操作後の状態が、対象一件の変更以外は操作前と同じかを確認する。
func matchesAfter(before,after remote.State,op Operation)bool{
	if before.Account!=after.Account||!reflect.DeepEqual(before.Groups,after.Groups){return false}
	b,a:=map[string]remote.Favorite{},map[string]remote.Favorite{}
	for _,f:=range before.Favorites{b[f.World]=f}
	for _,f:=range after.Favorites{a[f.World]=f}
	old,oldOK:=b[op.World]
	newValue,newOK:=a[op.World]
	switch op.Kind{
	case "delete":if !oldOK||old.ID!=op.FavoriteID||old.Group!=op.Group||newOK{return false}
	case "add":if oldOK||!newOK||newValue.Group!=op.Group{return false}
	default:return false
	}
	delete(b,op.World)
	delete(a,op.World)
	return reflect.DeepEqual(b,a)
}

// 未確定操作を再送せずに再取得で照合する。
func(e Executor)reconcile(ctx context.Context,j *Journal,old *[]byte)(bool,error){
	current,err:=e.read(ctx)
	if err!=nil{return false,err}
	if reflect.DeepEqual(current,j.Expected){return false,nil}
	if !j.Pending||!matchesAfter(j.Expected,current,j.Plan.Operations[j.Next]){return false,fmt.Errorf("unexpected remote change; recovery journal retained")}
	j.Expected=current
	j.Next++
	j.Pending=false
	e.log("pending operation verified by remote read")
	return true,e.save(j,old)
}

// 各操作の意図を先に永続化し、応答にかかわらず再取得する。
func(e Executor)execute(ctx context.Context,j *Journal,old *[]byte)error{
	for j.Next<len(j.Plan.Operations){
		if err:=ctx.Err();err!=nil{return err}
		if e.Guard!=nil&&!j.Recovering{if err:=e.Guard();err!=nil{return err}}
		advanced,err:=e.reconcile(ctx,j,old)
		if err!=nil{return err}
		if advanced{continue}
		op:=j.Plan.Operations[j.Next]
		w,err:=e.Client.World(ctx,op.World)
		if err!=nil||w.ID!=op.World{return fmt.Errorf("world availability changed before operation: %s",op.World)}
		if !j.Pending{
			j.Pending=true
			if err:=e.save(j,old);err!=nil{return err}
		}
		e.log(fmt.Sprintf("operation %d/%d %s %s %s",j.Next+1,len(j.Plan.Operations),op.Kind,op.World,op.Group))
		var mutationErr error
		if op.Kind=="delete"{mutationErr=e.Client.Delete(ctx,op.FavoriteID)}else{_,mutationErr=e.Client.Add(ctx,op.World,op.Group)}
		// レート制限・認証異常時には追加の通信をせず未確定記録を保持する。
		var status remote.StatusError
		if errors.As(mutationErr,&status)&&(status.Code==429||status.Code==401||status.Code==403){return fmt.Errorf("remote operation halted; explicit resume required: %w",mutationErr)}
		advanced,err=e.reconcile(ctx,j,old)
		if err!=nil{return fmt.Errorf("operation outcome not verified: %w",err)}
		if !advanced{
			if mutationErr!=nil{return fmt.Errorf("operation not applied; explicit resume required: %w",mutationErr)}
			return fmt.Errorf("operation did not change remote state; explicit resume required")
		}
		if mutationErr!=nil{e.log("mutation response failed but effect was verified")}
	}
	final,err:=e.read(ctx)
	if err!=nil{return err}
	if !reflect.DeepEqual(final,j.Expected)||!reflect.DeepEqual(remote.Membership(final),j.Plan.Desired){return fmt.Errorf("final remote verification failed")}
	j.Complete=true
	return e.save(j,old)
}

func(e Executor)Start(ctx context.Context,p Plan,allowLarge bool)(Journal,error){
	var j Journal
	unlock,err:=e.lock()
	if err!=nil{return j,err}
	defer unlock()
	if _,err:=os.Lstat(e.Path);!os.IsNotExist(err){return j,fmt.Errorf("journal already exists; resume or retain/archive it")}
	if e.Guard!=nil{if err:=e.Guard();err!=nil{return j,err}}
	r,err:=e.read(ctx)
	if err!=nil{return j,err}
	if !reflect.DeepEqual(r,p.Remote){return j,fmt.Errorf("remote changed after planning")}
	available,err:=e.available(ctx,r,p.Desired)
	if err!=nil{return j,err}
	verified,err:=Build(p.Base,r,p.Desired,available)
	if err!=nil||!reflect.DeepEqual(verified,p){return j,fmt.Errorf("plan verification failed: %v",err)}
	if p.Warning&&!allowLarge{return j,fmt.Errorf("large change requires explicit approval")}
	j=Journal{SchemaVersion:1,Original:r,Plan:p,Expected:r}
	var old []byte
	if err:=e.save(&j,&old);err!=nil{return j,err}
	err=e.execute(ctx,&j,&old)
	return j,err
}

func(e Executor)Resume(ctx context.Context)(Journal,error){
	unlock,err:=e.lock()
	if err!=nil{return Journal{},err}
	defer unlock()
	j,old,err:=readJournal(e.Path)
	if err!=nil{return j,err}
	if j.Complete{
		r,err:=e.read(ctx)
		if err!=nil||!reflect.DeepEqual(r,j.Expected){return j,fmt.Errorf("completed remote state changed")}
		return j,nil
	}
	err=e.execute(ctx,&j,&old)
	return j,err
}

// 未確定操作を照合してから、最初の所属への復元計画を別途確定する。
func(e Executor)Recover(ctx context.Context)(Journal,error){
	unlock,err:=e.lock()
	if err!=nil{return Journal{},err}
	defer unlock()
	j,old,err:=readJournal(e.Path)
	if err!=nil{return j,err}
	if j.Recovering{
		if j.Complete{
			r,err:=e.read(ctx)
			if err!=nil||!reflect.DeepEqual(r,j.Expected){return j,fmt.Errorf("recovered remote state changed")}
			return j,nil
		}
		err=e.execute(ctx,&j,&old)
		return j,err
	}
	if _,err:=e.reconcile(ctx,&j,&old);err!=nil{return j,err}
	desired:=remote.Membership(j.Original)
	available,err:=e.available(ctx,j.Expected,desired)
	if err!=nil{return j,err}
	p,err:=Build(j.Expected,j.Expected,desired,available)
	if err!=nil{return j,err}
	j.Plan=p
	j.Next=0
	j.Pending=false
	j.Complete=false
	j.Recovering=true
	if err:=e.save(&j,&old);err!=nil{return j,err}
	err=e.execute(ctx,&j,&old)
	return j,err
}


// LoadJournal は検証済みの中断記録を対話確認用に返す。
func LoadJournal(path string)(Journal,error){
	j,_,err:=readJournal(path)
	return j,err
}
