package worldimage

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"syscall"
	"net/url"
	"regexp"
	"time"
)

// 保存済みの公開サムネイル URL だけを許可する。認証情報や任意の URL は受け付けない。
var publicThumbnailPath=regexp.MustCompile("^/api/1/image/file_[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}/[0-9]{1,12}/(64|128|256|512|1024|2048)$")

func PublicThumbnailURL(value string) bool {
	u,err:=url.Parse(value)
	return err==nil&&u.Scheme=="https"&&u.Host=="api.vrchat.cloud"&&u.User==nil&&u.RawQuery==""&&!u.ForceQuery&&u.Fragment==""&&u.RawPath==""&&u.Opaque==""&&publicThumbnailPath.MatchString(u.Path)
}

type PublicFetcher struct {
	client *http.Client
	next time.Time
	interval time.Duration
}

func NewPublicFetcher() *PublicFetcher {
	f:= &PublicFetcher{
		client:&http.Client{
			Timeout:25*time.Second,
			Transport:&http.Transport{Proxy:nil,DisableCompression:true,DisableKeepAlives:true,MaxConnsPerHost:1,DialContext:(&net.Dialer{Timeout:10*time.Second,Control:publicAddressOnly}).DialContext},
		},
		interval:time.Second,
	}
	f.client.CheckRedirect=f.checkRedirect
	return f
}

// HTTPS の公開配信先を許可する。CDN の固定リストに依存しない。
func allowedImageRedirect(u *url.URL) bool {
	return u!=nil&&u.Scheme=="https"&&u.Hostname()!=""&&u.User==nil&&u.Opaque==""&&(u.Port()==""||u.Port()=="443")
}

// 解決された接続先がローカルネットワークの場合は通信しない。
func publicAddressOnly(network,address string,_ syscall.RawConn)error{
	host,_,err:=net.SplitHostPort(address)
	if err!=nil{return err}
	ip:=net.ParseIP(host)
	if ip==nil||!ip.IsGlobalUnicast()||ip.IsPrivate()||ip.IsLoopback()||ip.IsLinkLocalUnicast(){return fmt.Errorf("non-public image destination")}
	return nil
}

func (f *PublicFetcher) checkRedirect(req *http.Request,via []*http.Request)error{
	// Go 標準と同程度の転送上限とし、認証・参照元情報は渡さない。
	if len(via)>=10||!allowedImageRedirect(req.URL)||req.Method!=http.MethodGet{return http.ErrUseLastResponse}
	req.Header.Del("Referer")
	req.Header.Del("Authorization")
	req.Header.Del("Cookie")
	return nil
}

func (f *PublicFetcher) Close(){f.client.CloseIdleConnections()}

// 404 だけは未取得として続行可能。その他の HTTP 異常や通信失敗では停止する。
func (f *PublicFetcher) Fetch(ctx context.Context,root,id,value string)(bool,error){
	if !PublicThumbnailURL(value){return false,fmt.Errorf("unsupported public thumbnail URL")}
	if ok,err:=Has(root,id,"thumbnail");err!=nil||ok{return ok,err}
	if delay:=time.Until(f.next);delay>0{
		timer:=time.NewTimer(delay)
		defer timer.Stop()
		select{case <-ctx.Done():return false,ctx.Err();case <-timer.C:}
	}
	req,err:=http.NewRequestWithContext(ctx,http.MethodGet,value,nil)
	if err!=nil{return false,fmt.Errorf("invalid thumbnail request")}
	req.Header.Set("User-Agent","VRCWorldStorage/0.0.1 https://github.com/hatolife/VRCWorldStorage/issues")
	req.Header.Set("Accept","image/png, image/jpeg")
	// Space the starts of the sequential requests. Slow responses never
	// accumulate permits for a burst of catch-up requests.
	f.next=time.Now().Add(f.interval)
	resp,err:=f.client.Do(req)
	if err!=nil{return false,fmt.Errorf("thumbnail network request failed")}
	defer resp.Body.Close()
	if resp.StatusCode==404{return false,nil}
	if resp.StatusCode!=200{
		if resp.StatusCode>=300&&resp.StatusCode<400{
			// Location のクエリ・パスをログに出さず、HTTPS 転送条件を満たすかだけを報告する。
			target,err:=resp.Location()
			known:=err==nil&&allowedImageRedirect(target)
			return false,fmt.Errorf("thumbnail HTTP %d; redirect rejected (HTTPS destination=%t); stopped without retry",resp.StatusCode,known)
		}
		return false,fmt.Errorf("thumbnail HTTP %d; stopped without retry",resp.StatusCode)
	}
	if resp.ContentLength>maxBytes{return false,fmt.Errorf("thumbnail exceeds size limit")}
	b,err:=io.ReadAll(io.LimitReader(resp.Body,maxBytes+1))
	if err!=nil{return false,fmt.Errorf("thumbnail response read failed")}
	if len(b)>maxBytes{return false,fmt.Errorf("thumbnail exceeds size limit")}
	_,err=SaveBytes(ctx,root,id,"thumbnail","public-thumbnail",b)
	return err==nil,err
}
