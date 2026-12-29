package favorites

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/safepath"
)

// InitRemoteGroups は空の VRChat 領域に限り対応表を新規作成する。
func InitRemoteGroups(root string,s remote.State, labels map[string]string)error{
	if err:=remote.Validate(s);err!=nil{return err}
	unlock,err:=lockEdit(root)
	if err!=nil{return err}
	defer unlock()
	current,err:=Scan(root)
	if err!=nil{return err}
	if len(current.Groups)!=0{return fmt.Errorf("group mapping already exists")}
	for _,e:=range current.Entries{if strings.HasPrefix(e.Path,"VRChat/"){return fmt.Errorf("remote area not empty")}}
	mapping:=Groups{1,[]Group{}}
	for i,g:=range orderedGroups(s){
		p:=numberedPath(i+1,g,labels[g.Key()])
		mapping.Groups=append(mapping.Groups,Group{p,g.Type,g.Name})
		if err:=safepath.EnsureDir(filepath.Join(root,"favorites",filepath.FromSlash(p)));err!=nil{return err}
	}
	b,err:=marshal(mapping)
	if err!=nil{return err}
	return writeAtomic(filepath.Join(root,"data","groups.json"),b,nil)
}

// ImportRemote は模擬原本の完全な所属をプレビューし、承認時だけ反映する。
func ImportRemote(root string,s remote.Snapshot,apply,allowLarge,allowLocalMove bool)(RestoreResult,error){
	var result RestoreResult
	if err:=remote.Validate(s.State);err!=nil{return result,err}
	unlock,err:=lockEdit(root)
	if err!=nil{return result,err}
	defer unlock()
	current,err:=Scan(root)
	if err!=nil{return result,err}
	mapping:=map[string]string{}
	for _,g:=range current.Groups{mapping[g.RemoteType+":"+g.RemoteGroup]=g.Path}
	if len(mapping)!=len(s.State.Groups){return result,fmt.Errorf("group mapping mismatch")}
	for _,g:=range s.State.Groups{if mapping[g.Key()]==""{return result,fmt.Errorf("group mapping missing")}}
	target:=State{Directories:append([]string{},current.Directories...),Groups:append([]Group{},current.Groups...),Entries:[]Entry{}}
	membership:=remote.Membership(s.State)
	previous:=map[string]Entry{}
	localMove:=false
	for _,e:=range current.Entries{
		previous[e.ID]=e
		if strings.HasPrefix(e.Path,"Local/"){
			if membership[e.ID]==""{target.Entries=append(target.Entries,e)}else{localMove=true}
		}
	}
	for _,f:=range s.State.Favorites{
		if _,err:=readSmall(filepath.Join(root,"data","worlds",f.World,"world.json"),32<<20);err!=nil{return result,err}
		dir:=mapping[f.Group]
		if e,ok:=previous[f.World];ok&&strings.HasPrefix(e.Path,dir+"/"){target.Entries=append(target.Entries,e);continue}
		name,err:=Name(s.Worlds[f.World].Name,f.World)
		if err!=nil{return result,err}
		target.Entries=append(target.Entries,Entry{f.World,dir+"/"+name})
	}
	sort.Slice(target.Entries,func(i,j int)bool{return target.Entries[i].ID<target.Entries[j].ID})
	result.Diff=Compare(current,target)
	if !apply{return result,nil}
	if localMove&&!allowLocalMove{return result,fmt.Errorf("explicit local move approval required")}
	if result.Diff.Warning&&!allowLarge{return result,fmt.Errorf("explicit large change approval required")}
	if _,err:=checkpoint(root,time.Now(),false);err!=nil{return result,err}
	result,err=applyState(root,current,target,true)
	if err!=nil{return result,err}
	_,err=checkpoint(root,time.Now(),true)
	return result,err
}
