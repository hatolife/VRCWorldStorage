package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/raw"
)

type Snapshot struct{
	State State
	Worlds map[string]World
	Unavailable []string
}

func unavailable(err error)bool{
	var status StatusError
	return errors.As(err,&status)&&(status.Code==403||status.Code==404)
}

// Capture は全所属と取得可否を再照合してから原本を確定する。
func Capture(ctx context.Context,c *HTTP,root,id string)(string,error){
	s,err:=c.Read(ctx)
	if err!=nil{return "",err}
	snap:=Snapshot{s,map[string]World{},[]string{}}
	for _,f:=range s.Favorites{
		w,err:=c.World(ctx,f.World)
		if unavailable(err){snap.Unavailable=append(snap.Unavailable,f.World);continue}
		if err!=nil{return "",err}
		// 模擬画像は固定パスで取得するため外部 URL は保存しない。
		w.ImageURL,w.ThumbnailURL="",""
		snap.Worlds[f.World]=w
	}
	after,err:=c.Read(ctx)
	if err!=nil{return "",err}
	if !reflect.DeepEqual(s,after){return "",fmt.Errorf("remote changed while capturing")}
	b,err:=json.Marshal(snap)
	if err!=nil{return "",err}
	m:=raw.Manifest{SchemaVersion:1,Source:"vrchat-mock",SnapshotID:id,AcquiredAt:time.Now().UTC(),Scope:"favorites",Complete:true,Files:[]raw.File{raw.Entry("snapshot.json",b)}}
	if _,err:=DecodeSnapshot(m,map[string][]byte{"snapshot.json":b});err!=nil{return "",err}
	if err:=ctx.Err();err!=nil{return "",err}
	return raw.Save(root,m,map[string][]byte{"snapshot.json":b})
}

func DecodeSnapshot(m raw.Manifest,p map[string][]byte)(Snapshot,error){
	var s Snapshot
	if m.Source!="vrchat-mock"||!m.Complete||len(p)!=1||p["snapshot.json"]==nil{return s,fmt.Errorf("invalid mock snapshot")}
	d:=json.NewDecoder(bytes.NewReader(p["snapshot.json"]))
	d.DisallowUnknownFields()
	if err:=d.Decode(&s);err!=nil{return s,err}
	if d.Decode(new(any))!=io.EOF||s.Worlds==nil||s.Unavailable==nil{return s,fmt.Errorf("incomplete mock snapshot")}
	if err:=Validate(s.State);err!=nil{return s,err}
	seen:=map[string]bool{}
	membership:=Membership(s.State)
	for id,w:=range s.Worlds{
		if id!=w.ID||membership[id]==""||w.ImageURL!=""||w.ThumbnailURL!=""{return s,fmt.Errorf("invalid mock world")}
		seen[id]=true
	}
	for _,id:=range s.Unavailable{
		if membership[id]==""||seen[id]{return s,fmt.Errorf("invalid unavailable world")}
		seen[id]=true
	}
	if len(seen)!=len(membership){return s,fmt.Errorf("missing world observation")}
	return s,nil
}
