package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"

	"github.com/hatolife/VRCWorldStorage/internal/app"
	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
	"github.com/hatolife/VRCWorldStorage/internal/mockworkflow"
)

func main(){os.Exit(run())}

func run()int{
	exe,err:=os.Executable()
	if err!=nil{fmt.Fprintln(os.Stderr,err);return 1}
	c,args,err:=app.Parse(os.Args[1:],exe)
	if err!=nil{fmt.Fprintln(os.Stderr,err);return 2}
	if len(args)!=1||args[0]!="demo"{fmt.Fprintln(os.Stderr,"Usage: vrcws-mock demo");return 2}
	l,err:=c.Logger("vrcws-mock",os.Stderr)
	if err!=nil{fmt.Fprintln(os.Stderr,"WARN:",err)}
	if l==nil{return 1}
	defer l.Close()
	ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt)
	defer stop()
	r,err:=mockworkflow.Run(ctx,c.Root,func(s string){l.Log(diagnostic.Debug,"%s",s)})
	if err!=nil{l.Log(diagnostic.Error,"mock demo failed: %v",err);return 1}
	l.Log(diagnostic.Info,"mock demo verified and recovered")
	if err:=json.NewEncoder(os.Stdout).Encode(r);err!=nil{return 1}
	return 0
}
