package vrchatapi

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/safepath"
)

type fixturePageBatchResult struct {
	Saved int
	Reused int
}

// 同じ合成取得単位の確定済み原本を再利用する。取得先の変更や実通信は行わない。
func runFixturePageBatch(ctx context.Context,root,id string,worlds []string,fetch func(context.Context,string)(map[string][]byte,error))(fixturePageBatchResult,error){
	var r fixturePageBatchResult
	if !pageSnapshotID.MatchString(id)||pageReservedID.MatchString(id)||fetch==nil{return r,fmt.Errorf("ページ取得計画が不正です。")}
	seen:=map[string]bool{}
	for _,world:=range worlds{
		if !remote.ValidWorld(world)||seen[world]{return r,fmt.Errorf("ページ取得対象が不正です。")}
		seen[world]=true
	}
	for _,world:=range worlds{
		if err:=ctx.Err();err!=nil{return r,err}
		parent:=filepath.Join(root,"data","raw","vrchat-mock-pages",world)
		target:=filepath.Join(parent,id)
		if err:=safepath.EnsureDir(parent);err!=nil{return r,err}
		if _,err:=os.Lstat(target);err==nil{
			m,err:=verifyFixturePage(target)
			if err!=nil{return r,err}
			if m.WorldID!=world||m.SnapshotID!=id{return r,fmt.Errorf("ページ原本の識別子が一致しません。")}
			r.Reused++
			continue
		}else if !os.IsNotExist(err){return r,err}
		p,err:=fetch(ctx,world)
		if err!=nil{return r,err}
		if _,err:=saveFixturePage(ctx,root,world,id,time.Now(),true,p);err!=nil{return r,err}
		r.Saved++
	}
	return r,nil
}
