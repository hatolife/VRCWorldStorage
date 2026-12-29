package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"io"
	"strings"
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/app"
	"github.com/hatolife/VRCWorldStorage/internal/authbroker"
	"github.com/hatolife/VRCWorldStorage/internal/archive"
	"github.com/hatolife/VRCWorldStorage/internal/layout"
	"github.com/hatolife/VRCWorldStorage/internal/officialsync"
	"github.com/hatolife/VRCWorldStorage/internal/syncplan"
	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
	"github.com/hatolife/VRCWorldStorage/internal/vrchatapi"
)

type result struct {
	Mode string
	State vrchatapi.AuthState
	Authenticated bool
	Cancelled bool
	Groups int
	Favorites int
	WorldDetails int
	Unavailable int
	Archive archive.Result
	Sync officialsync.Result
	Execution officialsync.Execution
	SyncDeclined bool
	Snapshot string
	AuthBrokerBuild string
	AuthBrokerPID int
	SessionReused bool
	SessionRetained bool
	Stopped string
}

func main(){os.Exit(run())}

func run()(code int){
	exe,err:=os.Executable()
	if err!=nil{fmt.Fprintln(os.Stderr,err);return 1}
	c,args,err:=app.Parse(os.Args[1:],exe)
	if err!=nil{fmt.Fprintln(os.Stderr,err);return 2}
	flags:=flag.NewFlagSet("auth-session",flag.ContinueOnError)
	apply:=flags.Bool("apply",false,"本人アカウントの実験的認証")
	readOnly:=flags.Bool("read-only",false,"実同期を無効にする")
	window:=flags.Bool("window",false,"専用のログイン画面を使用する")
	compare:=flags.Bool("compare-only",false,"差分を取得し、反映計画を作成しない")
	verifyPlan:=flags.String("verify-plan","","保存済み同期計画を通信なしで検証する")
	if err:=flags.Parse(args);err!=nil||flags.NArg()!=0||(*verifyPlan!=""&&(*apply||*readOnly))||((*window||*compare)&&(!*apply||!*readOnly)){return 2}
	l,err:=c.Logger("vrcws-auth-session",os.Stderr)
	if err!=nil{fmt.Fprintln(os.Stderr,"WARN:",err)}
	if l==nil{return 1}
	start:=time.Now()
	defer func(){l.Log(diagnostic.Info,"exit=%d elapsed=%s",code,time.Since(start));if err:=l.Close();err!=nil{fmt.Fprintln(os.Stderr,err)}}()
	if *verifyPlan!=""{
		p,err:=officialsync.LoadPlan(*verifyPlan)
		if err==nil{err=officialsync.VerifyLocalPlan(c.Root,p)}
		if err!=nil{l.Log(diagnostic.Error,"同期計画検証失敗: %v",err);return 1}
		l.Log(diagnostic.Info,"同期計画のローカル検証成功 operations=%d warning=%t liveRequests=0",len(p.Operations),p.Warning)
		if err:=json.NewEncoder(os.Stdout).Encode(struct{Verified,SmallPlan,RemoteVerified bool;Operations int;Warning bool}{true,officialsync.SmallPlan(p),false,len(p.Operations),p.Warning});err!=nil{return 1}
		return 0
	}
	ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt)
	defer stop()
	r:=result{Mode:"offline",State:vrchatapi.AuthUnknown}
	if *apply{r,err=interactive(ctx,c.Root,l,*readOnly,*window,*compare)}
	if err!=nil{r.Stopped=err.Error();l.Log(diagnostic.Error,"%v",err)}
	if err:=json.NewEncoder(os.Stdout).Encode(r);err!=nil{return 1}
	if r.Stopped!=""{return 1}
	return 0
}

