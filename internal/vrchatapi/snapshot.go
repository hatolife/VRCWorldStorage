package vrchatapi

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/raw"
	"github.com/hatolife/VRCWorldStorage/internal/remote"
)

// 認証応答を含めず、確認済みのお気に入り所属のみを保存する。
func SaveFavorites(root,id string,state remote.State)(string,error){
	if err:=remote.Validate(state);err!=nil{return "",err}
	b,err:=json.MarshalIndent(remote.Normalize(state),"","\t")
	if err!=nil{return "",err}
	m:=raw.Manifest{SchemaVersion:1,Source:"vrchat",SnapshotID:id,AcquiredAt:time.Now(),Scope:"favorites",Complete:true,Files:[]raw.File{raw.Entry("membership.json",b)}}
	return raw.Save(root,m,map[string][]byte{"membership.json":b})
}

func DecodeFavorites(m raw.Manifest,p map[string][]byte)(remote.State,error){
	var state remote.State
	if m.Source!="vrchat"||!m.Complete||len(p)!=1||p["membership.json"]==nil{return state,fmt.Errorf("invalid VRChat membership snapshot")}
	if err:=json.Unmarshal(p["membership.json"],&state);err!=nil{return state,fmt.Errorf("invalid VRChat membership JSON")}
	if err:=remote.Validate(state);err!=nil{return state,err}
	return remote.Normalize(state),nil
}
