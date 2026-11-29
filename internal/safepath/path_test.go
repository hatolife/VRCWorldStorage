package safepath

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRejectLinkedParent(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	link := filepath.Join(root, "redirect")
	if runtime.GOOS == "windows" {
		if output, err := exec.Command("cmd", "/c", "mklink", "/J", link, outside).CombinedOutput(); err != nil { t.Fatalf("junction: %v %s", err, output) }
	} else if err := os.Symlink(outside, link); err != nil { t.Fatal(err) }
	defer os.Remove(link)
	if err := Check(link); err == nil { t.Fatal("accepted link") }
	if err := EnsureDir(filepath.Join(link, "new")); err == nil { t.Fatal("accepted linked parent") }
	if _, err := os.Stat(filepath.Join(outside, "new")); !os.IsNotExist(err) { t.Fatal("wrote outside root") }
	if err := EnsureDir(filepath.Join(root, "normal", "new")); err != nil { t.Fatal(err) }
}

func TestPublishNew(t *testing.T) {
	root:=t.TempDir()
	stage:=filepath.Join(root,"stage")
	target:=filepath.Join(root,"target")
	if err:=os.WriteFile(stage,[]byte("new"),0600);err!=nil{t.Fatal(err)}
	if err:=os.WriteFile(target,[]byte("old"),0600);err!=nil{t.Fatal(err)}
	if err:=PublishNew(stage,target);err==nil{t.Fatal("overwrote target")}
	b,err:=os.ReadFile(target)
	if err!=nil||string(b)!="old"{t.Fatal("target changed",err)}
	if err:=os.Remove(target);err!=nil{t.Fatal(err)}
	if err:=PublishNew(stage,target);err!=nil{t.Fatal(err)}
	b,err=os.ReadFile(target)
	if err!=nil||string(b)!="new"{t.Fatal("publication failed",err)}
}