// 実認証は本人の端末の対話操作だけで開始する。秘密はログ・引数・ファイルへ出さない。
func interactive(ctx context.Context,root string,l *diagnostic.Logger,readOnly,window,compare bool)(r result,retErr error){
	r.Mode="broker"
	r.State=vrchatapi.AuthUnknown
	in:=bufio.NewReader(os.Stdin)
	approved,err:=confirmRead(in,os.Stderr)
	if err!=nil{return r,err}
	if !approved{r.Cancelled=true;return r,nil}
	if err:=ctx.Err();err!=nil{return r,err}
	fmt.Fprintln(os.Stderr,"常駐認証プロセスに接続します。認証が必要な場合は、別の認証ウィンドウで操作してください。")
	s,err:=authbroker.ConnectOrStart(ctx,window)
	if err!=nil{return r,err}
	defer s.Close()
	r.AuthBrokerBuild=s.Info.Build
	r.AuthBrokerPID=s.Info.PID
	l.Log(diagnostic.Info,"認証プロセス PID=%d build=%s protocol=%d",r.AuthBrokerPID,r.AuthBrokerBuild,authbroker.Protocol)
	defer func(){
		r.State=vrchatapi.AuthState(s.Info.State)
		r.SessionRetained=r.State==vrchatapi.AuthAuthenticated
	}()
	info,err:=s.Ensure(ctx)
	if err!=nil{return r,err}
	if info.Cancelled{r.Cancelled=true;return r,nil}
	if info.State!=string(vrchatapi.AuthAuthenticated){return r,fmt.Errorf("認証が完了しませんでした。")}
	r.Authenticated=true
	r.SessionReused=info.Reused
	l.Log(diagnostic.Info,"認証済みセッションを使用します。再利用=%t",r.SessionReused)
	pending,err:=officialsync.Pending(root)
	if err!=nil{return r,err}
	if pending!=nil{
		if readOnly{return r,fmt.Errorf("同期中断記録があります。個別の 16 で確認してください。")}
		r.Execution,r.SyncDeclined,err=resumeSync(ctx,root,s,in,l,*pending)
		return r,err
	}
	l.Log(diagnostic.Info,"認証成功。お気に入りグループと所属を取得します。")
	snap,err:=s.CaptureFavorites(ctx)
	if err!=nil{return r,err}
	// Do not import another account's data into this library.
	if base,e:=syncplan.LoadBaseline(officialsync.BaselinePath(root));e==nil{
		if base.Account!=snap.State.Account{return r,fmt.Errorf("保存済みの同期基準とアカウントが異なります。")}
	}else if !os.IsNotExist(e){return r,fmt.Errorf("同期基準を確認できません。")}
	r.Groups=len(snap.State.Groups)
	r.Favorites=len(snap.State.Favorites)
	r.WorldDetails=len(snap.Worlds)
	r.Unavailable=len(snap.Unavailable)
	id,err:=diagnostic.NewRunID()
	if err!=nil{return r,err}
	r.Snapshot,err=vrchatapi.SaveSnapshot(root,id,snap)
	if err!=nil{return r,err}
	if err:=layout.Init(root);err!=nil{return r,err}
	r.Archive,err=archive.Import(ctx,root,r.Snapshot,func(v string){l.Log(diagnostic.Trace,"%s",v)})
	if err!=nil{return r,err}
	l.Log(diagnostic.Info,"公式原本・ワールド正本を保存しました。グループ=%d お気に入り=%d 詳細=%d 取得不可=%d",r.Groups,r.Favorites,r.WorldDetails,r.Unavailable)
	if compare{
		r.Sync,err=officialsync.Compare(ctx,root,r.Snapshot)
		if err==nil{l.Log(diagnostic.Info,"所属の比較完了 差分=%d 反映計画なし",len(r.Sync.Comparison))}
		return r,err
	}
	r.Sync,err=officialsync.Prepare(ctx,root,r.Snapshot,func(ctx context.Context,id string)(bool,error){_,ok,err:=s.ReadWorld(ctx,id);return ok,err})
	if err!=nil{return r,err}
	l.Log(diagnostic.Info,"同期計画を保存しました。初期化=%t 操作数=%d 警告=%t パス=%q",r.Sync.Initialized,r.Sync.Operations,r.Sync.Warning,r.Sync.PlanPath)
	if !readOnly&&r.Sync.Operations>0{
		r.Execution,r.SyncDeclined,err=offerSync(ctx,root,s,in,l,r.Sync.PlanPath)
		if err!=nil{return r,err}
	}
	return r,nil
}

// 常駐セッションが存在する場合でも、公式読み取りの開始前に本人の確認を得る。
func confirmRead(in *bufio.Reader,out io.Writer)(bool,error){
	fmt.Fprintln(out,"公式のお気に入りを読み取る本人利用向け試験機能です。利用条件上許容されることを確認した場合のみ実行してください。")
	fmt.Fprint(out,"公式読み取りを開始しますか？ [y/N]: ")
	line,err:=in.ReadString('\n')
	if err!=nil{return false,fmt.Errorf("読み取りの確認入力を読み取れませんでした。")}
	return strings.EqualFold(strings.TrimSpace(line),"y"),nil
}
