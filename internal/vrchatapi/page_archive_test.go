package vrchatapi

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const fixturePageWorld="wrld_00000000-0000-0000-0000-000000000001"

func TestFixturePageArchive(t *testing.T){
	root:=t.TempDir()
	ctx:=context.Background()
	at:=time.Now().UTC()
	body:=[]byte("<!doctype html>\n<html><title>合成ページ</title></html>\n")
	dir,err:=saveFixturePage(ctx,root,fixturePageWorld,"first",at,true,body)
	if err!=nil{t.Fatal(err)}
	want:=filepath.Join(root,"data","raw","vrchat-mock-pages",fixturePageWorld,"first")
	if dir!=want{t.Fatalf("unexpected path: %s",dir)}
	m,err:=verifyFixturePage(dir)
	if err!=nil||m.WorldID!=fixturePageWorld||m.SnapshotID!="first"||!m.AcquiredAt.Equal(at)||m.Kind!="initial-html"||m.Source!="mock"||!m.Complete{t.Fatalf("invalid record: %+v %v",m,err)}
	b,err:=os.ReadFile(filepath.Join(dir,"page.html.txt"))
	if err!=nil||!bytes.Equal(b,body){t.Fatal("original bytes changed",err)}
	if _,err:=saveFixturePage(ctx,root,fixturePageWorld,"first",at,true,[]byte("changed"));err==nil{t.Fatal("overwrote original")}
	b,err=os.ReadFile(filepath.Join(dir,"page.html.txt"))
	if err!=nil||!bytes.Equal(b,body){t.Fatal("original not preserved",err)}
	if err:=os.WriteFile(filepath.Join(dir,"page.html.txt"),[]byte("corrupt"),0600);err!=nil{t.Fatal(err)}
	if _,err:=verifyFixturePage(dir);err==nil{t.Fatal("accepted corrupted page")}
}

func TestFixturePageArchiveRejectsInvalidInput(t *testing.T){
	root:=t.TempDir()
	ctx:=context.Background()
	at:=time.Now()
	body:=[]byte("<html>fixture</html>")
	for _,tc:=range []struct{world,id string;complete bool;data []byte}{
		{"../bad","valid",true,body},
		{fixturePageWorld,"../bad",true,body},
		{fixturePageWorld,"CON",true,body},
		{fixturePageWorld,"incomplete",false,body},
		{fixturePageWorld,"empty",true,nil},
		{fixturePageWorld,"invalid-utf8",true,[]byte{0xff}},
		{fixturePageWorld,"nul",true,[]byte{0}},
		{fixturePageWorld,"oversized",true,bytes.Repeat([]byte("x"),pageMaxBytes+1)},
	}{
		if _,err:=saveFixturePage(ctx,root,tc.world,tc.id,at,tc.complete,tc.data);err==nil{t.Fatalf("accepted invalid input: %s",tc.id)}
	}
	cancelled,cancel:=context.WithCancel(ctx)
	cancel()
	if _,err:=saveFixturePage(cancelled,root,fixturePageWorld,"cancelled",at,true,body);err==nil{t.Fatal("accepted cancelled operation")}
	if _,err:=os.Stat(filepath.Join(root,"data"));!os.IsNotExist(err){t.Fatal("invalid request created storage",err)}
}

func TestFixturePageArchiveConcurrent(t *testing.T){
	root:=t.TempDir()
	body:=[]byte("<html>fixture</html>")
	at:=time.Now()
	done:=make(chan error,8)
	for i:=0;i<8;i++{go func(){_,err:=saveFixturePage(context.Background(),root,fixturePageWorld,"same",at,true,body);done<-err}()}
	ok:=0
	for i:=0;i<8;i++{if <-done==nil{ok++}}
	if ok!=1{t.Fatalf("successful saves: %d",ok)}
	dir:=filepath.Join(root,"data","raw","vrchat-mock-pages",fixturePageWorld,"same")
	if _,err:=verifyFixturePage(dir);err!=nil{t.Fatal(err)}
	if err:=os.WriteFile(filepath.Join(dir,"extra.txt"),[]byte("extra"),0600);err!=nil{t.Fatal(err)}
	if _,err:=verifyFixturePage(dir);err==nil{t.Fatal("accepted unexpected file")}
}
