package favorites

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
)

func TestSeedPreservesExistingClassification(t *testing.T){
	root:=fixture(t)
	ctx:=context.Background()
	p:=makeRaw(t,root,"one","vrcx",map[string][]vrcx.Membership{"A":{{WorldID:a}}})
	r,err:=Seed(ctx,root,p)
	if err!=nil||r.Added!=1||r.Total!=1{t.Fatal(r,err)}
	s,err:=Scan(root)
	if err!=nil||len(s.Entries)!=1{t.Fatal(s,err)}
	old:=filepath.Join(root,"favorites",filepath.FromSlash(s.Entries[0].Path))
	moved:=filepath.Join(root,"favorites","Local","custom.url")
	if err:=os.Rename(old,moved);err!=nil{t.Fatal(err)}
	memo:=filepath.Join(filepath.Dir(old),"memo.md")
	if err:=os.WriteFile(memo,[]byte("keep"),0600);err!=nil{t.Fatal(err)}
	p=makeRaw(t,root,"two","vrcx0",map[string][]vrcx.Membership{"B":{{WorldID:a},{WorldID:b}}})
	r,err=Seed(ctx,root,p)
	if err!=nil||r.Added!=1||r.AlreadyClassified!=1||r.Total!=2{t.Fatal(r,err)}
	r,err=Seed(ctx,root,p)
	if err!=nil||r.Added!=0||r.AlreadyClassified!=2{t.Fatal(r,err)}
	if _,err:=os.Stat(moved);err!=nil{t.Fatal(err)}
	if b,err:=os.ReadFile(memo);err!=nil||string(b)!="keep"{t.Fatal("memo changed",err)}
	s,err=Scan(root)
	if err!=nil||len(s.Entries)!=2{t.Fatal(s,err)}
}
func TestSeedRejectsMultipleGroups(t *testing.T){
	root:=fixture(t)
	p:=makeRaw(t,root,"duplicate","vrcx",map[string][]vrcx.Membership{"A":{{WorldID:a}},"B":{{WorldID:a}}})
	if _,err:=Seed(context.Background(),root,p);err==nil{t.Fatal("conflict accepted")}
	s,err:=Scan(root)
	if err!=nil||len(s.Entries)!=0{t.Fatal(s,err)}
}

func TestSeedName(t *testing.T){
	used:=map[string]bool{}
	first,err:=seedName("World",a,used)
	if err!=nil||first!="World.url"{t.Fatal(first,err)}
	second,err:=seedName("world",b,used)
	if err!=nil||second!="world [01234567].url"{t.Fatal(second,err)}
	third,err:=seedName("World",a,used)
	if err!=nil||third!="World ["+a+"].url"{t.Fatal(third,err)}
	if _,err:=seedName("World",a,used);err==nil{t.Fatal("occupied path accepted")}
}
