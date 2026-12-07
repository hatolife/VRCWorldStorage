package vrchatapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

const renderedLimit=256<<20

// インストール済み Edge / Chrome を利用し、ブラウザー自体は同梱しない。
func FindPageBrowser() (string,error){
	for _,base:=range []string{os.Getenv("ProgramFiles(x86)"),os.Getenv("ProgramFiles"),os.Getenv("LOCALAPPDATA")}{
		if base==""{continue}
		for _,name:=range []string{"Microsoft/Edge/Application/msedge.exe","Google/Chrome/Application/chrome.exe"}{
			p:=filepath.Join(base,filepath.FromSlash(name))
			if info,err:=os.Stat(p);err==nil&&info.Mode().IsRegular(){return p,nil}
		}
	}
	for _,name:=range []string{"msedge","chrome","chromium","google-chrome"}{if p,err:=exec.LookPath(name);err==nil{return p,nil}}
	return "",fmt.Errorf("Edge または Chrome が見つかりません。ブラウザーの実行ファイルを指定してください。")
}

// 描画済み DOM、MHTML、ブラウザーが取得したネットワーク応答を保存する。
func RenderPages(ctx context.Context,root,snapshot,browser string,report func(string))(PageFetchResult,error){
	p,err:=BuildPagePlan(snapshot)
	if err!=nil{return PageFetchResult{},err}
	if browser==""{browser,err=FindPageBrowser();if err!=nil{return PageFetchResult{},err}}
	browser,err=filepath.Abs(browser)
	if err!=nil{return PageFetchResult{},err}
	return capturePages(ctx,root,p,"rendered-bundle","page.zip",2*time.Second,report,func(ctx context.Context,t PageTarget)([]byte,int,error){
		return renderPage(ctx,browser,t.URL,5*time.Second)
	})
}

type pageResource struct{
	URL string `json:"url"`
	Method string `json:"method"`
	Type string `json:"type"`
	MIME string `json:"mime"`
	Status int `json:"status"`
	File string `json:"file,omitempty"`
	Unavailable string `json:"unavailable,omitempty"`
	finished bool
}

type pageCDP struct{
	conn *websocket.Conn
	next int
	resources map[string]*pageResource
	order []string
	redirects []pageResource
	active map[string]bool
	lastActivity time.Time
	halt int
}

// ループバック上の DevTools だけに接続する。
func openPageCDP(ctx context.Context,profile string)(*pageCDP,error){
	client:=&http.Client{Timeout:2*time.Second,Transport:&http.Transport{Proxy:nil}}
	defer client.CloseIdleConnections()
	for{
		if err:=ctx.Err();err!=nil{return nil,err}
		b,err:=os.ReadFile(filepath.Join(profile,"DevToolsActivePort"))
		if err==nil{
			port,err:=strconv.Atoi(strings.TrimSpace(strings.SplitN(string(b),"\n",2)[0]))
			if err==nil&&port>0&&port<=65535{
				addr:="127.0.0.1:"+strconv.Itoa(port)
				req,err:=http.NewRequestWithContext(ctx,"GET","http://"+addr+"/json/list",nil)
				if err!=nil{return nil,err}
				resp,err:=client.Do(req)
				if err==nil{
					var targets []struct{Type string;WebSocketDebuggerURL string}
					decodeErr:=json.NewDecoder(io.LimitReader(resp.Body,1<<20)).Decode(&targets)
					resp.Body.Close()
					if resp.StatusCode==200&&decodeErr==nil{
						for _,target:=range targets{
							if target.Type!="page"{continue}
							u,err:=url.Parse(target.WebSocketDebuggerURL)
							if err!=nil||u.Scheme!="ws"||u.Host!=addr||!strings.HasPrefix(u.Path,"/devtools/page/"){continue}
							d:=websocket.Dialer{HandshakeTimeout:5*time.Second}
							conn,_,err:=d.DialContext(ctx,u.String(),nil)
							if err!=nil{return nil,err}
							conn.SetReadLimit(256<<20)
							return &pageCDP{conn:conn,resources:map[string]*pageResource{},active:map[string]bool{},lastActivity:time.Now()},nil
						}
					}
				}
			}
		}
		select{case <-ctx.Done():return nil,ctx.Err();case <-time.After(150*time.Millisecond):}
	}
}

