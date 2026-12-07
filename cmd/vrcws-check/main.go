package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"flag"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/app"
	"github.com/hatolife/VRCWorldStorage/internal/authbroker"
	"github.com/hatolife/VRCWorldStorage/internal/archive"
	"github.com/hatolife/VRCWorldStorage/internal/buildinfo"
	"github.com/hatolife/VRCWorldStorage/internal/config"
	"github.com/hatolife/VRCWorldStorage/internal/favorites"
	"github.com/hatolife/VRCWorldStorage/internal/raw"
	"github.com/hatolife/VRCWorldStorage/internal/safepath"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
	"github.com/hatolife/VRCWorldStorage/internal/vrchatapi"
	"github.com/hatolife/VRCWorldStorage/internal/officialsync"
)

type stepResult struct {
	Number string `json:"number"`
	Name string `json:"name"`
	Status string `json:"status"`
	ExitCode *int `json:"exitCode"`
	Detail string `json:"detail"`
}

type suite struct {
	dir, exe, work, synthetic, library string
	fetchImages bool
	full bool
	thumbnailFailed bool
	probeVerified bool
	brokerPID int
	imageLimit int
	openExplorer bool
	env []string
	imports config.Import
	snapshots map[string]string
	fixture string
	icon string
	results []stepResult
}

const testID = "wrld_00000000-0000-0000-0000-000000000001"
var errSkip = errors.New("skipped")

type childError struct { label string; code int }
func (e childError) Error() string { return fmt.Sprintf("%s exit=%d; see %s.stderr.txt",e.label,e.code,e.label) }

func main(){os.Exit(run())}

// 本番データへの書き込みを避けて配布済み独立 EXE を順に確認する。
func run() int {
	exe,err:=os.Executable()
	if err!=nil{fmt.Fprintln(os.Stderr,err);return 1}
	c,args,err:=app.Parse(os.Args[1:],exe)
	if err!=nil{fmt.Fprintln(os.Stderr,err);return 2}
	flags:=flag.NewFlagSet("check",flag.ContinueOnError)
	fetchImages:=flags.Bool("apply",false,"allow public thumbnail and unauthenticated API requests")
	full:=flags.Bool("full",false,"include retired diagnostic steps")
	imageLimit:=flags.Int("limit",3,"maximum public thumbnail requests (1-400)")
	noExplorer:=flags.Bool("no-explorer",false,"verify Explorer target without launching Explorer")
	if err:=flags.Parse(args);err!=nil||flags.NArg()!=0||*imageLimit<1||*imageLimit>400{return 2}
	parent:=filepath.Join(c.Root,"data","check-runs")
	if err:=safepath.EnsureDir(parent);err!=nil{fmt.Fprintln(os.Stderr,err);return 1}
	dir,err:=os.MkdirTemp(parent,"check-")
	if err!=nil{fmt.Fprintln(os.Stderr,err);return 1}
	name:="vrcws"
	if runtime.GOOS=="windows"{name+=".exe"}
	s:=suite{dir:dir,exe:filepath.Join(filepath.Dir(exe),name),work:filepath.Join(dir,"work"),synthetic:filepath.Join(dir,"synthetic"),imports:c.Import,snapshots:map[string]string{},library:filepath.Join(dir,"library"),fetchImages:*fetchImages,full:*full,imageLimit:*imageLimit,openExplorer:!*noExplorer&&runtime.GOOS=="windows"}
	for _,e:=range os.Environ(){if !strings.HasPrefix(strings.ToUpper(e),"VRCWS_"){s.env=append(s.env,e)}}
	for _,p:=range []string{s.work,s.synthetic,s.library}{if err:=os.Mkdir(p,0700);err!=nil{fmt.Fprintln(os.Stderr,err);return 1}}
	fmt.Println("Build:",buildinfo.String())
	fmt.Println("Report:",dir)
	fmt.Println("All writes are isolated; source databases are read-only.")
	s.regression("01","doctor",s.doctor)
	s.regression("02","config-init",s.init)
	s.step("03","config-ui HTTP",s.checkUI)
	s.regression("04","vrcx-export",func()(string,error){return s.export("04","vrcx")})
	s.regression("05","vrcx0-export",func()(string,error){return s.export("05","vrcx0")})
	s.regression("06","raw-reuse",s.reuse)
	s.regression("07","raw verify",s.verify)
	s.regression("08","archive-import",s.importWorlds)
	s.regression("09","image (synthetic)",s.image)
	s.regression("10","favorites (synthetic)",s.favorites)
	s.regression("11","mock demo",s.mock)
	s.step("12","prepare-local",s.prepareLibrary)
	s.step("13","open-favorites",s.explorer)
	s.step("14","fetch-thumbnails",func()(string,error){detail,err:=s.thumbnails();s.thumbnailFailed=err!=nil;return detail,err})
	s.step("15","api-probe",s.apiProbe)
	s.step("16","auth-session",s.authSession)
	s.step("17","auth-control",s.authControl)
	var summary strings.Builder
	fmt.Fprintln(&summary,"Build:",buildinfo.String())
	fmt.Fprintln(&summary,"Report:",dir)
	fmt.Fprintln(&summary,"Library:",filepath.Join(s.library,"favorites"))
	if _,err:=os.Stat(filepath.Join(s.dir,"icon-preview"));err==nil{fmt.Fprintln(&summary,"Icon preview:",filepath.Join(s.dir,"icon-preview"))}
	fmt.Fprintf(&summary,"Full regression: %t; live requests enabled: %t; Explorer rendering/drag-and-drop remain manual.\n",s.full,s.fetchImages)
	fmt.Fprintln(&summary,"NUMBER  STATUS  EXIT  OPERATION / DETAIL")
	code:=0
	pass,fail,skip:=0,0,0
	for _,r:=range s.results{
		exit:="-"
		if r.ExitCode!=nil{exit=fmt.Sprint(*r.ExitCode)}
		fmt.Fprintf(&summary,"%s      %-7s %-5s %s / %s\n",r.Number,r.Status,exit,r.Name,r.Detail)
		switch r.Status{case "PASS":pass++;case "FAIL":fail++;code=1;default:skip++;code=1}
	}
	fmt.Fprintf(&summary,"PASS=%d FAIL=%d SKIP=%d\n",pass,fail,skip)
	fmt.Print("\n"+summary.String())
	data,err:=json.MarshalIndent(s.results,"","\t")
	if err!=nil{fmt.Fprintln(os.Stderr,err);return 1}
	if err:=os.WriteFile(filepath.Join(dir,"summary.json"),append(data,'\n'),0600);err!=nil{fmt.Fprintln(os.Stderr,err);return 1}
	if err:=os.WriteFile(filepath.Join(dir,"summary.txt"),[]byte(summary.String()),0600);err!=nil{fmt.Fprintln(os.Stderr,err);return 1}
	if err:=os.WriteFile(filepath.Join(dir,"share-report.txt"),[]byte(shareReport(buildinfo.String(),s.full,s.fetchImages,s.openExplorer,s.results)),0600);err!=nil{fmt.Fprintln(os.Stderr,err);return 1}
	fmt.Println("共有用報告: share-report.txt（Report に表示されたフォルダ内）")
	return code
}

