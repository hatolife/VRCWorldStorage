package vrchatapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"
	"unicode/utf8"

	"github.com/hatolife/VRCWorldStorage/internal/raw"
	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/safepath"
)

const pageMaxBytes = 16 << 20

var pageSnapshotID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,95}$`)
var pageReservedID = regexp.MustCompile(`(?i)^(CON|PRN|AUX|NUL|COM[1-9]|LPT[1-9])$`)

type PageRecord struct {
	SchemaVersion int `json:"schemaVersion"`
	Source string `json:"source"`
	WorldID string `json:"worldId"`
	SnapshotID string `json:"snapshotId"`
	URL string `json:"url"`
	AcquiredAt time.Time `json:"acquiredAt"`
	Kind string `json:"kind"`
	Complete bool `json:"complete"`
	File raw.File `json:"file"`
}

// 合成 HTML の保存基盤のみを実装する。実ページの秘密除外・取得成功判定は別途必要。
func saveFixturePage(ctx context.Context, root, world, id string, acquired time.Time, complete bool, body []byte) (string,error) {
	if err:=ctx.Err();err!=nil{return "",err}
	if !remote.ValidWorld(world)||!pageSnapshotID.MatchString(id)||pageReservedID.MatchString(id)||acquired.IsZero()||!complete||!validPageBytes(body){return "",fmt.Errorf("不正または不完全なページ原本です。")}
	m:=PageRecord{SchemaVersion:1,Source:"mock",WorldID:world,SnapshotID:id,URL:"https://vrchat.com/home/world/"+world,AcquiredAt:acquired.UTC(),Kind:"initial-html",Complete:true,File:raw.Entry("page.html.txt",body)}
	parent:=filepath.Join(root,"data","raw","vrchat-mock-pages",world)
	if err:=safepath.EnsureDir(parent);err!=nil{return "",err}
	lock:=filepath.Join(parent,"."+id+".lock")
	f,err:=os.OpenFile(lock,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600)
	if err!=nil{return "",err}
	defer os.Remove(lock)
	if err:=f.Close();err!=nil{return "",err}
	target:=filepath.Join(parent,id)
	if _,err:=os.Lstat(target);!os.IsNotExist(err){return "",fmt.Errorf("ページ原本が既に存在するか確認できません。")}
	stage,err:=os.MkdirTemp(parent,".staging-")
	if err!=nil{return "",err}
	defer os.RemoveAll(stage)
	if err:=writePageFile(filepath.Join(stage,m.File.Name),body);err!=nil{return "",err}
	b,err:=json.MarshalIndent(m,"","\t")
	if err!=nil{return "",err}
	if err:=writePageFile(filepath.Join(stage,"manifest.json"),append(b,'\n'));err!=nil{return "",err}
	if _,err:=verifyFixturePage(stage);err!=nil{return "",err}
	if err:=ctx.Err();err!=nil{return "",err}
	if err:=safepath.Check(parent);err!=nil{return "",err}
	if err:=safepath.PublishNew(stage,target);err!=nil{return "",err}
	return target,nil
}

// HTML の実行や表示をせず、記録とバイト列の整合性だけを検証する。
func verifyFixturePage(dir string)(PageRecord,error){
	var m PageRecord
	if err:=safepath.Check(dir);err!=nil{return m,err}
	entries,err:=os.ReadDir(dir)
	if err!=nil{return m,err}
	if len(entries)!=2{return m,fmt.Errorf("ページ原本のファイル構成が不正です。")}
	b,err:=readPageFile(filepath.Join(dir,"manifest.json"),16<<10)
	if err!=nil{return m,err}
	if err:=decodeStrict(b,&m);err!=nil{return PageRecord{},fmt.Errorf("ページ原本の manifest が不正です。")}
	if m.SchemaVersion!=1||m.Source!="mock"||!remote.ValidWorld(m.WorldID)||!pageSnapshotID.MatchString(m.SnapshotID)||pageReservedID.MatchString(m.SnapshotID)||m.URL!="https://vrchat.com/home/world/"+m.WorldID||m.AcquiredAt.IsZero()||m.Kind!="initial-html"||!m.Complete||m.File.Name!="page.html.txt"||m.File.Size<=0||m.File.Size>pageMaxBytes{return PageRecord{},fmt.Errorf("ページ原本の manifest が不正です。")}
	body,err:=readPageFile(filepath.Join(dir,m.File.Name),pageMaxBytes)
	if err!=nil{return PageRecord{},err}
	if !validPageBytes(body)||raw.Entry(m.File.Name,body)!=m.File{return PageRecord{},fmt.Errorf("ページ原本の内容またはハッシュが不正です。")}
	return m,nil
}

func validPageBytes(b []byte)bool{return len(bytes.TrimSpace(b))>0&&len(b)<=pageMaxBytes&&utf8.Valid(b)&&!bytes.ContainsRune(b,0)}

func readPageFile(path string,limit int64)([]byte,error){
	if err:=safepath.Check(path);err!=nil{return nil,err}
	f,err:=os.Open(path)
	if err!=nil{return nil,err}
	defer f.Close()
	info,err:=f.Stat()
	if err!=nil{return nil,err}
	if !info.Mode().IsRegular()||info.Size()>limit{return nil,fmt.Errorf("ページ原本のファイル形式またはサイズが不正です。")}
	b,err:=io.ReadAll(io.LimitReader(f,limit+1))
	if err!=nil{return nil,err}
	if int64(len(b))>limit{return nil,fmt.Errorf("ページ原本のサイズ上限を超えました。")}
	return b,nil
}

func writePageFile(path string,b []byte)error{
	f,err:=os.OpenFile(path,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600)
	if err!=nil{return err}
	if _,err:=f.Write(b);err!=nil{f.Close();return err}
	if err:=f.Sync();err!=nil{f.Close();return err}
	return f.Close()
}
