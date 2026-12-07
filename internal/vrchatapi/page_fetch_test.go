package vrchatapi

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type pageTransport func(*http.Request)(*http.Response,error)
func(f pageTransport) RoundTrip(r *http.Request)(*http.Response,error){return f(r)}

func TestFetchPages(t *testing.T){
	root:=t.TempDir()
	ids:=[]string{fixturePageWorld,"wrld_00000000-0000-0000-0000-000000000002"}
	p:=PagePlan{SnapshotID:"batch"}
	for _,id:=range ids{p.Targets=append(p.Targets,PageTarget{WorldID:id,URL:"https://vrchat.com/home/world/"+id})}
	const body="<!doctype html><html>原本</html>"
	calls:=0
	stop:=true
	c:=&http.Client{Transport:pageTransport(func(r *http.Request)(*http.Response,error){
		calls++
		if r.Method!="GET"||r.Header.Get("Cookie")!=""||r.Header.Get("Authorization")!=""||r.Header.Get("User-Agent")==""{t.Fatal("unexpected request")}
		status:=200
		if stop&&strings.HasSuffix(r.URL.Path,ids[1]){status=429}
		return &http.Response{StatusCode:status,Header:http.Header{"Content-Type":{"text/html; charset=utf-8"}},Body:io.NopCloser(strings.NewReader(body))},nil
	})}
	r,err:=fetchPages(context.Background(),root,p,c,0,nil)
	if err==nil||r.Saved!=1||r.Requests!=2{t.Fatal(r,err)}
	dir:=filepath.Join(root,"data","raw","vrchat","pages",ids[0],"batch","http-html")
	b,err:=os.ReadFile(filepath.Join(dir,"page.html"))
	if err!=nil||string(b)!=body{t.Fatal("original changed",err)}
	stop=false
	r,err=fetchPages(context.Background(),root,p,c,0,nil)
	if err!=nil||r.Saved!=1||r.Reused!=1||r.Requests!=1||calls!=3{t.Fatal(r,err,calls)}
	r,err=fetchPages(context.Background(),root,p,c,0,nil)
	if err!=nil||r.Reused!=2||r.Requests!=0{t.Fatal(r,err)}
	if err:=os.WriteFile(filepath.Join(dir,"page.html"),[]byte("broken"),0600);err!=nil{t.Fatal(err)}
	if _,err:=fetchPages(context.Background(),root,p,c,0,nil);err==nil{t.Fatal("corrupt original accepted")}
}
func TestGetPageHTML(t *testing.T){
	for _,tc:=range []struct{status int;media,body string;fail bool}{
		{200,"text/html","html",false},{404,"text/html","error",false},{403,"text/html","error",true},{429,"text/html","error",true},{302,"text/html","redirect",true},{200,"application/json","{}",true},{200,"text/html","",true},{200,"text/html",strings.Repeat("x",pageMaxBytes+1),true},
	}{
		c:=&http.Client{Transport:pageTransport(func(r *http.Request)(*http.Response,error){return &http.Response{StatusCode:tc.status,Header:http.Header{"Content-Type":{tc.media}},Body:io.NopCloser(strings.NewReader(tc.body))},nil})}
		req,err:=http.NewRequest("GET","https://example.invalid",nil)
		if err!=nil{t.Fatal(err)}
		b,status,err:=getPageHTML(c,req)
		if status!=tc.status||(err!=nil)!=tc.fail{t.Fatal(status,err)}
		if !tc.fail&&status==200&&string(b)!=tc.body{t.Fatal("body mismatch")}
	}
}
func TestSeparateRenderedArchive(t *testing.T){
	root:=t.TempDir()
	p:=PagePlan{SnapshotID:"both",Targets:[]PageTarget{{WorldID:fixturePageWorld,URL:"https://vrchat.com/home/world/"+fixturePageWorld}}}
	for _,v:=range []struct{kind,name,body string}{{"http-html","page.html","html"},{"rendered-mhtml","page.mhtml","mhtml"}}{
		r,err:=capturePages(context.Background(),root,p,v.kind,v.name,0,nil,func(context.Context,PageTarget)([]byte,int,error){return []byte(v.body),200,nil})
		if err!=nil||r.Saved!=1{t.Fatal(r,err)}
		m,err:=VerifyPageArchive(filepath.Join(root,"data","raw","vrchat","pages",fixturePageWorld,"both",v.kind))
		if err!=nil||m.Kind!=v.kind{t.Fatal(m,err)}
	}
}