// 確認済みの旧試験は明示指定した場合だけ実行する。
func (s *suite) regression(number,name string,f func()(string,error)){
	if s.full{s.step(number,name,f)}
}

func (s *suite) step(number,name string,f func()(string,error)){
	fmt.Printf("\n[%s] %s\n",number,name)
	detail,err:=f()
	code:=0
	r:=stepResult{Number:number,Name:name,Status:"PASS",ExitCode:&code,Detail:detail}
	if err!=nil{
		r.Status="FAIL"
		code=1
		var child childError
		if errors.As(err,&child){code=child.code}
		if errors.Is(err,errSkip){r.Status="SKIP";r.ExitCode=nil}
		if detail!=""{detail+="; "}
		r.Detail=detail+err.Error()
	}
	s.results=append(s.results,r)
	fmt.Printf("[%s] %s: %s\n",number,r.Status,r.Detail)
}

func (s *suite) tool(name string) string {
	return filepath.Join(filepath.Dir(s.exe),"vrcws-"+name+filepath.Ext(s.exe))
}

// 標準出力と診断を分け、子プロセスの実際の終了コードを保存する。
func (s *suite) command(label,root string,args ...string)([]byte,error){
	timeout:=3*time.Minute
	if label=="14-apply"{timeout=time.Duration(s.imageLimit)*28*time.Second+3*time.Minute}
	if label=="16"{timeout=45*time.Minute}
	ctx,cancel:=context.WithTimeout(context.Background(),timeout)
	defer cancel()
	// Doctor でディスパッチャを検証し、他はタイムアウト時に子を残さないため直接起動する。
	target:=s.exe
	if label!="01"{target=s.tool(args[0]);args=args[1:]}
	cmd:=exec.CommandContext(ctx,target,append([]string{"--root",root,"--log-level","debug","--file-log-level","trace","--file-log=true"},args...)...)
	cmd.Env=s.env
	var stdout,stderr bytes.Buffer
	cmd.Stdout=&stdout
	cmd.Stderr=&stderr
	if label=="14-apply"||label=="16"{cmd.Stderr=io.MultiWriter(&stderr,os.Stderr)}
	if label=="16"{cmd.Stdin=os.Stdin}
	err:=cmd.Run()
	code:=0
	if err!=nil{code=1;var e *exec.ExitError;if errors.As(err,&e)&&e.ExitCode()>=0{code=e.ExitCode()}}
	for name,b:=range map[string][]byte{label+".stdout.json":stdout.Bytes(),label+".stderr.txt":stderr.Bytes(),label+".exit.txt":[]byte(fmt.Sprintf("ERRORLEVEL=%d\n",code))}{
		if writeErr:=os.WriteFile(filepath.Join(s.dir,name),b,0600);writeErr!=nil{return nil,writeErr}
	}
	if err!=nil{return stdout.Bytes(),childError{label,code}}
	return stdout.Bytes(),nil
}

