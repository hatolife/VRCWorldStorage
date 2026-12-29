package favorites

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hatolife/VRCWorldStorage/internal/safepath"
)

var idPattern=regexp.MustCompile("^wrld_[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")
const prefix="https://vrchat.com/home/world/"

type Group struct {
	Path string `json:"path"`
	RemoteType string `json:"remoteType"`
	RemoteGroup string `json:"remoteGroup"`
}
type Groups struct {
	SchemaVersion int `json:"schemaVersion"`
	Groups []Group `json:"groups"`
}
type Entry struct {
	ID string `json:"id"`
	Path string `json:"path"`
}
type State struct {
	Directories []string `json:"directories"`
	Entries []Entry `json:"entries"`
	Groups []Group `json:"groups"`
}

func ValidID(id string)bool{return idPattern.MatchString(id)}

func validName(s string)bool{
	if s==""||s=="."||s==".."||!utf8.ValidString(s)||strings.HasSuffix(s," ")||strings.HasSuffix(s,"."){return false}
	for _,r:=range s{if unicode.IsControl(r)||strings.ContainsRune("<>:\"/\\|?*",r){return false}}
	base:=strings.ToUpper(strings.TrimRight(strings.SplitN(s,".",2)[0]," "))
	switch base{case "CON","PRN","AUX","NUL","CONIN$","CONOUT$":return false}
	for _,p:=range []string{"COM","LPT"}{if strings.HasPrefix(base,p)&&strings.Contains("123456789¹²³",strings.TrimPrefix(base,p))&&len([]rune(strings.TrimPrefix(base,p)))==1{return false}}
	return true
}

// ファイル名を識別子として使用せず、名前衝突を ID で回避する。
func Name(title,id string)(string,error){
	if !ValidID(id){return "",fmt.Errorf("invalid world ID")}
	var b strings.Builder
	for i,r:=range []rune(title){
		if i>=60{break}
		if unicode.IsControl(r)||strings.ContainsRune("<>:\"/\\|?*",r){r='_'}
		b.WriteRune(r)
	}
	s:=strings.Trim(strings.ToValidUTF8(b.String(),"_")," .")
	if !validName(s){s="World_"+s}
	return s+" ["+id+"].url",nil
}

func readSmall(path string,limit int64)([]byte,error){
	if err:=safepath.Check(path);err!=nil{return nil,err}
	info,err:=os.Lstat(path)
	if err!=nil{return nil,err}
	if !info.Mode().IsRegular()||info.Size()>limit{return nil,fmt.Errorf("invalid file or size: %q",path)}
	f,err:=os.Open(path)
	if err!=nil{return nil,err}
	defer f.Close()
	b,err:=io.ReadAll(io.LimitReader(f,limit+1))
	if err!=nil{return nil,err}
	if int64(len(b))>limit{return nil,fmt.Errorf("file exceeds limit")}
	return b,nil
}

// 自動アクセスせず、InternetShortcut の URL から正規 ID だけを抽出する。
func Parse(b []byte)(string,error){
	b=bytes.TrimPrefix(b,[]byte{0xef,0xbb,0xbf})
	if !utf8.Valid(b){return "",fmt.Errorf("invalid shortcut encoding")}
	section:=""
	id:=""
	for _,line:=range strings.Split(string(b),"\n"){
		line=strings.TrimSpace(line)
		if line==""||strings.HasPrefix(line,";"){continue}
		if strings.HasPrefix(line,"[")&&strings.HasSuffix(line,"]"){section=strings.ToLower(line);continue}
		key,value,ok:=strings.Cut(line,"=")
		if !ok{continue}
		if !strings.EqualFold(strings.TrimSpace(key),"URL"){continue}
		if section!="[internetshortcut]"||id!=""||!strings.HasPrefix(value,prefix){return "",fmt.Errorf("invalid or duplicate shortcut URL")}
		id=strings.TrimPrefix(value,prefix)
		if !ValidID(id){return "",fmt.Errorf("invalid shortcut world ID")}
	}
	if id==""{return "",fmt.Errorf("missing shortcut URL")}
	return id,nil
}

