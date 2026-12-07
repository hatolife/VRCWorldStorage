package vrchatapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"image"
	_ "image/jpeg"
	_ "image/png"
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
	Files []raw.File `json:"files"`
}

// 合成ページの保存基盤。実ページの秘密除外・取得成功判定は別途必要。
func saveFixturePage(ctx context.Context, root, world, id string, acquired time.Time, complete bool, payload map[string][]byte) (string,error) {
	if err:=ctx.Err();err!=nil{return "",err}
	if !remote.ValidWorld(world)||!pageSnapshotID.MatchString(id)||pageReservedID.MatchString(id)||acquired.IsZero()||!complete{return "",fmt.Errorf("不正または不完全なページ原本です。")}
	files,err:=validateFixturePayload(world,payload)
	if err!=nil{return "",err}
	m:=PageRecord{SchemaVersion:1,Source:"mock",WorldID:world,SnapshotID:id,URL:"https://vrchat.com/home/world/"+world,AcquiredAt:acquired.UTC(),Kind:"initial-html-bundle",Complete:true,Files:files}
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
	for _,f:=range m.Files{
		if err:=writePageFile(filepath.Join(stage,f.Name),payload[f.Name]);err!=nil{return "",err}
	}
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
	if len(entries)!=4{return m,fmt.Errorf("ページ原本のファイル構成が不正です。")}
	b,err:=readPageFile(filepath.Join(dir,"manifest.json"),16<<10)
	if err!=nil{return m,err}
	if err:=decodeStrict(b,&m);err!=nil{return PageRecord{},fmt.Errorf("ページ原本の manifest が不正です。")}
	if m.SchemaVersion!=1||m.Source!="mock"||!remote.ValidWorld(m.WorldID)||!pageSnapshotID.MatchString(m.SnapshotID)||pageReservedID.MatchString(m.SnapshotID)||m.URL!="https://vrchat.com/home/world/"+m.WorldID||m.AcquiredAt.IsZero()||m.Kind!="initial-html-bundle"||!m.Complete||len(m.Files)!=3{return PageRecord{},fmt.Errorf("ページ原本の manifest が不正です。")}
	payload:=map[string][]byte{}
	for _,f:=range m.Files{
		limit:=fixtureFileLimit(f.Name)
		if limit==0||f.Size<=0||f.Size>limit||payload[f.Name]!=nil{return PageRecord{},fmt.Errorf("ページ原本のファイル構成が不正です。")}
		body,err:=readPageFile(filepath.Join(dir,f.Name),limit)
		if err!=nil{return PageRecord{},err}
		if raw.Entry(f.Name,body)!=f{return PageRecord{},fmt.Errorf("ページ原本のハッシュが不正です。")}
		payload[f.Name]=body
	}
	files,err:=validateFixturePayload(m.WorldID,payload)
	if err!=nil{return PageRecord{},err}
	for i,f:=range files{if f!=m.Files[i]{return PageRecord{},fmt.Errorf("ページ原本のファイル順が不正です。")}}
	return m,nil
}

func validPageBytes(b []byte)bool{return len(bytes.TrimSpace(b))>0&&len(b)<=pageMaxBytes&&utf8.Valid(b)&&!bytes.ContainsRune(b,0)}

// ファイル名を固定し、任意のパスや任意の形式を保存しない。
func fixtureFileLimit(name string)int64{
	switch name{case "page.html.txt":return pageMaxBytes;case "detail.json":return 1<<20;case "thumbnail.png","thumbnail.jpeg":return 32<<20}
	return 0
}

// 合成ページの必須データと実画像を検証し、固定順の manifest を生成する。
func validateFixturePayload(world string,p map[string][]byte)([]raw.File,error){
	if len(p)!=3||!validPageBytes(p["page.html.txt"]){return nil,fmt.Errorf("ページ本文が不正です。")}
	var detail struct{ID string `json:"id"`;Name string `json:"name"`}
	b:=p["detail.json"]
	if !validPageBytes(b)||int64(len(b))>fixtureFileLimit("detail.json")||decodeStrict(b,&detail)!=nil||detail.ID!=world||detail.Name==""{return nil,fmt.Errorf("関連 JSON が不正です。")}
	name:="thumbnail.png"
	format:="png"
	if _,ok:=p[name];!ok{name="thumbnail.jpeg";format="jpeg"}
	b=p[name]
	if len(b)==0||int64(len(b))>fixtureFileLimit(name){return nil,fmt.Errorf("画像サイズが不正です。")}
	cfg,actual,err:=image.DecodeConfig(bytes.NewReader(b))
	if err!=nil||actual!=format||cfg.Width<=0||cfg.Height<=0||int64(cfg.Width)>(16<<20)/int64(cfg.Height){return nil,fmt.Errorf("画像形式または寸法が不正です。")}
	img,actual,err:=image.Decode(bytes.NewReader(b))
	if err!=nil||actual!=format||img.Bounds().Dx()!=cfg.Width||img.Bounds().Dy()!=cfg.Height{return nil,fmt.Errorf("画像内容が不正です。")}
	return []raw.File{raw.Entry("page.html.txt",p["page.html.txt"]),raw.Entry("detail.json",p["detail.json"]),raw.Entry(name,b)},nil
}

func readPageFile(path string,limit int64)([]byte,error){
	if err:=safepath.Check(path);err!=nil{return nil,err}
	info,err:=os.Lstat(path)
	if err!=nil{return nil,err}
	if !info.Mode().IsRegular()||info.Size()>limit{return nil,fmt.Errorf("ページ原本のファイル形式またはサイズが不正です。")}
	f,err:=os.Open(path)
	if err!=nil{return nil,err}
	defer f.Close()
	info,err=f.Stat()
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
