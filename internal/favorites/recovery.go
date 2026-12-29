package favorites

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/safepath"
)

type Snapshot struct {
	At time.Time `json:"at"`
	State State `json:"state"`
}
type Generations struct {
	SchemaVersion int `json:"schemaVersion"`
	Current *Snapshot `json:"current"`
	Previous *Snapshot `json:"previous,omitempty"`
	Daily *Snapshot `json:"daily,omitempty"`
}

func recoveryDir(root string)string{return filepath.Join(root,"data","recovery","favorites")}
func statePath(root string)string{return filepath.Join(recoveryDir(root),"generations.json")}

func validRelative(p string)bool{
	parts:=strings.Split(p,"/")
	if len(parts)==0||(parts[0]!="Local"&&parts[0]!="VRChat"){return false}
	for _,part:=range parts{if !validName(part){return false}}
	return true
}

// スナップショットのパス、重複、親ディレクトリと対応表を検証する。
func validateState(s State)error{
	if s.Directories==nil||s.Entries==nil||s.Groups==nil{return fmt.Errorf("incomplete snapshot")}
	dirs,paths,ids:=map[string]bool{},map[string]bool{},map[string]bool{}
	for _,p:=range s.Directories{
		if !validRelative(p)||paths[strings.ToLower(p)]{return fmt.Errorf("invalid snapshot directory")}
		if strings.HasPrefix(p,"VRChat/")&&strings.Count(p,"/")!=1{return fmt.Errorf("nested group")}
		dirs[p]=true
		paths[strings.ToLower(p)]=true
	}
	if !dirs["VRChat"]||!dirs["Local"]{return fmt.Errorf("missing roots")}
	for p:=range dirs{
		if strings.Contains(p,"/")&&!dirs[strings.TrimSuffix(p,"/"+filepath.Base(p))]{return fmt.Errorf("missing parent directory")}
	}
	mapped,remote:=map[string]bool{},map[string]bool{}
	for _,g:=range s.Groups{
		if !strings.HasPrefix(g.Path,"VRChat/")||strings.Count(g.Path,"/")!=1||!dirs[g.Path]||mapped[g.Path]||(g.RemoteType!="world"&&g.RemoteType!="vrcPlusWorld")||strings.TrimSpace(g.RemoteGroup)==""||remote[g.RemoteType+":"+g.RemoteGroup]{return fmt.Errorf("invalid snapshot group mapping")}
		mapped[g.Path]=true
		remote[g.RemoteType+":"+g.RemoteGroup]=true
	}
	for p:=range dirs{if strings.HasPrefix(p,"VRChat/")&&!mapped[p]{return fmt.Errorf("unmapped group")}}
	if err:=checkSlots(s.Groups);err!=nil{return err}
	for _,e:=range s.Entries{
		p:=e.Path
		if !ValidID(e.ID)||ids[e.ID]||!validRelative(p)||!strings.EqualFold(filepath.Ext(p),".url")||paths[strings.ToLower(p)]{return fmt.Errorf("invalid snapshot entry")}
		parent:=strings.TrimSuffix(p,"/"+filepath.Base(p))
		if !dirs[parent]||strings.HasPrefix(p,"VRChat/")&&strings.Count(p,"/")!=2{return fmt.Errorf("invalid entry parent")}
		ids[e.ID]=true
		paths[strings.ToLower(p)]=true
	}
	return nil
}

func LoadGenerations(root string)(Generations,[]byte,error){
	g:=Generations{SchemaVersion:1}
	b,err:=readSmall(statePath(root),32<<20)
	if os.IsNotExist(err){return g,nil,nil}
	if err!=nil{return g,nil,err}
	d:=json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err:=d.Decode(&g);err!=nil{return g,nil,err}
	if d.Decode(new(any))!=io.EOF||g.SchemaVersion!=1||g.Current==nil{return g,nil,fmt.Errorf("invalid recovery data")}
	for _,s:=range []*Snapshot{g.Current,g.Previous,g.Daily}{
		if s!=nil{
			if s.At.IsZero(){return g,nil,fmt.Errorf("missing snapshot time")}
			if err:=validateState(s.State);err!=nil{return g,nil,err}
			if s.At.After(g.Current.At){return g,nil,fmt.Errorf("invalid snapshot chronology")}
		}
	}
	return g,b,nil
}

func lockEdit(root string)(func(),error){
	base:=filepath.Join(root,"favorites")
	if err:=safepath.Check(base);err!=nil{return nil,err}
	path:=filepath.Join(base,".edit.lock")
	f,err:=os.OpenFile(path,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600)
	if err!=nil{return nil,err}
	if err:=f.Close();err!=nil{os.Remove(path);return nil,err}
	return func(){os.Remove(path)},nil
}

