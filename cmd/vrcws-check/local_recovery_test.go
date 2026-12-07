package main

import (
	"testing"

	"github.com/hatolife/VRCWorldStorage/internal/favorites"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
)

func TestVerifyLocalGroups(t *testing.T){
	const a="wrld_00000000-0000-0000-0000-000000000001"
	const b="wrld_00000000-0000-0000-0000-000000000002"
	const c="wrld_00000000-0000-0000-0000-000000000003"
	e:=vrcx.Export{Groups:map[string][]vrcx.Membership{"一":{{WorldID:a},{WorldID:b}},"二":{{WorldID:c}}}}
	for _,tc:=range []struct{name string;paths []string;valid bool}{
		{"valid",[]string{"Local/Imported/vrcx/A/a.url","Local/Imported/vrcx/A/b.url","Local/Imported/vrcx/B/c.url"},true},
		{"split",[]string{"Local/Imported/vrcx/A/a.url","Local/Imported/vrcx/B/b.url","Local/Imported/vrcx/C/c.url"},false},
		{"mixed",[]string{"Local/Imported/vrcx/A/a.url","Local/Imported/vrcx/A/b.url","Local/Imported/vrcx/A/c.url"},false},
		{"wrong source",[]string{"Local/Imported/vrcx0/A/a.url","Local/Imported/vrcx/A/b.url","Local/Imported/vrcx/B/c.url"},false},
		{"missing",[]string{"Local/Imported/vrcx/A/a.url","Local/Imported/vrcx/A/b.url"},false},
	}{
		t.Run(tc.name,func(t *testing.T){
			s:=favorites.State{}
			for i,p:=range tc.paths{s.Entries=append(s.Entries,favorites.Entry{ID:[]string{a,b,c}[i],Path:p})}
			if err:=verifyLocalGroups("vrcx",e,s);(err==nil)!=tc.valid{t.Fatalf("unexpected result: %v",err)}
		})
	}
}
