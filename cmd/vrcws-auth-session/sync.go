package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
	"github.com/hatolife/VRCWorldStorage/internal/archive"
	"github.com/hatolife/VRCWorldStorage/internal/officialsync"
	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/syncplan"
	"github.com/hatolife/VRCWorldStorage/internal/authbroker"
)

func showPlan(root string,p syncplan.Plan){
	names:=map[string]string{}
	if worlds,err:=archive.List(root);err==nil{for _,w:=range worlds{if w.Latest!=nil&&w.Latest.Info.Name!=nil{names[w.ID]=*w.Latest.Info.Name}}}
	fmt.Fprintln(os.Stderr,"VRChat 側の変更予定:")
	for i,op:=range p.Operations{
		kind:="追加"
		if op.Kind=="delete"{kind="解除"}
		fmt.Fprintf(os.Stderr,"  %d. %s: %q [%s] グループ=%s\n",i+1,kind,names[op.World],op.World,op.Group)
	}
}

func confirmSync(in *bufio.Reader)(bool,error){
	fmt.Fprint(os.Stderr,"表示された範囲の実際のお気に入り変更を許可しますか？ [y/N]: ")
	line,err:=in.ReadString('\n')
	if err!=nil{return false,fmt.Errorf("同期の確認入力を読み取れませんでした。")}
	return strings.EqualFold(strings.TrimSpace(line),"y"),nil
}

func offerSync(ctx context.Context,root string,s *authbroker.Client,in *bufio.Reader,l *diagnostic.Logger,path string)(r officialsync.Execution,declined bool,err error){
	p,err:=officialsync.LoadPlan(path)
	if err!=nil{return r,false,err}
	if err:=officialsync.VerifyLocalPlan(root,p);err!=nil{return r,false,err}
	showPlan(root,p)
	if !officialsync.SmallPlan(p){
		fmt.Fprintln(os.Stderr,"初期試験の上限は一ワールド・最大二操作です。計画だけを保存しました。")
		return r,true,nil
	}
	approved,err:=confirmSync(in)
	if err!=nil||!approved{return r,!approved,err}
	if err:=s.Bind(ctx,p.Remote.Account,true);err!=nil{return r,false,err}
	r,err=officialsync.Apply(ctx,root,s,p,true,func(v string){l.Log(diagnostic.Info,"%s",v)})
	return r,false,err
}

func resumeSync(ctx context.Context,root string,s *authbroker.Client,in *bufio.Reader,l *diagnostic.Logger,j syncplan.Journal)(r officialsync.Execution,declined bool,err error){
	fmt.Fprintf(os.Stderr,"中断された同期記録があります。確定済み=%d / %d、未確定操作=%t\n",j.Next,len(j.Plan.Operations),j.Pending)
	showPlan(root,j.Plan)
	fmt.Fprintln(os.Stderr,"復元先（元の所属。登録 ID や登録順の復元ではありません）:")
	target:=remote.Membership(j.Original)
	for _,id:=range syncplan.Affected(j.Original,j.Plan.Desired){fmt.Fprintf(os.Stderr,"  %s: %s\n",id,target[id])}
	if j.Recovering{
		for _,op:=range j.Plan.Operations{fmt.Fprintf(os.Stderr,"  復元対象: %s: %s\n",op.World,target[op.World])}
	}
	fmt.Fprintln(os.Stderr,"  1. 中断された処理を再開\n  2. 元の所属へ復元\n  0. 中止")
	for{
		fmt.Fprint(os.Stderr,"番号を入力してください: ")
		line,err:=in.ReadString('\n')
		if err!=nil{return r,false,fmt.Errorf("復旧方法の入力を読み取れませんでした。")}
		choice:=strings.TrimSpace(line)
		if choice=="0"||choice==""{return r,true,nil}
		if choice!="1"&&choice!="2"{fmt.Fprintln(os.Stderr,"選択できない番号です。");continue}
		approved,err:=confirmSync(in)
		if err!=nil||!approved{return r,!approved,err}
		if err:=s.Bind(ctx,j.Original.Account,true);err!=nil{return r,false,err}
		r,err=officialsync.Continue(ctx,root,s,j,choice=="2",true,func(v string){l.Log(diagnostic.Info,"%s",v)})
		return r,false,err
	}
}
