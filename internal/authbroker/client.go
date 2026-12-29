package authbroker

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"slices"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/buildinfo"
	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/vrchatapi"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
)

type Client struct {
	conn net.Conn
	Info Response
	window bool
}
var _ remote.Client=(*Client)(nil)

func NewClient(ctx context.Context,c net.Conn,build string)(*Client,error){
	b:=&Client{conn:c}
	if _,err:=b.call(ctx,Request{Operation:"hello",Build:build},nil);err!=nil{c.Close();return nil,err}
	return b,nil
}

func Connect(ctx context.Context)(*Client,error){
	c,err:=dial(ctx)
	if err!=nil{return nil,err}
	return NewClient(ctx,c,buildinfo.String())
}

func(c *Client)Close(){c.conn.Close()}

// 通信切断時は変更結果を推測せず、呼び出し側の復旧記録に処理を委ねる。
func(c *Client)call(ctx context.Context,q Request,out any)(Response,error){
	var r Response
	if err:=ctx.Err();err!=nil{return r,err}
	q.Version=Protocol
	deadline:=time.Now().Add(45*time.Minute)
	if d,ok:=ctx.Deadline();ok&&d.Before(deadline){deadline=d}
	if err:=c.conn.SetDeadline(deadline);err!=nil{return r,err}
	done:=context.AfterFunc(ctx,func(){c.conn.Close()})
	defer done()
	if err:=writeFrame(c.conn,q);err!=nil{c.Close();return r,fmt.Errorf("認証プロセスへの送信に失敗しました。")}
	if err:=readFrame(c.conn,&r);err!=nil{c.Close();return r,fmt.Errorf("認証プロセスからの応答を取得できませんでした。")}
	if r.Version!=Protocol{c.Close();return r,fmt.Errorf("認証通信プロトコルの版が一致しません。認証プロセスを更新してください。")}
	c.Info=r
	if r.Error!=""{
		if r.HTTPStatus!=0{return r,remote.StatusError{Code:r.HTTPStatus}}
		return r,fmt.Errorf("%s",r.Error)
	}
	if out!=nil{if err:=json.Unmarshal(r.Data,out);err!=nil{c.Close();return r,fmt.Errorf("認証応答のデータ形式が不正です。")}}
	return r,nil
}
func(c *Client)Status(ctx context.Context)(Response,error){return c.call(ctx,Request{Operation:"status"},nil)}
func (r Response) SupportsWindow()bool{
	return slices.Contains(r.Capabilities,"ensure-window")
}
func (r Response) SupportsOwnedWindow()bool{return r.SupportsWindow()&&slices.Contains(r.Capabilities,"owned-window")}
func (c *Client) PreferWindow(){c.window=c.Info.SupportsWindow()}
func (c *Client) Ensure(ctx context.Context)(Response,error){
	op:="ensure"
	if c.window{op="ensure-window"}
	return c.call(ctx,Request{Operation:op},nil)
}
func(c *Client)Stop(ctx context.Context)error{_,err:=c.call(ctx,Request{Operation:"stop"},nil);return err}
func(c *Client)CaptureFavorites(ctx context.Context)(vrchatapi.Snapshot,error){
	var s vrchatapi.Snapshot
	_,err:=c.call(ctx,Request{Operation:"capture"},&s)
	return s,err
}
func(c *Client)ReadWorld(ctx context.Context,id string)(vrcx.World,bool,error){
	var w worldResult
	_,err:=c.call(ctx,Request{Operation:"world-detail",ID:id},&w)
	return w.World,w.Available,err
}
func(c *Client)Bind(ctx context.Context,account string,write bool)error{_,err:=c.call(ctx,Request{Operation:"bind",Account:account,Write:write},nil);return err}
func(c *Client)Read(ctx context.Context)(remote.State,error){
	var s remote.State
	_,err:=c.call(ctx,Request{Operation:"read"},&s)
	return s,err
}
func(c *Client)World(ctx context.Context,id string)(remote.World,error){
	var w remote.World
	_,err:=c.call(ctx,Request{Operation:"world",ID:id},&w)
	return w,err
}
func(c *Client)Add(ctx context.Context,id,group string)(remote.Favorite,error){
	var f remote.Favorite
	_,err:=c.call(ctx,Request{Operation:"add",ID:id,Group:group},&f)
	return f,err
}
func(c *Client)Delete(ctx context.Context,id string)error{_,err:=c.call(ctx,Request{Operation:"delete",ID:id},nil);return err}
