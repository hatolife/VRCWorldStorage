package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"

	"github.com/hatolife/VRCWorldStorage/internal/favorites"
	"github.com/hatolife/VRCWorldStorage/internal/officialsync"
	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/safepath"
	"github.com/hatolife/VRCWorldStorage/internal/syncplan"
	"github.com/hatolife/VRCWorldStorage/internal/vrchatapi"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
)

// 独立認証ツールが生成した公式分類・基準・計画を検証する。
func(s *suite) verifyOfficial(snap vrchatapi.Snapshot,r officialsync.Result)error{
	if !r.Initialized||r.Operations!=0||r.Warning||r.Baseline!=officialsync.BaselinePath(s.library)||filepath.Dir(r.PlanPath)!=filepath.Dir(r.Baseline){return fmt.Errorf("初期同期計画が不正です。")}
	base,err:=syncplan.LoadBaseline(r.Baseline)
	if err!=nil{return err}
	if !reflect.DeepEqual(base,snap.State){return fmt.Errorf("同期基準が原本と一致しません。")}
	state,err:=favorites.Scan(s.library)
	if err!=nil{return err}
	desired,err:=syncplan.Desired(state,snap.State)
	if err!=nil{return err}
	if !reflect.DeepEqual(desired,remote.Membership(snap.State)){return fmt.Errorf("公式分類の所属が原本と一致しません。")}
	if err:=safepath.Check(r.PlanPath);err!=nil{return err}
	b,err:=os.ReadFile(r.PlanPath)
	if err!=nil{return err}
	var plan syncplan.Plan
	if err:=json.Unmarshal(b,&plan);err!=nil{return err}
	expected,err:=syncplan.Build(base,snap.State,desired,nil)
	if err!=nil||!reflect.DeepEqual(plan,expected){return fmt.Errorf("保存された同期計画が一致しません。")}
	if s.openExplorer{return openFolder(filepath.Join(s.library,"favorites","VRChat"))}
	return nil
}

// 合成公式原本を独立 EXE で検証し、ページ取得対象の出力を確認する。
func(s *suite) verifyPagePlan()error{
	const world="wrld_00000000-0000-0000-0000-000000000001"
	snap:=vrchatapi.Snapshot{
		State:remote.State{Account:"usr_00000000-0000-0000-0000-000000000001",Complete:true,Groups:[]remote.Group{{Type:"world",Name:"worlds1",Capacity:32}},Favorites:[]remote.Favorite{{ID:"fvrt_00000000-0000-0000-0000-000000000001",World:world,Group:"world:worlds1"}}},
		Worlds:map[string]vrcx.World{},Unavailable:[]string{world},
	}
	dir,err:=vrchatapi.SaveSnapshot(s.synthetic,"check-page-plan",snap)
	if err!=nil{return err}
	b,err:=s.command("16-page-plan",s.synthetic,"raw","page-plan",dir)
	if err!=nil{return err}
	var p vrchatapi.PagePlan
	if err:=json.Unmarshal(b,&p);err!=nil{return err}
	if p.SchemaVersion!=1||p.SnapshotID!="check-page-plan"||p.AcquiredAt.IsZero()||!p.PageCaptureImplemented||p.DetailAvailable!=0||p.DetailUnavailable!=1||len(p.Targets)!=1{return fmt.Errorf("ページ取得対象の集計が不正です。")}
	if p.Targets[0]!=(vrchatapi.PageTarget{WorldID:world,URL:"https://vrchat.com/home/world/"+world,DetailStatus:"unavailable"}){return fmt.Errorf("ページ取得対象の内容が不正です。")}
	return nil
}
