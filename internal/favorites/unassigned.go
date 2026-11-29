package favorites

import "github.com/hatolife/VRCWorldStorage/internal/archive"

type UnassignedWorld struct{
	ID string
	Name string
}

// Unassigned は全領域の正常走査に成功した場合のみ未所属を列挙する。
func Unassigned(root string)([]UnassignedWorld,error){
	s,err:=Scan(root)
	if err!=nil{return nil,err}
	worlds,err:=archive.List(root)
	if err!=nil{return nil,err}
	assigned:=map[string]bool{}
	for _,e:=range s.Entries{assigned[e.ID]=true}
	out:=[]UnassignedWorld{}
	for _,w:=range worlds{
		if assigned[w.ID]||!w.EverFavorite{continue}
		name:=""
		if w.Latest!=nil&&w.Latest.Info.Name!=nil{name=*w.Latest.Info.Name}
		out=append(out,UnassignedWorld{w.ID,name})
	}
	return out,nil
}
