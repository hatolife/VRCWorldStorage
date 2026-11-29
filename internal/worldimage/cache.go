package worldimage

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var cacheKey = regexp.MustCompile("^file_[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")
var cacheVersion = regexp.MustCompile("^[0-9]{1,12}$")

// URL はキャッシュの識別にだけ使う。ネットワークにはアクセスしない。
func cachePath(root, imageURL string) (string,bool) {
	u,err:=url.Parse(imageURL)
	if err!=nil||u.Scheme!="https"||u.User!=nil||u.Port()!=""||u.Opaque!=""{return "",false}
	switch strings.ToLower(u.Hostname()){
	case "api.vrchat.cloud","files.vrchat.cloud","d348imysud55la.cloudfront.net","assets.vrchat.com","vrchat.com":
	default:return "",false
	}
	parts:=strings.Split(u.Path,"/")
	for i:=0;i+1<len(parts);i++{
		if cacheKey.MatchString(parts[i])&&cacheVersion.MatchString(parts[i+1]){
			return filepath.Join(root,parts[i],parts[i+1]+".png"),true
		}
	}
	return "",false
}

type Cache struct { Directory string; Source string }

// 同じ file ID と版番号の画像のみを読み取り専用で取得する。
func ImportCached(ctx context.Context, root,id,kind,imageURL string,caches []Cache)(bool,error){
	ok,err:=Has(root,id,kind)
	if err!=nil||ok{return ok,err}
	var last error
	for _,cache:=range caches{
		if err:=ctx.Err();err!=nil{return false,err}
		if cache.Directory==""{continue}
		if cache.Source!="vrcx-cache"&&cache.Source!="vrcx0-cache"{return false,fmt.Errorf("invalid cache source")}
		path,ok:=cachePath(cache.Directory,imageURL)
		if !ok{continue}
		b,err:=readFile(path,maxBytes)
		if os.IsNotExist(err){continue}
		if err!=nil{last=err;continue}
		if _,_,err:=decode(b);err!=nil{last=err;continue}
		_,err=SaveBytes(ctx,root,id,kind,cache.Source,b)
		return err==nil,err
	}
	return false,last
}
