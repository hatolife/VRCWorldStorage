package vrchatapi

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

const Endpoint = "https://api.vrchat.cloud/api/1/auth/user"
const userAgent = "VRCWorldStorage/0.0.1 https://github.com/hatolife/VRCWorldStorage/issues"

type Result struct {
	Endpoint string
	Requests int
	HTTPStatus int
	State AuthState
	AuthenticationRequired bool
	Authenticated bool
	Stopped string
}

// 認証情報を受け取らず、未認証の接続確認のみを実施する。
func Probe(ctx context.Context,apply bool)(Result,error){
	transport:=&http.Transport{Proxy:nil,DisableKeepAlives:true,DisableCompression:true}
	defer transport.CloseIdleConnections()
	return probe(ctx,apply,transport)
}

func probe(ctx context.Context,apply bool,transport http.RoundTripper)(Result,error){
	r:=Result{Endpoint:Endpoint,State:AuthUnknown}
	if !apply{return r,nil}
	client:=&http.Client{Transport:transport,Timeout:25*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
	req,err:=http.NewRequestWithContext(ctx,http.MethodGet,Endpoint,nil)
	if err!=nil{return r,fmt.Errorf("cannot construct API probe")}
	req.Header.Set("User-Agent",userAgent)
	req.Header.Set("Accept","application/json")
	r.Requests=1
	resp,err:=client.Do(req)
	if err!=nil{r.State=AuthFailed;return r,fmt.Errorf("VRChat API connection failed")}
	defer resp.Body.Close()
	// 応答本体・Cookie・ヘッダーを保存しない。401 だけを期待する。
	r.HTTPStatus=resp.StatusCode
	var flow AuthFlow
	// 未認証の probe では 200 応答をログイン成功とみなさない。
	if r.HTTPStatus==http.StatusUnauthorized{
		_ = flow.ObserveCurrentUser(r.HTTPStatus,nil)
		r.State=flow.State
		r.AuthenticationRequired=true
		return r,nil
	}
	_ = flow.observeStatus(r.HTTPStatus)
	r.State=flow.State
	return r,fmt.Errorf("unexpected API HTTP %d; stopped without retry",r.HTTPStatus)
}