func (s *suite) doctor()(string,error){
	b,err:=s.command("01",s.work,"doctor")
	if err!=nil{return "",err}
	var r struct{Root,Build,OS,Arch,LogPath string;LogAvailable bool}
	if err:=json.Unmarshal(b,&r);err!=nil{return "",err}
	if r.Root!=s.work||r.Build!=buildinfo.String()||r.OS!=runtime.GOOS||r.Arch!=runtime.GOARCH||!r.LogAvailable{return "",fmt.Errorf("doctor output mismatch")}
	if _,err:=os.Stat(r.LogPath);err!=nil{return "",err}
	return "root, build, OS, architecture and file log verified",nil
}

func (s *suite) init()(string,error){
	if _,err:=s.command("02",s.work,"config","init");err!=nil{return "",err}
	for _,p:=range []string{"data/raw","data/worlds","data/cache","data/logs","favorites/Local","favorites/VRChat"}{
		i,err:=os.Stat(filepath.Join(s.work,filepath.FromSlash(p)))
		if err!=nil||!i.IsDir(){return "",fmt.Errorf("missing initialized directory: %s",p)}
	}
	cfg,err:=config.Load(s.work)
	if err!=nil{return "",err}
	if cfg.Revision=="missing"||cfg.Config!=config.Default(){return "",fmt.Errorf("initial config mismatch")}
	cfg.Config.Import=s.imports
	if err:=config.Save(s.work,cfg.Config,cfg.Revision);err!=nil{return "",err}
	if _,err:=s.command("02-repeat",s.work,"config","init");err!=nil{return "",err}
	got,err:=config.Load(s.work)
	if err!=nil||got.Config!=cfg.Config{return "",fmt.Errorf("config not preserved")}
	return "directories, defaults and repeat preservation verified",nil
}

func (s *suite) export(label,source string)(string,error){
	command:=source+"-export"
	path:=s.imports.VRCXPath
	if source=="vrcx0"{path=s.imports.VRCX0Path}
	args:=[]string{command}
	if path!=""{args=append(args,"--db",path)}
	b,err:=s.command(label,s.work,args...)
	if err!=nil{return "",err}
	var r struct{Path string}
	if err:=json.Unmarshal(b,&r);err!=nil{return "",err}
	m,p,err:=raw.Load(r.Path)
	if err!=nil{return "",err}
	if m.Source!=source{return "",fmt.Errorf("wrong source")}
	e,err:=vrcx.Decode(m,p)
	if err!=nil{return "",err}
	s.snapshots[source]=r.Path
	return fmt.Sprintf("favorites=%d worlds=%d missing_cache=%d groups=%d",e.FavoriteCount,e.WorldCount,e.MissingCacheCount,len(e.Groups)),nil
}

