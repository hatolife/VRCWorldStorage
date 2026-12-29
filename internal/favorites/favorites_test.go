package favorites

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const a="wrld_01234567-89ab-cdef-0123-456789abcdef"
const b="wrld_01234567-89ab-cdef-0123-456789abcdee"

func fixture(t *testing.T)string{
	t.Helper()
	root:=t.TempDir()
	for _,p:=range []string{"favorites/VRChat","favorites/Local","data/worlds/"+a,"data/worlds/"+b}{
		if err:=os.MkdirAll(filepath.Join(root,filepath.FromSlash(p)),0700);err!=nil{t.Fatal(err)}
	}
	for _,id:=range []string{a,b}{if err:=os.WriteFile(filepath.Join(root,"data","worlds",id,"world.json"),[]byte("{}"),0600);err!=nil{t.Fatal(err)}}
	return root
}

func TestScanAdd(t *testing.T){
	root:=fixture(t)
	p,err:=Add(root,"景観/自然",a,"CON")
	if err!=nil{t.Fatal(err)}
	if !strings.HasPrefix(filepath.Base(p),"World_CON"){t.Fatal(p)}
	q,err:=Add(root,"景観/自然",b,"CON")
	if err!=nil||p==q{t.Fatal(q,err)}
	if _,err:=Add(root,"other",a,"duplicate");err==nil{t.Fatal("duplicate accepted")}
	if _,err:=Add(root,"../other",a,"bad");err==nil{t.Fatal("traversal accepted")}
	memo:=filepath.Join(filepath.Dir(p),"memo.md")
	if err:=os.WriteFile(memo,[]byte("keep"),0600);err!=nil{t.Fatal(err)}
	before,err:=Scan(root)
	if err!=nil||len(before.Entries)!=2{t.Fatal(before,err)}
	newName:=filepath.Join(root,"favorites","Local","変更.url")
	if err:=os.Rename(p,newName);err!=nil{t.Fatal(err)}
	after,err:=Scan(root)
	if err!=nil{t.Fatal(err)}
	if d:=Compare(before,after);len(d.Changes)!=1||d.Changes[0].ID!=a{t.Fatal(d)}
	if err:=os.WriteFile(p,[]byte("[InternetShortcut]\nURL="+prefix+a),0600);err!=nil{t.Fatal(err)}
	if _,err:=Scan(root);err==nil{t.Fatal("duplicate accepted")}
	if data,err:=os.ReadFile(memo);err!=nil||string(data)!="keep"{t.Fatal("memo changed",err)}
}

func TestGroupsAndInvalid(t *testing.T){
	root:=fixture(t)
	g:=filepath.Join(root,"favorites","VRChat","01_G")
	if err:=os.Mkdir(g,0700);err!=nil{t.Fatal(err)}
	if _,err:=Scan(root);err==nil{t.Fatal("unknown group accepted")}
	m:=filepath.Join(root,"data","groups.json")
	if err:=os.WriteFile(m,[]byte("{\"schemaVersion\":1,\"groups\":[{\"path\":\"VRChat/01_G\",\"remoteType\":\"world\",\"remoteGroup\":\"worlds1\"}]}"),0600);err!=nil{t.Fatal(err)}
	if _,err:=Scan(root);err!=nil{t.Fatal(err)}
	if err:=os.Remove(g);err!=nil{t.Fatal(err)}
	if _,err:=Scan(root);err==nil{t.Fatal("missing group accepted")}
	for _,s:=range []string{"[InternetShortcut]\nURL=https://evil.example/"+a,"[InternetShortcut]\nURL="+prefix+a+"?x=1","[InternetShortcut]\nURL="+prefix+a+"\nURL="+prefix+b}{
		if _,err:=Parse([]byte(s));err==nil{t.Fatal("accepted invalid URL")}
	}
}

func TestMassRemoval(t *testing.T){
	before:=State{Entries:[]Entry{{a,"Local/a.url"}}}
	if !Compare(before,State{}).Warning{t.Fatal("missing warning")}
}
