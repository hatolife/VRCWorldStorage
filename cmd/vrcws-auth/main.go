package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/app"
	"github.com/hatolife/VRCWorldStorage/internal/authbroker"
	"github.com/hatolife/VRCWorldStorage/internal/buildinfo"
	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
	"github.com/hatolife/VRCWorldStorage/internal/vrchatapi"
)

func main(){
	if err:=run();err!=nil{fmt.Fprintln(os.Stderr,err);os.Exit(1)}
}

func run()error{
	ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt)
	defer stop()
	if len(os.Args)==1||len(os.Args)==2&&os.Args[1]=="serve"{return serve(ctx,false)}
	if len(os.Args)==2&&os.Args[1]=="serve-gui"{return serve(ctx,true)}
	exe,err:=os.Executable()
	if err!=nil{return err}
	_,args,err:=app.Parse(os.Args[1:],exe)
	if err!=nil{return err}
	if len(args)!=1{return fmt.Errorf("認証プロセスの操作を指定してください。")}
	switch args[0]{
	case "self-test":
		if err:=authbroker.Check(ctx);err!=nil{return err}
		return json.NewEncoder(os.Stdout).Encode(map[string]any{"Protocol":authbroker.Protocol,"Verified":true})
	case "status":
		c,err:=authbroker.Connect(ctx)
		if err!=nil{return err}
		defer c.Close()
		r,err:=c.Status(ctx)
		if err!=nil{return err}
		return json.NewEncoder(os.Stdout).Encode(r)
	case "control":return control(ctx)
	default:return fmt.Errorf("未対応の認証操作です。")
	}
}

// 認証用のコンソールとログをビルド別の作業フォルダから分離する。
func serve(ctx context.Context,window bool)error{
	if !window{if err:=attachConsole();err!=nil{return err}}
	listener,err:=authbroker.Listen()
	if err!=nil{return fmt.Errorf("認証プロセスが既に起動しているか、名前付きパイプを作成できません: %w",err)}
	defer listener.Close()
	cache,err:=os.UserCacheDir()
	if err!=nil{return err}
	l,err:=diagnostic.Open(filepath.Join(cache,"VRCWorldStorage","auth"),"vrcws-auth","",os.Stderr,diagnostic.Info,diagnostic.Trace,true)
	if err!=nil{fmt.Fprintln(os.Stderr,"ログ初期化:",err)}
	if l==nil{return fmt.Errorf("認証ログを初期化できません。")}
	defer l.Close()
	session:=vrchatapi.NewSession()
	defer session.Close()
	session.Report=func(v string){l.Log(diagnostic.Info,"%s",v)}
	in:=bufio.NewReader(os.Stdin)
	ui:=authbroker.SessionBackend{Session:session,Login:loginWindow}
	backend:=ui
	if !window{backend.Login=func(ctx context.Context,s *vrchatapi.Session)(bool,error){return login(ctx,in,s)}}
	server:=authbroker.Server{Build:buildinfo.String(),Backend:backend,EnsureWindow:ui.Ensure,Report:func(v string){l.Log(diagnostic.Debug,"operation=%s",v)}}
	fmt.Fprintln(os.Stderr,"VRCWorldStorage 常駐認証プロセス")
	fmt.Fprintf(os.Stderr,"ビルド: %s / 通信プロトコル: %d\n",buildinfo.String(),authbroker.Protocol)
	fmt.Fprintln(os.Stderr,"このウィンドウは開いたままにしてください。認証が必要なときにここへ案内を表示します。")
	l.Log(diagnostic.Info,"started build=%s protocol=%d log=%q",buildinfo.String(),authbroker.Protocol,l.Path)
	return server.Serve(ctx,listener)
}

// パスワードと認証コードはこのプロセスのコンソールにだけ入力する。
func login(ctx context.Context,in *bufio.Reader,s *vrchatapi.Session)(bool,error){
	fmt.Fprintln(os.Stderr,"VRChat 認証（本人利用向け試験機能）")
	fmt.Fprintln(os.Stderr,"利用条件上許容されることを確認した場合のみ、本人のアカウントで実行してください。")
	fmt.Fprintln(os.Stderr,"認証情報はディスクや他のプロセスに渡しません。")
	fmt.Fprint(os.Stderr,"認証を開始しますか？ [y/N]: ")
	line,err:=in.ReadString('\n')
	if err!=nil{return false,fmt.Errorf("確認入力を読み取れませんでした。")}
	if !strings.EqualFold(strings.TrimSpace(line),"y"){return true,nil}
	user,err:=secret(in,"VRChat のユーザー名またはメールアドレス（入力は表示されません）: ")
	if err!=nil{return false,err}
	password,err:=secret(in,"VRChat のパスワード（入力は表示されません）: ")
	if err!=nil{return false,err}
	err=s.Login(ctx,user,password)
	user,password="",""
	if err!=nil{return false,err}
	if s.State()==vrchatapi.AuthTwoFactor{
		fmt.Fprintln(os.Stderr,"二段階認証が必要です。認証アプリの6桁のコードを使用します。")
		code,err:=readTOTP(func()(string,error){return secret(in,"TOTPコード（入力非表示・空欄で中止）: ")},os.Stderr)
		if err!=nil{return false,err}
		if code==""{return true,nil}
		err=s.Verify(ctx,"totp",code)
		code=""
		if err!=nil{return false,err}
	}
	if s.State()!=vrchatapi.AuthAuthenticated{return false,fmt.Errorf("認証が完了しませんでした。")}
	fmt.Fprintln(os.Stderr,"認証成功。以後の実行でも、このプロセスのセッションを再利用します。")
	return false,nil
}

// 管理用の入口。終了操作だけが常駐セッションをログアウトする。
func control(ctx context.Context)error{
	if err:=requireConsole();err!=nil{return err}
	c,err:=authbroker.ConnectOrStart(ctx,false)
	if err!=nil{return err}
	defer c.Close()
	r,err:=c.Status(ctx)
	if err!=nil{return err}
	fmt.Fprintf(os.Stderr,"常駐認証: PID=%d ビルド=%s 状態=%s\n",r.PID,r.Build,r.State)
	fmt.Fprintln(os.Stderr,"  1. 認証状態を確認し、必要なら認証\n  2. ログアウトして常駐プロセスを終了\n  0. この操作画面だけ閉じる")
	in:=bufio.NewReader(os.Stdin)
	for{
		fmt.Fprint(os.Stderr,"番号を入力してください: ")
		line,err:=in.ReadString('\n')
		if err!=nil{return err}
		switch strings.TrimSpace(line){
		case "","0":return nil
		case "1":
			fmt.Fprintln(os.Stderr,"認証が必要な場合は常駐認証ウィンドウで操作してください。")
			r,err:=c.Ensure(ctx)
			if err!=nil{return err}
			fmt.Fprintf(os.Stderr,"状態=%s 再利用=%t 中止=%t\n",r.State,r.Reused,r.Cancelled)
			return nil
		case "2":
			fmt.Fprint(os.Stderr,"ログアウトして終了しますか？ [y/N]: ")
			line,err:=in.ReadString('\n')
			if err!=nil{return err}
			if !strings.EqualFold(strings.TrimSpace(line),"y"){return nil}
			call,cancel:=context.WithTimeout(ctx,40*time.Second)
			defer cancel()
			return c.Stop(call)
		default:fmt.Fprintln(os.Stderr,"選択できない番号です。")
		}
	}
}