func (s *suite) reuse()(string,error){
	if len(s.snapshots)==0{return "",errSkip}
	for _,source:=range []string{"vrcx","vrcx0"}{
		path,ok:=s.snapshots[source]
		if !ok{continue}
		b,err:=s.command("06-"+source,s.work,"raw-reuse","--source",source)
		if err!=nil{return "",err}
		var r raw.ReuseResult
		if err:=json.Unmarshal(b,&r);err!=nil{return "",err}
		if r.Reused||r.Path!=path{return "",fmt.Errorf("current snapshot was not reused")}
		// 明示した旧ビルドからのコピーを専用の合成ビルド配置で確認する。
		m,p,err:=raw.Load(path)
		if err!=nil{return "",err}
		oldID:="v0.0.1.20000101-000000.0000001"
		old:=filepath.Join(s.dir,"VRCWorldStorage."+oldID)
		if err:=os.MkdirAll(filepath.Join(old,"_app"),0700);err!=nil{return "",err}
		info:=map[string]string{"version":"v0.0.1","timestamp":"2000-01-01T00:00:00+09:00","commit":"0000001"+strings.Repeat("0",33),"identifier":oldID,"os":"windows","arch":"amd64"}
		b,err=json.Marshal(info)
		if err!=nil{return "",err}
		if err:=os.WriteFile(filepath.Join(old,"_app","build-info.json"),b,0600);err!=nil{return "",err}
		oldPath,err:=raw.Save(old,m,p)
		if err!=nil{return "",err}
		target:=filepath.Join(s.dir,"reuse")
		if err:=os.MkdirAll(target,0700);err!=nil{return "",err}
		b,err=s.command("06-copy-"+source,target,"raw-reuse","--source",source,"--from",old)
		if err!=nil{return "",err}
		if err:=json.Unmarshal(b,&r);err!=nil{return "",err}
		if !r.Reused||r.From!=oldPath{return "",fmt.Errorf("previous snapshot was not copied")}
		for _,name:=range []string{"manifest.json","favorites.json"}{
			original,err:=os.ReadFile(filepath.Join(path,name));if err!=nil{return "",err}
			for _,d:=range []string{oldPath,r.Path}{got,err:=os.ReadFile(filepath.Join(d,name));if err!=nil||!bytes.Equal(got,original){return "",fmt.Errorf("reused snapshot content mismatch")}}
		}
	}
	return fmt.Sprintf("%d sources: current reuse and isolated previous-build copy verified",len(s.snapshots)),nil
}

func (s *suite) verify()(string,error){
	if len(s.snapshots)==0{return "",errSkip}
	b,err:=s.command("07",s.work,"raw","verify")
	if err!=nil{return "",err}
	var r []raw.Candidate
	if err:=json.Unmarshal(b,&r);err!=nil{return "",err}
	if len(r)!=len(s.snapshots){return "",fmt.Errorf("snapshot count mismatch")}
	for _,v:=range r{if s.snapshots[v.Manifest.Source]!=v.Dir{return "",fmt.Errorf("wrong selected snapshot")}}
	return fmt.Sprintf("%d source snapshots verified",len(r)),nil
}

func (s *suite) importWorlds()(string,error){
	if len(s.snapshots)==0{return "",errSkip}
	b,err:=s.command("08",s.work,"archive-import")
	if err!=nil{return "",err}
	var r []struct{Path,Source string;Result archive.Result}
	if err:=json.Unmarshal(b,&r);err!=nil{return "",err}
	if len(r)!=len(s.snapshots){return "",fmt.Errorf("import result count mismatch")}
	ids:=map[string]bool{}
	for _,v:=range r{
		if s.snapshots[v.Source]!=v.Path{return "",fmt.Errorf("wrong import snapshot")}
		m,p,err:=raw.Load(v.Path)
		if err!=nil{return "",err}
		e,err:=vrcx.Decode(m,p)
		if err!=nil{return "",err}
		if v.Result.Created+v.Result.Updated+v.Result.Unchanged!=e.WorldCount{return "",fmt.Errorf("world count mismatch")}
		for id:=range e.Worlds{ids[id]=true}
	}
	worlds,err:=archive.List(s.work)
	if err!=nil{return "",err}
	if len(worlds)!=len(ids){return "",fmt.Errorf("archive count mismatch")}
	for _,w:=range worlds{if !ids[w.ID]{return "",fmt.Errorf("unexpected world")}}
	return fmt.Sprintf("%d unique world records verified",len(worlds)),nil
}

// 画像・分類の変更は実データとは別の合成原本で確認する。
func (s *suite) prepareFixture() error {
	if _,err:=s.command("09-init",s.synthetic,"config","init");err!=nil{return err}
	title:="Synthetic check"
	e:=vrcx.Export{SchemaVersion:1,Source:"VRCX",FavoriteCount:1,WorldCount:1,Groups:map[string][]vrcx.Membership{"Test":{{WorldID:testID}}},Worlds:map[string]vrcx.World{testID:{CacheFound:true,Name:&title}}}
	b,err:=json.Marshal(e)
	if err!=nil{return err}
	m:=raw.Manifest{SchemaVersion:1,Source:"vrcx",SnapshotID:"fixture",AcquiredAt:time.Now(),Scope:"favorites",Complete:true,Files:[]raw.File{raw.Entry("favorites.json",b)}}
	s.fixture,err=raw.Save(s.synthetic,m,map[string][]byte{"favorites.json":b})
	if err!=nil{return err}
	_,err=s.command("09-fixture",s.synthetic,"archive-import",s.fixture)
	return err
}

