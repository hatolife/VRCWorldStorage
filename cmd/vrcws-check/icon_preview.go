package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/hatolife/VRCWorldStorage/internal/favorites"
	"github.com/hatolife/VRCWorldStorage/internal/safepath"
)

// 画像取得済みのショートカットだけを試験レポート内の目視確認用フォルダに複製する。
func (s *suite) previewIcons()(int,error){
	state,err:=favorites.Scan(s.library)
	if err!=nil{return 0,err}
	dir:=filepath.Join(s.dir,"icon-preview")
	count:=0
	for _,entry:=range state.Entries{
		icon:=filepath.Join(s.library,"data","cache","icons",entry.ID+".ico")
		if err:=safepath.Check(icon);os.IsNotExist(err){continue}else if err!=nil{return count,err}
		b,err:=os.ReadFile(icon)
		if err!=nil{return count,err}
		if len(b)<22||!bytes.Equal(b[:4],[]byte{0,0,1,0}){return count,fmt.Errorf("invalid ICO: %s",entry.ID)}
		p:=filepath.Join(s.library,"favorites",filepath.FromSlash(entry.Path))
		shortcut,err:=os.ReadFile(p)
		if err!=nil{return count,err}
		id,err:=favorites.Parse(shortcut)
		if err!=nil||id!=entry.ID{return count,fmt.Errorf("invalid preview shortcut")}
		found:=false
		for _,line:=range strings.Split(strings.ReplaceAll(string(shortcut),"\r\n","\n"),"\n"){
			if line=="IconFile="+icon{found=true;break}
		}
		if !found{return count,fmt.Errorf("missing icon reference: %s",entry.ID)}
		if count==0{if err:=os.Mkdir(dir,0700);err!=nil{return count,err}}
		// 元の名前を保持し、別グループ間の同名衝突だけ番号で区別する。
		name:=filepath.Base(p)
		target:=filepath.Join(dir,name)
		if _,err:=os.Lstat(target);err==nil{target=filepath.Join(dir,fmt.Sprintf("%03d - %s.url",count+1,entry.ID))}else if !os.IsNotExist(err){return count,err}
		f,err:=os.OpenFile(target,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600)
		if err!=nil{return count,err}
		_,writeErr:=f.Write(shortcut)
		closeErr:=f.Close()
		if writeErr!=nil{return count,writeErr}
		if closeErr!=nil{return count,closeErr}
		count++
	}
	return count,nil
}
