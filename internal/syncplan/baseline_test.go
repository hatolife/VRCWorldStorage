package syncplan

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/hatolife/VRCWorldStorage/internal/remote"
)

func TestBaselineVerifiedOnly(t *testing.T){
	ctx:=context.Background()
	s:=sample(1)
	m:=&remote.Mock{State:s}
	server:=httptest.NewServer(m)
	defer server.Close()
	c,err:=remote.NewHTTP(server.URL)
	if err!=nil{t.Fatal(err)}
	p:=filepath.Join(t.TempDir(),"baseline.json")
	if err:=SaveVerifiedBaseline(ctx,c,p,s);err!=nil{t.Fatal(err)}
	before,err:=os.ReadFile(p)
	if err!=nil{t.Fatal(err)}
	other:=remote.Normalize(s)
	other.Favorites=[]remote.Favorite{}
	if err:=SaveVerifiedBaseline(ctx,c,p,other);err==nil{t.Fatal("unverified state accepted")}
	after,err:=os.ReadFile(p)
	if err!=nil||string(before)!=string(after){t.Fatal("baseline changed")}
	got,err:=LoadBaseline(p)
	if err!=nil||!reflect.DeepEqual(got,remote.Normalize(s)){t.Fatal(got,err)}
}
