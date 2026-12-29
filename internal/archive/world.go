package archive

import (
	"context"

	"github.com/hatolife/VRCWorldStorage/internal/safepath"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/raw"
	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
	"github.com/hatolife/VRCWorldStorage/internal/vrchatapi"
)

type Provenance struct {
	Source string `json:"source"`
	SnapshotID string `json:"snapshotId"`
	AcquiredAt time.Time `json:"acquiredAt"`
}

type Observation struct {
	Info vrcx.World `json:"info"`
	Provenance Provenance `json:"provenance"`
}

type World struct {
	SchemaVersion int `json:"schemaVersion"`
	ID string `json:"id"`
	EverFavorite bool `json:"everFavorite"`
	FirstSeen time.Time `json:"firstSeen"`
	LastSeen time.Time `json:"lastSeen"`
	First *Observation `json:"first,omitempty"`
	Latest *Observation `json:"latest,omitempty"`
	FavoriteGroups []string `json:"lastObservedGroups"`
	FavoritedAt *string `json:"lastObservedFavoritedAt,omitempty"`
	FavoriteSource Provenance `json:"favoriteSource"`
	LatestFieldSources map[string]Provenance `json:"latestFieldSources,omitempty"`
	LastKnownFavoritedAt *string `json:"lastKnownFavoritedAt,omitempty"`
	LastKnownFavoriteSource *Provenance `json:"lastKnownFavoriteSource,omitempty"`
}

type Result struct {
	Created int `json:"created"`
	Updated int `json:"updated"`
	Unchanged int `json:"unchanged"`
	MissingCache int `json:"missingCache"`
}

// 未知の項目を破棄せず、未対応の正本は書き換えない。
func read(path,id string)(World,error){
	var w World
	if err:=safepath.Check(path);err!=nil{return w,err}
	info,err:=os.Lstat(path)
	if err!=nil{return w,err}
	if !info.Mode().IsRegular(){return w,fmt.Errorf("invalid world file")}
	b,err:=os.ReadFile(path)
	if err!=nil{return w,err}
	d:=json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err:=d.Decode(&w);err!=nil{return w,err}
	if err:=d.Decode(new(any));err!=io.EOF{return w,fmt.Errorf("trailing world data")}
	if w.SchemaVersion!=2||w.ID!=id||!w.EverFavorite||w.FirstSeen.IsZero()||w.LastSeen.Before(w.FirstSeen)||w.FavoriteSource.AcquiredAt.IsZero(){return w,fmt.Errorf("invalid world record")}
	if (w.First==nil)!=(w.Latest==nil){return w,fmt.Errorf("invalid observation state")}
	if w.First!=nil&&(!w.First.Info.CacheFound||!w.Latest.Info.CacheFound||w.First.Provenance.AcquiredAt.IsZero()||w.Latest.Provenance.AcquiredAt.IsZero()||w.Latest.Provenance.AcquiredAt.Before(w.First.Provenance.AcquiredAt)){return w,fmt.Errorf("invalid observation")}
	if (w.LastKnownFavoritedAt==nil)!=(w.LastKnownFavoriteSource==nil){return w,fmt.Errorf("invalid favorite source")}
	if w.Latest!=nil{
		if !w.Latest.Info.ValidTags()||!w.First.Info.ValidTags(){return w,fmt.Errorf("invalid tags")}
		if _,ok:=w.LatestFieldSources["tags"];ok!=(w.Latest.Info.Tags!=nil){return w,fmt.Errorf("missing field source")}
		if _,ok:=w.LatestFieldSources["cachedAt"];ok!=(w.Latest.Info.CachedAt!=nil){return w,fmt.Errorf("missing field source")}
		if _,ok:=w.LatestFieldSources["name"];ok!=(w.Latest.Info.Name!=nil){return w,fmt.Errorf("missing field source")}
		if _,ok:=w.LatestFieldSources["authorId"];ok!=(w.Latest.Info.AuthorID!=nil){return w,fmt.Errorf("missing field source")}
		if _,ok:=w.LatestFieldSources["authorName"];ok!=(w.Latest.Info.AuthorName!=nil){return w,fmt.Errorf("missing field source")}
		if _,ok:=w.LatestFieldSources["description"];ok!=(w.Latest.Info.Description!=nil){return w,fmt.Errorf("missing field source")}
		if _,ok:=w.LatestFieldSources["imageUrl"];ok!=(w.Latest.Info.ImageURL!=nil){return w,fmt.Errorf("missing field source")}
		if _,ok:=w.LatestFieldSources["thumbnailImageUrl"];ok!=(w.Latest.Info.ThumbnailImageURL!=nil){return w,fmt.Errorf("missing field source")}
		if _,ok:=w.LatestFieldSources["releaseStatus"];ok!=(w.Latest.Info.ReleaseStatus!=nil){return w,fmt.Errorf("missing field source")}
		if _,ok:=w.LatestFieldSources["createdAt"];ok!=(w.Latest.Info.CreatedAt!=nil){return w,fmt.Errorf("missing field source")}
		if _,ok:=w.LatestFieldSources["updatedAt"];ok!=(w.Latest.Info.UpdatedAt!=nil){return w,fmt.Errorf("missing field source")}
		if _,ok:=w.LatestFieldSources["version"];ok!=(w.Latest.Info.Version!=nil){return w,fmt.Errorf("missing field source")}
	}
	return w,nil
}

