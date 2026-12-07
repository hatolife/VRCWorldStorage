package vrchatapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/raw"
	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/safepath"
)

type PageFetchResult struct {
	Targets int
	Requests int
	Saved int
	Reused int
	NotFound int
}

// 認証なしの通常の HTTP GET で初期 HTML を取得する。
func FetchPages(ctx context.Context,root,snapshot string,report func(string))(PageFetchResult,error){
	p,err:=BuildPagePlan(snapshot)
	if err!=nil{return PageFetchResult{},err}
	tr:=&http.Transport{DisableKeepAlives:true}
	defer tr.CloseIdleConnections()
	c:=&http.Client{Transport:tr,Timeout:30*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
	return fetchPages(ctx,root,p,c,2*time.Second,report)
}

func fetchPages(ctx context.Context,root string,p PagePlan,c *http.Client,interval time.Duration,report func(string))(PageFetchResult,error){
	return capturePages(ctx,root,p,"http-html","page.html",interval,report,func(ctx context.Context,t PageTarget)([]byte,int,error){
		req,err:=http.NewRequestWithContext(ctx,http.MethodGet,t.URL,nil)
		if err!=nil{return nil,0,err}
		req.Header.Set("User-Agent",userAgent)
		req.Header.Set("Accept","text/html")
		return getPageHTML(c,req)
	})
}

// HTML と描画済みアーカイブで同じ取得単位・中断再開処理を使う。
func capturePages(ctx context.Context,root string,p PagePlan,kind,name string,interval time.Duration,report func(string),fetch func(context.Context,PageTarget)([]byte,int,error))(PageFetchResult,error){
	r:=PageFetchResult{Targets:len(p.Targets)}
	if !pageSnapshotID.MatchString(p.SnapshotID)||pageReservedID.MatchString(p.SnapshotID){return r,fmt.Errorf("不正な原本 ID です。")}
	seen:=map[string]bool{}
	for _,t:=range p.Targets{
		if !remote.ValidWorld(t.WorldID)||t.URL!="https://vrchat.com/home/world/"+t.WorldID||seen[t.WorldID]{return r,fmt.Errorf("不正な取得対象です。")}
		seen[t.WorldID]=true
	}
	var last time.Time
	for _,t:=range p.Targets{
		if err:=ctx.Err();err!=nil{return r,err}
		parent:=filepath.Join(root,"data","raw","vrchat","pages",t.WorldID,p.SnapshotID)
		target:=filepath.Join(parent,kind)
		if _,err:=os.Lstat(target);err==nil{
			m,err:=VerifyPageArchive(target)
			if err!=nil{return r,err}
			if m.WorldID!=t.WorldID||m.SnapshotID!=p.SnapshotID||m.Kind!=kind{return r,fmt.Errorf("ページ原本の識別子が一致しません。")}
			r.Reused++
			continue
		}else if !os.IsNotExist(err){return r,err}
		if wait:=time.Until(last.Add(interval));wait>0{
			timer:=time.NewTimer(wait)
			select{case <-ctx.Done():timer.Stop();return r,ctx.Err();case <-timer.C:}
		}
		r.Requests++
		if report!=nil{report(fmt.Sprintf("page %s %s (%d/%d)",kind,t.WorldID,r.Saved+r.Reused+r.NotFound+1,r.Targets))}
		body,status,err:=fetch(ctx,t)
		last=time.Now()
		if err!=nil{return r,err}
		if status==http.StatusNotFound{r.NotFound++;continue}
		if status!=http.StatusOK{return r,fmt.Errorf("ページ取得 HTTP %d",status)}
		if err:=savePageArchive(ctx,parent,t,p.SnapshotID,kind,name,body);err!=nil{return r,err}
		r.Saved++
	}
	return r,nil
}

func getPageHTML(c *http.Client,req *http.Request)([]byte,int,error){
	resp,err:=c.Do(req)
	if err!=nil{return nil,0,err}
	defer resp.Body.Close()
	status:=resp.StatusCode
	if status==http.StatusNotFound{return nil,status,nil}
	if status!=http.StatusOK{return nil,status,fmt.Errorf("ページ取得 HTTP %d: 停止しました。",status)}
	media,_,err:=mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err!=nil||media!="text/html"{return nil,status,fmt.Errorf("HTML 応答ではありません。")}
	b,err:=io.ReadAll(io.LimitReader(resp.Body,pageMaxBytes+1))
	if err!=nil{return nil,status,err}
	if len(b)==0||len(b)>pageMaxBytes{return nil,status,fmt.Errorf("ページ原本のサイズが不正です。")}
	return b,status,nil
}

func archiveLimit(kind,name string)int64{
	if kind=="http-html"&&name=="page.html"{return pageMaxBytes}
	if kind=="rendered-bundle"&&name=="page.zip"{return renderedLimit}
	return 0
}

func savePageArchive(ctx context.Context,parent string,t PageTarget,id,kind,name string,body []byte)error{
	if err:=ctx.Err();err!=nil{return err}
	if len(body)==0||int64(len(body))>archiveLimit(kind,name){return fmt.Errorf("ページ原本のサイズが不正です。")}
	if err:=safepath.EnsureDir(parent);err!=nil{return err}
	lock:=filepath.Join(parent,"."+kind+".lock")
	f,err:=os.OpenFile(lock,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600)
	if err!=nil{return err}
	defer os.Remove(lock)
	if err:=f.Close();err!=nil{return err}
	target:=filepath.Join(parent,kind)
	if _,err:=os.Lstat(target);!os.IsNotExist(err){return fmt.Errorf("ページ原本が既に存在するか確認できません。")}
	stage,err:=os.MkdirTemp(parent,".staging-")
	if err!=nil{return err}
	defer os.RemoveAll(stage)
	m:=PageRecord{SchemaVersion:1,Source:"vrchat",WorldID:t.WorldID,SnapshotID:id,URL:t.URL,AcquiredAt:time.Now().UTC(),Kind:kind,Complete:true,Files:[]raw.File{raw.Entry(name,body)}}
	if err:=writePageFile(filepath.Join(stage,name),body);err!=nil{return err}
	b,err:=json.MarshalIndent(m,"","\t")
	if err!=nil{return err}
	if err:=writePageFile(filepath.Join(stage,"manifest.json"),append(b,'\n'));err!=nil{return err}
	if _,err:=VerifyPageArchive(stage);err!=nil{return err}
	if err:=ctx.Err();err!=nil{return err}
	if err:=safepath.Check(parent);err!=nil{return err}
	return safepath.PublishNew(stage,target)
}

// Complete は取得したファイルの保存完了を表す。
func VerifyPageArchive(dir string)(PageRecord,error){
	var m PageRecord
	b,err:=readPageFile(filepath.Join(dir,"manifest.json"),16<<10)
	if err!=nil{return m,err}
	if err:=decodeStrict(b,&m);err!=nil{return m,err}
	if m.SchemaVersion!=1||m.Source!="vrchat"||!m.Complete||!remote.ValidWorld(m.WorldID)||!pageSnapshotID.MatchString(m.SnapshotID)||pageReservedID.MatchString(m.SnapshotID)||m.URL!="https://vrchat.com/home/world/"+m.WorldID||m.AcquiredAt.IsZero()||len(m.Files)!=1{return m,fmt.Errorf("ページ原本の manifest が不正です。")}
	f:=m.Files[0]
	limit:=archiveLimit(m.Kind,f.Name)
	if limit==0{return m,fmt.Errorf("ページ原本の形式が不正です。")}
	body,err:=readPageFile(filepath.Join(dir,f.Name),limit)
	if err!=nil{return m,err}
	if len(body)==0||raw.Entry(f.Name,body)!=f{return m,fmt.Errorf("ページ原本が破損しています。")}
	return m,nil
}
