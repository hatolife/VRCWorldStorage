package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hatolife/VRCWorldStorage/internal/layout"
)

func TestCheckPrepared(t *testing.T){
	root:=t.TempDir()
	if err:=checkPrepared(root);err==nil||!strings.Contains(err.Error(),"12 - prepare-local.bat"){t.Fatal(err)}
	if _,err:=os.Stat(filepath.Join(root,"favorites"));!os.IsNotExist(err){t.Fatal("preflight changed root",err)}
	if err:=layout.Init(root);err!=nil{t.Fatal(err)}
	if err:=checkPrepared(root);err!=nil{t.Fatal(err)}
	if err:=os.Remove(filepath.Join(root,"favorites","Local"));err!=nil{t.Fatal(err)}
	if err:=checkPrepared(root);err==nil||!strings.Contains(err.Error(),"favorites/Local"){t.Fatal(err)}
}