func (s *suite) image()(string,error){
	if err:=s.prepareFixture();err!=nil{return "",err}
	img:=image.NewRGBA(image.Rect(0,0,16,16))
	img.Set(0,0,color.RGBA{255,0,0,255})
	var b bytes.Buffer
	if err:=png.Encode(&b,img);err!=nil{return "",err}
	path:=filepath.Join(s.synthetic,"test.png")
	if err:=os.WriteFile(path,b.Bytes(),0600);err!=nil{return "",err}
	if _,err:=s.command("09-save",s.synthetic,"image","save",testID,"thumbnail",path);err!=nil{return "",err}
	out,err:=s.command("09-icon",s.synthetic,"image","icon",testID)
	if err!=nil{return "",err}
	if err:=json.Unmarshal(out,&s.icon);err!=nil{return "",err}
	ico,err:=os.ReadFile(s.icon)
	if err!=nil{return "",err}
	if len(ico)<22||!bytes.Equal(ico[:6],[]byte{0,0,1,0,1,0}){return "",fmt.Errorf("invalid ICO header")}
	stored,err:=os.ReadFile(filepath.Join(s.synthetic,"data","worlds",testID,"images","thumbnail","original.png"))
	if err!=nil||!bytes.Equal(stored,b.Bytes()){return "",fmt.Errorf("original image mismatch")}
	return "PNG original and ICO verified; Explorer display is manual",nil
}

func (s *suite) favorites()(string,error){
	if s.fixture==""{return "",errSkip}
	b,err:=s.command("10-plan",s.synthetic,"favorites","import-plan",s.fixture)
	if err!=nil{return "",err}
	var p struct{Digest string;Conflicts []json.RawMessage}
	if err:=json.Unmarshal(b,&p);err!=nil{return "",err}
	if len(p.Conflicts)!=0||len(p.Digest)!=64{return "",fmt.Errorf("invalid import plan")}
	if _,err:=s.command("10-apply",s.synthetic,"favorites","import-apply",s.fixture,p.Digest);err!=nil{return "",err}
	b,err=s.command("10-scan",s.synthetic,"favorites","scan")
	if err!=nil{return "",err}
	var state favorites.State
	if err:=json.Unmarshal(b,&state);err!=nil{return "",err}
	if len(state.Entries)!=1||state.Entries[0].ID!=testID{return "",fmt.Errorf("wrong favorites")}
	original:=filepath.Join(s.synthetic,"favorites",filepath.FromSlash(state.Entries[0].Path))
	content,err:=os.ReadFile(original)
	if err!=nil{return "",err}
	if s.icon!=""&&!strings.Contains(string(content),s.icon){return "",fmt.Errorf("missing shortcut icon")}
	if _,err:=s.command("10-checkpoint",s.synthetic,"favorites","checkpoint");err!=nil{return "",err}
	destDir:=filepath.Join(s.synthetic,"favorites","Local","Moved")
	if err:=os.Mkdir(destDir,0700);err!=nil{return "",err}
	moved:=filepath.Join(destDir,filepath.Base(original))
	if err:=os.Rename(original,moved);err!=nil{return "",err}
	b,err=s.command("10-diff",s.synthetic,"favorites","diff")
	if err!=nil{return "",err}
	if !bytes.Contains(b,[]byte(testID))||!bytes.Contains(b,[]byte("Local/Moved/")){return "",fmt.Errorf("move was not detected")}
	if err:=os.WriteFile(original,content,0600);err!=nil{return "",err}
	if _,err:=s.command("10-duplicate",s.synthetic,"favorites","scan");err==nil{return "",fmt.Errorf("duplicate was accepted")}else{var child childError;if !errors.As(err,&child)||child.code!=1{return "",err}}
	if err:=os.Remove(original);err!=nil{return "",err}
	if _,err:=s.command("10-preview",s.synthetic,"favorites","restore","current");err!=nil{return "",err}
	if _,err:=os.Stat(moved);err!=nil{return "",fmt.Errorf("preview changed shortcut")}
	if _,err:=s.command("10-restore",s.synthetic,"favorites","restore","current","--apply");err!=nil{return "",err}
	if _,err:=os.Stat(original);err!=nil{return "",err}
	if _,err:=os.Stat(moved);!os.IsNotExist(err){return "",fmt.Errorf("moved shortcut remains")}
	return "plan, apply, move, diff, duplicate rejection and restore verified",nil
}

