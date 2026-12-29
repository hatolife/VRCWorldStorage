package worldimage

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeTransport func(*http.Request)(*http.Response,error)
func (f fakeTransport) RoundTrip(r *http.Request)(*http.Response,error){return f(r)}

func TestPublicThumbnail(t *testing.T){
	url:="https://api.vrchat.cloud/api/1/image/file_01234567-89ab-cdef-0123-456789abcdef/1/256"
	if !PublicThumbnailURL(url){t.Fatal("valid URL rejected")}
	for _,u:=range []string{url+"?token=x",url+"#x",url+"?",strings.Replace(url,"https","http",1),strings.Replace(url,"api.vrchat.cloud","evil.example",1),strings.Replace(url,"/image/","/file/",1),strings.Replace(url,"/256","/../256",1)}{
		if PublicThumbnailURL(u){t.Fatal("invalid URL accepted")}
	}
	root:=t.TempDir()
	id:="wrld_01234567-89ab-cdef-0123-456789abcdef"
	dir:=filepath.Join(root,"data","worlds",id)
	if err:=os.MkdirAll(dir,0700);err!=nil{t.Fatal(err)}
	if err:=os.WriteFile(filepath.Join(dir,"world.json"),[]byte("{}"),0600);err!=nil{t.Fatal(err)}
	var b bytes.Buffer
	if err:=png.Encode(&b,image.NewNRGBA(image.Rect(0,0,4,4)));err!=nil{t.Fatal(err)}
	f:=NewPublicFetcher()
	if f.interval!=time.Second{t.Fatal("public request interval",f.interval)}
	defer f.Close()
	f.interval=0
	calls:=0
	status:=429
	f.client.Transport=fakeTransport(func(r *http.Request)(*http.Response,error){
		calls++
		if r.Header.Get("Cookie")!=""||r.Header.Get("Authorization")!=""||!strings.HasPrefix(r.Header.Get("User-Agent"),"VRCWorldStorage/"){t.Fatal("unexpected headers")}
		return &http.Response{StatusCode:status,Header:make(http.Header),Body:io.NopCloser(bytes.NewReader(b.Bytes()))},nil
	})
	ctx:=context.Background()
	for _,v:=range []int{429,401,403,302,503}{
		status=v
		if ok,err:=f.Fetch(ctx,root,id,url);ok||err==nil{t.Fatal("accepted status",v)}
	}
	status=404
	f.interval=time.Second
	issued:=time.Now()
	if ok,err:=f.Fetch(ctx,root,id,url);ok||err!=nil{t.Fatal(ok,err)}
	if f.next.Before(issued.Add(time.Second)){t.Fatal("request interval was not reserved")}
	cancelled,cancel:=context.WithCancel(ctx)
	cancel()
	if _,err:=f.Fetch(cancelled,root,id,url);err!=context.Canceled||calls!=6{t.Fatal("request was not cancelled during throttle",err,calls)}
	f.interval=0
	f.next=time.Time{}
	status=200
	if ok,err:=f.Fetch(ctx,root,id,url);!ok||err!=nil{t.Fatal(ok,err)}
	if ok,err:=f.Fetch(ctx,root,id,url);!ok||err!=nil{t.Fatal(ok,err)}
	if calls!=7{t.Fatal("existing image was fetched again",calls)}
	_,r,err:=load(filepath.Join(dir,"images","thumbnail"))
	if err!=nil||r.Source!="public-thumbnail"{t.Fatal(r,err)}
}


func TestThumbnailRedirect(t *testing.T){
	root:=t.TempDir()
	id:="wrld_01234567-89ab-cdef-0123-456789abcdef"
	dir:=filepath.Join(root,"data","worlds",id)
	if err:=os.MkdirAll(dir,0700);err!=nil{t.Fatal(err)}
	if err:=os.WriteFile(filepath.Join(dir,"world.json"),[]byte("{}"),0600);err!=nil{t.Fatal(err)}
	start:="https://api.vrchat.cloud/api/1/image/file_01234567-89ab-cdef-0123-456789abcdef/1/256"
	cdn:="https://new-cdn.example/image.png?Signature=synthetic"
	var b bytes.Buffer
	if err:=png.Encode(&b,image.NewNRGBA(image.Rect(0,0,4,4)));err!=nil{t.Fatal(err)}
	f:=NewPublicFetcher()
	defer f.Close()
	f.interval=0
	calls:=0
	location:=cdn
	loop:=false
	f.client.Transport=fakeTransport(func(r *http.Request)(*http.Response,error){
		calls++
		if r.Header.Get("Cookie")!=""||r.Header.Get("Authorization")!=""||r.Header.Get("Referer")!=""{t.Fatal("unexpected headers")}
		h:=http.Header{"Set-Cookie":{"auth=synthetic"}}
		status:=200
		if r.URL.String()==start||loop{status=302;h.Set("Location",location)}else if r.URL.String()!=cdn{t.Fatal("unexpected URL")}
		return &http.Response{StatusCode:status,Header:h,Body:io.NopCloser(bytes.NewReader(b.Bytes()))},nil
	})
	ctx:=context.Background()
	for _,bad:=range []string{"http://assets.vrchat.com/file","https://assets.vrchat.com:444/file","https://user@assets.vrchat.com/file"}{
		calls=0
		location=bad
		if ok,err:=f.Fetch(ctx,root,id,start);ok||err==nil||calls!=1{t.Fatal(bad,ok,err,calls)}
	}
	calls=0
	location=cdn
	loop=true
	if ok,err:=f.Fetch(ctx,root,id,start);ok||err==nil||calls!=10{t.Fatal("redirect loop",ok,err,calls)}
	calls=0
	loop=false
	if ok,err:=f.Fetch(ctx,root,id,start);!ok||err!=nil||calls!=2{t.Fatal(ok,err,calls)}
	if ok,err:=f.Fetch(ctx,root,id,start);!ok||err!=nil||calls!=2{t.Fatal("cached image",ok,err,calls)}
}

func TestPublicAddressOnly(t *testing.T){
	for _,address:=range []string{"127.0.0.1:443","10.0.0.1:443","192.168.0.1:443","169.254.169.254:443","[::1]:443","[fc00::1]:443"}{
		if publicAddressOnly("tcp",address,nil)==nil{t.Fatal("accepted local destination",address)}
	}
	if err:=publicAddressOnly("tcp","1.1.1.1:443",nil);err!=nil{t.Fatal(err)}
}