func groups(root string)([]Group,error){
	path:=filepath.Join(root,"data","groups.json")
	b,err:=readSmall(path,1<<20)
	if os.IsNotExist(err){return []Group{},nil}
	if err!=nil{return nil,err}
	var g Groups
	d:=json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err:=d.Decode(&g);err!=nil{return nil,err}
	if d.Decode(new(any))!=io.EOF||g.SchemaVersion!=1||g.Groups==nil{return nil,fmt.Errorf("invalid group mapping")}
	paths,remote:=map[string]bool{},map[string]bool{}
	for _,v:=range g.Groups{
		p:=strings.Split(v.Path,"/")
		key:=v.RemoteType+"/"+v.RemoteGroup
		if len(p)!=2||p[0]!="VRChat"||!validName(p[1])||(v.RemoteType!="world"&&v.RemoteType!="vrcPlusWorld")||strings.TrimSpace(v.RemoteGroup)==""||paths[strings.ToLower(v.Path)]||remote[key]{return nil,fmt.Errorf("invalid or duplicate group mapping")}
		paths[strings.ToLower(v.Path)]=true
		remote[key]=true
	}
	sort.Slice(g.Groups,func(i,j int)bool{return slotOf(g.Groups[i].Path)<slotOf(g.Groups[j].Path)})
	if err:=checkSlots(g.Groups);err!=nil{return nil,err}
	return g.Groups,nil
}

// 二領域全体を検証し、未知ファイルは変更しない。
func Scan(root string)(State,error){return scan(root,false)}

// 復元時だけ欠落ディレクトリを許容し、その他の不正構造は拒否する。
func scan(root string,allowMissing bool)(State,error){
	state:=State{Directories:[]string{},Entries:[]Entry{}}
	var err error
	state.Groups,err=groups(root)
	if err!=nil{return state,err}
	if err:=resolveSlots(root,state.Groups,allowMissing);err!=nil{return state,err}
	base:=filepath.Join(root,"favorites")
	if err:=safepath.Check(base);err!=nil{return state,err}
	mapped:=map[string]bool{}
	for _,g:=range state.Groups{mapped[g.Path]=false}
	seen:=map[string]string{}
	folded:=map[string]string{}
	for _,area:=range []string{"VRChat","Local"}{
		start:=filepath.Join(base,area)
		if err:=safepath.Check(start);err!=nil{if allowMissing&&os.IsNotExist(err){continue};return state,err}
		info,err:=os.Lstat(start)
		if err!=nil||!info.IsDir(){return state,fmt.Errorf("missing area %s",area)}
		err=filepath.WalkDir(start,func(path string,e os.DirEntry,err error)error{
			if err!=nil{return err}
			if err:=safepath.Check(path);err!=nil{return err}
			rel,err:=filepath.Rel(base,path)
			if err!=nil{return err}
			rel=filepath.ToSlash(rel)
			if prior,ok:=folded[strings.ToLower(rel)];ok&&prior!=rel{return fmt.Errorf("case collision: %q and %q",prior,rel)}
			folded[strings.ToLower(rel)]=rel
			parts:=strings.Split(rel,"/")
			if !validName(e.Name()){return fmt.Errorf("invalid Windows name: %q",rel)}
			if e.IsDir(){
				if area=="VRChat"&&len(parts)>1{
					if len(parts)!=2{return fmt.Errorf("nested remote group: %q",rel)}
					if _,ok:=mapped[rel];!ok{return fmt.Errorf("unknown remote group: %q",rel)}
					mapped[rel]=true
				}
				state.Directories=append(state.Directories,rel)
				return nil
			}
			info,err:=e.Info()
			if err!=nil{return err}
			if !info.Mode().IsRegular(){return fmt.Errorf("nonregular entry: %q",rel)}
			if !strings.EqualFold(filepath.Ext(rel),".url"){return nil}
			if area=="VRChat"&&len(parts)!=3{return fmt.Errorf("shortcut outside group: %q",rel)}
			b,err:=readSmall(path,64<<10)
			if err!=nil{return err}
			id,err:=Parse(b)
			if err!=nil{return fmt.Errorf("%q: %w",rel,err)}
			if old,ok:=seen[id];ok{return fmt.Errorf("duplicate %s: %q and %q",id,old,rel)}
			seen[id]=rel
			state.Entries=append(state.Entries,Entry{id,rel})
			return nil
		})
		if err!=nil{return state,err}
	}
	for p,found:=range mapped{if !found&&!allowMissing{return state,fmt.Errorf("missing remote group: %q",p)}}
	sort.Strings(state.Directories)
	sort.Slice(state.Entries,func(i,j int)bool{return state.Entries[i].ID<state.Entries[j].ID})
	return state,nil
}