func writeAtomic(path string,b,expected []byte)error{
	dir:=filepath.Dir(path)
	if err:=safepath.EnsureDir(dir);err!=nil{return err}
	tmp,err:=os.CreateTemp(dir,".staging-")
	if err!=nil{return err}
	defer os.Remove(tmp.Name())
	if _,err:=tmp.Write(b);err!=nil{tmp.Close();return err}
	if err:=tmp.Sync();err!=nil{tmp.Close();return err}
	if err:=tmp.Close();err!=nil{return err}
	if err:=safepath.Check(dir);err!=nil{return err}
	if expected==nil{return safepath.PublishNew(tmp.Name(),path)}
	current,err:=readSmall(path,32<<20)
	if err!=nil{return err}
	if !bytes.Equal(current,expected){return fmt.Errorf("file changed before replacement")}
	return os.Rename(tmp.Name(),path)
}

func marshal(v any)([]byte,error){
	b,err:=json.MarshalIndent(v,"","\t")
	if err!=nil{return nil,err}
	return append(b,'\n'),nil
}

func day(t time.Time)string{return t.In(time.FixedZone("JST",9*3600)).Format("2006-01-02")}

// 大規模変更や異常状態では正常世代を変更しない。
func Checkpoint(root string,at time.Time,allowLarge bool)(Diff,error){
	unlock,err:=lockEdit(root)
	if err!=nil{return Diff{},err}
	defer unlock()
	return checkpoint(root,at,allowLarge)
}

func checkpoint(root string,at time.Time,allowLarge bool)(Diff,error){
	var d Diff
	s,err:=Scan(root)
	if err!=nil{return d,err}
	g,old,err:=LoadGenerations(root)
	if err!=nil{return d,err}
	if g.Current!=nil{
		if at.Before(g.Current.At){return d,fmt.Errorf("clock moved backwards")}
		base,alignErr:=alignGroups(g.Current.State,s.Groups)
		if alignErr!=nil{base=g.Current.State}
		d=Compare(base,s)
		if alignErr!=nil{d.Warning=true}
		if d.Warning&&!allowLarge{return d,fmt.Errorf("large change; review diff and explicitly approve")}
		if reflect.DeepEqual(base,s){
			// 日付跨ぎでも同一分類は previous を失わない。
			if day(at)==day(g.Current.At){return d,nil}
			g.Daily=g.Current
			g.Current=&Snapshot{at,s}
		}else{
			if day(at)!=day(g.Current.At){g.Daily=g.Current}
			g.Previous=g.Current
			g.Current=&Snapshot{at,s}
		}
	}else{g.Current=&Snapshot{at,s}}
	b,err:=marshal(g)
	if err!=nil{return d,err}
	return d,writeAtomic(statePath(root),b,old)
}

func Inspect(root string)(Diff,error){
	s,err:=Scan(root)
	if err!=nil{return Diff{},err}
	g,_,err:=LoadGenerations(root)
	if err!=nil{return Diff{},err}
	if g.Current==nil{return Diff{},fmt.Errorf("no checkpoint exists")}
	base,alignErr:=alignGroups(g.Current.State,s.Groups)
	if alignErr!=nil{base=g.Current.State}
	d:=Compare(base,s)
	if alignErr!=nil{d.Warning=true}
	return d,nil
}

type RestoreResult struct{
	Diff Diff `json:"diff"`
	Backup string `json:"backup,omitempty"`
	RetainedDirectories []string `json:"retainedDirectories"`
}

func shortcut(root,id string)([]byte,error){
	content:="[InternetShortcut]\r\nURL="+prefix+id+"\r\n"
	icon:=filepath.Join(root,"data","cache","icons",id+".ico")
	if err:=safepath.Check(icon);err==nil{
		info,err:=os.Lstat(icon)
		if err!=nil||!info.Mode().IsRegular(){return nil,fmt.Errorf("invalid icon")}
		abs,err:=filepath.Abs(icon)
		if err!=nil{return nil,err}
		if strings.ContainsAny(abs,"\r\n"){return nil,fmt.Errorf("invalid icon path")}
		content+="IconFile="+abs+"\r\nIconIndex=0\r\n"
	}else if !os.IsNotExist(err){return nil,err}
	return []byte(content),nil
}

// 現在の正常構造を退避し、指定世代の分類だけを復元する。
func Restore(root,which string,apply bool)(RestoreResult,error){
	r:=RestoreResult{RetainedDirectories:[]string{}}
	unlock,err:=lockEdit(root)
	if err!=nil{return r,err}
	defer unlock()
	current,err:=scan(root,true)
	if err!=nil{return r,fmt.Errorf("repair invalid current structure before restore: %w",err)}
	g,_,err:=LoadGenerations(root)
	if err!=nil{return r,err}
	var target *Snapshot
	switch which{case "current":target=g.Current;case "previous":target=g.Previous;case "daily":target=g.Daily;default:return r,fmt.Errorf("unknown generation")}
	if target==nil{return r,fmt.Errorf("generation unavailable")}
	aligned,err:=alignGroups(target.State,current.Groups)
	if err!=nil{return r,err}
	return applyState(root,current,aligned,apply)
}

