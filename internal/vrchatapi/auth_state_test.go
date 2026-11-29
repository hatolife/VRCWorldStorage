package vrchatapi

import (
	"testing"
)

func TestAuthFlow(t *testing.T){
	for _,method:=range []string{"totp"}{
		t.Run(method,func(t *testing.T){
			var f AuthFlow
			if err:=f.ObserveCurrentUser(401,nil);err!=nil||f.State!=AuthRequired{t.Fatal(f,err)}
			if err:=f.ObserveCurrentUser(200,[]byte("{\"requiresTwoFactorAuth\":[\""+method+"\"]}"));err!=nil||f.State!=AuthTwoFactor||len(f.Methods)!=1||f.Methods[0]!=method{t.Fatal(f,err)}
			if err:=f.ObserveVerification("unsupported",200,[]byte("{\"verified\":true}"));err==nil||f.State!=AuthTwoFactor{t.Fatal("unoffered method accepted")}
			if err:=f.ObserveVerification(method,200,[]byte("{\"verified\":false}"));err==nil||f.State!=AuthTwoFactor{t.Fatal("unverified response accepted")}
			if err:=f.ObserveVerification(method,200,[]byte("{\"verified\":true}"));err!=nil||f.State!=AuthConfirm{t.Fatal(f,err)}
			if err:=f.ObserveCurrentUser(200,[]byte("{\"id\":\"usr_00000000-0000-0000-0000-000000000001\"}"));err!=nil||f.State!=AuthAuthenticated{t.Fatal(f,err)}
			if err:=f.ObserveCurrentUser(401,nil);err!=nil||f.State!=AuthRequired{t.Fatal("expiration not detected")}
			f.Reset()
			if f.State!=AuthUnknown||len(f.Methods)!=0{t.Fatal(f)}
		})
	}
}

func TestAuthInvalidResponses(t *testing.T){
	for _,body:=range []string{"","null","{}","{\"id\":\"wrong\"}","{\"requiresTwoFactorAuth\":[\"unknown\"]}","{\"requiresTwoFactorAuth\":true}"}{
		var f AuthFlow
		if err:=f.ObserveCurrentUser(200,[]byte(body));err==nil||f.State!=AuthFailed{t.Fatal("invalid response accepted",f)}
	}
	for _,tc:=range []struct{status int;state AuthState}{{403,AuthDenied},{429,AuthRateLimited},{302,AuthFailed},{503,AuthFailed}}{
		var f AuthFlow
		if err:=f.ObserveCurrentUser(tc.status,nil);err==nil||f.State!=tc.state{t.Fatal(tc,f,err)}
	}
	var f AuthFlow
	if err:=f.ObserveVerification("totp",200,[]byte("{\"verified\":true}"));err==nil{t.Fatal("verification without challenge")}
	if err:=f.ObserveCurrentUser(200,[]byte("{\"requiresTwoFactorAuth\":[\"totp\",\"emailOtp\",\"totp\",\"unknown\"]}"));err!=nil||len(f.Methods)!=1||f.Methods[0]!="totp"{t.Fatal(f,err)}
	if err:=f.ObserveVerification("totp",429,nil);err==nil||f.State!=AuthRateLimited||len(f.Methods)!=0{t.Fatal(f,err)}
}

func TestVerificationExpired(t *testing.T){
	var f AuthFlow
	if err:=f.ObserveCurrentUser(200,[]byte(`{"requiresTwoFactorAuth":["totp"]}`));err!=nil{t.Fatal(err)}
	if err:=f.ObserveVerification("totp",401,nil);err==nil||f.State!=AuthRequired||len(f.Methods)!=0{t.Fatal(f,err)}
}


func TestTOTPOnly(t *testing.T){
	for _,body:=range []string{
		`{"requiresTwoFactorAuth":["otp"]}`,
		`{"requiresTwoFactorAuth":["emailOtp"]}`,
		`{"requiresTwoFactorAuth":["emailOtp","otp"]}`,
	}{
		var f AuthFlow
		if err:=f.ObserveCurrentUser(200,[]byte(body));err==nil||f.State!=AuthFailed||len(f.Methods)!=0{t.Fatal("non-TOTP challenge accepted")}
	}
	var f AuthFlow
	if err:=f.ObserveCurrentUser(200,[]byte(`{"requiresTwoFactorAuth":["otp","emailOtp","totp"]}`));err!=nil||len(f.Methods)!=1||f.Methods[0]!="totp"{t.Fatal(f,err)}
	for _,method:=range []string{"otp","emailOtp"}{
		if err:=f.ObserveVerification(method,200,[]byte(`{"verified":true}`));err==nil||f.State!=AuthTwoFactor{t.Fatal("non-TOTP verification accepted")}
	}
}
