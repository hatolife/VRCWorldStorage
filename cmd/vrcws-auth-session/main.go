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
	apply:=flags.Bool("apply",false,"interactive personal account experiment")
	if err:=flags.Parse(args);err!=nil||flags.NArg()!=0{return 2}
	l,err:=c.Logger("vrcws-auth-session",os.Stderr)
	if err!=nil{fmt.Fprintln(os.Stderr,"WARN:",err)}
	if l==nil{return 1}
	start:=time.Now()
	defer func(){l.Log(diagnostic.Info,"exit=%d elapsed=%s",code,time.Since(start));if err:=l.Close();err!=nil{fmt.Fprintln(os.Stderr,err)}}()
	ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt)
	defer stop()
	r:=result{Mode:"offline",State:vrchatapi.AuthUnknown}
	if *apply{r,err=interactive(ctx,c.Root,l)}
	if err!=nil{r.Stopped=err.Error();l.Log(diagnostic.Error,"%v",err)}
	if err:=json.NewEncoder(os.Stdout).Encode(r);err!=nil{return 1}
	if r.Stopped!=""{return 1}
	return 0
}

// 実認証は本人の端末の対話操作だけで開始する。秘密はログ・引数・ファイルへ出さない。
func interactive(ctx context.Context,root string,l *diagnostic.Logger)(r result,retErr error){
	r.Mode="personal-experiment"
	r.State=vrchatapi.AuthUnknown
	if err:=requireConsole();err!=nil{return r,err}
	in:=bufio.NewReader(os.Stdin)
	fmt.Fprintln(os.Stderr,"Unofficial VRChat personal-use authentication experiment.")
	fmt.Fprintln(os.Stderr,"VRChat guidelines restrict requesting and storing credentials; personal-use permission is not established.")
	fmt.Fprintln(os.Stderr,"Proceed only for your own account if this use is permitted. No favorites will be changed.")
	fmt.Fprint(os.Stderr,"Continue? [y/N]: ")
	choice,err:=in.ReadString('\n')
	if err!=nil{return r,fmt.Errorf("confirmation input failed")}
	if !strings.EqualFold(strings.TrimSpace(choice),"y"){r.Cancelled=true;return r,nil}
	s:=vrchatapi.NewSession()
	defer s.Close()
	s.Report=func(v string){l.Log(diagnostic.Info,"%s",v)}
	defer func(){
		r.State=s.State()
		if s.State()!=vrchatapi.AuthAuthenticated{return}
		logoutCtx,cancel:=context.WithTimeout(context.Background(),35*time.Second)
		defer cancel()
		if err:=s.Logout(logoutCtx);err!=nil{if retErr==nil{retErr=fmt.Errorf("session logout failed: %w",err)};return}
		r.LoggedOut=true
	}()
	if err:=s.Check(ctx);err!=nil{return r,err}
	if s.State()!=vrchatapi.AuthRequired{return r,fmt.Errorf("unexpected initial authentication state")}
	user,err:=secret(in,"VRChat username/email: ")
	if err!=nil{return r,err}
	password,err:=secret(in,"VRChat password: ")
	if err!=nil{return r,err}
	err=s.Login(ctx,user,password)
	user,password="",""
	if err!=nil{return r,err}
	if s.State()==vrchatapi.AuthTwoFactor{
		methods:=s.Methods()
		method:=methods[0]
		if len(methods)>1{
			fmt.Fprintf(os.Stderr,"Two-factor methods: %s\nChoose method: ",strings.Join(methods,", "))
			line,err:=in.ReadString('\n')
			if err!=nil{return r,fmt.Errorf("two-factor selection failed")}
			method=strings.TrimSpace(line)
			valid:=false
			for _,v:=range methods{if v==method{valid=true;break}}
			if !valid{return r,fmt.Errorf("invalid two-factor selection")}
		}
		code,err:=secret(in,"Two-factor code ("+method+"): ")
		if err!=nil{return r,err}
		err=s.Verify(ctx,method,code)
		code=""
		if err!=nil{return r,err}
	}
	if s.State()!=vrchatapi.AuthAuthenticated{return r,fmt.Errorf("authentication did not complete")}
	r.Authenticated=true
	l.Log(diagnostic.Info,"authenticated; reading favorite groups and memberships")
	state,err:=s.ReadFavorites(ctx)
	if err!=nil{return r,err}
	r.Groups=len(state.Groups)
	r.Favorites=len(state.Favorites)
	id,err:=diagnostic.NewRunID()
	if err!=nil{return r,err}
	r.Snapshot,err=vrchatapi.SaveFavorites(root,id,state)
	if err!=nil{return r,err}
	l.Log(diagnostic.Info,"favorite membership saved groups=%d favorites=%d",r.Groups,r.Favorites)
	return r,nil
}
