package main

import (
	"strings"
	"testing"
)

func TestShareReport(t *testing.T){
	r:=shareReport("v0.0.1.20261208-010203.123abcd",false,true,true,[]stepResult{
		{Number:"03",Status:"PASS",Name:"private-name",Detail:"C:\\Users\\private-user\\db"},
		{Number:"12",Status:"FAIL",Detail:"wrld_01234567-private"},
		{Number:"16",Status:"SKIP",Detail:"private-token"},
		{Number:"17",Status:"private-status"},
		{Number:"private-number",Status:"PASS"},
	})
	for _,want:=range []string{"Build: v0.0.1.20261208-010203.123abcd","03 PASS","12 FAIL","16 SKIP","17 UNKNOWN","PASS=1 FAIL=1 SKIP=1 UNKNOWN=2","Live requests enabled: true","G2 実同期:","未確認"}{if !strings.Contains(r,want){t.Fatalf("missing %q",want)}}
	for _,secret:=range []string{"private-name","private-user","wrld_01234567-private","private-token","private-status","private-number"}{if strings.Contains(r,secret){t.Fatalf("unexpected data %q",secret)}}
	if got:=shareReport("private-build",false,false,false,nil);strings.Contains(got,"private-build")||!strings.Contains(got,"Build: unknown"){t.Fatal("invalid build was exposed")}
}
