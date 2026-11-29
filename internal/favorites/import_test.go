package favorites

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/raw"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
)

func makeRaw(t *testing.T,root,snapshot,source string,members map[string][]vrcx.Membership)string{
	t.Helper()
	e:=vrcx.Export{SchemaVersion:1,Source:"VRCX",Groups:members,Worlds:map[string]vrcx.World{}}
	if source=="vrcx0"{e.Source="VRCX-0"}
	for _,items:=range members{
		for _,m:=range items{e.Worlds[m.WorldID]=vrcx.World{};e.FavoriteCount++;e.MissingCacheCount++}
	}
	e.WorldCount=len(e.Worlds)
	b,err:=json.Marshal(e)
	if err!=nil{t.Fatal(err)}
	m:=raw.Manifest{SchemaVersion:1,Source:source,SnapshotID:snapshot,AcquiredAt:time.Now(),Scope:"favorites",Complete:true,Files:[]raw.File{raw.Entry("favorites.json",b)}}
	p,err:=raw.Save(root,m,map[string][]byte{"favorites.json":b})
	if err!=nil{t.Fatal(err)}
	return p
}

func TestImportPlanApply(t *testing.T){
	root:=fixture(t)
	p:=makeRaw(t,root,"first","vrcx",map[string][]vrcx.Membership{"景観":{{WorldID:a}}})
	plan,err:=PlanImport(root,p)
	if err!=nil||len(plan.Diff.Changes)!=1{t.Fatal(plan,err)}
	if _,err:=ApplyImport(root,p,"bad-digest",false);err==nil{t.Fatal("invalid digest accepted")}
	if _,err:=ApplyImport(root,p,plan.Digest,false);err!=nil{t.Fatal(err)}
	plan,err=PlanImport(root,p)
	if err!=nil||len(plan.Diff.Changes)!=0{t.Fatal(plan,err)}
	path:=filepath.Join(root,"favorites",filepath.FromSlash(plan.Desired.Entries[0].Path))
	memo:=filepath.Join(filepath.Dir(path),"memo.md")
	if err:=os.WriteFile(memo,[]byte("keep"),0600);err!=nil{t.Fatal(err)}
	q:=makeRaw(t,root,"other","vrcx0",map[string][]vrcx.Membership{"別":{{WorldID:a}}})
	conflict,err:=PlanImport(root,q)
	if err!=nil||len(conflict.Conflicts)!=1{t.Fatal(conflict,err)}
	if _,err:=ApplyImport(root,q,conflict.Digest,true);err==nil{t.Fatal("conflict applied")}
	r:=makeRaw(t,root,"second","vrcx",map[string][]vrcx.Membership{"ゲーム":{{WorldID:b}}})
	plan,err=PlanImport(root,r)
	if err!=nil||len(plan.Diff.Changes)!=2{t.Fatal(plan,err)}
	if _,err:=ApplyImport(root,r,plan.Digest,false);err!=nil{t.Fatal(err)}
	if data,err:=os.ReadFile(memo);err!=nil||string(data)!="keep"{t.Fatal("memo lost",err)}
	if _,err:=os.Stat(path);!os.IsNotExist(err){t.Fatal("old favorite retained")}
}

func TestImportDuplicateGroups(t *testing.T){
	root:=fixture(t)
	p:=makeRaw(t,root,"duplicate","vrcx",map[string][]vrcx.Membership{"A":{{WorldID:a}},"B":{{WorldID:a}}})
	plan,err:=PlanImport(root,p)
	if err!=nil||len(plan.Conflicts)!=1{t.Fatal(plan,err)}
}
