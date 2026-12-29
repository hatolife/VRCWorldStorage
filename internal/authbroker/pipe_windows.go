package authbroker

import (
	"context"
	"fmt"
	"errors"
	"github.com/hatolife/VRCWorldStorage/internal/buildinfo"
	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
	"github.com/hatolife/VRCWorldStorage/internal/safepath"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// ビルド名や作業ルートに依存しない。同一 Windows ユーザーの SID で分離する。
func endpoint()(string,string,error){
	u,err:=windows.GetCurrentProcessToken().GetTokenUser()
	if err!=nil{return "","",err}
	sid:=u.User.Sid.String()
	return "\\\\.\\pipe\\VRCWorldStorage.Auth."+sid,"D:P(A;;GA;;;"+sid+")",nil
}
func Listen()(net.Listener,error){
	path,acl,err:=endpoint()
	if err!=nil{return nil,err}
	return winio.ListenPipe(path,&winio.PipeConfig{SecurityDescriptor:acl})
}
func dial(ctx context.Context)(net.Conn,error){
	path,_,err:=endpoint()
	if err!=nil{return nil,err}
	return winio.DialPipeContext(ctx,path)
}

// 起動中のサービスを優先する。通信版不一致や接続後の異常で別プロセスを起動しない。
func ConnectOrStart(ctx context.Context,window bool)(*Client,error){
	exe,err:=os.Executable()
	if err!=nil{return nil,err}
	return ConnectOrStartFrom(ctx,filepath.Dir(exe),window)
}

// ConnectOrStartFrom は GUI または CLI が決定した同梱ディレクトリだけを使用する。
func ConnectOrStartFrom(ctx context.Context,bin string,window bool)(*Client,error){
	client:=func(conn net.Conn)(*Client,error){
		c,err:=NewClient(ctx,conn,buildinfo.String())
		if err==nil{c.window=window&&c.Info.SupportsWindow()}
		return c,err
	}
	short,cancel:=context.WithTimeout(ctx,2*time.Second)
	c,err:=dial(short)
	cancel()
	if err==nil{return client(c)}
	if !errors.Is(err,windows.ERROR_FILE_NOT_FOUND)&&!os.IsNotExist(err){return nil,fmt.Errorf("既存の認証プロセスに接続できません: %w",err)}
	exe:=filepath.Join(bin,"vrcws-auth.exe")
	if !filepath.IsAbs(bin)||safepath.Check(exe)!=nil{return nil,fmt.Errorf("同梱の認証プロセスが見つかりません。")}
	cmd:=exec.Command(exe,"serve")
	cmd.SysProcAttr=&syscall.SysProcAttr{CreationFlags:0x00000010}
	if window{
		cmd=exec.Command(exe,"serve-gui")
		cmd.SysProcAttr=&syscall.SysProcAttr{CreationFlags:windows.CREATE_NO_WINDOW}
	}
	if err:=cmd.Start();err!=nil{return nil,fmt.Errorf("認証プロセスを起動できませんでした: %w",err)}
	go cmd.Wait()
	ready,cancel:=context.WithTimeout(ctx,15*time.Second)
	defer cancel()
	for{
		try,stop:=context.WithTimeout(ready,time.Second)
		c,err:=dial(try)
		stop()
		if err==nil{return client(c)}
		select{case <-ready.Done():return nil,fmt.Errorf("認証プロセスに接続できませんでした。");case <-time.After(200*time.Millisecond):}
	}
}


// 試験では本番の名前付きパイプを使用しない。
func fixtureTransport()(net.Listener,func(context.Context)(net.Conn,error),error){
	path,acl,err:=endpoint()
	if err!=nil{return nil,nil,err}
	id,err:=diagnostic.NewRunID()
	if err!=nil{return nil,nil,err}
	path+=".test."+id
	l,err:=winio.ListenPipe(path,&winio.PipeConfig{SecurityDescriptor:acl})
	if err!=nil{return nil,nil,err}
	return l,func(ctx context.Context)(net.Conn,error){return winio.DialPipeContext(ctx,path)},nil
}
