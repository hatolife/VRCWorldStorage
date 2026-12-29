package favorites

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRepairIcons(t *testing.T){
	root:=fixture(t)
	p,err:=Add(root,"",a,"test")
	if err!=nil{t.Fatal(err)}
	original:="[InternetShortcut]\r\nURL=https://vrchat.com/home/world/"+a+"\r\nIconFile=C:\\old\\old.ico\r\nIconIndex=8\r\nComment=keep\r\n"
	if err:=os.WriteFile(p,[]byte(original),0600);err!=nil{t.Fatal(err)}
	dir:=filepath.Join(root,"data","cache","icons")
	if err:=os.MkdirAll(dir,0700);err!=nil{t.Fatal(err)}
	if err:=os.WriteFile(filepath.Join(dir,a+".ico"),[]byte("fixture"),0600);err!=nil{t.Fatal(err)}
	if r,err:=RepairIcons(root,false);err!=nil||len(r)!=1{t.Fatal(r,err)}
	if got,_:=os.ReadFile(p);string(got)!=original{t.Fatal("preview modified")}
	if _,err:=RepairIcons(root,true);err!=nil{t.Fatal(err)}
	got,err:=os.ReadFile(p)
	if err!=nil||!strings.Contains(string(got),"Comment=keep")||strings.Contains(string(got),"old.ico"){t.Fatal(string(got),err)}
	if r,err:=RepairIcons(root,false);err!=nil||len(r)!=0{t.Fatal(r,err)}
}

func TestRepairOnlySelectedWorld(t *testing.T) {
	root := fixture(t)
	dir := filepath.Join(root, "data", "cache", "icons")
	if err := os.MkdirAll(dir, 0700); err != nil {t.Fatal(err)}
	for _, id := range []string{a,b} {
		if _, err := Add(root, "", id, id); err != nil {t.Fatal(err)}
		if err := os.WriteFile(filepath.Join(dir,id+".ico"),[]byte("fixture"),0600);err!=nil{t.Fatal(err)}
	}
	if _, err := RepairSelectedIcons(root,nil); err == nil {t.Fatal("accepted empty target")}
	repaired, err := RepairSelectedIcons(root, []string{a})
	if err!=nil || len(repaired)!=1 || !strings.Contains(repaired[0].Path, a){t.Fatal(repaired, err)}
	remaining, err := RepairIcons(root, false)
	if err!=nil || len(remaining)!=1 || !strings.Contains(remaining[0].Path, b){t.Fatal(remaining, err)}
}