// 欠落と空文字を区別し、取得できなかった値で既存値を消さない。
func merge(old,next vrcx.World)vrcx.World{
	if next.Tags==nil{next.Tags=old.Tags}
	if next.CachedAt==nil{next.CachedAt=old.CachedAt}
	if next.Name==nil{next.Name=old.Name}
	if next.AuthorID==nil{next.AuthorID=old.AuthorID}
	if next.AuthorName==nil{next.AuthorName=old.AuthorName}
	if next.Description==nil{next.Description=old.Description}
	if next.ImageURL==nil{next.ImageURL=old.ImageURL}
	if next.ThumbnailImageURL==nil{next.ThumbnailImageURL=old.ThumbnailImageURL}
	if next.ReleaseStatus==nil{next.ReleaseStatus=old.ReleaseStatus}
	if next.CreatedAt==nil{next.CreatedAt=old.CreatedAt}
	if next.UpdatedAt==nil{next.UpdatedAt=old.UpdatedAt}
	if next.Version==nil{next.Version=old.Version}
	return next
}

func containsGroup(groups []string,name string)bool{
	for _,group:=range groups{if group==name{return true}}
	return false
}

func ensureDir(path string)error{return safepath.EnsureDir(path)}

// 既存メモや画像には触れず、ワールド情報だけを置換する。
func write(path string,w World,expected []byte)error{
	b,err:=json.MarshalIndent(w,"","\t")
	if err!=nil{return err}
	f,err:=os.CreateTemp(filepath.Dir(path),".world-*.tmp")
	if err!=nil{return err}
	defer os.Remove(f.Name())
	if _,err:=f.Write(append(b,'\n'));err!=nil{f.Close();return err}
	if err:=f.Sync();err!=nil{f.Close();return err}
	if err:=f.Close();err!=nil{return err}
	if err:=safepath.Check(filepath.Dir(path));err!=nil{return err}
	if expected==nil {
		// 新規ファイルは既存ファイルを置き換えない。
		return safepath.PublishNew(f.Name(),path)
	}
	current,err:=read(path,w.ID)
	if err!=nil{return err}
	bCurrent,err:=json.Marshal(current)
	if err!=nil{return err}
	if !bytes.Equal(expected,bCurrent){return fmt.Errorf("world changed before replacement")}
	return os.Rename(f.Name(),path)
}

// 原本からワールド正本を更新する。所属の変更・削除は行わない。
func Import(ctx context.Context,root,snapshot string,report func(string))(Result,error){
	var result Result
	if err:=ctx.Err();err!=nil{return result,err}
	m,p,err:=raw.Load(snapshot)
	if err!=nil{return result,err}
	if m.Source=="vrchat"{
		s,err:=vrchatapi.DecodeSnapshot(m,p)
		if err!=nil{return result,err}
		e:=vrcx.Export{Groups:map[string][]vrcx.Membership{},Worlds:map[string]vrcx.World{}}
		for _,f:=range s.State.Favorites{
			e.Groups[f.Group]=append(e.Groups[f.Group],vrcx.Membership{WorldID:f.World})
			e.Worlds[f.World]=s.Worlds[f.World]
		}
		return importExport(ctx,root,m,e,report)
	}
	e,err:=vrcx.Decode(m,p)
	if err!=nil{return result,err}
	return importExport(ctx,root,m,e,report)
}

// ImportMock は明示的な模擬処理専用の入口とする。
func ImportMock(ctx context.Context,root,snapshot string,report func(string))(Result,error){
	m,p,err:=raw.Load(snapshot)
	if err!=nil{return Result{},err}
	s,err:=remote.DecodeSnapshot(m,p)
	if err!=nil{return Result{},err}
	e:=vrcx.Export{Groups:map[string][]vrcx.Membership{},Worlds:map[string]vrcx.World{}}
	for _,f:=range s.State.Favorites{
		e.Groups[f.Group]=append(e.Groups[f.Group],vrcx.Membership{WorldID:f.World})
		w,ok:=s.Worlds[f.World]
		info:=vrcx.World{CacheFound:ok}
		if ok{info.Name=&w.Name}
		e.Worlds[f.World]=info
	}
	return importExport(ctx,root,m,e,report)
}