// 明示された Local 分類だけに新規参照を生成する。
func Add(root,category,id,title string)(string,error){
	if !ValidID(id){return "",fmt.Errorf("invalid world ID")}
	if err:=safepath.Check(filepath.Join(root,"data","worlds",id,"world.json"));err!=nil{return "",err}
	if category!=""{for _,part:=range strings.Split(category,"/"){if !validName(part){return "",fmt.Errorf("invalid category")}}}
	base:=filepath.Join(root,"favorites")
	if err:=safepath.Check(base);err!=nil{return "",err}
	lock:=filepath.Join(base,".edit.lock")
	f,err:=os.OpenFile(lock,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600)
	if err!=nil{return "",err}
	defer os.Remove(lock)
	if err:=f.Close();err!=nil{return "",err}
	state,err:=Scan(root)
	if err!=nil{return "",err}
	for _,e:=range state.Entries{if e.ID==id{return "",fmt.Errorf("world already classified: %q",e.Path)}}
	dir:=filepath.Join(base,"Local",filepath.FromSlash(category))
	if err:=safepath.EnsureDir(dir);err!=nil{return "",err}
	name,err:=Name(title,id)
	if err!=nil{return "",err}
	target:=filepath.Join(dir,name)
	content:="[InternetShortcut]\r\nURL="+prefix+id+"\r\n"
	icon:=filepath.Join(root,"data","cache","icons",id+".ico")
	if err:=safepath.Check(icon);err==nil{
		info,err:=os.Lstat(icon)
		if err!=nil||!info.Mode().IsRegular(){return "",fmt.Errorf("invalid icon")}
		abs,err:=filepath.Abs(icon)
		if err!=nil{return "",err}
		if strings.ContainsAny(abs,"\r\n"){return "",fmt.Errorf("invalid icon path")}
		content+="IconFile="+abs+"\r\nIconIndex=0\r\n"
	}else if !os.IsNotExist(err){return "",err}
	tmp,err:=os.CreateTemp(dir,".shortcut-")
	if err!=nil{return "",err}
	defer os.Remove(tmp.Name())
	if _,err:=tmp.WriteString(content);err!=nil{tmp.Close();return "",err}
	if err:=tmp.Sync();err!=nil{tmp.Close();return "",err}
	if err:=tmp.Close();err!=nil{return "",err}
	if err:=safepath.Check(dir);err!=nil{return "",err}
	return target,safepath.PublishNew(tmp.Name(),target)
}

type Change struct {
	ID string `json:"id"`
	Before string `json:"before,omitempty"`
	After string `json:"after,omitempty"`
}
type Diff struct {
	Changes []Change `json:"changes"`
	Warning bool `json:"warning"`
	RemovedDirectories []string `json:"removedDirectories"`
}

func Compare(before,after State)Diff{
	d:=Diff{Changes:[]Change{},RemovedDirectories:[]string{}}
	old,next:=map[string]string{},map[string]string{}
	for _,e:=range before.Entries{old[e.ID]=e.Path}
	for _,e:=range after.Entries{next[e.ID]=e.Path}
	for id,p:=range old{if next[id]!=p{d.Changes=append(d.Changes,Change{id,p,next[id]})}}
	for id,p:=range next{if _,ok:=old[id];!ok{d.Changes=append(d.Changes,Change{id,"",p})}}
	sort.Slice(d.Changes,func(i,j int)bool{return d.Changes[i].ID<d.Changes[j].ID})
	dirs:=map[string]bool{}
	for _,p:=range after.Directories{dirs[p]=true}
	for _,p:=range before.Directories{if !dirs[p]{d.RemovedDirectories=append(d.RemovedDirectories,p)}}
	sort.Strings(d.RemovedDirectories)
	n:=len(d.Changes)
	d.Warning=n>=50||(n>=10&&n*4>=len(before.Entries))||(len(before.Entries)>0&&len(after.Entries)==0)||len(d.RemovedDirectories)>0
	return d
}
