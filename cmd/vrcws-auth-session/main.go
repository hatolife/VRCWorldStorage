package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/app"
	"github.com/hatolife/VRCWorldStorage/internal/archive"
	"github.com/hatolife/VRCWorldStorage/internal/layout"
	"github.com/hatolife/VRCWorldStorage/internal/officialsync"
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
	LoggedOut bool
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
	if err:=flags.Parse(args);err!=nil||flags.NArg()!=0{return 2}
	l,err:=c.Logger("vrcws-auth-session",os.Stderr)
	if err!=nil{fmt.Fprintln(os.Stderr,"WARN:",err)}
	if l==nil{return 1}
	start:=time.Now()
	defer func(){l.Log(diagnostic.Info,"exit=%d elapsed=%s",code,time.Since(start));if err:=l.Close();err!=nil{fmt.Fprintln(os.Stderr,err)}}()
	ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt)
	defer stop()
	r:=result{Mode:"offline",State:vrchatapi.AuthUnknown}
	if *apply{r,err=interactive(ctx,c.Root,l,*readOnly)}
	if err!=nil{r.Stopped=err.Error();l.Log(diagnostic.Error,"%v",err)}
	if err:=json.NewEncoder(os.Stdout).Encode(r);err!=nil{return 1}
	if r.Stopped!=""{return 1}
	return 0
}

// 実認証は本人の端末の対話操作だけで開始する。秘密はログ・引数・ファイルへ出さない。
func interactive(ctx context.Context,root string,l *diagnostic.Logger,readOnly bool)(r result,retErr error){
	r.Mode="personal-experiment"
	r.State=vrchatapi.AuthUnknown
	if err:=requireConsole();err!=nil{return r,err}
	in:=bufio.NewReader(os.Stdin)
	fmt.Fprintln(os.Stderr,"VRChat 認証（本人利用向け試験機能）")
	fmt.Fprintln(os.Stderr,"VRChat の利用条件上許容されることを確認した場合のみ、本人のアカウントで実行してください。")
	fmt.Fprintln(os.Stderr,"認証情報は保存しません。実同期は変更対象を表示して明示承認を受けた場合だけ行います。")
	if readOnly{fmt.Fprintln(os.Stderr,"一括試験では VRChat 側のお気に入りを変更しません。")}
	fmt.Fprintln(os.Stderr,"初回は公式所属を優先してローカル分類を作成し、次回以降は編集を保持して同期計画だけを作成します。")
	fmt.Fprint(os.Stderr,"認証を開始しますか？ [y/N]: ")
	choice,err:=in.ReadString('\n')
	if err!=nil{return r,fmt.Errorf("確認入力を読み取れませんでした。")}
	if !strings.EqualFold(strings.TrimSpace(choice),"y"){r.Cancelled=true;return r,nil}
	s:=vrchatapi.NewSession()
	defer s.Close()
	s.Report=func(v string){l.Log(diagnostic.Info,"%s",v)}
	defer func(){
		r.State=s.State()
		if s.State()!=vrchatapi.AuthAuthenticated{return}
		logoutCtx,cancel:=context.WithTimeout(context.Background(),35*time.Second)
		defer cancel()
		if err:=s.Logout(logoutCtx);err!=nil{if retErr==nil{retErr=fmt.Errorf("ログアウトに失敗しました: %w",err)};return}
		r.LoggedOut=true
	}()
	if err:=s.Check(ctx);err!=nil{return r,err}
	if s.State()!=vrchatapi.AuthRequired{return r,fmt.Errorf("初期認証状態が想定と異なります。")}
	user,err:=secret(in,"VRChat のユーザー名またはメールアドレス: ")
	if err!=nil{return r,err}
	password,err:=secret(in,"VRChat のパスワード（入力は表示されません）: ")
	if err!=nil{return r,err}
	err=s.Login(ctx,user,password)
	user,password="",""
	if err!=nil{return r,err}
	if s.State()==vrchatapi.AuthTwoFactor{
		fmt.Fprintln(os.Stderr,"二段階認証が必要です。コードの入力内容は表示されません。")
		method,err:=chooseMethod(in,os.Stderr,s.Methods())
		if err!=nil{return r,err}
		if method==""{r.Cancelled=true;return r,nil}
		code,err:=secret(in,methodLabel(method)+"のコードを入力してください: ")
		if err!=nil{return r,err}
		err=s.Verify(ctx,method,code)
		code=""
		if err!=nil{return r,err}
	}
	if s.State()!=vrchatapi.AuthAuthenticated{return r,fmt.Errorf("認証が完了しませんでした。")}
	r.Authenticated=true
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
	r.Sync,err=officialsync.Prepare(ctx,root,r.Snapshot,func(ctx context.Context,id string)(bool,error){_,ok,err:=s.ReadWorld(ctx,id);return ok,err})
	if err!=nil{return r,err}
	l.Log(diagnostic.Info,"同期計画を保存しました。初期化=%t 操作数=%d 警告=%t パス=%q",r.Sync.Initialized,r.Sync.Operations,r.Sync.Warning,r.Sync.PlanPath)
	if !readOnly&&r.Sync.Operations>0{
		r.Execution,r.SyncDeclined,err=offerSync(ctx,root,s,in,l,r.Sync.PlanPath)
		if err!=nil{return r,err}
	}
	return r,nil
}
