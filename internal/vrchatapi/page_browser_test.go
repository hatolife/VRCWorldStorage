package vrchatapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// 実ブラウザーで JavaScript による DOM 変更、CSS、JSON、画像の保存を確認する。
func TestRenderPageBrowser(t *testing.T){
	if runtime.GOOS!="windows"{t.Skip("Windows browser integration")}
	browser,err:=FindPageBrowser()
	if err!=nil{t.Skip(err)}
	var mediaRequests atomic.Int32
	mux:=http.NewServeMux()
	mux.HandleFunc("/",func(w http.ResponseWriter,r *http.Request){
		w.Header().Set("Content-Type","text/html")
		io.WriteString(w,`<!doctype html><html><head><link rel="stylesheet" href="/style.css"></head><body><img src="/image.svg"><div id="result"></div><video preload="none" src="/clip.mp4"></video><a href="https://www.youtube.com/watch?v=example">動画</a><script>fetch("/clip.mp4").catch(()=>{});</script><script>fetch('/data.json').then(r=>r.json()).then(x=>document.getElementById('result').textContent=x.name)</script></body></html>`)
	})
	mux.HandleFunc("/style.css",func(w http.ResponseWriter,r *http.Request){w.Header().Set("Content-Type","text/css");io.WriteString(w,"body {color: blue;}")})
	mux.HandleFunc("/image.svg",func(w http.ResponseWriter,r *http.Request){w.Header().Set("Content-Type","image/svg+xml");io.WriteString(w,`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect width="10" height="10" fill="blue"/></svg>`)})
	mux.HandleFunc("/data.json",func(w http.ResponseWriter,r *http.Request){w.Header().Set("Content-Type","application/json");io.WriteString(w,`{"name":"rendered-fixture"}`)})
	mux.HandleFunc("/clip.mp4",func(w http.ResponseWriter,r *http.Request){mediaRequests.Add(1);w.Header().Set("Content-Type","video/mp4");io.WriteString(w,"video-fixture")})
	server:=httptest.NewServer(mux)
	defer server.Close()
	b,status,err:=renderPage(context.Background(),browser,server.URL+"/",time.Second)
	if err!=nil||status!=200{t.Fatal(status,err)}
	z,err:=zip.NewReader(bytes.NewReader(b),int64(len(b)))
	if err!=nil{t.Fatal(err)}
	files:=map[string]string{}
	for _,f:=range z.File{
		r,err:=f.Open()
		if err!=nil{t.Fatal(err)}
		data,err:=io.ReadAll(r)
		r.Close()
		if err!=nil{t.Fatal(err)}
		files[f.Name]=string(data)
	}
	if !strings.Contains(files["dom.html"],`id="result">rendered-fixture</div>`)||!strings.Contains(files["page.mhtml"],"multipart/related"){t.Fatal("rendered page missing")}
	var resources []pageResource
	if err:=json.Unmarshal([]byte(files["resources.json"]),&resources);err!=nil{t.Fatal(err)}
	if mediaRequests.Load()!=0{t.Fatal("video was downloaded")}
	var refs []pageMediaReference
	if err:=json.Unmarshal([]byte(files["media-references.json"]),&refs);err!=nil{t.Fatal(err)}
	for _,want:=range []string{server.URL+"/clip.mp4","https://www.youtube.com/watch?v=example"}{
		found:=false
		for _,v:=range refs{if v.URL==want{found=true}}
		if !found{t.Fatal("missing video reference",want,refs)}
	}
	for _,r:=range resources{if mediaResource(r)&&r.File!=""{t.Fatal("media body saved",r)}}
	for _,path:=range []string{"/style.css","/image.svg","/data.json"}{
		found:=false
		for _,r:=range resources{if strings.HasSuffix(r.URL,path)&&r.File!=""&&len(files[r.File])>0{found=true}}
		if !found{t.Fatal("resource missing",path,resources)}
	}
}

func TestBrowserResourceEvents(t *testing.T){
	c:=pageCDP{resources:map[string]*pageResource{},active:map[string]bool{}}
	event:=func(name,data string){c.event(name,json.RawMessage(data))}
	event("Network.requestWillBeSent",`{"requestId":"1","type":"XHR","request":{"url":"https://example.invalid/old","method":"GET"}}`)
	event("Network.requestWillBeSent",`{"requestId":"1","type":"XHR","request":{"url":"https://example.invalid/new","method":"GET"},"redirectResponse":{"url":"https://example.invalid/old","mimeType":"text/html","status":302}}`)
	event("Network.responseReceived",`{"requestId":"1","type":"XHR","response":{"url":"https://example.invalid/new","mimeType":"application/json","status":200}}`)
	event("Network.loadingFinished",`{"requestId":"1"}`)
	event("Network.requestWillBeSent",`{"requestId":"2","type":"Image","request":{"url":"https://example.invalid/missing","method":"GET"}}`)
	event("Network.loadingFailed",`{"requestId":"2"}`)
	if len(c.order)!=2||len(c.redirects)!=1||c.redirects[0].Status!=302||c.resources["1"].Method!="GET"||!c.resources["1"].finished||c.resources["2"].Unavailable!="loading-failed"||len(c.active)!=0{t.Fatalf("unexpected resources: %+v",c)}
	event("Network.responseReceived",`{"requestId":"3","type":"Fetch","response":{"url":"https://example.invalid/rate","mimeType":"text/plain","status":429}}`)
	if c.halt!=429{t.Fatal("rate limit not detected")}
}
