package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/app"
	"github.com/hatolife/VRCWorldStorage/internal/archive"
	"github.com/hatolife/VRCWorldStorage/internal/config"
	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
	"github.com/hatolife/VRCWorldStorage/internal/favorites"
	"github.com/hatolife/VRCWorldStorage/internal/layout"
	"github.com/hatolife/VRCWorldStorage/internal/raw"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
	"github.com/hatolife/VRCWorldStorage/internal/worldimage"
)

type result struct {
	Snapshot string
	FavoritesDirectory string
	Worlds int
	Archive archive.Result
	Shortcuts favorites.SeedResult
	Icons int
	MissingImages int
	ImageErrors int
	RepairedIcons int
}

func main(){os.Exit(run())}

func run()(code int){
	exe,err:=os.Executable()
	if err!=nil{fmt.Fprintln(os.Stderr,err);return 1}
	c,args,err:=app.Parse(os.Args[1:],exe)
	if err!=nil{fmt.Fprintln(os.Stderr,err);return 2}
	flags:=flag.NewFlagSet("prepare-local",flag.ContinueOnError)
	source:=flags.String("source","vrcx","vrcx or vrcx0")
	snapshot:=flags.String("snapshot","","existing local snapshot instead of reading DB")
	if err:=flags.Parse(args);err!=nil||flags.NArg()!=0||(*source!="vrcx"&&*source!="vrcx0"){return 2}
	l,err:=c.Logger("vrcws-prepare-local",os.Stderr)
	if err!=nil{fmt.Fprintln(os.Stderr,"WARN:",err)}
	if l==nil{return 1}
	start:=time.Now()
	defer func(){l.Log(diagnostic.Info,"exit=%d elapsed=%s",code,time.Since(start));if err:=l.Close();err!=nil{fmt.Fprintln(os.Stderr,err)}}()
	ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt)
	defer stop()
	r,err:=prepare(ctx,c.Root,c.Import,*source,*snapshot,l)
	if e:=json.NewEncoder(os.Stdout).Encode(r);e!=nil{return 1}
	if err!=nil{l.Log(diagnostic.Error,"prepare failed: %v",err);return 1}
	if r.ImageErrors>0{l.Log(diagnostic.Warn,"some images could not be imported; shortcuts were prepared");return 1}
	return 0
}

// 元の DB と画像キャッシュを変更せず、管理用の正本・ICO・未分類ショートカットを準備する。
func prepare(ctx context.Context,root string,imports config.Import,source,snapshot string,l *diagnostic.Logger)(result,error){
	r:=result{FavoritesDirectory:filepath.Join(root,"favorites")}
	if err:=layout.Init(root);err!=nil{return r,err}
	s,err:=config.Load(root)
	if err!=nil{return r,err}
	if s.Revision=="missing"{if err:=config.Save(root,s.Config,s.Revision);err!=nil{return r,err}}
	db:=imports.VRCXPath
	if source=="vrcx0"{db=imports.VRCX0Path}
	var e vrcx.Export
	if snapshot==""{
		if db==""{return r,fmt.Errorf("database path unavailable")}
		l.Log(diagnostic.Info,"reading %s database",source)
		if source=="vrcx0"{e,err=vrcx.ReadVRCX0(ctx,db)}else{e,err=vrcx.Read(ctx,db)}
		if err!=nil{return r,err}
		if err:=vrcx.Validate(e);err!=nil{return r,err}
		b,err:=json.MarshalIndent(e,"","\t")
		if err!=nil{return r,err}
		id,err:=diagnostic.NewRunID()
		if err!=nil{return r,err}
		m:=raw.Manifest{SchemaVersion:1,Source:source,SnapshotID:id,AcquiredAt:time.Now(),Scope:"favorites",Complete:true,Files:[]raw.File{raw.Entry("favorites.json",b)}}
		if err:=ctx.Err();err!=nil{return r,err}
		snapshot,err=raw.Save(root,m,map[string][]byte{"favorites.json":b})
		if err!=nil{return r,err}
	}else{
		m,p,err:=raw.Load(snapshot)
		if err!=nil{return r,err}
		if m.Source!=source{return r,fmt.Errorf("snapshot source does not match --source")}
		e,err=vrcx.Decode(m,p)
		if err!=nil{return r,err}
	}
	r.Snapshot=snapshot
	r.Worlds=e.WorldCount
	l.Log(diagnostic.Info,"favorites=%d worlds=%d groups=%d snapshot=%q",e.FavoriteCount,e.WorldCount,len(e.Groups),snapshot)
	r.Archive,err=archive.Import(ctx,root,snapshot,func(v string){l.Log(diagnostic.Trace,"%s",v)})
	if err!=nil{return r,err}
	caches:=[]worldimage.Cache{}
	for _,v:=range []struct{path,source string}{{imports.VRCXPath,"vrcx-cache"},{imports.VRCX0Path,"vrcx0-cache"}}{
		if v.path!=""{caches=append(caches,worldimage.Cache{Directory:filepath.Join(filepath.Dir(v.path),"ImageCache"),Source:v.source})}
	}
	for _,v:=range caches{
		info,err:=os.Stat(v.Directory)
		l.Log(diagnostic.Info,"image cache source=%s directory=%q available=%t",v.Source,v.Directory,err==nil&&info.IsDir())
	}
	ids:=make([]string,0,len(e.Worlds))
	for id:=range e.Worlds{ids=append(ids,id)}
	sort.Strings(ids)
	for i,id:=range ids{
		if err:=ctx.Err();err!=nil{return r,err}
		w:=e.Worlds[id]
		l.Log(diagnostic.Trace,"image candidate world=%s thumbnail_url_present=%t image_url_present=%t",id,w.ThumbnailImageURL!=nil&&*w.ThumbnailImageURL!="",w.ImageURL!=nil&&*w.ImageURL!="")
		has,err:=worldimage.Has(root,id,"thumbnail")
		if err==nil&&!has&&w.ThumbnailImageURL!=nil{has,err=worldimage.ImportCached(ctx,root,id,"thumbnail",*w.ThumbnailImageURL,caches)}
		if err==nil&&!has{
			has,err=worldimage.Has(root,id,"image")
			if err==nil&&!has&&w.ImageURL!=nil{has,err=worldimage.ImportCached(ctx,root,id,"image",*w.ImageURL,caches)}
		}
		if err==nil&&has{_,err=worldimage.Generate(root,id)}
		if err!=nil{r.ImageErrors++;l.Log(diagnostic.Warn,"image %s: %v",id,err)}else if has{r.Icons++}else{r.MissingImages++}
		if (i+1)%25==0||i+1==len(ids){l.Log(diagnostic.Info,"images %d/%d icons=%d missing=%d errors=%d",i+1,len(ids),r.Icons,r.MissingImages,r.ImageErrors)}
	}
	if err:=ctx.Err();err!=nil{return r,err}
	r.Shortcuts,err=favorites.Seed(ctx,root,snapshot)
	if err!=nil{return r,err}
	repairs,err:=favorites.RepairIcons(root,true)
	if err!=nil{return r,err}
	r.RepairedIcons=len(repairs)
	l.Log(diagnostic.Info,"shortcuts added=%d already_classified=%d icons=%d missing_images=%d image_errors=%d",r.Shortcuts.Added,r.Shortcuts.AlreadyClassified,r.Icons,r.MissingImages,r.ImageErrors)
	l.Log(diagnostic.Info,"Explorer directory=%q",r.FavoritesDirectory)
	return r,nil
}