func importExport(ctx context.Context,root string,m raw.Manifest,e vrcx.Export,report func(string))(Result,error){
	var result Result
	if report==nil{report=func(string){}}
	for _,dir:=range []string{root,filepath.Join(root,"data"),filepath.Join(root,"data","worlds")}{
		if err:=ensureDir(dir);err!=nil{return result,err}
	}
	dir:=filepath.Join(root,"data","worlds")
	lock:=filepath.Join(dir,".import.lock")
	f,err:=os.OpenFile(lock,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600)
	if err!=nil{return result,fmt.Errorf("archive lock: %w",err)}
	defer os.Remove(lock)
	if err:=f.Close();err!=nil{return result,err}
	prov:=Provenance{m.Source,m.SnapshotID,m.AcquiredAt}
	groups:=map[string][]string{}
	dates:=map[string]*string{}
	for name,members:=range e.Groups{
		for _,member:=range members{
			if !containsGroup(groups[member.WorldID],name){groups[member.WorldID]=append(groups[member.WorldID],name)}
			if member.FavoritedAt!=nil&&(dates[member.WorldID]==nil||*member.FavoritedAt>*dates[member.WorldID]){dates[member.WorldID]=member.FavoritedAt}
		}
	}
	ids:=make([]string,0,len(e.Worlds))
	for id:=range e.Worlds{ids=append(ids,id)}
	sort.Strings(ids)
	type pending struct{path string;world World;created bool;expected []byte}
	var changes []pending
	// 全件を検証してから正本の更新を開始する。
	for _,id:=range ids{
		if err:=ctx.Err();err!=nil{return result,err}
		info:=e.Worlds[id]
		if !info.ValidTags(){return result,fmt.Errorf("invalid world tags")}
		if !info.CacheFound{result.MissingCache++}
		path:=filepath.Join(dir,id,"world.json")
		if stat,err:=os.Lstat(filepath.Dir(path));err==nil&&(!stat.IsDir()||stat.Mode()&os.ModeSymlink!=0){return result,fmt.Errorf("invalid world directory")}else if err!=nil&&!os.IsNotExist(err){return result,err}
		w,err:=read(path,id)
		created:=os.IsNotExist(err)
		if err!=nil&&!created{return result,fmt.Errorf("read %s: %w",id,err)}
		if created{w=World{SchemaVersion:2,ID:id,EverFavorite:true,FirstSeen:m.AcquiredAt,LastSeen:m.AcquiredAt,FavoriteSource:prov}}
		before,_:=json.Marshal(w)
		if m.AcquiredAt.Before(w.FirstSeen){w.FirstSeen=m.AcquiredAt}
		if m.AcquiredAt.After(w.LastSeen){w.LastSeen=m.AcquiredAt}
		if created||m.AcquiredAt.After(w.FavoriteSource.AcquiredAt){
			sort.Strings(groups[id])
			w.FavoriteGroups=groups[id]
			w.FavoritedAt=dates[id]
			w.FavoriteSource=prov
		}
		if dates[id]!=nil&&(w.LastKnownFavoriteSource==nil||m.AcquiredAt.After(w.LastKnownFavoriteSource.AcquiredAt)){
			w.LastKnownFavoritedAt=dates[id]
			w.LastKnownFavoriteSource=&prov
		}
		if info.CacheFound{
			if w.First==nil{w.First=&Observation{info,prov}}
			if w.Latest==nil||m.AcquiredAt.After(w.Latest.Provenance.AcquiredAt){
				if w.LatestFieldSources==nil{w.LatestFieldSources=map[string]Provenance{}}
				if info.CachedAt!=nil{w.LatestFieldSources["cachedAt"]=prov}
				if info.Name!=nil{w.LatestFieldSources["name"]=prov}
				if info.AuthorID!=nil{w.LatestFieldSources["authorId"]=prov}
				if info.AuthorName!=nil{w.LatestFieldSources["authorName"]=prov}
				if info.Description!=nil{w.LatestFieldSources["description"]=prov}
				if info.ImageURL!=nil{w.LatestFieldSources["imageUrl"]=prov}
				if info.ThumbnailImageURL!=nil{w.LatestFieldSources["thumbnailImageUrl"]=prov}
				if info.ReleaseStatus!=nil{w.LatestFieldSources["releaseStatus"]=prov}
				if info.CreatedAt!=nil{w.LatestFieldSources["createdAt"]=prov}
				if info.UpdatedAt!=nil{w.LatestFieldSources["updatedAt"]=prov}
				if info.Version!=nil{w.LatestFieldSources["version"]=prov}
				if info.Tags!=nil {
					if previous,ok:=w.LatestFieldSources["tags"];ok&&!m.AcquiredAt.After(previous.AcquiredAt){
						info.Tags=nil
					}else{w.LatestFieldSources["tags"]=prov}
				}
				if w.Latest!=nil{info=merge(w.Latest.Info,info)}
				w.Latest=&Observation{info,prov}
			}
		}
		after,_:=json.Marshal(w)
		if !created&&bytes.Equal(before,after){result.Unchanged++;report("unchanged "+id);continue}
		if created{before=nil}
		changes=append(changes,pending{path,w,created,before})
	}
	for _,change:=range changes{
		if err:=ctx.Err();err!=nil{return result,err}
		if err:=ensureDir(filepath.Dir(change.path));err!=nil{return result,err}
		if err:=write(change.path,change.world,change.expected);err!=nil{return result,err}
		if change.created{result.Created++}else{result.Updated++}
		report("saved "+change.world.ID)
	}
	return result,nil
}
