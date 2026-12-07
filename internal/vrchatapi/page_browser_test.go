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
	"testing"
	"time"
)

// 実ブラウザーで JavaScript による DOM 変更、CSS、JSON、画像の保存を確認する。
func TestRenderPageBrowser(t *testing.T){
	if runtime.GOOS!="windows"{t.Skip("Windows browser integration")}
	browser,err:=FindPageBrowser()
	if err!=nil{t.Skip(err)}
	mux:=http.NewServeMux()
	mux.HandleFunc("/",func(w http.ResponseWriter,r *http.Request){
		w.Header().Set("Content-Type","text/html")
		io.WriteString(w,`<!doctype html><html><head><link rel="stylesheet" href="/style.css"></head><body><img src="/image.svg"><div id="result"></div><script>fetch('/data.json').then(r=>r.json()).then(x=>document.getElementById('result').textContent=x.name)</script></body></html>`)
	})
	mux.HandleFunc("/style.css",func(w http.ResponseWriter,r *http.Request){w.Header().Set("Content-Type","text/css");io.WriteString(w,"body {color: blue;}")})
	mux.HandleFunc("/image.svg",func(w http.ResponseWriter,r *http.Request){w.Header().Set("Content-Type","image/svg+xml");io.WriteString(w,`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect width="10" height="10" fill="blue"/></svg>`)})
	mux.HandleFunc("/data.json",func(w http.ResponseWriter,r *http.Request){w.Header().Set("Content-Type","application/json");io.WriteString(w,`{"name":"rendered-fixture"}`)})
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
	for _,path:=range []string{"/style.css","/image.svg","/data.json"}{
		found:=false
		for _,r:=range resources{if strings.HasSuffix(r.URL,path)&&r.File!=""&&len(files[r.File])>0{found=true}}
		if !found{t.Fatal("resource missing",path,resources)}
	}
}
