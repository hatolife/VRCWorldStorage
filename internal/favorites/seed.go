package favorites

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/hatolife/VRCWorldStorage/internal/safepath"
	"sort"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/raw"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
)

type SeedResult struct {
	Added int
	AlreadyClassified int
	Total int
	Backup string
}

// 未分類のワールドだけを補助分類へ追加し、既存の所属・名前・メモを保持する。
func Seed(ctx context.Context, root, snapshot string) (SeedResult,error) {
	var r SeedResult
	m,p,err:=raw.Load(snapshot)
	if err!=nil{return r,err}
	e,err:=vrcx.Decode(m,p)
	if err!=nil{return r,err}
	unlock,err:=lockEdit(root)
	if err!=nil{return r,err}
	defer unlock()
	current,err:=Scan(root)
	if err!=nil{return r,err}
	target:=State{Directories:append([]string{},current.Directories...),Entries:append([]Entry{},current.Entries...),Groups:append([]Group{},current.Groups...)}
	existing:=map[string]bool{}
	for _,v:=range current.Entries{existing[v.ID]=true}
	dirs:=map[string]bool{}
	for _,v:=range current.Directories{dirs[v]=true}
	assigned:=map[string]string{}
	groups:=make([]string,0,len(e.Groups))
	for name:=range e.Groups{groups=append(groups,name)}
	sort.Strings(groups)
	for _,name:=range groups{
		dir:="Local/Imported/"+m.Source+"/"+groupName(name)
		used:=map[string]bool{}
		fullDir:=filepath.Join(root,"favorites",filepath.FromSlash(dir))
		if err:=safepath.Check(fullDir);err==nil{
			items,err:=os.ReadDir(fullDir)
			if err!=nil{return r,err}
			for _,item:=range items{used[strings.ToLower(item.Name())]=true}
		}else if !os.IsNotExist(err){return r,err}
		for _,v:=range e.Groups[name]{
			if err:=ctx.Err();err!=nil{return r,err}
			id:=v.WorldID
			if existing[id]{continue}
			if previous,ok:=assigned[id];ok{
				if previous!=dir{return r,fmt.Errorf("multiple groups for unclassified world %s; resolve import conflict",id)}
				continue
			}
			assigned[id]=dir
			if _,err:=readSmall(filepath.Join(root,"data","worlds",id,"world.json"),32<<20);err!=nil{return r,err}
			title:=""
			if w:=e.Worlds[id];w.Name!=nil{title=*w.Name}
			file,err:=seedName(title,id,used)
			if err!=nil{return r,err}
			target.Entries=append(target.Entries,Entry{id,dir+"/"+file})
			for _,d:=range []string{"Local/Imported","Local/Imported/"+m.Source,dir}{
				if !dirs[d]{dirs[d]=true;target.Directories=append(target.Directories,d)}
			}
		}
	}
	r.Total=len(e.Worlds)
	r.AlreadyClassified=r.Total-len(assigned)
	if len(assigned)==0{return r,nil}
	sort.Strings(target.Directories)
	sort.Slice(target.Entries,func(i,j int)bool{return target.Entries[i].ID<target.Entries[j].ID})
	if err:=validateState(target);err!=nil{return r,err}
	if err:=ctx.Err();err!=nil{return r,err}
	// 既存の大規模な編集を暗黙に承認しない。
	if _,err:=checkpoint(root,time.Now(),false);err!=nil{return r,err}
	if err:=ctx.Err();err!=nil{return r,err}
	res,err:=applyState(root,current,target,true)
	r.Backup=res.Backup
	if err!=nil{return r,err}
	r.Added=len(assigned)
	_,err=checkpoint(root,time.Now(),true)
	return r,err
}

// 名前だけで識別せず、衝突時だけ ID を付加する。
func seedName(title,id string,used map[string]bool)(string,error){
	full,err:=Name(title,id)
	if err!=nil{return "",err}
	base:=strings.TrimSuffix(full," ["+id+"].url")
	for _,name:=range []string{base+".url",base+" ["+id[5:13]+"].url",full}{
		key:=strings.ToLower(name)
		if !used[key]{
			used[key]=true
			return name,nil
		}
	}
	return "",fmt.Errorf("all shortcut names occupied for %s",id)
}
