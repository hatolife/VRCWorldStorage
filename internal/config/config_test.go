package config

import (
	"os"
	"testing"
)

func TestSaveAndConflict(t *testing.T) {
	root := t.TempDir()
	s, err := Load(root)
	if err != nil || s.Revision != "missing" { t.Fatalf("%+v %v", s, err) }
	if _, err := os.Stat(Path(root)); !os.IsNotExist(err) { t.Fatal("load wrote file") }
	if err := Save(root, s.Config, s.Revision); err != nil { t.Fatal(err) }
	next, err := Load(root)
	if err != nil { t.Fatal(err) }
	next.Config.Log.ConsoleLevel = "debug"
	if err := Save(root, next.Config, next.Revision); err != nil { t.Fatal(err) }
	if err := Save(root, s.Config, s.Revision); err == nil { t.Fatal("accepted stale revision") }
	got, err := Load(root)
	if err != nil || got.Config.Log.ConsoleLevel != "debug" { t.Fatalf("%+v %v", got, err) }
}

func TestDecode(t *testing.T) {
	for _, input := range []string{`{}`, `{"schemaVersion":2}`, `{"schemaVersion":1,"secret":"x"}`, `{"schemaVersion":1,"log":{"consoleLevel":"bad"}}`, `{"schemaVersion":1} {}`} {
		if _, err := Decode([]byte(input)); err == nil { t.Fatalf("accepted %s", input) }
	}
}

func TestImportPaths(t *testing.T) {
	c:=Default()
	c.Import.VRCXPath="relative.sqlite3"
	if err:=Validate(c);err==nil{t.Fatal("accepted relative database setting")}
	root:=t.TempDir()
	c.Import.VRCXPath=Path(root)
	if err:=Save(root,c,"missing");err!=nil{t.Fatal(err)}
	s,err:=Load(root)
	if err!=nil||s.Config.Import.VRCXPath!=c.Import.VRCXPath{t.Fatalf("%+v %v",s,err)}
}

func TestConcurrentSaveAndStaleLock(t *testing.T) {
	root:=t.TempDir()
	if err:=Save(root,Default(),"missing");err!=nil{t.Fatal(err)}
	s,err:=Load(root)
	if err!=nil{t.Fatal(err)}
	start:=make(chan struct{})
	results:=make(chan error,2)
	for _,level:=range []string{"debug","warn"}{
		go func(level string){
			c:=s.Config
			c.Log.ConsoleLevel=level
			<-start
			results<-Save(root,c,s.Revision)
		}(level)
	}
	close(start)
	a,b:=<-results,<-results
	if (a==nil)==(b==nil){t.Fatalf("expected one save: %v / %v",a,b)}
	before,err:=os.ReadFile(Path(root))
	if err!=nil{t.Fatal(err)}
	s,err=Load(root)
	if err!=nil{t.Fatal(err)}
	lock:=Path(root)+".lock"
	if err:=os.WriteFile(lock,[]byte("interrupted"),0600);err!=nil{t.Fatal(err)}
	if err:=Save(root,Default(),s.Revision);err==nil{t.Fatal("accepted stale lock")}
	after,err:=os.ReadFile(Path(root))
	if err!=nil||string(before)!=string(after){t.Fatal("changed existing configuration")}
	if err:=os.Remove(lock);err!=nil{t.Fatal(err)}
	if err:=Save(root,Default(),s.Revision);err!=nil{t.Fatal(err)}
}
