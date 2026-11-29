package remote

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/hatolife/VRCWorldStorage/internal/raw"
)

func TestCaptureIncomplete(t *testing.T){
	id:="wrld_00000000-0000-0000-0000-000000000001"
	m:=&Mock{State:State{Account:"usr_00000000-0000-0000-0000-000000000001",Complete:true,Groups:[]Group{{"world","worlds1",1}},Favorites:[]Favorite{{"fvrt_00000000-0000-0000-0000-000000000001",id,"world:worlds1"}}},Worlds:map[string]World{}}
	s:=httptest.NewServer(m)
	defer s.Close()
	c,err:=NewHTTP(s.URL)
	if err!=nil{t.Fatal(err)}
	root:=t.TempDir()
	p,err:=Capture(context.Background(),c,root,"missing")
	if err!=nil{t.Fatal(err)}
	manifest,data,err:=raw.Load(p)
	if err!=nil{t.Fatal(err)}
	snap,err:=DecodeSnapshot(manifest,data)
	if err!=nil||len(snap.Unavailable)!=1{t.Fatalf("%+v %v",snap,err)}
	m.Fault=func(method,path string)int{return 429}
	if _,err:=Capture(context.Background(),c,root,"failed");err==nil{t.Fatal("429 accepted")}
}
