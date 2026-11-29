//go:build !windows

package authbroker

import (
	"context"
	"fmt"
	"net"
)

func Listen()(net.Listener,error){return nil,fmt.Errorf("認証常駐プロセスは Windows 専用です。")}
func dial(context.Context)(net.Conn,error){return nil,fmt.Errorf("認証常駐プロセスは Windows 専用です。")}
func ConnectOrStart(context.Context)(*Client,error){return nil,fmt.Errorf("認証常駐プロセスは Windows 専用です。")}