func (s *suite) mock()(string,error){
	b,err:=s.command("11",s.work,"mock","demo")
	if err!=nil{return "",err}
	var r struct{Worlds,Operations int;Verified,Recovered bool}
	if err:=json.Unmarshal(b,&r);err!=nil{return "",err}
	if r.Worlds!=2||r.Operations!=4||!r.Verified||!r.Recovered{return "",fmt.Errorf("unexpected mock result")}
	return "Worlds=2 Operations=4 Verified=true Recovered=true",nil
}

// 取得済み原本から実操作用の独立ライブラリを準備する。
func (s *suite) prepareLibrary()(string,error){
	if len(s.snapshots)==0{
		source:="vrcx"
		if _,err:=os.Stat(s.imports.VRCXPath);os.IsNotExist(err){source="vrcx0"}
		if _,err:=s.export("12-export",source);err!=nil{return "",err}
	}
	source:="vrcx"
	if s.snapshots[source]==""{source="vrcx0"}
	if _,err:=s.command("12-init",s.library,"config","init");err!=nil{return "",err}
	cfg,err:=config.Load(s.library)
	if err!=nil{return "",err}
	cfg.Config.Import=s.imports
	if err:=config.Save(s.library,cfg.Config,cfg.Revision);err!=nil{return "",err}
	b,err:=s.command("12",s.library,"prepare-local","--source",source,"--snapshot",s.snapshots[source])
	if err!=nil{return "",err}
	var r struct{Worlds,Icons,MissingImages,ImageErrors int;Shortcuts struct{Added,AlreadyClassified,Total int}}
	if err:=json.Unmarshal(b,&r);err!=nil{return "",err}
	m,p,err:=raw.Load(s.snapshots[source])
	if err!=nil{return "",err}
	e,err:=vrcx.Decode(m,p)
	if err!=nil{return "",err}
	state,err:=favorites.Scan(s.library)
	if err!=nil{return "",err}
	if r.Worlds!=e.WorldCount||r.Shortcuts.Added!=e.WorldCount||r.Shortcuts.Total!=e.WorldCount||r.Shortcuts.AlreadyClassified!=0||len(state.Entries)!=e.WorldCount||r.Icons+r.MissingImages+r.ImageErrors!=r.Worlds||r.ImageErrors!=0{return "",fmt.Errorf("library result mismatch")}
	for _,v:=range state.Entries{if _,ok:=e.Worlds[v.ID];!ok{return "",fmt.Errorf("unexpected classified ID")}}
	if err:=verifyLocalGroups(source,e,state);err!=nil{return "",err}
	detail,err:=s.verifyLocalRecovery(state)
	if err!=nil{return detail,err}
	return fmt.Sprintf("source=%s worlds=%d shortcuts=%d icons=%d missing=%d; グループ対応確認; %s",source,r.Worlds,r.Shortcuts.Added,r.Icons,r.MissingImages,detail),nil
}

// Explorer の起動先を確認し、Windows では開く。描画は目視確認とする。
func (s *suite) explorer()(string,error){
	path:=filepath.Join(s.library,"favorites")
	if err:=safepath.Check(path);err!=nil{if os.IsNotExist(err){return "",errSkip};return "",err}
	info,err:=os.Stat(path)
	if err!=nil{return "",err}
	if !info.IsDir(){return "",fmt.Errorf("invalid Explorer target")}
	if !s.openExplorer{return "Explorer target verified; window launch disabled",nil}
	if err:=openFolder(path);err!=nil{return "",err}
	return "Explorer launch requested; rendering is manual",nil
}

func openFolder(path string)error{
	win:=os.Getenv("SystemRoot")
	if !filepath.IsAbs(win){return fmt.Errorf("SystemRoot unavailable")}
	cmd:=exec.Command(filepath.Join(win,"explorer.exe"),path)
	if err:=cmd.Start();err!=nil{return err}
	return cmd.Process.Release()
}

