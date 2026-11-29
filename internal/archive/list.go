package archive

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/hatolife/VRCWorldStorage/internal/safepath"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
)

// List は正本を読み取り、過去のお気に入りの集合を得る。
func List(root string)([]World,error){
	dir:=filepath.Join(root,"data","worlds")
	if err:=safepath.Check(dir);err!=nil{return nil,err}
	items,err:=os.ReadDir(dir)
	if err!=nil{return nil,err}
	out:=[]World{}
	for _,item:=range items{
		if !vrcx.ValidID(item.Name()){continue}
		if !item.IsDir(){return nil,fmt.Errorf("invalid world directory: %s",item.Name())}
		w,err:=read(filepath.Join(dir,item.Name(),"world.json"),item.Name())
		if err!=nil{return nil,err}
		out=append(out,w)
	}
	return out,nil
}
