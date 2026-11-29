package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/app"
	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
	"github.com/hatolife/VRCWorldStorage/internal/raw"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
)

func main(){ os.Exit(run()) }

// VRCX の読み取り結果を取得原本として保存する。
func run()(code int){
	exe,err:=os.Executable()
	if err!=nil { fmt.Fprintln(os.Stderr,err);return 1 }
	c,args,err:=app.Parse(os.Args[1:],exe)
	if err!=nil { fmt.Fprintln(os.Stderr,err);return 2 }
	flags:=flag.NewFlagSet("vrcx-export",flag.ContinueOnError)
	db:=flags.String("db","","VRCX SQLite database")
	dataDir:=flags.String("data-dir","","VRCX custom data directory")
	if err:=flags.Parse(args);err!=nil||flags.NArg()!=0||(*db!=""&&*dataDir!="") { return 2 }
	if *dataDir!="" { *db=filepath.Join(*dataDir,"VRCX.sqlite3") }
	if *db=="" { *db=c.Import.VRCXPath }
	if *db=="" {
		base:=os.Getenv("APPDATA")
		if base=="" { fmt.Fprintln(os.Stderr,"APPDATA unavailable; specify --db");return 2 }
		*db=filepath.Join(base,"VRCX","VRCX.sqlite3")
	}
	l,err:=c.Logger("vrcws-vrcx-export",os.Stderr)
	if err!=nil { fmt.Fprintln(os.Stderr,"WARN:",err) }
	if l==nil { return 1 }
	start:=time.Now()
	defer func(){ l.Log(diagnostic.Info,"exit=%d elapsed=%s",code,time.Since(start)); if err:=l.Close();err!=nil{fmt.Fprintln(os.Stderr,err)} }()
	ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt)
	defer stop()
	l.Log(diagnostic.Info,"reading VRCX favorites")
	l.Log(diagnostic.Debug,"database=%q",*db)
	data,err:=vrcx.Read(ctx,*db)
	if err==nil { err=vrcx.Validate(data) }
	if err!=nil { l.Log(diagnostic.Error,"VRCX read failed: %v",err);return 1 }
	l.Log(diagnostic.Info,"favorites=%d worlds=%d missing_cache=%d groups=%d",data.FavoriteCount,data.WorldCount,data.MissingCacheCount,len(data.Groups))
	b,err:=json.MarshalIndent(data,"","\t")
	if err!=nil { l.Log(diagnostic.Error,"encode: %v",err);return 1 }
	id,err:=diagnostic.NewRunID()
	if err!=nil { l.Log(diagnostic.Error,"snapshot ID: %v",err);return 1 }
	m:=raw.Manifest{SchemaVersion:1,Source:"vrcx",SnapshotID:id,AcquiredAt:time.Now(),Scope:"favorites",Complete:true,Files:[]raw.File{raw.Entry("favorites.json",b)}}
	if err:=ctx.Err();err!=nil { l.Log(diagnostic.Error,"cancelled before save");return 1 }
	dir,err:=raw.Save(c.Root,m,map[string][]byte{"favorites.json":b})
	if err!=nil { l.Log(diagnostic.Error,"save: %v",err);return 1 }
	l.Log(diagnostic.Info,"snapshot saved=%q",dir)
	if err:=json.NewEncoder(os.Stdout).Encode(map[string]any{"path":dir,"manifest":m});err!=nil { return 1 }
	return 0
}