// 既定は通信なし。明示指定時のみ公開画像の実取得を試験する。
func (s *suite) thumbnails()(string,error){
	if _,err:=os.Stat(filepath.Join(s.library,"favorites"));os.IsNotExist(err){return "",errSkip}else if err!=nil{return "",err}
	type counts struct{Classified,Existing,Eligible,SkippedNonPublic,UnsupportedURL,Requests,Downloaded,NotFound,Deferred,RepairedIcons int;Stopped string}
	b,err:=s.command("14-preview",s.library,"fetch-thumbnails")
	if err!=nil{return "",err}
	var r counts
	if err:=json.Unmarshal(b,&r);err!=nil{return "",err}
	state,err:=favorites.Scan(s.library)
	if err!=nil{return "",err}
	if r.Classified!=len(state.Entries)||r.Classified!=r.Existing+r.Eligible+r.SkippedNonPublic+r.UnsupportedURL||r.Requests!=0||r.Downloaded!=0||r.Deferred!=r.Eligible||r.Stopped!=""{return "",fmt.Errorf("thumbnail preview mismatch")}
	detail:=fmt.Sprintf("classified=%d existing=%d eligible=%d nonpublic_or_unknown=%d unsupported=%d",r.Classified,r.Existing,r.Eligible,r.SkippedNonPublic,r.UnsupportedURL)
	if !s.fetchImages{return detail+"; offline preview only (live test via normal 00 BAT)",nil}
	b,err=s.command("14-apply",s.library,"fetch-thumbnails","--apply","--limit",fmt.Sprint(s.imageLimit))
	var applied counts
	if parseErr:=json.Unmarshal(b,&applied);parseErr!=nil{if err!=nil{return detail,err};return detail,parseErr}
	detail+=fmt.Sprintf("; requests=%d downloaded=%d not_found=%d deferred=%d repaired=%d",applied.Requests,applied.Downloaded,applied.NotFound,applied.Deferred,applied.RepairedIcons)
	if err!=nil{return detail+"; "+applied.Stopped,err}
	if applied.Requests>s.imageLimit||applied.Requests!=applied.Downloaded+applied.NotFound||applied.Deferred!=applied.Eligible-applied.Requests||applied.Stopped!=""{return detail,fmt.Errorf("thumbnail apply mismatch")}
	count,err:=s.previewIcons()
	if err!=nil{return detail,err}
	if count!=applied.Existing+applied.Downloaded{return detail,fmt.Errorf("icon preview count mismatch: got %d, expected %d",count,applied.Existing+applied.Downloaded)}
	if count>0&&s.openExplorer{if err:=openFolder(filepath.Join(s.dir,"icon-preview"));err!=nil{return detail,err}}
	return fmt.Sprintf("%s; icon preview=%d (rendering manual)",detail,count),nil
}

// 実認証は未実装。API の認証要求だけを確認する。
func (s *suite) apiProbe()(string,error){
	s.probeVerified=false
	args:=[]string{"api-probe"}
	if s.fetchImages&&!s.thumbnailFailed{
		// 画像取得直後の連続リクエストを避ける。
		time.Sleep(2*time.Second)
		args=append(args,"--apply")
	}
	b,err:=s.command("15",s.library,args...)
	if err!=nil{return "",err}
	var r struct{Requests,HTTPStatus int;AuthenticationRequired,Authenticated bool;State,Stopped string}
	if err:=json.Unmarshal(b,&r);err!=nil{return "",err}
	if r.Authenticated||r.Stopped!=""{return "",fmt.Errorf("unexpected authentication result")}
	if len(args)==1{
		if r.Requests!=0||r.HTTPStatus!=0||r.State!="unknown"{return "",fmt.Errorf("unexpected live API request")}
		if s.fetchImages{return "live probe not attempted after thumbnail failure",errSkip}
		return "offline preview; live authentication boundary not tested",nil
	}
	if r.Requests!=1||r.HTTPStatus!=401||!r.AuthenticationRequired||r.State!="authentication_required"{return "",fmt.Errorf("API authentication boundary mismatch")}
	s.probeVerified=true
	return "VRChat API HTTP 401; authentication required; no credentials supplied; not logged in",nil
}


// 公開画像と未認証 API の前段確認に異常がなければ実認証を選択できる。
func(s *suite) officialReadAllowed()bool{return s.fetchImages&&!s.thumbnailFailed&&s.probeVerified}

