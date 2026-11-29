package vrchatapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/hatolife/VRCWorldStorage/internal/remote"
)

func TestSyncClientMutation(t *testing.T){
	const account="usr_00000000-0000-0000-0000-000000000001"
	const id="wrld_00000000-0000-0000-0000-000000000001"
	const fid="fvrt_00000000-0000-0000-0000-000000000001"
	state:=remote.State{Account:account,Complete:true,Groups:[]remote.Group{{Type:"world",Name:"worlds1",Capacity:1}},Favorites:[]remote.Favorite{}}
	calls:=0
	responseCode:=200
	transport:=transportFunc(func(req *http.Request)(*http.Response,error){
		calls++
		if req.URL.Host!="api.vrchat.cloud"||req.Header.Get("Authorization")!=""{t.Fatal("unexpected request")}
		switch req.Method{
		case "POST":
			if req.URL.Path!="/api/1/favorites"{t.Fatal(req.URL.Path)}
			var v apiFavorite
			if err:=json.NewDecoder(req.Body).Decode(&v);err!=nil||v.FavoriteID!=id||v.Type!="world"||len(v.Tags)!=1||v.Tags[0]!="worlds1"{t.Fatal("invalid payload",err)}
		case "DELETE":
			if req.URL.Path!="/api/1/favorites/"+fid{t.Fatal(req.URL.Path)}
		default:t.Fatal(req.Method)
		}
		body:=fmt.Sprintf("{\"id\":%q,\"favoriteId\":%q,\"type\":\"world\",\"tags\":[\"worlds1\"]}",fid,id)
		return &http.Response{StatusCode:responseCode,Header:make(http.Header),Body:io.NopCloser(strings.NewReader(body))},nil
	})
	s:=newSession(transport,0)
	s.account=account
	s.flow.State=AuthAuthenticated
	ctx:=context.Background()
	c,err:=NewSyncClient(s,account,false)
	if err!=nil{t.Fatal(err)}
	c.last=state
	if _,err:=c.Add(ctx,id,"world:worlds1");err==nil||calls!=0{t.Fatal("unapproved add")}
	c,err=NewSyncClient(s,account,true)
	if err!=nil{t.Fatal(err)}
	if _,err:=c.Add(ctx,id,"world:worlds1");err==nil||calls!=0{t.Fatal("unverified add")}
	c.last=state
	f,err:=c.Add(ctx,id,"world:worlds1")
	if err!=nil||f.ID!=fid||calls!=1{t.Fatal(f,err,calls)}
	if err:=c.Delete(ctx,fid);err==nil||calls!=1{t.Fatal("missing read after mutation")}
	state.Favorites=append(state.Favorites,f)
	c.last=state
	if err:=c.Delete(ctx,fid);err!=nil||calls!=2{t.Fatal(err,calls)}
	c.last=state
	responseCode=429
	if err:=c.Delete(ctx,fid);err==nil||s.State()!=AuthRateLimited||calls!=3{t.Fatal(err,s.State(),calls)}
	if err:=c.Delete(ctx,fid);err==nil||calls!=3{t.Fatal("unexpected retry")}
}
