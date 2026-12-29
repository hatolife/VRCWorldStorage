package favorites

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/hatolife/VRCWorldStorage/internal/safepath"
)

type IconRepair struct{
	Path string
	Changed bool
}

// RepairIcons は URL・ファイル名・未知項目を変更せず IconFile/IconIndex だけを修復する。
func RepairIcons(root string,apply bool)([]IconRepair,error){
	return repairIcons(root,apply,"")
}

// RepairWorldIcon は選んだ1件だけのショートカットを更新する。
func RepairWorldIcon(root,id string)([]IconRepair,error){
	if !ValidID(id){return nil,fmt.Errorf("invalid world ID")}
	return repairIcons(root,true,id)
}

func repairIcons(root string,apply bool,only string)([]IconRepair,error){
	unlock,err:=lockEdit(root)
	if err!=nil{return nil,err}
	defer unlock()
	s,err:=Scan(root)
	if err!=nil{return nil,err}
	type pending struct{path string;old,next []byte}
	changes:=[]pending{}
	results:=[]IconRepair{}
	for _,e:=range s.Entries{
		if only!=""&&e.ID!=only{continue}
		icon:=filepath.Join(root,"data","cache","icons",e.ID+".ico")
		if err:=safepath.Check(icon);os.IsNotExist(err){continue}else if err!=nil{return nil,err}
		info,err:=os.Lstat(icon)
		if err!=nil||!info.Mode().IsRegular(){return nil,fmt.Errorf("invalid icon")}
		abs,err:=filepath.Abs(icon)
		if err!=nil{return nil,err}
		if strings.ContainsAny(abs,"\r\n"){return nil,fmt.Errorf("invalid icon path")}
		p:=filepath.Join(root,"favorites",filepath.FromSlash(e.Path))
		b,err:=readSmall(p,64<<10)
		if err!=nil{return nil,err}
		id,err:=Parse(b)
		if err!=nil||id!=e.ID{return nil,fmt.Errorf("shortcut changed")}
		lines:=strings.Split(strings.ReplaceAll(string(b),"\r\n","\n"),"\n")
		section:=""
		inserted:=false
		out:=[]string{}
		for _,line:=range lines{
			trim:=strings.TrimSpace(strings.TrimPrefix(line,"\ufeff"))
			if strings.HasPrefix(trim,"[")&&strings.HasSuffix(trim,"]"){
				section=strings.ToLower(trim)
				out=append(out,line)
				if section=="[internetshortcut]"&&!inserted{out=append(out,"IconFile="+abs,"IconIndex=0");inserted=true}
				continue
			}
			key,_,ok:=strings.Cut(trim,"=")
			if section=="[internetshortcut]"&&ok&&(strings.EqualFold(strings.TrimSpace(key),"IconFile")||strings.EqualFold(strings.TrimSpace(key),"IconIndex")){continue}
			out=append(out,line)
		}
		next:=[]byte(strings.Join(out,"\r\n"))
		if id,err:=Parse(next);err!=nil||id!=e.ID{return nil,fmt.Errorf("invalid repaired shortcut")}
		if string(next)!=string(b){changes=append(changes,pending{p,b,next});results=append(results,IconRepair{e.Path,true})}
	}
	if !apply{return results,nil}
	for _,c:=range changes{if err:=writeAtomic(c.path,c.next,c.old);err!=nil{return results,err}}
	return results,nil
}
