package vrchatapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/raw"
	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
)

type Snapshot struct{
	State remote.State
	Worlds map[string]vrcx.World
	Unavailable []string
}

// 公式お気に入りの詳細情報を取得する。取得不可と通信異常を区別する。
func(s *Session) ReadWorld(ctx context.Context,id string)(vrcx.World,bool,error){
	var info vrcx.World
	if !remote.ValidWorld(id)||s.State()!=AuthAuthenticated||s.account==""{return info,false,fmt.Errorf("認証状態またはワールド ID が不正です。")}
	status,b,err:=s.request(ctx,http.MethodGet,"/worlds/"+id,nil,"","")
	if err!=nil{return info,false,err}
	if status==403||status==404{return info,false,nil}
	if status!=200{
		_ = s.flow.observeStatus(status)
		s.account=""
		return info,false,HTTPError{status}
	}
	var w struct{ID string;vrcx.World}
	if json.Unmarshal(b,&w)!=nil||w.ID!=id||w.Name==nil{return info,false,fmt.Errorf("ワールド詳細の応答が不正です。")}
	w.World.CacheFound=true
	w.World.CachedAt=nil
	return w.World,true,nil
}

// 所属を取得し、詳細取得後に所属と認証アカウントが変わっていないことを確認する。
func(s *Session) CaptureFavorites(ctx context.Context)(Snapshot,error){
	state,err:=s.readFavorites(ctx)
	if err!=nil{return Snapshot{},err}
	snap:=Snapshot{state,map[string]vrcx.World{},[]string{}}
	for _,f:=range state.Favorites{
		w,ok,err:=s.ReadWorld(ctx,f.World)
		if err!=nil{return Snapshot{},err}
		if !ok{snap.Unavailable=append(snap.Unavailable,f.World);continue}
		snap.Worlds[f.World]=w
	}
	if err:=s.confirmFavorites(ctx,state);err!=nil{return Snapshot{},err}
	return snap,validateSnapshot(snap)
}

func validateSnapshot(s Snapshot)error{
	if err:=remote.Validate(s.State);err!=nil{return err}
	if s.Worlds==nil||s.Unavailable==nil{return fmt.Errorf("ワールド詳細の取得結果がありません。")}
	members:=remote.Membership(s.State)
	seen:=map[string]bool{}
	for id,w:=range s.Worlds{
		if members[id]==""||!w.CacheFound||w.Name==nil||w.CachedAt!=nil{return fmt.Errorf("ワールド詳細の原本が不正です。")}
		seen[id]=true
	}
	for _,id:=range s.Unavailable{
		if members[id]==""||seen[id]{return fmt.Errorf("取得不可ワールドの記録が不正です。")}
		seen[id]=true
	}
	if len(seen)!=len(members){return fmt.Errorf("ワールド詳細の取得結果が不足しています。")}
	return nil
}

// 所属と詳細を分け、認証応答や秘密を含めず原本を確定する。
func SaveSnapshot(root,id string,s Snapshot)(string,error){
	if err:=validateSnapshot(s);err!=nil{return "",err}
	b,err:=json.MarshalIndent(remote.Normalize(s.State),"","\t")
	if err!=nil{return "",err}
	d,err:=json.MarshalIndent(struct{Worlds map[string]vrcx.World;Unavailable []string}{s.Worlds,s.Unavailable},"","\t")
	if err!=nil{return "",err}
	m:=raw.Manifest{SchemaVersion:1,Source:"vrchat",SnapshotID:id,AcquiredAt:time.Now(),Scope:"favorites",Complete:true,Files:[]raw.File{raw.Entry("membership.json",b),raw.Entry("worlds.json",d)}}
	return raw.Save(root,m,map[string][]byte{"membership.json":b,"worlds.json":d})
}

func decodeStrict(b []byte,out any)error{
	d:=json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err:=d.Decode(out);err!=nil{return err}
	if d.Decode(new(any))!=io.EOF{return fmt.Errorf("原本 JSON に余分なデータがあります。")}
	return nil
}

func DecodeSnapshot(m raw.Manifest,p map[string][]byte)(Snapshot,error){
	var s Snapshot
	if m.Source!="vrchat"||!m.Complete||len(p)!=2||p["membership.json"]==nil||p["worlds.json"]==nil{return s,fmt.Errorf("VRChat の取得原本が不正です。")}
	if err:=decodeStrict(p["membership.json"],&s.State);err!=nil{return s,err}
	var details struct{Worlds map[string]vrcx.World;Unavailable []string}
	if err:=decodeStrict(p["worlds.json"],&details);err!=nil{return s,err}
	s.Worlds,s.Unavailable=details.Worlds,details.Unavailable
	if err:=validateSnapshot(s);err!=nil{return s,err}
	s.State=remote.Normalize(s.State)
	return s,nil
}

func DecodeFavorites(m raw.Manifest,p map[string][]byte)(remote.State,error){
	s,err:=DecodeSnapshot(m,p)
	return s.State,err
}