func(c *pageCDP) event(method string,p json.RawMessage){
	switch method{
	case "Network.requestWillBeSent":
		var v struct{RequestID string;Type string;Request struct{URL,Method string};RedirectResponse *struct{URL,MimeType string;Status int}}
		if json.Unmarshal(p,&v)==nil&&v.RequestID!=""{
			if v.RedirectResponse!=nil{
				r:=pageResource{URL:v.RedirectResponse.URL,Type:v.Type,MIME:v.RedirectResponse.MimeType,Status:v.RedirectResponse.Status,Unavailable:"redirect-body-not-available"}
				if prior:=c.resources[v.RequestID];prior!=nil{r.Method=prior.Method}
				c.redirects=append(c.redirects,r)
			}
			if _,ok:=c.resources[v.RequestID];!ok{c.order=append(c.order,v.RequestID)}
			c.resources[v.RequestID]=&pageResource{URL:v.Request.URL,Method:v.Request.Method,Type:v.Type}
			if v.Type!="WebSocket"&&v.Type!="EventSource"&&v.Type!="Media"{c.active[v.RequestID]=true;c.lastActivity=time.Now()}
		}
	case "Network.responseReceived":
		var v struct{RequestID string;Type string;Response struct{URL string;MimeType string;Status int}}
		if json.Unmarshal(p,&v)!=nil||v.RequestID==""{return}
		if v.Response.Status==429{c.halt=429}
		r:=c.resources[v.RequestID]
		if r==nil{r=&pageResource{};c.resources[v.RequestID]=r;c.order=append(c.order,v.RequestID)}
		r.URL,r.Type,r.MIME,r.Status=v.Response.URL,v.Type,v.Response.MimeType,v.Response.Status
	case "Network.loadingFinished","Network.loadingFailed":
		var v struct{RequestID string}
		if json.Unmarshal(p,&v)!=nil{return}
		if c.active[v.RequestID]{delete(c.active,v.RequestID);c.lastActivity=time.Now()}
		if r:=c.resources[v.RequestID];r!=nil{
			r.finished=method=="Network.loadingFinished"
			if !r.finished{r.Unavailable="loading-failed"}
		}
	}
}

// CDP の応答と非同期イベントを同一の接続で順次処理する。
func(c *pageCDP) call(ctx context.Context,method string,params any,out any)error{
	if err:=ctx.Err();err!=nil{return err}
	deadline:=time.Now().Add(30*time.Second)
	if d,ok:=ctx.Deadline();ok&&d.Before(deadline){deadline=d}
	c.conn.SetWriteDeadline(deadline)
	c.conn.SetReadDeadline(deadline)
	c.next++
	id:=c.next
	if err:=c.conn.WriteJSON(map[string]any{"id":id,"method":method,"params":params});err!=nil{return err}
	for{
		var m struct{ID int;Method string;Params json.RawMessage;Result json.RawMessage;Error *struct{Code int;Message string}}
		if err:=c.conn.ReadJSON(&m);err!=nil{return err}
		if m.Method!=""{c.event(m.Method,m.Params);continue}
		if m.ID!=id{continue}
		if m.Error!=nil{return fmt.Errorf("CDP %s: code=%d",method,m.Error.Code)}
		if out==nil{return nil}
		return json.Unmarshal(m.Result,out)
	}
}

func(c *pageCDP) evaluate(ctx context.Context,expression string,out any)error{
	var r struct{Result struct{Value json.RawMessage};ExceptionDetails json.RawMessage}
	if err:=c.call(ctx,"Runtime.evaluate",map[string]any{"expression":expression,"returnByValue":true},&r);err!=nil{return err}
	if len(r.ExceptionDetails)!=0||len(r.Result.Value)==0{return fmt.Errorf("ブラウザーの描画状態を取得できません。")}
	return json.Unmarshal(r.Result.Value,out)
}

