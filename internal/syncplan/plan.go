package syncplan

import (
	"fmt"
	"reflect"
	"sort"

	"github.com/hatolife/VRCWorldStorage/internal/favorites"
	"github.com/hatolife/VRCWorldStorage/internal/remote"
)

type Operation struct {
	Kind string `json:"kind"`
	World string `json:"world"`
	Group string `json:"group"`
	FavoriteID string `json:"favoriteId,omitempty"`
}
type Plan struct {
	SchemaVersion int `json:"schemaVersion"`
	Base remote.State `json:"base"`
	Remote remote.State `json:"remote"`
	Desired map[string]string `json:"desired"`
	Operations []Operation `json:"operations"`
	Warning bool `json:"warning"`
}

func keys(m map[string]string)[]string{
	out:=make([]string,0,len(m))
	for id:=range m{out=append(out,id)}
	sort.Strings(out)
	return out
}

// Local の所属は除外し、全公式グループと対応表を照合する。
func Desired(s favorites.State,r remote.State)(map[string]string,error){
	if err:=remote.Validate(r);err!=nil{return nil,err}
	capacity:=map[string]int{}
	for _,g:=range r.Groups{capacity[g.Key()]=g.Capacity}
	mapping,seen:=map[string]string{},map[string]bool{}
	for _,g:=range s.Groups{
		key:=g.RemoteType+":"+g.RemoteGroup
		if capacity[key]==0||seen[key]||mapping[g.Path]!=""{return nil,fmt.Errorf("group mapping mismatch")}
		mapping[g.Path]=key
		seen[key]=true
	}
	if len(seen)!=len(capacity){return nil,fmt.Errorf("missing remote group mapping")}
	out:=map[string]string{}
	worlds:=map[string]bool{}
	for _,e:=range s.Entries{
		if !remote.ValidWorld(e.ID)||worlds[e.ID]{return nil,fmt.Errorf("invalid or duplicate local world")}
		worlds[e.ID]=true
		dir:=""
		for i:=len(e.Path)-1;i>=0;i--{if e.Path[i]=='/'{dir=e.Path[:i];break}}
		if len(e.Path)>=6&&e.Path[:6]=="Local/"{continue}
		key:=mapping[dir]
		if key==""{return nil,fmt.Errorf("unknown local remote path")}
		out[e.ID]=key
	}
	return out,nil
}

// 変更を必要とするワールドを列挙する。取得可否検証は計画と分離する。
func Affected(r remote.State,desired map[string]string)[]string{
	old:=remote.Membership(r)
	all:=map[string]string{}
	for id,g:=range old{if desired[id]!=g{all[id]=g}}
	for id,g:=range desired{if old[id]!=g{all[id]=g}}
	return keys(all)
}

// Base/Remote/Desired を照合し、容量を超えない決定的な操作列を計算する。
func Build(base,r remote.State,desired map[string]string,available map[string]bool)(Plan,error){
	p:=Plan{SchemaVersion:1,Base:remote.Normalize(base),Remote:remote.Normalize(r),Desired:map[string]string{},Operations:[]Operation{}}
	if err:=remote.Validate(base);err!=nil{return p,fmt.Errorf("initial baseline required: %w",err)}
	if err:=remote.Validate(r);err!=nil{return p,err}
	if base.Account!=r.Account||!reflect.DeepEqual(p.Base.Groups,p.Remote.Groups){return p,fmt.Errorf("account or group capacity changed")}
	caps,counts:=map[string]int{},map[string]int{}
	for _,g:=range r.Groups{caps[g.Key()]=g.Capacity}
	for id,g:=range desired{
		if !remote.ValidWorld(id)||caps[g]==0{return p,fmt.Errorf("invalid desired membership")}
		p.Desired[id]=g
		counts[g]++
		if counts[g]>caps[g]{return p,fmt.Errorf("desired group capacity exceeded")}
	}
	old:=remote.Membership(r)
	if !reflect.DeepEqual(p.Base,p.Remote)&&!reflect.DeepEqual(old,p.Desired){return p,fmt.Errorf("remote changed since baseline")}
	affected:=Affected(r,p.Desired)
	for _,id:=range affected{if !available[id]{return p,fmt.Errorf("world availability not confirmed: %s",id)}}
	n:=len(affected)
	p.Warning=n>=50||(n>=10&&n*4>=len(old))||(len(old)>0&&len(p.Desired)==0)
	current:=remote.Membership(r)
	records:=map[string]remote.Favorite{}
	counts=map[string]int{}
	for _,f:=range r.Favorites{records[f.World]=f;counts[f.Group]++}
	del:=func(id string){
		f:=records[id]
		p.Operations=append(p.Operations,Operation{"delete",id,current[id],f.ID})
		counts[current[id]]--
		delete(current,id)
	}
	add:=func(id,g string){
		p.Operations=append(p.Operations,Operation{"add",id,g,""})
		current[id]=g
		counts[g]++
	}
	// 恒久的な解除で空き枠を確保する。
	for _,id:=range keys(current){if p.Desired[id]==""{del(id)}}
	wanted:=keys(p.Desired)
	for{
		pending:=false
		progress:=false
		for _,id:=range wanted{
			g:=p.Desired[id]
			if current[id]==g{continue}
			pending=true
			if counts[g]>=caps[g]{continue}
			if current[id]!=""{del(id)}
			add(id,g)
			progress=true
		}
		if !pending{break}
		if progress{continue}
		// 満杯循環では一件だけ解除して空きを作る。
		for _,id:=range wanted{
			if current[id]!=""&&current[id]!=p.Desired[id]{del(id);progress=true;break}
		}
		if !progress{return p,fmt.Errorf("no feasible capacity schedule")}
	}
	return p,nil
}
