package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/app"
	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
	"github.com/hatolife/VRCWorldStorage/internal/raw"
	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
	"github.com/hatolife/VRCWorldStorage/internal/vrchatapi"
)

func main() { os.Exit(run()) }

// 原本の検証を独立して実行する。
func run() (code int) {
	exe,err := os.Executable()
	if err != nil { fmt.Fprintln(os.Stderr,err); return 1 }
	c,args,err := app.Parse(os.Args[1:],exe)
	if err != nil { fmt.Fprintln(os.Stderr,err); return 2 }
	if len(args)==0 || !((args[0]=="verify" && (len(args)==1 || len(args)==2)) || (args[0]=="page-plan" && len(args)==2) || (args[0]=="page-self-test" && len(args)==1) || ((args[0]=="page-fetch" || args[0]=="page-verify") && len(args)==2) || (args[0]=="page-render" && (len(args)==2 || len(args)==3))) { fmt.Fprintln(os.Stderr,"Usage: vrcws-raw verify [SNAPSHOT_DIRECTORY]\n       vrcws-raw page-plan SNAPSHOT_DIRECTORY\n       vrcws-raw page-self-test\n       vrcws-raw page-fetch SNAPSHOT_DIRECTORY\n       vrcws-raw page-verify PAGE_DIRECTORY\n       vrcws-raw page-render SNAPSHOT_DIRECTORY [BROWSER_EXE]"); return 2 }
	l,err := c.Logger("vrcws-raw",os.Stderr)
	if err != nil { fmt.Fprintln(os.Stderr,"WARN:",err) }
	if l == nil { return 1 }
	start := time.Now()
	defer func(){ l.Log(diagnostic.Info,"exit=%d elapsed=%s",code,time.Since(start)); if err := l.Close(); err != nil { fmt.Fprintln(os.Stderr,err) } }()
	if args[0]=="page-render" {
		ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt)
		defer stop()
		browser:=""
		if len(args)==3{browser=args[2]}
		p,err:=vrchatapi.RenderPages(ctx,c.Root,args[1],browser,func(v string){l.Log(diagnostic.Info,"%s",v)})
		if e:=json.NewEncoder(os.Stdout).Encode(p);e!=nil{return 1}
		if err!=nil{l.Log(diagnostic.Error,"page render failed: %v",err);return 1}
		return 0
	}
	if args[0]=="page-fetch" {
		ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt)
		defer stop()
		p,err:=vrchatapi.FetchPages(ctx,c.Root,args[1],func(v string){l.Log(diagnostic.Info,"%s",v)})
		if e:=json.NewEncoder(os.Stdout).Encode(p);e!=nil{return 1}
		if err!=nil{l.Log(diagnostic.Error,"page fetch failed: %v",err);return 1}
		return 0
	}
	if args[0]=="page-verify" {
		p,err:=vrchatapi.VerifyPageArchive(args[1])
		if err!=nil{l.Log(diagnostic.Error,"page verify failed: %v",err);return 1}
		if err:=json.NewEncoder(os.Stdout).Encode(p);err!=nil{return 1}
		return 0
	}
	if args[0]=="page-self-test" {
		p,err:=vrchatapi.CheckPageArchive(context.Background(),c.Root)
		if err!=nil{l.Log(diagnostic.Error,"page self-test failed: %v",err);return 1}
		l.Log(diagnostic.Info,"page archive verified=%t initialSaved=%d resumedSaved=%d resumedReused=%d finalReused=%d fixtureRequests=%d liveRequests=0",p.Verified,p.InitialSaved,p.ResumedSaved,p.ResumedReused,p.FinalReused,p.FixtureRequests)
		if err:=json.NewEncoder(os.Stdout).Encode(p);err!=nil{l.Log(diagnostic.Error,"output failed: %v",err);return 1}
		return 0
	}
	if args[0]=="page-plan" {
		p,err:=vrchatapi.BuildPagePlan(args[1])
		if err!=nil{l.Log(diagnostic.Error,"page plan failed: %v",err);return 1}
		l.Log(diagnostic.Info,"page targets=%d detailAvailable=%d detailUnavailable=%d liveRequests=0",len(p.Targets),p.DetailAvailable,p.DetailUnavailable)
		if err:=json.NewEncoder(os.Stdout).Encode(p);err!=nil{l.Log(diagnostic.Error,"output failed: %v",err);return 1}
		return 0
	}
	if len(args)==1 {
		candidates,err:=raw.LatestLocal(c.Root,vrcx.Accept)
		if err!=nil { l.Log(diagnostic.Error,"verify failed: %v",err); return 1 }
		for _,v:=range candidates { l.Log(diagnostic.Info,"verified source=%s path=%q",v.Manifest.Source,v.Dir) }
		if err:=json.NewEncoder(os.Stdout).Encode(candidates);err!=nil{return 1}
		return 0
	}
	l.Log(diagnostic.Info,"verifying raw snapshot")
	m,p,err := raw.Load(args[1])
	if err == nil {
		if m.Source=="vrchat-mock"{_,err=remote.DecodeSnapshot(m,p)}else if m.Source=="vrchat"{_,err=vrchatapi.DecodeFavorites(m,p)}else{err=vrcx.Accept(m,p)}
	}
	if err != nil { l.Log(diagnostic.Error,"verify failed: %v",err); return 1 }
	l.Log(diagnostic.Debug,"source=%s snapshot=%s files=%d",m.Source,m.SnapshotID,len(m.Files))
	if err := json.NewEncoder(os.Stdout).Encode(m); err != nil { l.Log(diagnostic.Error,"output failed: %v",err); return 1 }
	return 0
}
