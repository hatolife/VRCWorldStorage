package vrchatapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
)

type AuthState string

const (
	AuthUnknown AuthState = "unknown"
	AuthRequired AuthState = "authentication_required"
	AuthTwoFactor AuthState = "two_factor_required"
	AuthConfirm AuthState = "confirmation_required"
	AuthAuthenticated AuthState = "authenticated"
	AuthDenied AuthState = "denied"
	AuthRateLimited AuthState = "rate_limited"
	AuthFailed AuthState = "failed"
)

type AuthFlow struct {
	State AuthState
	Methods []string
}

var userIDPattern=regexp.MustCompile("^usr_[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")

// 認証応答を状態に変換する。利用者情報・認証情報は保持しない。
func (f *AuthFlow) ObserveCurrentUser(status int,body []byte) error {
	f.Methods=nil
	if status!=http.StatusOK{return f.observeStatus(status)}
	f.State=AuthFailed
	var response struct{
		ID string `json:"id"`
		Requires []string `json:"requiresTwoFactorAuth"`
	}
	if len(body)>2<<20||json.Unmarshal(body,&response)!=nil{return fmt.Errorf("invalid authentication response")}
	if len(response.Requires)>0{
		for _,method:=range response.Requires{
			if method!="totp"&&method!="emailOtp"&&method!="otp"{continue}
			found:=false
			for _,known:=range f.Methods{if known==method{found=true;break}}
			if !found{f.Methods=append(f.Methods,method)}
		}
		if len(f.Methods)==0{return fmt.Errorf("unsupported two-factor method")}
		f.State=AuthTwoFactor
		return nil
	}
	if !userIDPattern.MatchString(response.ID){return fmt.Errorf("missing valid current user identity")}
	f.State=AuthAuthenticated
	return nil
}

// 二段階認証の成功だけでログイン済みとみなさず、利用者状態の再確認を要求する。
func (f *AuthFlow) ObserveVerification(method string,status int,body []byte) error{
	if f.State!=AuthTwoFactor{return fmt.Errorf("two-factor authentication is not pending")}
	allowed:=false
	for _,v:=range f.Methods{if v==method{allowed=true;break}}
	if !allowed{return fmt.Errorf("two-factor method was not offered")}
	if status!=http.StatusOK{
		f.Methods=nil
		if err:=f.observeStatus(status);err!=nil{return err}
		return fmt.Errorf("two-factor session expired")
	}
	var response struct{Verified bool `json:"verified"`}
	if len(body)>2<<20||json.Unmarshal(body,&response)!=nil{f.State=AuthFailed;f.Methods=nil;return fmt.Errorf("invalid two-factor response")}
	if !response.Verified{return fmt.Errorf("two-factor verification unsuccessful")}
	f.State=AuthConfirm
	f.Methods=nil
	return nil
}

// 認証・制限エラーの再送判断を状態として分離する。
func (f *AuthFlow) observeStatus(status int) error{
	switch status{
	case http.StatusUnauthorized:f.State=AuthRequired;return nil
	case http.StatusForbidden:f.State=AuthDenied
	case http.StatusTooManyRequests:f.State=AuthRateLimited
	default:f.State=AuthFailed
	}
	return fmt.Errorf("authentication HTTP %d",status)
}

// ログアウト後は保持していた認証状態を破棄する。
func (f *AuthFlow) Reset(){f.State=AuthUnknown;f.Methods=nil}
