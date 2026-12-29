package authbroker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/vrchatapi"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
)

type Backend interface {
	State() vrchatapi.AuthState
	Ensure(context.Context)(cancelled,reused bool,err error)
	CaptureFavorites(context.Context)(vrchatapi.Snapshot,error)
	ReadWorld(context.Context,string)(vrcx.World,bool,error)
	Bind(string,bool)(remote.Client,error)
	Logout(context.Context)error
}

type SessionBackend struct {
	Session *vrchatapi.Session
	Login func(context.Context,*vrchatapi.Session)(bool,error)
}

func(b SessionBackend)State()vrchatapi.AuthState{return b.Session.State()}
func(b SessionBackend)Ensure(ctx context.Context)(bool,bool,error){
	was:=b.State()==vrchatapi.AuthAuthenticated
	if err:=b.Session.Check(ctx);err!=nil{return false,false,err}
	if b.State()==vrchatapi.AuthAuthenticated{return false,was,nil}
	if b.State()!=vrchatapi.AuthRequired{return false,false,fmt.Errorf("認証状態を確認できません。認証プロセスを確認してください。")}
	cancelled,err:=b.Login(ctx,b.Session)
	if (cancelled||err!=nil)&&b.State()!=vrchatapi.AuthRateLimited{b.Session.Close()}
	return cancelled,false,err
}
func(b SessionBackend)CaptureFavorites(ctx context.Context)(vrchatapi.Snapshot,error){return b.Session.CaptureFavorites(ctx)}
func(b SessionBackend)ReadWorld(ctx context.Context,id string)(vrcx.World,bool,error){return b.Session.ReadWorld(ctx,id)}
func(b SessionBackend)Bind(account string,write bool)(remote.Client,error){return vrchatapi.NewSyncClient(b.Session,account,write)}
func(b SessionBackend)Logout(ctx context.Context)error{return b.Session.Logout(ctx)}

type Server struct {
	Backend Backend
	Build string
	Report func(string)
	EnsureWindow func(context.Context)(bool,bool,error)
}

type worldResult struct{ World vrcx.World; Available bool }

// 接続単位で同期用の状態を持つ。接続は直列処理し、別ビルドの操作を混在させない。
func(s *Server)Serve(ctx context.Context,l net.Listener)error{
	defer l.Close()
	done:=context.AfterFunc(ctx,func(){l.Close()})
	defer done()
	for{
		c,err:=l.Accept()
		if err!=nil{if ctx.Err()!=nil{return nil};return err}
		cancel:=context.AfterFunc(ctx,func(){c.Close()})
		stop:=s.serveConn(ctx,c)
		cancel()
		c.Close()
		if stop{return nil}
	}
}

func(s *Server)serveConn(ctx context.Context,c net.Conn)(stop bool){
	var bound remote.Client
	writeAllowed:=false
	hello:=false
	for{
		_ = c.SetDeadline(time.Now().Add(10*time.Minute))
		var q Request
		if err:=readFrame(c,&q);err!=nil{return false}
		r:=Response{Version:Protocol,Build:s.Build,PID:os.Getpid()}
		if q.Version!=Protocol{
			r.Error="認証通信プロトコルの版が一致しません。認証プロセスを終了してから再実行してください。"
			_ = writeFrame(c,r)
			return false
		}
		if !hello&&q.Operation!="hello"{return false}
		if s.Report!=nil{switch q.Operation{case "hello","status","ensure","ensure-window","capture","world-detail","bind","read","world","add","delete","stop":s.Report(q.Operation)}}
		call,cancel:=context.WithTimeout(ctx,45*time.Minute)
		var data any
		var err error
		switch q.Operation{
		case "hello":
			hello=true
			r.Capabilities=[]string{"ensure","status","capture","world-detail","world-tags","bind","read","world","add","delete","stop"}
			if s.EnsureWindow!=nil{r.Capabilities=append(r.Capabilities,"ensure-window","owned-window")}
		case "status":
			r.Capabilities=[]string{"world-tags"};if s.EnsureWindow!=nil{r.Capabilities=append(r.Capabilities,"ensure-window","owned-window")}
		case "ensure","ensure-window":
			bound=nil
			writeAllowed=false
			if q.Operation=="ensure-window"{
				if s.EnsureWindow==nil{err=fmt.Errorf("この認証プロセスはログイン画面に対応していません。");break}
				r.Cancelled,r.Reused,err=s.EnsureWindow(withWindowOwner(call,c))
			}else{r.Cancelled,r.Reused,err=s.Backend.Ensure(call)}
		case "capture":
			if s.Backend.State()!=vrchatapi.AuthAuthenticated{err=fmt.Errorf("認証済みセッションが必要です。");break}
			data,err=s.Backend.CaptureFavorites(call)
		case "world-detail":
			var w worldResult
			w.World,w.Available,err=s.Backend.ReadWorld(call,q.ID)
			data=w
		case "bind":
			// 再設定に失敗した場合も以前の接続権限を残さない。
			bound=nil
			writeAllowed=false
			var next remote.Client
			next,err=s.Backend.Bind(q.Account,q.Write)
			if err==nil{bound=next;writeAllowed=q.Write}
		case "read","world","add","delete":
			if bound==nil{err=fmt.Errorf("同期アカウントが未設定です。");break}
			// 下位クライアントの実装に依存せず読み取り専用接続の変更要求を拒否する。
			if (q.Operation=="add"||q.Operation=="delete")&&!writeAllowed{err=remote.StatusError{Code:403};break}
			switch q.Operation{
			case "read":data,err=bound.Read(call)
			case "world":data,err=bound.World(call,q.ID)
			case "add":data,err=bound.Add(call,q.ID,q.Group)
			case "delete":err=bound.Delete(call,q.ID)
			}
		case "stop":
			err=s.Backend.Logout(call)
			stop=true
		default:err=fmt.Errorf("未対応の認証操作です。")
		}
		cancel()
		r.State=string(s.Backend.State())
		if err==nil&&data!=nil{r.Data,err=json.Marshal(data)}
		if err!=nil{
			r.Error=err.Error()
			var re remote.StatusError
			var he vrchatapi.HTTPError
			if errors.As(err,&re){r.HTTPStatus=re.Code}else if errors.As(err,&he){r.HTTPStatus=he.Status}
		}
		_ = c.SetWriteDeadline(time.Now().Add(30*time.Second))
		if err:=writeFrame(c,r);err!=nil{return stop}
		if stop{return true}
	}
}
