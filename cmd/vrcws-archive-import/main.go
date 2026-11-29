package main

import (
	"context"
	"os/signal"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/app"
	"github.com/hatolife/VRCWorldStorage/internal/archive"
	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
	"github.com/hatolife/VRCWorldStorage/internal/raw"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
)

func main(){os.Exit(run())}

// 取得原本からワールド情報だけを永続化する。
func run()(code int){
	exe,err:=os.Executable()
	if err!=nil{fmt.Fprintln(os.Stderr,err);return 1}
	c,args,err:=app.Parse(os.Args[1:],exe)
	if err!=nil{fmt.Fprintln(os.Stderr,err);return 2}
	if len(args)>1{fmt.Fprintln(os.Stderr,"Usage: vrcws-archive-import [SNAPSHOT_DIRECTORY]");return 2}
	l,err:=c.Logger("vrcws-archive-import",os.Stderr)
	if err!=nil{fmt.Fprintln(os.Stderr,"WARN:",err)}
	if l==nil{return 1}
	start:=time.Now()
	defer func(){l.Log(diagnostic.Info,"exit=%d elapsed=%s",code,time.Since(start));if err:=l.Close();err!=nil{fmt.Fprintln(os.Stderr,err)}}()
	l.Log(diagnostic.Info,"importing world metadata; favorites will not be modified")
	ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt)
	defer stop()
	if len(args)==0 {
		candidates,err:=raw.LatestLocal(c.Root,vrcx.Accept)
		if err!=nil{l.Log(diagnostic.Error,"select snapshots: %v",err);return 1}
		type item struct { Path string `json:"path"`; Source string `json:"source"`; Result archive.Result `json:"result"` }
		results:=[]item{}
		for _,v:=range candidates{
			r,err:=archive.Import(ctx,c.Root,v.Dir,func(s string){l.Log(diagnostic.Trace,"%s",s)})
			l.Log(diagnostic.Info,"source=%s created=%d updated=%d unchanged=%d missing_cache=%d",v.Manifest.Source,r.Created,r.Updated,r.Unchanged,r.MissingCache)
			if err!=nil{l.Log(diagnostic.Error,"import failed: %v",err);return 1}
			results=append(results,item{v.Dir,v.Manifest.Source,r})
		}
		if err:=json.NewEncoder(os.Stdout).Encode(results);err!=nil{return 1}
		return 0
	}
	r,err:=archive.Import(ctx,c.Root,args[0],func(s string){l.Log(diagnostic.Trace,"%s",s)})
	l.Log(diagnostic.Info,"created=%d updated=%d unchanged=%d missing_cache=%d",r.Created,r.Updated,r.Unchanged,r.MissingCache)
	if err!=nil{l.Log(diagnostic.Error,"import failed: %v",err);return 1}
	if err:=json.NewEncoder(os.Stdout).Encode(r);err!=nil{return 1}
	return 0
}
