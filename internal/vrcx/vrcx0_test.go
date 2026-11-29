package vrcx

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/raw"
)

func TestVRCX0(t *testing.T) {
	path:=filepath.Join(t.TempDir(),"VRCX-0.sqlite3")
	db,err:=sql.Open("sqlite",path)
	if err!=nil { t.Fatal(err) }
	defer db.Close()
	_,err=db.Exec("PRAGMA journal_mode=WAL; CREATE TABLE favorite_world(id INTEGER PRIMARY KEY,created_at TEXT,world_id TEXT,group_name TEXT,sort_order INTEGER); CREATE TABLE cache_world(id TEXT PRIMARY KEY,added_at TEXT,author_id TEXT,author_name TEXT,created_at TEXT,description TEXT,image_url TEXT,name TEXT,release_status TEXT,thumbnail_image_url TEXT,updated_at TEXT,version INTEGER); INSERT INTO favorite_world VALUES(1,'date','wrld_00000000-0000-0000-0000-000000000001','景観',1),(2,NULL,'wrld_00000000-0000-0000-0000-000000000002','景観',0); INSERT INTO cache_world(id,name) VALUES('wrld_00000000-0000-0000-0000-000000000001',''); CREATE TABLE cookies(secret TEXT); INSERT INTO cookies VALUES('synthetic-secret');")
	if err!=nil { t.Fatal(err) }
	e,err:=ReadVRCX0(context.Background(),path)
	if err!=nil { t.Fatal(err) }
	if err:=Validate(e);err!=nil { t.Fatal(err) }
	if e.Source!="VRCX-0"||e.FavoriteCount!=2||e.MissingCacheCount!=1||e.Groups["景観"][0].WorldID!="wrld_00000000-0000-0000-0000-000000000002" { t.Fatalf("%+v",e) }
	b,err:=json.Marshal(e)
	if err!=nil { t.Fatal(err) }
	m:=raw.Manifest{SchemaVersion:1,Source:"vrcx0",SnapshotID:"fixture",AcquiredAt:time.Now(),Scope:"favorites",Complete:true,Files:[]raw.File{raw.Entry("favorites.json",b)}}
	p:=map[string][]byte{"favorites.json":b}
	if _,err:=Decode(m,p);err!=nil { t.Fatal(err) }
	m.Source="vrcx"
	if _,err:=Decode(m,p);err==nil { t.Fatal("accepted wrong source") }
}
