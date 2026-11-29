package raw

import (
	"context"

	"github.com/hatolife/VRCWorldStorage/internal/safepath"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var buildPattern = regexp.MustCompile(`^VRCWorldStorage\.(v[0-9]+\.[0-9]+\.[0-9]+)\.([0-9]{8}-[0-9]{6})\.([a-f0-9]{7})$`)

type build struct {
	Path string
	Time time.Time
}

type buildInfo struct {
	Version string `json:"version"`
	Timestamp time.Time `json:"timestamp"`
	Commit string `json:"commit"`
	Identifier string `json:"identifier"`
	OS string `json:"os"`
	Arch string `json:"arch"`
}

// ビルド識別子と配置名が一致する候補だけを採用する。
func inspectBuild(path string) (build,error) {
	var out build
	if err:=safepath.Check(path);err!=nil { return out,err }
	info,err:=os.Lstat(path)
	if err!=nil { return out,err }
	if !info.IsDir()||info.Mode()&os.ModeSymlink!=0 { return out,fmt.Errorf("not a build directory") }
	m:=buildPattern.FindStringSubmatch(filepath.Base(path))
	if m==nil { return out,fmt.Errorf("invalid build name") }
	data,err:=readRegular(filepath.Join(path,"_app","build-info.json"))
	if err!=nil { return out,err }
	var bi buildInfo
	if err:=json.Unmarshal(data,&bi);err!=nil { return out,err }
	if len(bi.Commit)!=40||!regexp.MustCompile(`^[a-f0-9]{40}$`).MatchString(bi.Commit)||bi.Version!=m[1]||bi.Commit[:7]!=m[3]||bi.Identifier!=strings.TrimPrefix(filepath.Base(path),"VRCWorldStorage.")||bi.OS!="windows"||bi.Arch!="amd64" { return out,fmt.Errorf("build identity mismatch") }
	t,err:=time.ParseInLocation("20060102-150405",m[2],time.FixedZone("JST",9*3600))
	if err!=nil||!bi.Timestamp.Truncate(time.Second).Equal(t) { return out,fmt.Errorf("build timestamp mismatch") }
	return build{Path:path,Time:t},nil
}

type Candidate struct {
	Dir string
	Manifest Manifest
}

// 完全な原本を取得日時の降順で列挙する。
func Candidates(root,source string,accept func(Manifest,map[string][]byte)error,report func(string)) []Candidate {
	dir:=filepath.Join(root,"data","raw",source)
	if err:=safepath.Check(dir);err!=nil { report(fmt.Sprintf("skip raw directory: %v",err));return nil }
	entries,err:=os.ReadDir(dir)
	if err!=nil { report(fmt.Sprintf("skip raw directory: %v",err));return nil }
	var out []Candidate
	for _,entry:=range entries {
		if !entry.IsDir()||!idPattern.MatchString(entry.Name()) { continue }
		path:=filepath.Join(dir,entry.Name())
		m,p,err:=Load(path)
		if err==nil&&(m.Source!=source||m.SnapshotID!=entry.Name()) { err=fmt.Errorf("snapshot identity mismatch") }
		if err==nil { err=accept(m,p) }
		if err!=nil { report(fmt.Sprintf("skip snapshot %q: %v",entry.Name(),err));continue }
		out=append(out,Candidate{path,m})
	}
	sort.Slice(out,func(i,j int)bool{
		if out[i].Manifest.AcquiredAt.Equal(out[j].Manifest.AcquiredAt) { return out[i].Dir<out[j].Dir }
		return out[i].Manifest.AcquiredAt.After(out[j].Manifest.AcquiredAt)
	})
	return out
}

// 読み取り時にもハッシュを検証し、検証後に別の内容を取り込まない。
func Load(dir string)(Manifest,map[string][]byte,error){
	m,err:=Verify(dir)
	if err!=nil { return m,nil,err }
	p:=map[string][]byte{}
	for _,f:=range m.Files {
		b,err:=readRegular(filepath.Join(dir,f.Name))
		if err!=nil { return m,nil,err }
		if int64(len(b))!=f.Size||hash(b)!=f.SHA256 { return m,nil,fmt.Errorf("snapshot changed") }
		p[f.Name]=b
	}
	return m,p,nil
}

type ReuseResult struct {
	Path string `json:"path"`
	From string `json:"from,omitempty"`
	Reused bool `json:"reused"`
}

// デバッグ専用として現在より古いビルドの原本だけをコピーする。
func Reuse(ctx context.Context,root,searchRoot,from,source string,accept func(Manifest,map[string][]byte)error,report func(string))(ReuseResult,error){
	var result ReuseResult
	if !sourcePattern.MatchString(source) { return result,fmt.Errorf("invalid source") }
	if err:=ctx.Err();err!=nil{return result,err}
	parent:=filepath.Join(root,"data","raw",source)
	if err:=safepath.EnsureDir(parent);err!=nil{return result,err}
	lock:=filepath.Join(parent,".reuse.lock")
	f,err:=os.OpenFile(lock,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600)
	if err!=nil{return result,fmt.Errorf("reuse lock: %w",err)}
	defer os.Remove(lock)
	if err:=f.Close();err!=nil{return result,err}
	if existing:=Candidates(root,source,accept,report);len(existing)>0 { return ReuseResult{Path:existing[0].Dir},nil }
	var builds []build
	if from!="" {
		b,err:=inspectBuild(from)
		if err!=nil { return result,err }
		realRoot,err:=filepath.EvalSymlinks(root)
		if err!=nil { return result,err }
		realFrom,err:=filepath.EvalSymlinks(from)
		if err!=nil { return result,err }
		a,err:=os.Stat(realRoot)
		if err!=nil { return result,err }
		z,err:=os.Stat(realFrom)
		if err!=nil { return result,err }
		if os.SameFile(a,z) { return result,fmt.Errorf("same build") }
		if current,err:=inspectBuild(root);err==nil&&!b.Time.Before(current.Time) { return result,fmt.Errorf("source is not older") }
		builds=append(builds,b)
	}else{
		current,err:=inspectBuild(root)
		if err!=nil { return result,fmt.Errorf("cannot identify current build; specify --from") }
		if searchRoot=="" { searchRoot=filepath.Dir(root) }
		if err:=safepath.Check(searchRoot);err!=nil { return result,err }
		entries,err:=os.ReadDir(searchRoot)
		if err!=nil { return result,err }
		for _,entry:=range entries {
			if !entry.IsDir()||!buildPattern.MatchString(entry.Name()) { continue }
			b,err:=inspectBuild(filepath.Join(searchRoot,entry.Name()))
			if err!=nil||!b.Time.Before(current.Time) { report(fmt.Sprintf("skip build %q: invalid or not older",entry.Name()));continue }
			builds=append(builds,b)
		}
		sort.Slice(builds,func(i,j int)bool{return builds[i].Time.After(builds[j].Time)})
	}
	for _,b:=range builds {
		if err:=ctx.Err();err!=nil{return result,err}
		report(fmt.Sprintf("checking build %q",b.Path))
		for _,candidate:=range Candidates(b.Path,source,accept,report){
			m,p,err:=Load(candidate.Dir)
			if err==nil { err=accept(m,p) }
			if err!=nil { report(fmt.Sprintf("skip changed snapshot: %v",err));continue }
			if err:=ctx.Err();err!=nil{return result,err}
			path,err:=Save(root,m,p)
			if err!=nil { return result,err }
			return ReuseResult{Path:path,From:candidate.Dir,Reused:true},nil
		}
	}
	return result,fmt.Errorf("no reusable snapshot; acquire a new snapshot")
}
