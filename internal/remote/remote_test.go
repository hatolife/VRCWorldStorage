package remote

import (
	"context"
	"fmt"
	"net/http/httptest"
	"testing"
)

func TestMock800(t *testing.T){
	s:=State{Account:"usr_00000000-0000-0000-0000-000000000001",Complete:true,Groups:[]Group{},Favorites:[]Favorite{}}
	for g:=0;g<8;g++{
		typ:="world"
		if g>=4{typ="vrcPlusWorld"}
		group:=Group{typ,fmt.Sprintf("g%d",g),100}
		s.Groups=append(s.Groups,group)
		for i:=0;i<100;i++{
			n:=g*100+i
			s.Favorites=append(s.Favorites,Favorite{fmt.Sprintf("fvrt_00000000-0000-0000-0000-%012x",n),fmt.Sprintf("wrld_00000000-0000-0000-0000-%012x",n),group.Key()})
		}
	}
	m:=&Mock{State:s}
	server:=httptest.NewServer(m)
	defer server.Close()
	c,err:=NewHTTP(server.URL)
	if err!=nil{t.Fatal(err)}
	r,err:=c.Read(context.Background())
	if err!=nil||!r.Complete||len(r.Favorites)!=800{t.Fatal(len(r.Favorites),err)}
	m.Fault=func(method,path string)int{if path=="/mock/favorites"{return 429};return 0}
	r,err=c.Read(context.Background())
	if err==nil||r.Complete{t.Fatal("partial data accepted")}
	m.Fault=func(method,path string)int{return 401}
	if r,err=c.Read(context.Background());err==nil||r.Complete{t.Fatal("authentication failure accepted")}
}

func TestExternalEndpointRejected(t *testing.T){
	for _,u:=range []string{"https://api.vrchat.cloud","http://localhost:80","http://127.0.0.1:80/path","http://192.0.2.1:8080"}{if _,err:=NewHTTP(u);err==nil{t.Fatal(u)}}
}
