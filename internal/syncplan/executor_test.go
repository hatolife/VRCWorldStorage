package syncplan

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/hatolife/VRCWorldStorage/internal/remote"
)

func TestExecutionRecovery(t *testing.T){
	ctx:=context.Background()
	s:=sample(2)
	d:=map[string]string{id(0):s.Groups[1].Key(),id(1):s.Groups[0].Key()}
	m:=&remote.Mock{State:s,Worlds:map[string]remote.World{id(0):{ID:id(0)},id(1):{ID:id(1)}}}
	server:=httptest.NewServer(m)
	defer server.Close()
	c,err:=remote.NewHTTP(server.URL)
	if err!=nil{t.Fatal(err)}
	p,err:=Build(s,s,d,map[string]bool{id(0):true,id(1):true})
	if err!=nil{t.Fatal(err)}
	e:=Executor{Client:c,Path:filepath.Join(t.TempDir(),"journal.json")}
	// 解除が成立した後に応答を失い、次の追加が失敗する。
	m.AfterMutation=func()bool{return true}
	m.Fault=func(method,path string)int{if method=="POST"{return 503};return 0}
	_,err=e.Start(ctx,p,true)
	if err==nil{t.Fatal("injected failure ignored")}
	j,_,err:=readJournal(e.Path)
	if err!=nil||!j.Pending||j.Complete||j.Next==0{t.Fatal(j,err)}
	m.Fault=nil
	m.AfterMutation=nil
	j,err=e.Resume(ctx)
	if err!=nil||!j.Complete||!reflect.DeepEqual(remote.Membership(j.Expected),d){t.Fatal(j,err)}
	j,err=e.Recover(ctx)
	if err!=nil||!j.Complete||!j.Recovering||!reflect.DeepEqual(remote.Membership(j.Expected),remote.Membership(s)){t.Fatal(j,err)}
}

func TestJournalConflict(t *testing.T){
	ctx:=context.Background()
	s:=sample(1)
	m:=&remote.Mock{State:s,Worlds:map[string]remote.World{id(0):{ID:id(0)}}}
	server:=httptest.NewServer(m)
	defer server.Close()
	c,err:=remote.NewHTTP(server.URL)
	if err!=nil{t.Fatal(err)}
	p,err:=Build(s,s,map[string]string{},map[string]bool{id(0):true})
	if err!=nil{t.Fatal(err)}
	e:=Executor{Client:c,Path:filepath.Join(t.TempDir(),"journal.json")}
	if _,err:=e.Start(ctx,p,false);err==nil{t.Fatal("large deletion not guarded")}
	m.Fault=func(method,path string)int{if method=="DELETE"{return 429};return 0}
	if _,err:=e.Start(ctx,p,true);err==nil{t.Fatal("429 ignored")}
	m.Fault=nil
	m.State.Account="usr_00000000-0000-0000-0000-000000000002"
	if _,err:=e.Resume(ctx);err==nil{t.Fatal("account change ignored")}
}


// 通信中断で結果を確認できなかった操作は、再起動後の照合から再開する。
func TestUncertainMutationAfterCancellation(t *testing.T){
	ctx,cancel:=context.WithCancel(context.Background())
	defer cancel()
	s:=sample(2)
	d:=map[string]string{id(0):s.Groups[1].Key(),id(1):s.Groups[0].Key()}
	m:=&remote.Mock{State:s,Worlds:map[string]remote.World{id(0):{ID:id(0)},id(1):{ID:id(1)}}}
	server:=httptest.NewServer(m)
	defer server.Close()
	c,err:=remote.NewHTTP(server.URL)
	if err!=nil{t.Fatal(err)}
	p,err:=Build(s,s,d,map[string]bool{id(0):true,id(1):true})
	if err!=nil{t.Fatal(err)}
	path:=filepath.Join(t.TempDir(),"journal.json")
	e:=Executor{Client:c,Path:path}
	m.AfterMutation=func()bool{cancel();return true}
	if _,err:=e.Start(ctx,p,false);err==nil{t.Fatal("cancellation not detected")}
	j,_,err:=readJournal(path)
	if err!=nil||!j.Pending||j.Next!=0||j.Complete{t.Fatal(j,err)}
	// 新しい実行コンテキストを使用する。既に成立した削除は再送しない。
	m.AfterMutation=nil
	e=Executor{Client:c,Path:path}
	j,err=e.Resume(context.Background())
	if err!=nil||!j.Complete||!reflect.DeepEqual(remote.Membership(j.Expected),d){t.Fatal(j,err)}
}

func TestRateLimitStopsAllRequests(t *testing.T){
	ctx:=context.Background()
	s:=sample(1)
	m:=&remote.Mock{State:s,Worlds:map[string]remote.World{id(0):{ID:id(0)}}}
	server:=httptest.NewServer(m)
	defer server.Close()
	c,err:=remote.NewHTTP(server.URL)
	if err!=nil{t.Fatal(err)}
	p,err:=Build(s,s,map[string]string{},map[string]bool{id(0):true})
	if err!=nil{t.Fatal(err)}
	e:=Executor{Client:c,Path:filepath.Join(t.TempDir(),"journal.json")}
	limited,after:=false,0
	m.Fault=func(method,path string)int{
		if limited{after++;return 429}
		if method=="DELETE"{limited=true;return 429}
		return 0
	}
	if _,err:=e.Start(ctx,p,true);err==nil{t.Fatal("rate limit not detected")}
	if !limited||after!=0{t.Fatalf("requests after 429: %d",after)}
	j,_,err:=readJournal(e.Path)
	if err!=nil||!j.Pending||j.Complete{t.Fatal(j,err)}
}
