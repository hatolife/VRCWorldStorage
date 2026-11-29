package favorites

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/hatolife/VRCWorldStorage/internal/raw"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
)

type ImportPlan struct{
	Manifest raw.Manifest `json:"manifest"`
	Current State `json:"current"`
	Desired State `json:"desired"`
	Diff Diff `json:"diff"`
	Conflicts []string `json:"conflicts"`
	SkippedRemote []string `json:"skippedRemote"`
	Digest string `json:"digest"`
}

func groupName(name string)string{
	var b strings.Builder
	for i,r:=range []rune(name){
		if i>=40{break}
		if unicode.IsControl(r)||strings.ContainsRune("<>:\"/\\|?*",r){r='_'}
		b.WriteRune(r)
	}
	s:=strings.Trim(b.String()," .")
	if !validName(s){s="Group_"+s}
	sum:=sha256.Sum256([]byte(name))
	return s+"-"+hex.EncodeToString(sum[:8])
}

// 補助原本の優先規則は分類モデルから分離する。
// 明示した取得元の専用範囲だけを置換し、同順位競合は自動決定しない。
func PlanImport(root,snapshot string)(ImportPlan,error){
	p:=ImportPlan{Conflicts:[]string{},SkippedRemote:[]string{}}
	m,payload,err:=raw.Load(snapshot)
	if err!=nil{return p,err}
	e,err:=vrcx.Decode(m,payload)
	if err!=nil{return p,err}
	p.Manifest=m
	p.Current,err=Scan(root)
	if err!=nil{return p,err}
	scope:="Local/Imported/"+m.Source
	within:=func(path string)bool{return strings.HasPrefix(path,scope+"/")}
	p.Desired=State{Groups:append([]Group{},p.Current.Groups...),Directories:append([]string{},p.Current.Directories...),Entries:[]Entry{}}
	old:=map[string]Entry{}
	dirs:=map[string]bool{}
	for _,d:=range p.Desired.Directories{dirs[d]=true}
	for _,entry:=range p.Current.Entries{
		old[entry.ID]=entry
		if !within(entry.Path){p.Desired.Entries=append(p.Desired.Entries,entry)}
	}
	groups:=make([]string,0,len(e.Groups))
	for group:=range e.Groups{groups=append(groups,group)}
	sort.Strings(groups)
	assigned:=map[string]string{}
	for _,group:=range groups{
		dir:=scope+"/"+groupName(group)
		for _,d:=range []string{"Local/Imported",scope,dir}{if !dirs[d]{dirs[d]=true;p.Desired.Directories=append(p.Desired.Directories,d)}}
		for _,member:=range e.Groups[group]{
			id:=member.WorldID
			if prev:=assigned[id];prev!=""{
				if prev!=dir{p.Conflicts=append(p.Conflicts,"multiple source groups: "+id)}
				continue
			}
			assigned[id]=dir
			if entry,ok:=old[id];ok{
				if strings.HasPrefix(entry.Path,"VRChat/"){p.SkippedRemote=append(p.SkippedRemote,id);continue}
				if !within(entry.Path){p.Conflicts=append(p.Conflicts,"outside import scope: "+id);continue}
				if strings.HasPrefix(entry.Path,dir+"/")&&strings.Count(entry.Path,"/")==strings.Count(dir,"/")+1{
					p.Desired.Entries=append(p.Desired.Entries,entry)
					continue
				}
			}
			if _,err:=readSmall(filepath.Join(root,"data","worlds",id,"world.json"),32<<20);err!=nil{return p,fmt.Errorf("import world metadata first: %s: %w",id,err)}
			title:=""
			if w:=e.Worlds[id];w.Name!=nil{title=*w.Name}
			name,err:=Name(title,id)
			if err!=nil{return p,err}
			p.Desired.Entries=append(p.Desired.Entries,Entry{id,dir+"/"+name})
		}
	}
	sort.Strings(p.Desired.Directories)
	sort.Slice(p.Desired.Entries,func(i,j int)bool{return p.Desired.Entries[i].ID<p.Desired.Entries[j].ID})
	sort.Strings(p.Conflicts)
	sort.Strings(p.SkippedRemote)
	if err:=validateState(p.Desired);err!=nil{return p,err}
	p.Diff=Compare(p.Current,p.Desired)
	b,err:=json.Marshal(p)
	if err!=nil{return p,err}
	sum:=sha256.Sum256(b)
	p.Digest=hex.EncodeToString(sum[:])
	return p,nil
}

// 計画を再計算して一致を確認し、復元用退避を確保してから適用する。
func ApplyImport(root,snapshot,digest string,allowLarge bool)(RestoreResult,error){
	unlock,err:=lockEdit(root)
	if err!=nil{return RestoreResult{},err}
	defer unlock()
	p,err:=PlanImport(root,snapshot)
	if err!=nil{return RestoreResult{},err}
	if p.Digest!=digest{return RestoreResult{},fmt.Errorf("import plan changed; regenerate preview")}
	if len(p.Conflicts)>0{return RestoreResult{},fmt.Errorf("unresolved import conflicts")}
	if p.Diff.Warning&&!allowLarge{return RestoreResult{},fmt.Errorf("large import change requires explicit approval")}
	// 原本取り込み前に正常状態を確保する。
	if _,err:=checkpoint(root,time.Now(),false);err!=nil{return RestoreResult{},fmt.Errorf("checkpoint before import: %w",err)}
	r,err:=applyState(root,p.Current,p.Desired,true)
	if err!=nil{return r,err}
	_,err=checkpoint(root,time.Now(),true)
	return r,err
}
