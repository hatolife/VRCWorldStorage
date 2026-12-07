package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/hatolife/VRCWorldStorage/internal/favorites"
	"github.com/hatolife/VRCWorldStorage/internal/safepath"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
)

// 取得元のグループと生成済み分類の対応を確認する。
func verifyLocalGroups(source string,e vrcx.Export,state favorites.State)error{
	paths:=map[string]string{}
	for _,v:=range state.Entries{paths[v.ID]=v.Path}
	groupPaths:=map[string]string{}
	owners:=map[string]string{}
	prefix:="Local/Imported/"+source+"/"
	for group,members:=range e.Groups{
		for _,v:=range members{
			p,ok:=paths[v.WorldID]
			if !ok||!strings.HasPrefix(p,prefix){return fmt.Errorf("取得元と分類の対応が不正です。")}
			dir:=filepath.ToSlash(filepath.Dir(p))
			if strings.Count(dir,"/")!=3{return fmt.Errorf("分類の階層が不正です。")}
			if prev,ok:=groupPaths[group];ok&&prev!=dir{return fmt.Errorf("同一取得元グループが分割されています。")}
			if prev,ok:=owners[dir];ok&&prev!=group{return fmt.Errorf("異なる取得元グループが混在しています。")}
			groupPaths[group]=dir
			owners[dir]=group
		}
	}
	return nil
}

// 実データの参照一件を専用領域に複製し、元の分類を変更せず移動・復元を検証する。
func(s *suite) verifyLocalRecovery(state favorites.State)(string,error){
	if len(state.Entries)==0{return "分類移動・復元: 対象なし（未確認）",nil}
	e:=state.Entries[0]
	if !strings.HasPrefix(e.Path,"Local/"){return "",fmt.Errorf("実機試験対象が Local 分類ではありません。")}
	source:=filepath.Join(s.library,"favorites",filepath.FromSlash(e.Path))
	if err:=safepath.Check(source);err!=nil{return "",err}
	content,err:=os.ReadFile(source)
	if err!=nil{return "",err}
	root:=filepath.Join(s.dir,"classification-recovery")
	if err:=os.Mkdir(root,0700);err!=nil{return "",err}
	for _,p:=range []string{"favorites/Local","favorites/VRChat"}{
		if err:=safepath.EnsureDir(filepath.Join(root,filepath.FromSlash(p)));err!=nil{return "",err}
	}
	original:=filepath.Join(root,"favorites",filepath.FromSlash(e.Path))
	if err:=safepath.EnsureDir(filepath.Dir(original));err!=nil{return "",err}
	if err:=os.WriteFile(original,content,0600);err!=nil{return "",err}
	memo:=filepath.Join(filepath.Dir(original),"check-memo.txt")
	const memoBody="VRCWorldStorage recovery fixture"
	if err:=os.WriteFile(memo,[]byte(memoBody),0600);err!=nil{return "",err}
	initial,err:=favorites.Scan(root)
	if err!=nil{return "",err}
	if len(initial.Entries)!=1||initial.Entries[0]!=e{return "",fmt.Errorf("試験用参照の複製が不正です。")}
	if _,err:=s.command("12-recovery-checkpoint",root,"favorites","checkpoint");err!=nil{return "",err}
	dest,err:=os.MkdirTemp(filepath.Join(root,"favorites","Local"),"check-move-")
	if err!=nil{return "",err}
	moved:=filepath.Join(dest,filepath.Base(original))
	if err:=os.Rename(original,moved);err!=nil{return "",err}
	rel,err:=filepath.Rel(filepath.Join(root,"favorites"),moved)
	if err!=nil{return "",err}
	want:=favorites.Change{ID:e.ID,Before:e.Path,After:filepath.ToSlash(rel)}
	b,err:=s.command("12-recovery-diff",root,"favorites","diff")
	if err!=nil{return "",err}
	var diff favorites.Diff
	if err:=json.Unmarshal(b,&diff);err!=nil{return "",err}
	if len(diff.Changes)!=1||diff.Changes[0]!=want{return "",fmt.Errorf("分類移動の差分が一致しません。")}
	if _,err:=s.command("12-recovery-preview",root,"favorites","restore","current");err!=nil{return "",err}
	if _,err:=os.Stat(moved);err!=nil{return "",err}
	if _,err:=os.Stat(original);!os.IsNotExist(err){return "",fmt.Errorf("復元プレビューが分類を変更しました。")}
	if _,err:=s.command("12-recovery-restore",root,"favorites","restore","current","--apply");err!=nil{return "",err}
	final,err:=favorites.Scan(root)
	if err!=nil{return "",err}
	if !reflect.DeepEqual(initial,final){return "",fmt.Errorf("復元後の分類が一致しません。")}
	got,err:=os.ReadFile(memo)
	if err!=nil||string(got)!=memoBody{return "",fmt.Errorf("復元時にメモが変更されました。")}
	got,err=os.ReadFile(source)
	if err!=nil||!bytes.Equal(got,content){return "",fmt.Errorf("元の参照が変更されました。")}
	return "分類移動・差分・復元・メモ保持（実データ参照の隔離コピー）確認",nil
}