func renderPage(ctx context.Context,browser,address string,settle time.Duration)([]byte,int,error){
	ctx,cancel:=context.WithTimeout(ctx,90*time.Second)
	defer cancel()
	profile,err:=os.MkdirTemp("","vrcws-page-browser-")
	if err!=nil{return nil,0,err}
	defer os.RemoveAll(profile)
	cmd:=exec.CommandContext(ctx,browser,"--headless=new","--remote-debugging-port=0","--remote-debugging-address=127.0.0.1","--user-data-dir="+profile,"--no-first-run","--no-default-browser-check","--disable-background-networking","--disable-sync","--disable-extensions","--disable-default-apps","about:blank")
	if err:=cmd.Start();err!=nil{return nil,0,err}
	done:=make(chan error,1)
	go func(){done<-cmd.Wait()}()
	defer func(){
		select{case <-done:case <-time.After(2*time.Second):_ = cmd.Process.Kill();<-done}
	}()
	startup,stop:=context.WithTimeout(ctx,20*time.Second)
	c,err:=openPageCDP(startup,profile)
	stop()
	if err!=nil{_ = cmd.Process.Kill();return nil,0,err}
	defer c.conn.Close()
	defer func(){
		closeCtx,stop:=context.WithTimeout(context.Background(),2*time.Second)
		defer stop()
		_ = c.call(closeCtx,"Browser.close",map[string]any{},nil)
	}()
	for _,method:=range []string{"Page.enable","Runtime.enable"}{if err:=c.call(ctx,method,map[string]any{},nil);err!=nil{return nil,0,err}}
	if err:=c.call(ctx,"Network.enable",map[string]any{"maxTotalBufferSize":128<<20,"maxResourceBufferSize":32<<20},nil);err!=nil{return nil,0,err}
	if err:=c.call(ctx,"Network.setBlockedURLs",map[string]any{"urls":mediaBlockPatterns()},nil);err!=nil{return nil,0,err}
	var nav struct{ErrorText string;IsDownload bool}
	if err:=c.call(ctx,"Page.navigate",map[string]any{"url":address},&nav);err!=nil{return nil,0,err}
	if nav.ErrorText!=""||nav.IsDownload{return nil,0,fmt.Errorf("ページを開けませんでした。")}
	started:=time.Now()
	status:=0
	for{
		var state struct{URL string;Ready string}
		err:=c.evaluate(ctx,"({URL:location.href,Ready:document.readyState})",&state)
		if c.halt!=0{return nil,c.halt,fmt.Errorf("ページ取得 HTTP %d: 停止しました。",c.halt)}
		for _,r:=range c.resources{if r.Type=="Document"&&r.URL==address&&r.Status!=0{status=r.Status}}
		if status==404{return nil,status,nil}
		if status>=400{return nil,status,fmt.Errorf("ページ取得 HTTP %d",status)}
		if err==nil&&state.Ready=="complete"&&state.URL!=address&&state.URL!="about:blank"{return nil,status,fmt.Errorf("目的のページと異なる URL に移動しました。")}
		if err==nil&&status==200&&state.URL==address&&state.Ready=="complete"&&time.Since(started)>=settle&&len(c.active)==0&&time.Since(c.lastActivity)>=time.Second{break}
		select{case <-ctx.Done():return nil,status,ctx.Err();case <-time.After(200*time.Millisecond):}
	}
	var dom string
	if err:=c.evaluate(ctx,"document.documentElement.outerHTML",&dom);err!=nil{return nil,status,err}
	var media []pageMediaReference
	if err:=c.evaluate(ctx,mediaDOMExpression,&media);err!=nil{return nil,status,err}
	var snapshot struct{Data string}
	if err:=c.call(ctx,"Page.captureSnapshot",map[string]any{"format":"mhtml"},&snapshot);err!=nil{return nil,status,err}
	if dom==""||snapshot.Data==""||len(dom)>pageMaxBytes||len(snapshot.Data)>128<<20{return nil,status,fmt.Errorf("描画済み原本のサイズが不正です。")}
	data,err:=c.bundle(ctx,dom,snapshot.Data,media)
	if c.halt!=0{return nil,c.halt,fmt.Errorf("ページ取得 HTTP %d: 停止しました。",c.halt)}
	return data,status,err
}

// 取得済みの応答を ZIP にまとめる。取得不能な応答は一覧に理由を残す。
func(c *pageCDP) bundle(ctx context.Context,dom,mhtml string,media []pageMediaReference)([]byte,error){
	var b bytes.Buffer
	z:=zip.NewWriter(&b)
	put:=func(name string,data []byte)error{
		w,err:=z.Create(name)
		if err!=nil{return err}
		_,err=w.Write(data)
		return err
	}
	if err:=put("dom.html",[]byte(dom));err!=nil{return nil,err}
	if err:=put("page.mhtml",[]byte(mhtml));err!=nil{return nil,err}
	records:=append([]pageResource{},c.redirects...)
	total:=0
	order:=append([]string{},c.order...)
	for _,id:=range order{
		if err:=ctx.Err();err!=nil{return nil,err}
		r:=*c.resources[id]
		if mediaResource(r){
			r.Unavailable="media-reference-only"
		}else if r.Status==0||r.Status>=400||!r.finished{
			if r.Unavailable==""{r.Unavailable="response-not-complete"}
		}else{
			var v struct{Body string;Base64Encoded bool}
			if err:=c.call(ctx,"Network.getResponseBody",map[string]any{"requestId":id},&v);err!=nil{r.Unavailable="body-not-available"}else{
				data:=[]byte(v.Body)
				var err error
				if v.Base64Encoded{data,err=base64.StdEncoding.DecodeString(v.Body)}
				if err!=nil{r.Unavailable="invalid-base64"}else if len(data)>32<<20||total+len(data)>128<<20{r.Unavailable="size-limit"}else{
					r.File=fmt.Sprintf("resources/%06d.bin",len(records)+1)
					if err:=put(r.File,data);err!=nil{return nil,err}
					total+=len(data)
				}
			}
		}
		records=append(records,r)
	}
	meta,err:=json.MarshalIndent(records,"","\t")
	if err!=nil{return nil,err}
	if err:=put("resources.json",meta);err!=nil{return nil,err}
	refs,err:=json.MarshalIndent(collectMediaReferences(media,records),"","\t")
	if err!=nil{return nil,err}
	if err:=put("media-references.json",refs);err!=nil{return nil,err}
	if err:=z.Close();err!=nil{return nil,err}
	if b.Len()>renderedLimit{return nil,fmt.Errorf("描画済み ZIP がサイズ上限を超えました。")}
	return b.Bytes(),nil
}
