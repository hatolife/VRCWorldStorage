package authbroker

import (
	"context"
	"fmt"
	"net"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/vrchatapi"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
)

const fixtureAccount="usr_00000000-0000-0000-0000-000000000001"

type fixtureBackend struct{
	state vrchatapi.AuthState
	logins int
}
func(b *fixtureBackend)State()vrchatapi.AuthState{return b.state}
func(b *fixtureBackend)Ensure(context.Context)(bool,bool,error){
	reused:=b.state==vrchatapi.AuthAuthenticated
	if !reused{b.logins++;b.state=vrchatapi.AuthAuthenticated}
	return false,reused,nil
}
func(b *fixtureBackend)CaptureFavorites(context.Context)(vrchatapi.Snapshot,error){
	return vrchatapi.Snapshot{State:remote.State{Account:fixtureAccount,Complete:true,Groups:[]remote.Group{},Favorites:[]remote.Favorite{}},Worlds:map[string]vrcx.World{},Unavailable:[]string{}},nil
}
func(b *fixtureBackend)ReadWorld(context.Context,string)(vrcx.World,bool,error){return vrcx.World{},false,nil}
func(b *fixtureBackend)Bind(account string,write bool)(remote.Client,error){
	if account!=fixtureAccount{return nil,fmt.Errorf("fixture account mismatch")}
	if write{return nil,fmt.Errorf("fixture is read only")}
	return fixtureRemote{},nil
}
func(b *fixtureBackend)Logout(context.Context)error{b.state=vrchatapi.AuthUnknown;return nil}

type fixtureRemote struct{}
func(fixtureRemote)Read(context.Context)(remote.State,error){return remote.State{Account:fixtureAccount,Complete:true,Groups:[]remote.Group{},Favorites:[]remote.Favorite{}},nil}
func(fixtureRemote)World(context.Context,string)(remote.World,error){return remote.World{},fmt.Errorf("fixture world unavailable")}
func(fixtureRemote)Add(context.Context,string,string)(remote.Favorite,error){return remote.Favorite{},remote.StatusError{Code:403}}
func(fixtureRemote)Delete(context.Context,string)error{return remote.StatusError{Code:403}}

// 合成セッションで異なるビルドからの再接続、通信版の拒否、接続単位の権限を確認する。
func Check(ctx context.Context)error{
	ctx,cancel:=context.WithTimeout(ctx,30*time.Second)
	defer cancel()
	listener,dialFixture,err:=fixtureTransport()
	if err!=nil{return err}
	defer listener.Close()
	return check(ctx,listener,dialFixture)
}

func check(ctx context.Context,listener net.Listener,dialFixture func(context.Context)(net.Conn,error))error{
	backend:=&fixtureBackend{state:vrchatapi.AuthUnknown}
	server:=Server{Backend:backend,Build:"fixture-broker"}
	done:=make(chan error,1)
	go func(){done<-server.Serve(ctx,listener)}()
	connect:=func(build string)(*Client,error){
		conn,err:=dialFixture(ctx)
		if err!=nil{return nil,err}
		return NewClient(ctx,conn,build)
	}
	{
		c,err:=connect("fixture-old")
		if err!=nil{return err}
		defer c.Close()
		r,err:=c.Ensure(ctx)
		if err!=nil{return err}
		if r.Reused||r.State!="authenticated"||r.Build!="fixture-broker"{return fmt.Errorf("合成初回認証が不正です。")}
		if err:=c.Bind(ctx,fixtureAccount,false);err!=nil{return err}
		if _,err:=c.Read(ctx);err!=nil{return err}
		if err:=c.Delete(ctx,"synthetic");err==nil{return fmt.Errorf("読み取り専用接続で変更できました。")}
		c.Close()
	}
	{
		conn,err:=dialFixture(ctx)
		if err!=nil{return err}
		defer conn.Close()
		if err:=conn.SetDeadline(time.Now().Add(5*time.Second));err!=nil{return err}
		if err:=writeFrame(conn,Request{Version:Protocol+1,Operation:"hello",Build:"incompatible"});err!=nil{return err}
		var r Response
		if err:=readFrame(conn,&r);err!=nil{return err}
		if r.Version!=Protocol||r.Error==""{return fmt.Errorf("非互換通信版を拒否できませんでした。")}
		conn.Close()
	}
	{
		c,err:=connect("fixture-new")
		if err!=nil{return err}
		defer c.Close()
		r,err:=c.Ensure(ctx)
		if err!=nil{return err}
		if !r.Reused||r.State!="authenticated"||r.Build!="fixture-broker"{return fmt.Errorf("別ビルドからのセッション再利用に失敗しました。")}
		if _,err:=c.Read(ctx);err==nil{return fmt.Errorf("接続間で同期権限が漏れています。")}
		s,err:=c.CaptureFavorites(ctx)
		if err!=nil{return err}
		if s.State.Account!=fixtureAccount||!s.State.Complete{return fmt.Errorf("合成取得結果が不正です。")}
		if err:=c.Stop(ctx);err!=nil{return err}
		c.Close()
	}
	select{
	case err:=<-done:
		if err!=nil{return err}
		if backend.logins!=1||backend.state!=vrchatapi.AuthUnknown{return fmt.Errorf("認証回数またはログアウト状態が不正です。")}
		return nil
	case <-ctx.Done():return ctx.Err()
	}
}
