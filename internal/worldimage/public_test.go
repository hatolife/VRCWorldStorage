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
	if ok,err:=f.Fetch(ctx,root,id,url);ok||err!=nil{t.Fatal(ok,err)}
	status=200
	if ok,err:=f.Fetch(ctx,root,id,url);!ok||err!=nil{t.Fatal(ok,err)}
	if ok,err:=f.Fetch(ctx,root,id,url);!ok||err!=nil{t.Fatal(ok,err)}
	if calls!=7{t.Fatal("existing image was fetched again",calls)}
	_,r,err:=load(filepath.Join(dir,"images","thumbnail"))
	if err!=nil||r.Source!="public-thumbnail"{t.Fatal(r,err)}
}
