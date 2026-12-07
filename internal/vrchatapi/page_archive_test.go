package vrchatapi

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const fixturePageWorld="wrld_00000000-0000-0000-0000-000000000001"

func fixturePagePayload(t *testing.T,world string,body []byte)map[string][]byte{
	t.Helper()
	var b bytes.Buffer
	if err:=png.Encode(&b,image.NewRGBA(image.Rect(0,0,2,2)));err!=nil{t.Fatal(err)}
	detail,err:=json.Marshal(map[string]string{"id":world,"name":"合成ページ"})
	if err!=nil{t.Fatal(err)}
	return map[string][]byte{"page.html.txt":body,"detail.json":detail,"thumbnail.png":b.Bytes()}
}

func TestFixturePageArchive(t *testing.T){
	root:=t.TempDir()
	ctx:=context.Background()
	at:=time.Now().UTC()
	body:=[]byte("<!doctype html>\n<html><title>合成ページ</title></html>\n")
	dir,err:=saveFixturePage(ctx,root,fixturePageWorld,"first",at,true,fixturePagePayload(t,fixturePageWorld,body))
	if err!=nil{t.Fatal(err)}
	want:=filepath.Join(root,"data","raw","vrchat-mock-pages",fixturePageWorld,"first")
	if dir!=want{t.Fatalf("unexpected path: %s",dir)}
	m,err:=verifyFixturePage(dir)
	if err!=nil||m.WorldID!=fixturePageWorld||m.SnapshotID!="first"||!m.AcquiredAt.Equal(at)||m.Kind!="initial-html-bundle"||m.Source!="mock"||!m.Complete{t.Fatalf("invalid record: %+v %v",m,err)}
	b,err:=os.ReadFile(filepath.Join(dir,"page.html.txt"))
	if err!=nil||!bytes.Equal(b,body){t.Fatal("original bytes changed",err)}
	if _,err:=saveFixturePage(ctx,root,fixturePageWorld,"first",at,true,fixturePagePayload(t,fixturePageWorld,[]byte("changed")));err==nil{t.Fatal("overwrote original")}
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
		if _,err:=saveFixturePage(ctx,root,tc.world,tc.id,at,tc.complete,fixturePagePayload(t,tc.world,tc.data));err==nil{t.Fatalf("accepted invalid input: %s",tc.id)}
	}
	cancelled,cancel:=context.WithCancel(ctx)
	cancel()
	if _,err:=saveFixturePage(cancelled,root,fixturePageWorld,"cancelled",at,true,fixturePagePayload(t,fixturePageWorld,body));err==nil{t.Fatal("accepted cancelled operation")}
	if _,err:=os.Stat(filepath.Join(root,"data"));!os.IsNotExist(err){t.Fatal("invalid request created storage",err)}
}

func TestFixturePageArchiveConcurrent(t *testing.T){
	root:=t.TempDir()
	body:=[]byte("<html>fixture</html>")
	at:=time.Now()
	done:=make(chan error,8)
	payload:=fixturePagePayload(t,fixturePageWorld,body)
	for i:=0;i<8;i++{go func(){_,err:=saveFixturePage(context.Background(),root,fixturePageWorld,"same",at,true,payload);done<-err}()}
	ok:=0
	for i:=0;i<8;i++{if <-done==nil{ok++}}
	if ok!=1{t.Fatalf("successful saves: %d",ok)}
	dir:=filepath.Join(root,"data","raw","vrchat-mock-pages",fixturePageWorld,"same")
	if _,err:=verifyFixturePage(dir);err!=nil{t.Fatal(err)}
	if err:=os.WriteFile(filepath.Join(dir,"extra.txt"),[]byte("extra"),0600);err!=nil{t.Fatal(err)}
	if _,err:=verifyFixturePage(dir);err==nil{t.Fatal("accepted unexpected file")}
}

func TestFixturePageBundle(t *testing.T){
	root:=t.TempDir()
	at:=time.Now()
	body:=[]byte("<html>fixture</html>")
	for _,format:=range []string{"png","jpeg"}{
		p:=fixturePagePayload(t,fixturePageWorld,body)
		if format=="jpeg"{
			var b bytes.Buffer
			if err:=jpeg.Encode(&b,image.NewRGBA(image.Rect(0,0,2,2)),nil);err!=nil{t.Fatal(err)}
			delete(p,"thumbnail.png")
			p["thumbnail.jpeg"]=b.Bytes()
		}
		dir,err:=saveFixturePage(context.Background(),root,fixturePageWorld,format,at,true,p)
		if err!=nil{t.Fatal(err)}
		m,err:=verifyFixturePage(dir)
		if err!=nil||len(m.Files)!=3{t.Fatal(m,err)}
		for name,want:=range p{
			got,err:=os.ReadFile(filepath.Join(dir,name))
			if err!=nil||!bytes.Equal(got,want){t.Fatal("bytes changed",name,err)}
		}
	}
	for _,tc:=range []struct{name string;change func(map[string][]byte)}{
		{"missing detail",func(p map[string][]byte){delete(p,"detail.json")}},
		{"wrong world",func(p map[string][]byte){p["detail.json"]=[]byte(`{"id":"wrong","name":"fixture"}`)}},
		{"unknown JSON",func(p map[string][]byte){p["detail.json"]=[]byte(`{"id":"`+fixturePageWorld+`","name":"fixture","token":"synthetic"}`)}},
		{"invalid image",func(p map[string][]byte){p["thumbnail.png"]=[]byte("invalid")}},
		{"wrong format",func(p map[string][]byte){p["thumbnail.jpeg"]=p["thumbnail.png"];delete(p,"thumbnail.png")}},
		{"traversal",func(p map[string][]byte){p["../thumbnail.png"]=p["thumbnail.png"];delete(p,"thumbnail.png")}},
	}{
		t.Run(tc.name,func(t *testing.T){
			p:=fixturePagePayload(t,fixturePageWorld,body)
			tc.change(p)
			if _,err:=saveFixturePage(context.Background(),root,fixturePageWorld,"invalid",at,true,p);err==nil{t.Fatal("invalid bundle accepted")}
		})
	}
}