// 認証情報は子の対話コンソールで入力する。親は状態と件数だけを検証する。
func (s *suite) authSession()(string,error){
	if err:=officialsync.Check(context.Background(),s.synthetic,false);err!=nil{return "合成同期・再開",err}
	if err:=officialsync.Check(context.Background(),s.synthetic,true);err!=nil{return "合成同期・復元",err}
	if err:=s.verifyPagePlan();err!=nil{return "合成ページ取得計画",err}
	b,err:=s.command("16-page-archive",s.synthetic,"raw","page-self-test")
	if err!=nil{return "合成ページ原本保存",err}
	var page vrchatapi.PageCheckResult
	if err:=json.Unmarshal(b,&page);err!=nil{return "合成ページ原本保存",err}
	if !page.Verified||page.InitialSaved!=1||page.ResumedSaved!=2||page.ResumedReused!=1||page.FinalReused!=3||page.FixtureRequests!=4{return "合成ページ原本保存",fmt.Errorf("ページ原本の再開結果が不正です。")}
	args:=[]string{"auth-session","--read-only"}
	if s.fetchImages{
		if !s.officialReadAllowed(){return "合成試験成功。画像取得または未認証 API の前段確認が正常でないため、実認証は行いません。",errSkip}
		time.Sleep(2*time.Second)
		args=append(args,"--apply")
	}
	b,err=s.command("16",s.library,args...)
	var r struct{Mode,State,Snapshot,Stopped string;Authenticated,Cancelled,SessionRetained,SessionReused bool;AuthBrokerBuild string;AuthBrokerPID int;Groups,Favorites,WorldDetails,Unavailable int;Sync officialsync.Result;Execution officialsync.Execution}
	if parseErr:=json.Unmarshal(b,&r);parseErr!=nil{if err!=nil{return "",err};return "",parseErr}
	if err!=nil{return r.Stopped,err}
	if r.Stopped!=""{return r.Stopped,fmt.Errorf("認証処理が停止しました。")}
	if r.Execution.Complete||r.Execution.Journal!=""{return "",fmt.Errorf("一括試験で実同期が実行されました。")}
	if !s.fetchImages{
		if r.Mode!="offline"||r.Authenticated||r.Snapshot!=""{return "",fmt.Errorf("unexpected live authentication")}
		return "合成同期・再開・復元・ページ取得計画・原本保存と再利用成功。認証通信はオフライン",nil
	}
	if r.Cancelled{return "本人認証が中止されました。",errSkip}
	if !r.Authenticated||!r.SessionRetained||r.AuthBrokerPID<=0||r.AuthBrokerBuild==""||r.State!="authenticated"||r.Snapshot==""{return "",fmt.Errorf("authentication did not complete")}
	m,p,err:=raw.Load(r.Snapshot)
	if err!=nil{return "",err}
	snap,err:=vrchatapi.DecodeSnapshot(m,p)
	if err!=nil{return "",err}
	if len(snap.State.Groups)!=r.Groups||len(snap.State.Favorites)!=r.Favorites||len(snap.Worlds)!=r.WorldDetails||len(snap.Unavailable)!=r.Unavailable{return "",fmt.Errorf("公式原本の件数が一致しません。")}
	if err:=s.verifyOfficial(snap,r.Sync);err!=nil{return "",err}
	s.brokerPID=r.AuthBrokerPID
	return fmt.Sprintf("認証成功、グループ=%d お気に入り=%d 詳細=%d 取得不可=%d、原本・同期計画・合成復旧検証、常駐認証 PID=%d 再利用=%t build=%s",r.Groups,r.Favorites,r.WorldDetails,r.Unavailable,r.AuthBrokerPID,r.SessionReused,r.AuthBrokerBuild),nil
}


// 常駐プロセスの試験用通信と、実行中のプロセスの認証維持を検証する。
func(s *suite) authControl()(string,error){
	b,err:=s.command("17-fixture",s.library,"auth","self-test")
	if err!=nil{return "",err}
	var fixture struct{Protocol int;Verified bool}
	if err:=json.Unmarshal(b,&fixture);err!=nil||!fixture.Verified||fixture.Protocol!=authbroker.Protocol{return "",fmt.Errorf("常駐認証の合成試験に失敗しました。")}
	if !s.fetchImages{return "名前付きパイプ・別ビルド再接続・通信版拒否・権限分離を確認",nil}
	if s.brokerPID==0{return "合成試験成功。実認証は未確認",errSkip}
	b,err=s.command("17",s.library,"auth","status")
	if err!=nil{return "",err}
	var r authbroker.Response
	if err:=json.Unmarshal(b,&r);err!=nil{return "",err}
	if r.PID!=s.brokerPID||r.State!="authenticated"||r.Version!=authbroker.Protocol{return "",fmt.Errorf("常駐セッションが維持されていません。")}
	return fmt.Sprintf("常駐認証 PID=%d build=%s protocol=%d、認証維持・合成試験成功",r.PID,r.Build,r.Version),nil
}
