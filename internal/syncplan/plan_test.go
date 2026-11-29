package syncplan

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/hatolife/VRCWorldStorage/internal/remote"
)

func id(i int)string{return fmt.Sprintf("wrld_00000000-0000-0000-0000-%012x",i)}
func sample(n int)remote.State{
	s:=remote.State{Account:"usr_00000000-0000-0000-0000-000000000001",Complete:true,Groups:[]remote.Group{},Favorites:[]remote.Favorite{}}
	for i:=0;i<n;i++{
		g:=remote.Group{Type:"world",Name:fmt.Sprintf("g%d",i),Capacity:1}
		s.Groups=append(s.Groups,g)
		s.Favorites=append(s.Favorites,remote.Favorite{ID:fmt.Sprintf("fvrt_00000000-0000-0000-0000-%012x",i),World:id(i),Group:g.Key()})
	}
	return s
}
func TestFullCycle(t *testing.T){
	for _,n:=range []int{2,3,8}{
		s:=sample(n)
		d:=map[string]string{}
		available:=map[string]bool{}
		for i:=0;i<n;i++{d[id(i)]=s.Groups[(i+1)%n].Key();available[id(i)]=true}
		p,err:=Build(s,s,d,available)
		if err!=nil||len(p.Operations)!=2*n{t.Fatal(p,err)}
		// 容量、一意性、favorite ID と最終所属を操作単位で検証する。
		current:=remote.Membership(s)
		counts:=map[string]int{}
		for _,g:=range current{counts[g]++}
		for _,op:=range p.Operations{
			if op.Kind=="delete"{
				if current[op.World]!=op.Group||op.FavoriteID==""{t.Fatal(op)}
				counts[op.Group]--
				delete(current,op.World)
			}else{
				if current[op.World]!=""||counts[op.Group]!=0{t.Fatal(op)}
				counts[op.Group]++
				current[op.World]=op.Group
			}
		}
		if !reflect.DeepEqual(current,d){t.Fatal(current)}
	}
}

func TestConflicts(t *testing.T){
	s:=sample(2)
	d:=map[string]string{id(0):s.Groups[1].Key(),id(1):s.Groups[0].Key()}
	if _,err:=Build(remote.State{},s,d,nil);err==nil{t.Fatal("missing baseline")}
	if _,err:=Build(s,s,d,nil);err==nil{t.Fatal("unavailable accepted")}
	if _,err:=Build(s,s,map[string]string{id(0):s.Groups[0].Key(),id(1):s.Groups[0].Key()},nil);err==nil{t.Fatal("capacity")}
	r:=remote.Normalize(s)
	r.Favorites=r.Favorites[:1]
	if _,err:=Build(s,r,d,nil);err==nil{t.Fatal("remote conflict")}
	p,err:=Build(s,r,remote.Membership(r),nil)
	if err!=nil||len(p.Operations)!=0{t.Fatal(p,err)}
}
