package vrchatapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"

	"github.com/hatolife/VRCWorldStorage/internal/safepath"
)

type PageCheckResult struct {
	Verified bool
	Root string
	InitialSaved int
	ResumedSaved int
	ResumedReused int
	FinalReused int
	FixtureRequests int
}

// 配布 EXE から合成ページの保存・中断・再利用を独立した領域で確認する。
func CheckPageArchive(ctx context.Context,root string)(PageCheckResult,error){
	var r PageCheckResult
	if err:=ctx.Err();err!=nil{return r,err}
	base:=filepath.Join(root,"data","mock-runs")
	if err:=safepath.EnsureDir(base);err!=nil{return r,err}
	dir,err:=os.MkdirTemp(base,"page-check-")
	if err!=nil{return r,err}
	r.Root=dir
	worlds:=[]string{"wrld_00000000-0000-0000-0000-000000000001","wrld_00000000-0000-0000-0000-000000000002","wrld_00000000-0000-0000-0000-000000000003"}
	var img bytes.Buffer
	if err:=png.Encode(&img,image.NewRGBA(image.Rect(0,0,2,2)));err!=nil{return r,err}
	fetch:=func(ctx context.Context,world string)(map[string][]byte,error){
		r.FixtureRequests++
		if err:=ctx.Err();err!=nil{return nil,err}
		detail,err:=json.Marshal(map[string]string{"id":world,"name":"合成ワールド"})
		if err!=nil{return nil,err}
		return map[string][]byte{"page.html.txt":[]byte("<!doctype html><html><title>Fixture</title></html>"),"detail.json":detail,"thumbnail.png":img.Bytes()},nil
	}
	initial,stop:=context.WithCancel(ctx)
	defer stop()
	first,err:=runFixturePageBatch(initial,dir,"fixture",worlds,func(c context.Context,world string)(map[string][]byte,error){
		if world==worlds[1]{r.FixtureRequests++;stop();return nil,c.Err()}
		return fetch(c,world)
	})
	r.InitialSaved=first.Saved
	if !errors.Is(err,context.Canceled)||first.Saved!=1||first.Reused!=0||r.FixtureRequests!=2{return r,fmt.Errorf("合成ページの中断確認に失敗しました。")}
	manifest:=filepath.Join(dir,"data","raw","vrchat-mock-pages",worlds[0],"fixture","manifest.json")
	before,err:=readPageFile(manifest,16<<10)
	if err!=nil{return r,err}
	resumed,err:=runFixturePageBatch(ctx,dir,"fixture",worlds,fetch)
	r.ResumedSaved,r.ResumedReused=resumed.Saved,resumed.Reused
	if err!=nil{return r,err}
	if resumed.Saved!=2||resumed.Reused!=1||r.FixtureRequests!=4{return r,fmt.Errorf("合成ページの再開確認に失敗しました。")}
	after,err:=readPageFile(manifest,16<<10)
	if err!=nil{return r,err}
	if !bytes.Equal(before,after){return r,fmt.Errorf("再利用した原本が変更されました。")}
	final,err:=runFixturePageBatch(ctx,dir,"fixture",worlds,fetch)
	r.FinalReused=final.Reused
	if err!=nil{return r,err}
	if final.Saved!=0||final.Reused!=3||r.FixtureRequests!=4{return r,fmt.Errorf("合成ページの全件再利用に失敗しました。")}
	r.Verified=true
	return r,nil
}
