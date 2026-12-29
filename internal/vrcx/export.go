package vrcx

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"reflect"
	"strings"

	_ "modernc.org/sqlite"
)

var worldID = regexp.MustCompile(`^wrld_[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type Membership struct {
	WorldID string `json:"worldId"`
	FavoritedAt *string `json:"favoritedAt"`
}

type World struct {
	CacheFound bool `json:"cacheFound"`
	CachedAt *string `json:"cachedAt"`
	Name *string `json:"name"`
	AuthorID *string `json:"authorId"`
	AuthorName *string `json:"authorName"`
	Description *string `json:"description"`
	ImageURL *string `json:"imageUrl"`
	ThumbnailImageURL *string `json:"thumbnailImageUrl"`
	ReleaseStatus *string `json:"releaseStatus"`
	CreatedAt *string `json:"createdAt"`
	UpdatedAt *string `json:"updatedAt"`
	Version *int64 `json:"version"`
	Tags *[]string `json:"tags,omitempty"`
}

// nil is an unknown tag list. An explicit empty list clears older tags.
func (w World) ValidTags() bool {
	if w.Tags==nil {return true}
	if len(*w.Tags)>256{return false}
	for _,tag:=range *w.Tags{if len(tag)>512{return false}}
	return true
}

type Export struct {
	SchemaVersion int `json:"schemaVersion"`
	Source string `json:"source"`
	FavoriteCount int `json:"favoriteCount"`
	WorldCount int `json:"worldCount"`
	MissingCacheCount int `json:"missingCacheCount"`
	Groups map[string][]Membership `json:"groups"`
	Worlds map[string]World `json:"worlds"`
}

func ValidID(id string) bool { return worldID.MatchString(id) }

// 必要なテーブルだけを読み取り専用で取得する。
func Read(ctx context.Context, path string) (Export,error) {
	return read(ctx,path,"VRCX",false)
}

// VRCX-0 のローカル登録順を保持して取得する。
func ReadVRCX0(ctx context.Context,path string)(Export,error){return read(ctx,path,"VRCX-0",true)}

func read(ctx context.Context,path,source string,customOrder bool)(Export,error){
	out := Export{SchemaVersion:1,Source:source,Groups:map[string][]Membership{},Worlds:map[string]World{}}
	abs,err := filepath.Abs(path)
	if err != nil { return out,err }
	info,err := os.Stat(abs)
	if err != nil { return out,err }
	if !info.Mode().IsRegular() { return out,fmt.Errorf("database is not a regular file") }
	p := filepath.ToSlash(abs)
	if !strings.HasPrefix(p,"/") { p = "/"+p }
	u := url.URL{Scheme:"file",Path:p,RawQuery:"mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(5000)"}
	db,err := sql.Open("sqlite",u.String())
	if err != nil { return out,err }
	defer db.Close()
	db.SetMaxOpenConns(1)
	order := "f.group_name,f.world_id,f.id"
	if customOrder { order = "f.group_name,COALESCE(f.sort_order,-f.id),f.id" }
	rows,err := db.QueryContext(ctx,`SELECT f.world_id,f.group_name,f.created_at,w.id,w.added_at,w.name,w.author_id,w.author_name,w.description,w.image_url,w.thumbnail_image_url,w.release_status,w.created_at,w.updated_at,w.version FROM favorite_world f LEFT JOIN cache_world w ON f.world_id=w.id ORDER BY `+order)
	if err != nil { return out,err }
	defer rows.Close()
	for rows.Next() {
		var id,group string
		var cached *string
		var membership Membership
		var w World
		if err := rows.Scan(&id,&group,&membership.FavoritedAt,&cached,&w.CachedAt,&w.Name,&w.AuthorID,&w.AuthorName,&w.Description,&w.ImageURL,&w.ThumbnailImageURL,&w.ReleaseStatus,&w.CreatedAt,&w.UpdatedAt,&w.Version); err != nil { return out,err }
		id = strings.ToLower(id)
		if !ValidID(id) || strings.TrimSpace(group)=="" { return out,fmt.Errorf("invalid favorite record") }
		membership.WorldID=id
		w.CacheFound=cached!=nil
		if !w.CacheFound { out.MissingCacheCount++ }
		out.Groups[group]=append(out.Groups[group],membership)
		if previous,ok:=out.Worlds[id];ok && !reflect.DeepEqual(previous,w) { return out,fmt.Errorf("conflicting cache rows") }
		out.Worlds[id]=w
		out.FavoriteCount++
	}
	if err := rows.Err(); err != nil { return out,err }
	out.WorldCount=len(out.Worlds)
	return out,nil
}

// 取得したデータの件数と参照整合性を検証する。
func Validate(e Export) error {
	if e.SchemaVersion!=1 || (e.Source!="VRCX"&&e.Source!="VRCX-0") || e.Groups==nil || e.Worlds==nil || e.WorldCount!=len(e.Worlds) { return fmt.Errorf("invalid VRCX export") }
	count,missing:=0,0
	seen:=map[string]bool{}
	for group, members:=range e.Groups {
		if strings.TrimSpace(group)=="" { return fmt.Errorf("invalid group") }
		for _,m:=range members {
			w,ok:=e.Worlds[m.WorldID]
			if !ValidID(m.WorldID)||!ok { return fmt.Errorf("invalid world reference") }
			seen[m.WorldID]=true
			count++
			if !w.CacheFound {
				if !reflect.DeepEqual(w,World{}) { return fmt.Errorf("cache fields present without cache record") }
				missing++
			}
		}
	}
	if len(seen)!=len(e.Worlds)||count!=e.FavoriteCount||missing!=e.MissingCacheCount { return fmt.Errorf("VRCX count mismatch") }
	return nil
}
