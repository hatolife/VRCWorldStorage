package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// HTTP は模擬プロトコル専用であり、実サービスやプロキシへ接続しない。
type HTTP struct{
	base string
	client *http.Client
	Report func(string)
}

func NewHTTP(base string)(*HTTP,error){
	u,err:=url.Parse(base)
	if err!=nil||u.Scheme!="http"||u.User!=nil||u.RawQuery!=""||u.Fragment!=""||(u.Path!=""&&u.Path!="/"){return nil,fmt.Errorf("invalid mock endpoint")}
	ip:=net.ParseIP(u.Hostname())
	port,err:=strconv.Atoi(u.Port())
	if ip==nil||!ip.IsLoopback()||err!=nil||port<1||port>65535{return nil,fmt.Errorf("mock endpoint must be numeric loopback with port")}
	return &HTTP{base:strings.TrimSuffix(base,"/"),client:&http.Client{Timeout:10*time.Second,Transport:&http.Transport{Proxy:nil,DialContext:(&net.Dialer{Timeout:3*time.Second}).DialContext},CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}},nil
}

type StatusError struct{Code int;RetryAfter string}
func(e StatusError)Error()string{return fmt.Sprintf("mock HTTP status %d",e.Code)}

func(h *HTTP)request(ctx context.Context,method,path string,body,out any)error{
	var input io.Reader
	if body!=nil{b,err:=json.Marshal(body);if err!=nil{return err};input=bytes.NewReader(b)}
	req,err:=http.NewRequestWithContext(ctx,method,h.base+path,input)
	if err!=nil{return err}
	req.Header.Set("User-Agent","VRCWorldStorage/0.0.1 mock-only")
	req.Header.Set("Content-Type","application/json")
	start:=time.Now()
	resp,err:=h.client.Do(req)
	if err!=nil{if h.Report!=nil{h.Report(fmt.Sprintf("%s transport failure elapsed=%s",method,time.Since(start)))};return fmt.Errorf("mock transport failure: %w",err)}
	defer resp.Body.Close()
	if h.Report!=nil{h.Report(fmt.Sprintf("%s status=%d elapsed=%s",method,resp.StatusCode,time.Since(start)))}
	if resp.StatusCode<200||resp.StatusCode>=300{return StatusError{resp.StatusCode,resp.Header.Get("Retry-After")}}
	if out==nil{return nil}
	b,err:=io.ReadAll(io.LimitReader(resp.Body,(4<<20)+1))
	if err!=nil{return err}
	if len(b)>4<<20{return fmt.Errorf("mock response too large")}
	d:=json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err:=d.Decode(out);err!=nil{return fmt.Errorf("invalid mock response: %w",err)}
	if d.Decode(new(any))!=io.EOF{return fmt.Errorf("trailing mock response")}
	return nil
}

type Header struct{
	Account string `json:"account"`
	Revision string `json:"revision"`
	Groups []Group `json:"groups"`
	Total int `json:"total"`
}
type Page struct{
	Revision string `json:"revision"`
	Offset int `json:"offset"`
	Total int `json:"total"`
	Items []Favorite `json:"items"`
}

// 全ページ取得と再照合が成功するまで Complete を設定しない。
func(h *HTTP)Read(ctx context.Context)(State,error){
	var header Header
	var s State
	if err:=h.request(ctx,"GET","/mock/state",nil,&header);err!=nil{return s,err}
	if header.Total<0||header.Total>100000||header.Revision==""||header.Groups==nil{return s,fmt.Errorf("invalid mock header")}
	s=State{Account:header.Account,Groups:header.Groups,Favorites:[]Favorite{}}
	for offset:=0;offset<header.Total;{
		var page Page
		path:="/mock/favorites?offset="+strconv.Itoa(offset)+"&n=100"
		if err:=h.request(ctx,"GET",path,nil,&page);err!=nil{return s,err}
		if page.Revision!=header.Revision||page.Offset!=offset||page.Total!=header.Total||len(page.Items)==0||len(page.Items)>100||offset+len(page.Items)>header.Total{return s,fmt.Errorf("inconsistent mock page")}
		s.Favorites=append(s.Favorites,page.Items...)
		offset+=len(page.Items)
	}
	var last Header
	if err:=h.request(ctx,"GET","/mock/state",nil,&last);err!=nil{return s,err}
	if last.Revision!=header.Revision||last.Account!=header.Account||last.Total!=header.Total{return s,fmt.Errorf("remote changed during read")}
	s.Complete=true
	if err:=Validate(s);err!=nil{s.Complete=false;return s,err}
	return Normalize(s),nil
}

func(h *HTTP)World(ctx context.Context,id string)(World,error){
	var w World
	if !ValidWorld(id){return w,fmt.Errorf("invalid world ID")}
	err:=h.request(ctx,"GET","/mock/world/"+id,nil,&w)
	if err==nil&&w.ID!=id{return w,fmt.Errorf("world ID mismatch")}
	return w,err
}

func(h *HTTP)Add(ctx context.Context,id,group string)(Favorite,error){
	var f Favorite
	if !ValidWorld(id)||group==""{return f,fmt.Errorf("invalid add")}
	err:=h.request(ctx,"POST","/mock/favorites",map[string]string{"world":id,"group":group},&f)
	if err==nil&&(!favoriteID.MatchString(f.ID)||f.World!=id||f.Group!=group){return f,fmt.Errorf("unexpected add response")}
	return f,err
}

func(h *HTTP)Delete(ctx context.Context,id string)error{
	if !favoriteID.MatchString(id){return fmt.Errorf("invalid favorite ID")}
	return h.request(ctx,"DELETE","/mock/favorites/"+id,nil,nil)
}

 // Image は固定の模擬エンドポイントから画像だけを取得する。
func(h *HTTP)Image(ctx context.Context,id,kind string)([]byte,error){
	if !ValidWorld(id)||(kind!="image"&&kind!="thumbnail"){return nil,fmt.Errorf("invalid image request")}
	req,err:=http.NewRequestWithContext(ctx,"GET",h.base+"/mock/image/"+id+"/"+kind,nil)
	if err!=nil{return nil,err}
	req.Header.Set("User-Agent","VRCWorldStorage/0.0.1 mock-only")
	resp,err:=h.client.Do(req)
	if err!=nil{return nil,err}
	defer resp.Body.Close()
	if h.Report!=nil{h.Report(fmt.Sprintf("image status=%d",resp.StatusCode))}
	if resp.StatusCode!=200{return nil,StatusError{resp.StatusCode,resp.Header.Get("Retry-After")}}
	b,err:=io.ReadAll(io.LimitReader(resp.Body,(32<<20)+1))
	if err!=nil{return nil,err}
	if len(b)>32<<20{return nil,fmt.Errorf("image too large")}
	return b,nil
}
