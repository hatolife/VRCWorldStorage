package mockworkflow

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/hatolife/VRCWorldStorage/internal/archive"
	"github.com/hatolife/VRCWorldStorage/internal/favorites"
	"github.com/hatolife/VRCWorldStorage/internal/layout"
	"github.com/hatolife/VRCWorldStorage/internal/raw"
	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/safepath"
	"github.com/hatolife/VRCWorldStorage/internal/syncplan"
	"github.com/hatolife/VRCWorldStorage/internal/worldimage"
)

type Result struct{
	Root string
	Snapshot string
	Worlds int
	Operations int
	Verified bool
	Recovered bool
}

// Run は新規の隔離領域だけを使い、実アカウント・実データを扱わない。
func Run(ctx context.Context,root string,report func(string))(Result,error){
	var out Result
	if report==nil{report=func(string){}}
	parent:=filepath.Join(root,"data","mock-runs")
	if err:=safepath.EnsureDir(parent);err!=nil{return out,err}
	dir,err:=os.MkdirTemp(parent,"demo-")
	if err!=nil{return out,err}
	out.Root=dir
	report("mock root="+dir)
	if err:=layout.Init(dir);err!=nil{return out,err}
	id1:="wrld_00000000-0000-0000-0000-000000000001"
	id2:="wrld_00000000-0000-0000-0000-000000000002"
	initial:=remote.State{Account:"usr_00000000-0000-0000-0000-000000000001",Complete:true,Groups:[]remote.Group{{Type:"world",Name:"worlds1",Capacity:1},{Type:"vrcPlusWorld",Name:"worlds2",Capacity:1}},Favorites:[]remote.Favorite{{ID:"fvrt_00000000-0000-0000-0000-000000000001",World:id1,Group:"world:worlds1"},{ID:"fvrt_00000000-0000-0000-0000-000000000002",World:id2,Group:"vrcPlusWorld:worlds2"}}}
	var pngData bytes.Buffer
	if err:=png.Encode(&pngData,image.NewNRGBA(image.Rect(0,0,32,16)));err!=nil{return out,err}
	m:=&remote.Mock{State:initial,Worlds:map[string]remote.World{id1:{ID:id1,Name:"合成ワールド1"},id2:{ID:id2,Name:"合成ワールド2"}},Images:map[string][]byte{id1+"/thumbnail":pngData.Bytes(),id2+"/thumbnail":pngData.Bytes()}}
	server:=httptest.NewServer(m)
	defer server.Close()
	c,err:=remote.NewHTTP(server.URL)
	if err!=nil{return out,err}
	c.Report=report
	out.Snapshot,err=remote.Capture(ctx,c,dir,"initial")
	if err!=nil{return out,err}
	manifest,payload,err:=raw.Load(out.Snapshot)
	if err!=nil{return out,err}
	snap,err:=remote.DecodeSnapshot(manifest,payload)
	if err!=nil{return out,err}
	imported,err:=archive.ImportMock(ctx,dir,out.Snapshot,report)
	if err!=nil{return out,err}
	out.Worlds=imported.Created
	// 二件目の画像取得を失敗させ、確定済み一件を残す。
	m.Fault=func(method,path string)int{if strings.Contains(path,"/mock/image/"+id2+"/thumbnail"){return 503};return 0}
	partial,err:=FetchImages(ctx,c,dir,snap.State,report)
	if err==nil||partial.Saved!=1{return out,fmt.Errorf("image fault not detected")}
	m.Fault=nil
	resumed,err:=FetchImages(ctx,c,dir,snap.State,report)
	if err!=nil||resumed.Saved!=1||resumed.Skipped!=1||resumed.Unavailable!=2{return out,fmt.Errorf("image resume failed: %+v %v",resumed,err)}
	for _,f:=range snap.State.Favorites{
		if _,err:=worldimage.Generate(dir,f.World);err!=nil{return out,err}
	}
	if u,err:=favorites.Unassigned(dir);err!=nil||len(u)!=2{return out,fmt.Errorf("unassigned before classification: %v",err)}
	if err:=favorites.InitRemoteGroups(dir,snap.State,nil);err!=nil{return out,err}
	if _,err:=favorites.ImportRemote(dir,snap,true,false,false);err!=nil{return out,err}
	if u,err:=favorites.Unassigned(dir);err!=nil||len(u)!=0{return out,fmt.Errorf("unassigned after classification: %v",err)}
	local,err:=favorites.Scan(dir)
	if err!=nil{return out,err}
	base,err:=syncplan.Desired(local,snap.State)
	if err!=nil||!reflect.DeepEqual(base,remote.Membership(snap.State)){return out,fmt.Errorf("initial import mismatch: %v",err)}
	baselinePath:=filepath.Join(dir,"data","sync","verified-baseline.json")
	if err:=syncplan.SaveVerifiedBaseline(ctx,c,baselinePath,snap.State);err!=nil{return out,err}
	baseline,err:=syncplan.LoadBaseline(baselinePath)
	if err!=nil{return out,err}
	// Explorer 編集に相当する二件の移動を行う。
	full:=func(p string)string{return filepath.Join(dir,"favorites",filepath.FromSlash(p))}
	if len(local.Entries)!=2{return out,fmt.Errorf("expected two entries")}
	first,second:=local.Entries[0],local.Entries[1]
	if err:=os.Rename(full(first.Path),filepath.Join(filepath.Dir(full(second.Path)),filepath.Base(full(first.Path))));err!=nil{return out,err}
	if err:=os.Rename(full(second.Path),filepath.Join(filepath.Dir(full(first.Path)),filepath.Base(full(second.Path))));err!=nil{return out,err}
	edited,err:=favorites.Scan(dir)
	if err!=nil{return out,err}
	desired,err:=syncplan.Desired(edited,snap.State)
	if err!=nil{return out,err}
	plan,err:=syncplan.Build(baseline,snap.State,desired,map[string]bool{id1:true,id2:true})
	if err!=nil{return out,err}
	out.Operations=len(plan.Operations)
	if out.Operations!=4{return out,fmt.Errorf("unexpected operation count")}
	planJSON,err:=json.MarshalIndent(plan,"","\t")
	if err!=nil{return out,err}
	if err:=os.WriteFile(filepath.Join(dir,"data","sync","mock-plan.json"),planJSON,0600);err!=nil{return out,err}
	// 一件の確定応答を失い、次の追加は変更前に失敗させる。
	lost:=false
	m.AfterMutation=func()bool{if !lost{lost=true;return true};return false}
	m.Fault=func(method,path string)int{if method=="POST"{return 503};return 0}
	exec:=syncplan.Executor{Client:c,Path:filepath.Join(dir,"data","sync","mock-journal.json"),Report:report,Guard:func()error{
		now,err:=favorites.Scan(dir)
		if err!=nil{return err}
		if !reflect.DeepEqual(now,edited){return fmt.Errorf("local changed")}
		return nil
	}}
	if _,err:=exec.Start(ctx,plan,false);err==nil{return out,fmt.Errorf("injected failure not detected")}
	m.Fault=nil
	j,err:=exec.Resume(ctx)
	if err!=nil{return out,err}
	if !j.Complete||!reflect.DeepEqual(remote.Membership(j.Expected),desired){return out,fmt.Errorf("resume verification failed")}
	out.Verified=true
	if err:=syncplan.SaveVerifiedBaseline(ctx,c,baselinePath,j.Expected);err!=nil{return out,err}
	j,err=exec.Recover(ctx)
	if err!=nil{return out,err}
	if !j.Complete||!reflect.DeepEqual(remote.Membership(j.Expected),base){return out,fmt.Errorf("recovery verification failed")}
	if err:=syncplan.SaveVerifiedBaseline(ctx,c,baselinePath,j.Expected);err!=nil{return out,err}
	if _,err:=favorites.Restore(dir,"current",true);err!=nil{return out,err}
	final,err:=favorites.Scan(dir)
	if err!=nil||!reflect.DeepEqual(final,local){return out,fmt.Errorf("local recovery mismatch: %v",err)}
	for _,e:=range final.Entries{if !strings.HasPrefix(e.Path,"VRChat/"){return out,fmt.Errorf("unexpected local entry")}}
	out.Recovered=true
	return out,nil
}
