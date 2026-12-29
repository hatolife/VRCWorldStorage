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
	"github.com/hatolife/VRCWorldStorage/internal/archive"
	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
	"github.com/hatolife/VRCWorldStorage/internal/favorites"
	"github.com/hatolife/VRCWorldStorage/internal/safepath"
	"github.com/hatolife/VRCWorldStorage/internal/worldimage"
)

type result struct {
	Classified int
	Existing int
	Eligible int
	SkippedNonPublic int
	UnsupportedURL int
	Requests int
	Downloaded int
	NotFound int
	Deferred int
	RepairedIcons int
	Stopped string
}

func main(){os.Exit(run())}

func run()(code int){
	exe,err:=os.Executable()
	if err!=nil{fmt.Fprintln(os.Stderr,err);return 1}
	c,args,err:=app.Parse(os.Args[1:],exe)
	if err!=nil{fmt.Fprintln(os.Stderr,err);return 2}
	flags:=flag.NewFlagSet("fetch-thumbnails",flag.ContinueOnError)
	apply:=flags.Bool("apply",false,"explicitly enable unauthenticated public image requests")
	limit:=flags.Int("limit",20,"maximum requests in this run (1-400)")
	var only string
	flags.Func("world-id","restrict preview, requests and icon repair to one classified world",func(id string) error{
		if only!=""||!favorites.ValidID(id){return fmt.Errorf("expected one VRChat world ID")}
		only=id
		return nil
	})
	if err:=flags.Parse(args);err!=nil||flags.NArg()!=0||*limit<1||*limit>400{return 2}
	l,err:=c.Logger("vrcws-fetch-thumbnails",os.Stderr)
	if err!=nil{fmt.Fprintln(os.Stderr,"WARN:",err)}
	if l==nil{return 1}
	start:=time.Now()
	defer func(){l.Log(diagnostic.Info,"exit=%d elapsed=%s",code,time.Since(start));if err:=l.Close();err!=nil{fmt.Fprintln(os.Stderr,err)}}()
	ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt)
	defer stop()
	r,err:=fetch(ctx,c.Root,*apply,*limit,only,l)
	if err!=nil{r.Stopped=err.Error();l.Log(diagnostic.Error,"%v",err)}
	if e:=json.NewEncoder(os.Stdout).Encode(r);e!=nil{return 1}
	if err!=nil{return 1}
	return 0
}

// 既存分類の正本だけを対象とする。プレビューでは外部通信も画像更新も行わない。
func fetch(ctx context.Context,root string,apply bool,limit int,only string,l *diagnostic.Logger)(r result,retErr error){
	if err:=checkPrepared(root);err!=nil{return r,err}
	if apply{
		dir:=filepath.Join(root,"data")
		if err:=safepath.Check(dir);err!=nil{return r,err}
		lock:=filepath.Join(dir,".fetch-thumbnails.lock")
		f,err:=os.OpenFile(lock,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600)
		if err!=nil{return r,err}
		defer os.Remove(lock)
		if err:=f.Close();err!=nil{return r,err}
	}
	state,err:=favorites.Scan(root)
	if err!=nil{return r,err}
	if only!=""{
		found:=false
		for _,entry:=range state.Entries{
			if entry.ID==only{
				state.Entries=[]favorites.Entry{entry}
				found=true
				break
			}
		}
		if !found{return r,fmt.Errorf("selected world not classified")}
	}
	worlds,err:=archive.List(root)
	if err!=nil{return r,err}
	byID:=map[string]archive.World{}
	for _,w:=range worlds{byID[w.ID]=w}
	r.Classified=len(state.Entries)
	if r.Classified==0{l.Log(diagnostic.Warn,"no classified worlds; run 12 - prepare-local.bat if this library is not prepared")}
	type candidate struct{id,url string}
	list:=[]candidate{}
	for _,e:=range state.Entries{
		if err:=ctx.Err();err!=nil{return r,err}
		w,ok:=byID[e.ID]
		if !ok{return r,fmt.Errorf("classified world has no archive record")}
		thumb,err:=worldimage.Has(root,w.ID,"thumbnail")
		if err!=nil{return r,err}
		full,err:=worldimage.Has(root,w.ID,"image")
		if err!=nil{return r,err}
		if thumb||full{r.Existing++;continue}
		if w.Latest==nil||w.Latest.Info.ReleaseStatus==nil||*w.Latest.Info.ReleaseStatus!="public"{r.SkippedNonPublic++;continue}
		p:=w.Latest.Info.ThumbnailImageURL
		if p==nil||!worldimage.PublicThumbnailURL(*p){r.UnsupportedURL++;continue}
		list=append(list,candidate{w.ID,*p})
	}
	r.Eligible=len(list)
	r.Deferred=len(list)
	l.Log(diagnostic.Info,"classified=%d existing=%d eligible=%d nonpublic_or_unknown=%d unsupported_url=%d apply=%t limit=%d",r.Classified,r.Existing,r.Eligible,r.SkippedNonPublic,r.UnsupportedURL,apply,limit)
	if !apply{return r,nil}
	// 中断時も取得済みの画像から作成した ICO を既存ショートカットに反映する。
	defer func(){
		var changes []favorites.IconRepair
		var err error
		if only==""{changes,err=favorites.RepairIcons(root,true)}else{changes,err=favorites.RepairWorldIcon(root,only)}
		r.RepairedIcons=len(changes)
		if err!=nil&&retErr==nil{retErr=err}
	}()
	f:=worldimage.NewPublicFetcher()
	defer f.Close()
	for _,e:=range state.Entries{
		if err:=ctx.Err();err!=nil{return r,err}
		w:=byID[e.ID]
		thumb,err:=worldimage.Has(root,w.ID,"thumbnail")
		if err!=nil{return r,err}
		full,err:=worldimage.Has(root,w.ID,"image")
		if err!=nil{return r,err}
		if thumb||full{
			if _,err:=worldimage.Generate(root,w.ID);err!=nil{return r,err}
		}
	}
	for _,v:=range list{
		if r.Requests>=limit{break}
		if err:=ctx.Err();err!=nil{return r,err}
		r.Requests++
		l.Log(diagnostic.Info,"public thumbnail request %d/%d world=%s",r.Requests,min(limit,len(list)),v.id)
		ok,err:=f.Fetch(ctx,root,v.id,v.url)
		if err!=nil{return r,err}
		r.Deferred--
		if !ok{r.NotFound++;continue}
		r.Downloaded++
		if _,err:=worldimage.Generate(root,v.id);err!=nil{return r,err}
	}
	return r,nil
}

// 未準備の新規展開先では処理を開始せず、実行すべき BAT を案内する。
func checkPrepared(root string) error {
	for _,rel:=range []string{"favorites","favorites/Local","favorites/VRChat","data/worlds"}{
		path:=filepath.Join(root,filepath.FromSlash(rel))
		if err:=safepath.Check(path);err!=nil{
			if os.IsNotExist(err){return fmt.Errorf("library not prepared in this build; run 12 - prepare-local.bat first (missing %s)",rel)}
			return err
		}
		info,err:=os.Stat(path)
		if err!=nil{return err}
		if !info.IsDir(){return fmt.Errorf("not a directory: %q",path)}
	}
	return nil
}
