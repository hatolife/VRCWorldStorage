package worldimage

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestImportCached(t *testing.T){
	root:=t.TempDir()
	id:="wrld_01234567-89ab-cdef-0123-456789abcdef"
	fileID:="file_01234567-89ab-cdef-0123-456789abcdef"
	world:=filepath.Join(root,"data","worlds",id)
	if err:=os.MkdirAll(world,0700);err!=nil{t.Fatal(err)}
	if err:=os.WriteFile(filepath.Join(world,"world.json"),[]byte("{}"),0600);err!=nil{t.Fatal(err)}
	cache:=filepath.Join(root,"cache")
	caches:=[]Cache{{cache,"vrcx-cache"}}
	url:="https://api.vrchat.cloud/api/1/image/"+fileID+"/7/256"
	path,ok:=cachePath(cache,url)
	if !ok||path!=filepath.Join(cache,fileID,"7.png"){t.Fatal(path)}
	for _,u:=range []string{"https://evil.example/"+fileID+"/7","https://api.vrchat.cloud.evil.example/"+fileID+"/7","http://api.vrchat.cloud/"+fileID+"/7","https://api.vrchat.cloud/"+fileID+"/../7","https://api.vrchat.cloud/"+fileID+"/%2e%2e","https://api.vrchat.cloud:123/"+fileID+"/7"}{
		if _,ok:=cachePath(cache,u);ok{t.Fatal("accepted invalid cache URL",u)}
	}
	ctx:=context.Background()
	if ok,err:=ImportCached(ctx,root,id,"thumbnail",url,caches);ok||err!=nil{t.Fatal(ok,err)}
	if err:=os.MkdirAll(filepath.Dir(path),0700);err!=nil{t.Fatal(err)}
	if err:=os.WriteFile(path,[]byte("bad"),0600);err!=nil{t.Fatal(err)}
	if ok,err:=ImportCached(ctx,root,id,"thumbnail",url,caches);ok||err==nil{t.Fatal("invalid image accepted")}
	var b bytes.Buffer
	if err:=png.Encode(&b,image.NewNRGBA(image.Rect(0,0,4,4)));err!=nil{t.Fatal(err)}
	if err:=os.WriteFile(path,b.Bytes(),0600);err!=nil{t.Fatal(err)}
	if ok,err:=ImportCached(ctx,root,id,"thumbnail",url,caches);!ok||err!=nil{t.Fatal(ok,err)}
	_,r,err:=load(filepath.Join(world,"images","thumbnail"))
	if err!=nil||r.Source!="vrcx-cache"||r.SHA256!=digest(b.Bytes()){t.Fatal(r,err)}
	if got,err:=os.ReadFile(path);err!=nil||!bytes.Equal(got,b.Bytes()){t.Fatal("cache changed",err)}
	if err:=os.Remove(path);err!=nil{t.Fatal(err)}
	if ok,err:=ImportCached(ctx,root,id,"thumbnail",url,caches);!ok||err!=nil{t.Fatal("existing original not retained",err)}
	if _,err:=Generate(root,id);err!=nil{t.Fatal(err)}
}
