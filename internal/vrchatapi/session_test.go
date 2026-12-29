package vrchatapi

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"github.com/hatolife/VRCWorldStorage/internal/raw"
)

func TestSessionReadFavorites(t *testing.T){
	const account="usr_00000000-0000-0000-0000-000000000001"
	const world="wrld_00000000-0000-0000-0000-000000000001"
	authenticated:=false
	calls:=0
	transport:=transportFunc(func(r *http.Request)(*http.Response,error){
		calls++
		if r.URL.Scheme!="https"||r.URL.Host!="api.vrchat.cloud"||r.Header.Get("User-Agent")!=userAgent{t.Fatal("unexpected endpoint")}
		h:=make(http.Header)
		status:=200
		body:="{}"
		switch r.URL.Path{
		case "/api/1/auth/user":
			if u,p,ok:=r.BasicAuth();ok{
				if u!="synthetic%2Buser"||p!="synthetic%3Apass"{t.Fatal("wrong basic encoding")}
				h.Add("Set-Cookie","auth=synthetic; Path=/; Secure")
				body="{\"requiresTwoFactorAuth\":[\"otp\",\"totp\"]}"
			}else if authenticated{body=fmt.Sprintf("{\"id\":%q}",account)}else{status=401}
		case "/api/1/auth/twofactorauth/totp/verify":
			if r.Method!="POST"||r.Header.Get("Cookie")!="auth=synthetic"||r.Header.Get("Authorization")!=""{t.Fatal("missing session")}
			b,_:=io.ReadAll(r.Body)
			if string(b)!="{\"code\":\"123456\"}"{t.Fatal("wrong synthetic code")}
			authenticated=true
			body="{\"verified\":true}"
		case "/api/1/auth/user/favoritelimits":
			body="{\"maxFavoriteGroups\":{\"world\":1,\"vrcPlusWorld\":0},\"maxFavoritesPerGroup\":{\"world\":100}}"
		case "/api/1/favorite/groups":
			if r.URL.Query().Get("type")=="world"{body=fmt.Sprintf("[{\"name\":\"worlds1\",\"displayName\":\"探検\",\"type\":\"world\",\"ownerId\":%q}]",account)}else{body="[]"}
		case "/api/1/favorites":
			if r.URL.Query().Get("type")=="world"{body=fmt.Sprintf("[{\"id\":\"fvrt_00000000-0000-0000-0000-000000000001\",\"favoriteId\":%q,\"type\":\"world\",\"tags\":[\"worlds1\"]}]",world)}else{body="[]"}
		case "/api/1/worlds/"+world:
			body=fmt.Sprintf("{\"id\":%q,\"name\":\"Synthetic World\",\"releaseStatus\":\"public\",\"version\":1,\"tags\":[\"author_tag_night\",\"author_tag_sky\"]}",world)
		case "/api/1/logout":
			if r.Method!="PUT"{t.Fatal("wrong logout method")}
			authenticated=false
		default:t.Fatal("unexpected path")
		}
		if !strings.HasSuffix(r.URL.Path,"/auth/user")&&r.Header.Get("Authorization")!=""{t.Fatal("basic auth forwarded")}
		return &http.Response{StatusCode:status,Header:h,Body:io.NopCloser(strings.NewReader(body))},nil
	})
	s:=newSession(transport,0)
	ctx:=context.Background()
	if err:=s.Check(ctx);err!=nil||s.State()!=AuthRequired{t.Fatal(s.State(),err)}
	if err:=s.Login(ctx,"synthetic+user","synthetic:pass");err!=nil||s.State()!=AuthTwoFactor{t.Fatal(s.State(),err)}
	before:=calls
	for _,method:=range []string{"otp","emailOtp"}{
		if err:=s.Verify(ctx,method,"123456");err==nil||calls!=before{t.Fatal("unsupported method sent a request")}
	}
	for _,code:=range []string{"","12345","1234567","abcdef","１２３４５６"}{
		if err:=s.Verify(ctx,"totp",code);err==nil||calls!=before{t.Fatal("invalid TOTP sent a request")}
	}
	if err:=s.Verify(ctx,"totp","123456");err!=nil||s.State()!=AuthAuthenticated{t.Fatal(s.State(),err)}
	snap,err:=s.CaptureFavorites(ctx)
	if err!=nil||!snap.State.Complete||len(snap.State.Favorites)!=1||snap.State.Favorites[0].World!=world||len(snap.Worlds)!=1||snap.Worlds[world].Name==nil||*snap.Worlds[world].Name!="Synthetic World"{t.Fatal(snap,err)}
	path,err:=SaveSnapshot(t.TempDir(),"test",snap)
	if err!=nil{t.Fatal(err)}
	m,p,err:=raw.Load(path)
	if err!=nil{t.Fatal(err)}
	got,err:=DecodeSnapshot(m,p)
	if err!=nil||len(got.Worlds)!=1{t.Fatal(got,err)}
	if got.GroupNames["world:worlds1"]!="探検"||got.Worlds[world].Tags==nil||len(*got.Worlds[world].Tags)!=2{t.Fatal("group display name or world tags lost")}
	if err:=s.Logout(ctx);err!=nil||s.State()!=AuthUnknown{t.Fatal(s.State(),err)}
	if calls!=17{t.Fatal("unexpected request count",calls)}
}
