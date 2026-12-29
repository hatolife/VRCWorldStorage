package vrchatapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"
)

const apiBase = "https://api.vrchat.cloud/api/1"

type Session struct {
	client *http.Client
	flow AuthFlow
	account string
	next time.Time
	interval time.Duration
	Report func(string)
}

type HTTPError struct { Status int }
func(e HTTPError)Error()string{return fmt.Sprintf("VRChat API HTTP %d",e.Status)}

// 認証情報をプロセス外に保存せず、固定の公式 API ホストだけに接続する。
func NewSession()*Session{
	return newSession(&http.Transport{Proxy:nil,DisableKeepAlives:true,DisableCompression:true},2*time.Second)
}

func newSession(transport http.RoundTripper,interval time.Duration)*Session{
	jar,_:=cookiejar.New(nil)
	return &Session{client:&http.Client{Transport:transport,Jar:jar,Timeout:25*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}},interval:interval,flow:AuthFlow{State:AuthUnknown}}
}

func (s *Session) State()AuthState{return s.flow.State}
func (s *Session) Methods()[]string{return append([]string{},s.flow.Methods...)}

// エラーとログには HTTP 状態のみを含める。URL のクエリ・ヘッダー・応答本文は記録しない。
func(s *Session) request(ctx context.Context,method,path string,input []byte,basicUser,basicPassword string)(int,[]byte,error){
	if s.flow.State==AuthRateLimited{return 0,nil,fmt.Errorf("通信制限を受けたためセッションを停止しました。")}
	if d:=time.Until(s.next);d>0{
		timer:=time.NewTimer(d)
		defer timer.Stop()
		select{case <-ctx.Done():return 0,nil,ctx.Err();case <-timer.C:}
	}
	req,err:=http.NewRequestWithContext(ctx,method,apiBase+path,bytes.NewReader(input))
	if err!=nil{return 0,nil,fmt.Errorf("API リクエストが不正です。")}
	req.Header.Set("User-Agent",userAgent)
	req.Header.Set("Accept","application/json")
	if input!=nil{req.Header.Set("Content-Type","application/json")}
	if basicUser!=""{req.SetBasicAuth(encodeCredential(basicUser),encodeCredential(basicPassword))}
	start:=time.Now()
	resp,err:=s.client.Do(req)
	// Only individual world reads use the shorter interval. Keep the usual
	// pause after authentication, membership requests and mutations.
	pause:=s.interval
	if method==http.MethodGet && strings.HasPrefix(path,"/worlds/wrld_") && pause>time.Second {pause=time.Second}
	defer func(){s.next=time.Now().Add(pause)}()
	if err!=nil{s.flow.State=AuthFailed;return 0,nil,fmt.Errorf("API との通信に失敗しました。")}
	defer resp.Body.Close()
	if s.Report!=nil{s.Report(fmt.Sprintf("%s status=%d elapsed=%s",method,resp.StatusCode,time.Since(start)))}
	if resp.StatusCode==429{s.flow.State=AuthRateLimited;s.account=""}
	if resp.StatusCode!=200{return resp.StatusCode,nil,nil}
	b,err:=io.ReadAll(io.LimitReader(resp.Body,(4<<20)+1))
	if err!=nil||len(b)>4<<20{return resp.StatusCode,nil,fmt.Errorf("API 応答のサイズ超過または読み取り失敗。")}
	return resp.StatusCode,b,nil
}

func encodeCredential(v string)string{return strings.ReplaceAll(url.QueryEscape(v),"+","%20")}

// 最初に既存のメモリ上のセッションを確認する。
func(s *Session) Check(ctx context.Context)error{return s.current(ctx,"","")}

// 本人がローカルで入力した認証情報だけを一度送信する。
func(s *Session) Login(ctx context.Context,user,password string)error{
	if s.flow.State!=AuthRequired{return fmt.Errorf("ログイン可能な未認証状態ではありません。")}
	if user==""||password==""{return fmt.Errorf("ユーザー名またはパスワードが空です。")}
	return s.current(ctx,user,password)
}

func(s *Session) current(ctx context.Context,user,password string)error{
	before:=s.account
	status,b,err:=s.request(ctx,http.MethodGet,"/auth/user",nil,user,password)
	if err!=nil{s.account="";return err}
	if err:=s.flow.ObserveCurrentUser(status,b);err!=nil{s.account="";return err}
	if s.flow.State!=AuthAuthenticated{s.account="";return nil}
	var v struct{ID string `json:"id"`}
	if json.Unmarshal(b,&v)!=nil||!userIDPattern.MatchString(v.ID){s.account="";s.flow.State=AuthFailed;return fmt.Errorf("アカウント ID が不正です。")}
	if before!=""&&before!=v.ID{s.account="";s.flow.State=AuthFailed;return fmt.Errorf("セッションのアカウントが変化しました。")}
	s.account=v.ID
	return nil
}

// TOTP は先頭のゼロを含めた6桁の半角数字だけを許可する。
func ValidTOTP(code string)bool{
	if len(code)!=6{return false}
	for i:=0;i<len(code);i++{if code[i]<'0'||code[i]>'9'{return false}}
	return true
}

// TOTP のみ送信し、成功後に現在利用者を再確認する。
func(s *Session) Verify(ctx context.Context,method,code string)error{
	if s.flow.State!=AuthTwoFactor{return fmt.Errorf("二段階認証の入力を受け付けられない状態です。")}
	if method!="totp"{return fmt.Errorf("二段階認証は TOTP のみ対応しています。")}
	if !ValidTOTP(code){return fmt.Errorf("TOTP コードは6桁の半角数字で入力してください。")}
	allowed:=false
	for _,m:=range s.flow.Methods{if m=="totp"{allowed=true;break}}
	if !allowed{return fmt.Errorf("TOTP 認証が提示されていません。")}
	b,err:=json.Marshal(map[string]string{"code":code})
	if err!=nil{return fmt.Errorf("認証コードをエンコードできませんでした。")}
	status,response,err:=s.request(ctx,http.MethodPost,"/auth/twofactorauth/totp/verify",b,"","")
	if err!=nil{return err}
	// 429 は request 内で状態更新済み。
	if status==429{return HTTPError{status}}
	if err:=s.flow.ObserveVerification(method,status,response);err!=nil{return err}
	return s.Check(ctx)
}

// 自分のセッションの終了だけを行い、メモリ上の Cookie を破棄する。
func(s *Session) Logout(ctx context.Context)error{
	defer s.Close()
	if s.flow.State!=AuthAuthenticated{return nil}
	status,_,err:=s.request(ctx,http.MethodPut,"/logout",nil,"","")
	if err!=nil{return err}
	if status!=200&&status!=204{return HTTPError{status}}
	return nil
}

func(s *Session) Close(){
	s.client.CloseIdleConnections()
	jar,_:=cookiejar.New(nil)
	s.client.Jar=jar
	s.account=""
	s.flow.Reset()
}
