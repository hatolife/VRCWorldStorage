package main

import (
	"fmt"
	"path/filepath"
	"reflect"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/archive"
	"github.com/hatolife/VRCWorldStorage/internal/favorites"
	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/syncplan"
	"github.com/hatolife/VRCWorldStorage/internal/vrchatapi"
)

// 一括試験専用の新規ライブラリにだけ公式分類を反映する。実アカウントは変更しない。
func(s *suite) importOfficial(snap vrchatapi.Snapshot)error{
	before,err:=favorites.Scan(s.library)
	if err!=nil{return err}
	if len(before.Groups)!=0{return fmt.Errorf("試験用公式分類が初期状態ではありません。")}
	worlds,err:=archive.List(s.library)
	if err!=nil{return err}
	names:=map[string]remote.World{}
	for _,w:=range worlds{
		title:=""
		if w.Latest!=nil&&w.Latest.Info.Name!=nil{title=*w.Latest.Info.Name}
		names[w.ID]=remote.World{ID:w.ID,Name:title}
	}
	membership:=remote.Membership(snap.State)
	expected:=map[string]bool{}
	for _,e:=range before.Entries{expected[e.ID]=true}
	for id:=range membership{
		if _,ok:=names[id];!ok{return fmt.Errorf("公式ワールドの正本がありません。")}
		expected[id]=true
	}
	if err:=favorites.InitRemoteGroups(s.library,snap.State);err!=nil{return err}
	// 新規グループの作成を明示承認するのは隔離した試験領域のみ。
	if _,err:=favorites.Checkpoint(s.library,time.Now(),true);err!=nil{return err}
	if _,err:=favorites.ImportRemote(s.library,remote.Snapshot{State:snap.State,Worlds:names,Unavailable:snap.Unavailable},true,true,true);err!=nil{return err}
	after,err:=favorites.Scan(s.library)
	if err!=nil{return err}
	if len(after.Entries)!=len(expected){return fmt.Errorf("公式・補助分類の和集合が一致しません。")}
	for _,e:=range after.Entries{if !expected[e.ID]{return fmt.Errorf("未取得のワールドが分類されています。")}}
	desired,err:=syncplan.Desired(after,snap.State)
	if err!=nil{return err}
	if !reflect.DeepEqual(desired,membership){return fmt.Errorf("公式分類の所属が原本と一致しません。")}
	plan,err:=syncplan.Build(snap.State,snap.State,desired,nil)
	if err!=nil{return err}
	if len(plan.Operations)!=0{return fmt.Errorf("初期取り込み直後に同期差分があります。")}
	if s.openExplorer{if err:=openFolder(filepath.Join(s.library,"favorites","VRChat"));err!=nil{return err}}
	return nil
}
