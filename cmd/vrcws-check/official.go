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