func applyState(root string,current,target State,apply bool)(RestoreResult,error){return applyStateWithFault(root,current,target,apply,nil)}

func applyStateWithFault(root string,current,target State,apply bool,afterRemove func()error)(RestoreResult,error){
	return applyStateKeepingShortcuts(root,current,target,apply,afterRemove,false)
}

func applyStateKeepingShortcuts(root string,current,target State,apply bool,afterRemove func()error,keep bool)(RestoreResult,error){
	r:=RestoreResult{RetainedDirectories:[]string{}}
	if err:=validateState(target);err!=nil{return r,err}
	r.Diff=Compare(current,target)
	if !apply{return r,nil}
	base:=filepath.Join(root,"favorites")
	full:=func(p string)string{return filepath.Join(base,filepath.FromSlash(p))}
	// 元の全参照を検証し、復元前の原本バイトを保存する。
	old:=map[string][]byte{}
	for _,e:=range current.Entries{
		b,err:=readSmall(full(e.Path),64<<10)
		if err!=nil{return r,err}
		id,err:=Parse(b)
		if err!=nil||id!=e.ID{return r,fmt.Errorf("current shortcut changed")}
		old[e.Path]=b
	}
	// 同じパスの非対象ファイルやディレクトリは置換しない。
	add:=map[string][]byte{}
	remove:=map[string][]byte{}
	for _,c:=range r.Diff.Changes{
		if c.Before!=""{remove[c.Before]=old[c.Before]}
		if c.After!=""{
			// GUI の移動では手動編集された .url の追加フィールドも維持する。
			if keep&&c.Before!=""{add[c.After]=old[c.Before];continue}
			b,err:=shortcut(root,c.ID)
			if err!=nil{return r,err}
			add[c.After]=b
		}
	}
	for p:=range add{
		if _,err:=os.Lstat(full(p));err==nil{
			if _,ok:=remove[p];!ok{return r,fmt.Errorf("restore path occupied: %q",p)}
		}else if !os.IsNotExist(err){return r,err}
	}
	for _,p:=range target.Directories{
		if info,err:=os.Lstat(full(p));err==nil{
			if !info.IsDir(){return r,fmt.Errorf("restore directory occupied: %q",p)}
			if err:=safepath.Check(full(p));err!=nil{return r,err}
		}else if !os.IsNotExist(err){return r,err}
	}
	if len(add)==0&&len(remove)==0&&reflect.DeepEqual(current.Directories,target.Directories){return r,nil}
	dir:=filepath.Join(recoveryDir(root),"before-restore")
	if err:=safepath.EnsureDir(dir);err!=nil{return r,err}
	backup,err:=os.MkdirTemp(dir,"backup-")
	if err!=nil{return r,err}
	r.Backup=backup
	payload:=struct{Snapshot Snapshot;Shortcuts map[string][]byte}{Snapshot{time.Now().UTC(),current},old}
	b,err:=marshal(payload)
	if err!=nil{return r,err}
	if err:=writeAtomic(filepath.Join(backup,"backup.json"),b,nil);err!=nil{return r,err}
	// 退避後に再走査し、非協調編集があれば変更前に停止する。
	check,err:=scan(root,true)
	if err!=nil||!reflect.DeepEqual(check,current){return r,fmt.Errorf("favorites changed before restore")}
	for p,want:=range remove{
		got,err:=readSmall(full(p),64<<10)
		if err!=nil||!bytes.Equal(got,want){return r,fmt.Errorf("shortcut changed before removal: %q",p)}
		if err:=os.Remove(full(p));err!=nil{return r,err}
		if afterRemove!=nil{if err:=afterRemove();err!=nil{return r,err}}
	}
	for _,p:=range target.Directories{if err:=safepath.EnsureDir(full(p));err!=nil{return r,err}}
	paths:=make([]string,0,len(add))
	for p:=range add{paths=append(paths,p)}
	sort.Strings(paths)
	for _,p:=range paths{if err:=writeAtomic(full(p),add[p],nil);err!=nil{return r,err}}
	dirs:=map[string]bool{}
	for _,p:=range target.Directories{dirs[p]=true}
	for i:=len(current.Directories)-1;i>=0;i--{
		p:=current.Directories[i]
		if dirs[p]{continue}
		if err:=safepath.Check(full(p));err!=nil{return r,err}
		children,err:=os.ReadDir(full(p))
		if err!=nil{return r,err}
		if len(children)!=0{r.RetainedDirectories=append(r.RetainedDirectories,p);continue}
		if err:=os.Remove(full(p));err!=nil{return r,err}
	}
	final,err:=Scan(root)
	if err!=nil{return r,err}
	if !reflect.DeepEqual(final.Entries,target.Entries){return r,fmt.Errorf("restore verification failed")}
	return r,nil
}
