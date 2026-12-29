//go:build !windows

package authbroker

import (
	"context"
	"fmt"
	"net"
)

func Listen()(net.Listener,error){return nil,fmt.Errorf("認証常駐プロセスは Windows 専用です。")}
func dial(context.Context)(net.Conn,error){return nil,fmt.Errorf("認証常駐プロセスは Windows 専用です。")}
func ConnectOrStart(context.Context,bool)(*Client,error){return nil,fmt.Errorf("認証常駐プロセスは Windows 専用です。")}
func ConnectOrStartFrom(context.Context,string,bool)(*Client,error){return nil,fmt.Errorf("認証常駐プロセスは Windows 専用です。")}
func withWindowOwner(ctx context.Context,_ net.Conn)context.Context{return ctx}


func fixtureTransport()(net.Listener,func(context.Context)(net.Conn,error),error){
	l,err:=net.Listen("tcp","127.0.0.1:0")
	if err!=nil{return nil,nil,err}
	return l,func(ctx context.Context)(net.Conn,error){return (&net.Dialer{}).DialContext(ctx,"tcp",l.Addr().String())},nil
}
