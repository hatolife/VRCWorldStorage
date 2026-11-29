package main

import (
	"context"
	"os/signal"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/app"
	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
	"github.com/hatolife/VRCWorldStorage/internal/raw"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
)

func main(){os.Exit(run())}

// 開発・デバッグ用に過去ビルドの原本を再利用する。
func run()(code int){
	exe,err:=os.Executable()
	if err!=nil {fmt.Fprintln(os.Stderr,err);return 1}
	c,args,err:=app.Parse(os.Args[1:],exe)
	if err!=nil {fmt.Fprintln(os.Stderr,err);return 2}
	fs:=flag.NewFlagSet("raw-reuse",flag.ContinueOnError)
	source:=fs.String("source","vrcx","vrcx or vrcx0")
	from:=fs.String("from","","explicit source build")
	search:=fs.String("search-root","","candidate parent directory")
	if err:=fs.Parse(args);err!=nil||fs.NArg()!=0||(*source!="vrcx"&&*source!="vrcx0")||(*from!=""&&*search!=""){return 2}
	l,err:=c.Logger("vrcws-raw-reuse",os.Stderr)
	if err!=nil {fmt.Fprintln(os.Stderr,"WARN:",err)}
	if l==nil{return 1}
	start:=time.Now()
	defer func(){l.Log(diagnostic.Info,"exit=%d elapsed=%s",code,time.Since(start));if err:=l.Close();err!=nil{fmt.Fprintln(os.Stderr,err)}}()
	l.Log(diagnostic.Info,"debug-only raw reuse")
	ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt)
	defer stop()
	result,err:=raw.Reuse(ctx,c.Root,*search,*from,*source,vrcx.Accept,func(s string){l.Log(diagnostic.Debug,"%s",s)})
	if err!=nil{l.Log(diagnostic.Error,"reuse failed: %v",err);return 1}
	l.Log(diagnostic.Info,"reused=%t path=%q from=%q",result.Reused,result.Path,result.From)
	if err:=json.NewEncoder(os.Stdout).Encode(result);err!=nil{return 1}
	return 0
}
