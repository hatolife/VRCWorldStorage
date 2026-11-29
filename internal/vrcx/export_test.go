package vrcx

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestRead(t *testing.T){
	path:=filepath.Join(t.TempDir(),"お気に入り #1.sqlite3")
	db,err:=sql.Open("sqlite",path)
	if err!=nil { t.Fatal(err) }
	defer db.Close()
	_,err=db.Exec(`PRAGMA journal_mode=WAL; CREATE TABLE favorite_world(id INTEGER PRIMARY KEY,created_at TEXT,world_id TEXT,group_name TEXT); CREATE TABLE cache_world(id TEXT PRIMARY KEY,added_at TEXT,author_id TEXT,author_name TEXT,created_at TEXT,description TEXT,image_url TEXT,name TEXT,release_status TEXT,thumbnail_image_url TEXT,updated_at TEXT,version INTEGER); INSERT INTO favorite_world VALUES(1,'date','wrld_00000000-0000-0000-0000-000000000001','景観'),(2,'date','wrld_00000000-0000-0000-0000-000000000001','雑談'),(3,NULL,'wrld_00000000-0000-0000-0000-000000000002','景観'); INSERT INTO cache_world(id,name,version) VALUES('wrld_00000000-0000-0000-0000-000000000001','星空',3);`)
	if err!=nil { t.Fatal(err) }
	before,err:=os.ReadFile(path)
	if err!=nil { t.Fatal(err) }
	e,err:=Read(context.Background(),path)
	if err!=nil { t.Fatal(err) }
	if err:=Validate(e);err!=nil { t.Fatal(err) }
	if e.FavoriteCount!=3||e.WorldCount!=2||e.MissingCacheCount!=1 { t.Fatalf("%+v",e) }
	after,err:=os.ReadFile(path)
	if err!=nil||string(before)!=string(after) { t.Fatal("database changed") }
}
