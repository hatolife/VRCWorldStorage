package raw

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLatestLocal(t *testing.T) {
	root := t.TempDir()
	at := time.Now()
	b := []byte("{}")
	save := func(source,id string, when time.Time) string {
		t.Helper()
		dir,err:=Save(root,Manifest{SchemaVersion:1,Source:source,SnapshotID:id,AcquiredAt:when,Scope:"favorites",Complete:true,Files:[]File{Entry("favorites.json",b)}},map[string][]byte{"favorites.json":b})
		if err!=nil{t.Fatal(err)}
		return dir
	}
	accept:=func(Manifest,map[string][]byte)error{return nil}
	if _,err:=LatestLocal(root,accept);err==nil{t.Fatal("accepted empty root")}
	save("vrcx","old",at)
	latest:=save("vrcx","new",at.Add(2*time.Second))
	other:=save("vrcx0","only",at.Add(time.Second))
	if err:=os.Mkdir(filepath.Join(root,"data","raw","vrcx",".staging-incomplete"),0700);err!=nil{t.Fatal(err)}
	got,err:=LatestLocal(root,accept)
	if err!=nil||len(got)!=2||got[0].Dir!=other||got[1].Dir!=latest{t.Fatalf("%+v %v",got,err)}
	if err:=os.WriteFile(filepath.Join(latest,"favorites.json"),[]byte("bad"),0600);err!=nil{t.Fatal(err)}
	if _,err:=LatestLocal(root,accept);err==nil{t.Fatal("silently accepted older snapshot")}
}
