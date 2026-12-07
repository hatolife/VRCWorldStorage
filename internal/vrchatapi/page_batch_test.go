package vrchatapi

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestFixturePageBatchResume(t *testing.T){
	root:=t.TempDir()
	worlds:=[]string{fixturePageWorld,"wrld_00000000-0000-0000-0000-000000000002","wrld_00000000-0000-0000-0000-000000000003"}
	calls:=[]string{}
	ctx,cancel:=context.WithCancel(context.Background())
	defer cancel()
	fetch:=func(ctx context.Context,world string)(map[string][]byte,error){
		calls=append(calls,world)
		if world==worlds[1]{cancel();return nil,ctx.Err()}
		return fixturePagePayload(t,world,[]byte("<html>fixture</html>")),nil
	}
	r,err:=runFixturePageBatch(ctx,root,"batch",worlds,fetch)
	if !errors.Is(err,context.Canceled)||r.Saved!=1||r.Reused!=0||!reflect.DeepEqual(calls,worlds[:2]){t.Fatal(r,err,calls)}
	first:=filepath.Join(root,"data","raw","vrchat-mock-pages",worlds[0],"batch")
	before,err:=os.ReadFile(filepath.Join(first,"manifest.json"))
	if err!=nil{t.Fatal(err)}
	calls=nil
	fetch=func(ctx context.Context,world string)(map[string][]byte,error){
		calls=append(calls,world)
		return fixturePagePayload(t,world,[]byte("<html>fixture</html>")),nil
	}
	r,err=runFixturePageBatch(context.Background(),root,"batch",worlds,fetch)
	if err!=nil||r.Saved!=2||r.Reused!=1||!reflect.DeepEqual(calls,worlds[1:]){t.Fatal(r,err,calls)}
	after,err:=os.ReadFile(filepath.Join(first,"manifest.json"))
	if err!=nil||string(before)!=string(after){t.Fatal("existing manifest changed",err)}
	calls=nil
	r,err=runFixturePageBatch(context.Background(),root,"batch",worlds,fetch)
	if err!=nil||r.Saved!=0||r.Reused!=3||len(calls)!=0{t.Fatal(r,err,calls)}
	if err:=os.WriteFile(filepath.Join(first,"detail.json"),[]byte("{}"),0600);err!=nil{t.Fatal(err)}
	r,err=runFixturePageBatch(context.Background(),root,"batch",worlds,fetch)
	if err==nil||r.Saved!=0||r.Reused!=0||len(calls)!=0{t.Fatal("corruption did not stop batch",r,err,calls)}
}

func TestFixturePageBatchRejectsInvalidPlan(t *testing.T){
	root:=t.TempDir()
	calls:=0
	fetch:=func(ctx context.Context,world string)(map[string][]byte,error){calls++;return nil,errors.New("unexpected fetch")}
	for _,worlds:=range [][]string{{fixturePageWorld,fixturePageWorld},{fixturePageWorld,"../bad"}}{
		if _,err:=runFixturePageBatch(context.Background(),root,"batch",worlds,fetch);err==nil{t.Fatal("invalid plan accepted")}
	}
	if _,err:=runFixturePageBatch(context.Background(),root,"../bad",[]string{fixturePageWorld},fetch);err==nil{t.Fatal("invalid batch ID accepted")}
	if calls!=0{t.Fatal("fetch before validating whole plan")}
	if _,err:=os.Stat(filepath.Join(root,"data"));!os.IsNotExist(err){t.Fatal("invalid plan modified storage",err)}
}
