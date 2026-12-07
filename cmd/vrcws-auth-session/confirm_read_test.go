package main

import (
	"bufio"
	"bytes"
	"strings"
	"testing"
)

func TestConfirmRead(t *testing.T){
	for _,tc:=range []struct{input string;approved,failed bool}{
		{"y\n",true,false},{" Y\r\n",true,false},{"n\n",false,false},{"\n",false,false},{"yes\n",false,false},{"",false,true},{"y",false,true},
	}{
		var out bytes.Buffer
		ok,err:=confirmRead(bufio.NewReader(strings.NewReader(tc.input)),&out)
		if ok!=tc.approved||(err!=nil)!=tc.failed{t.Fatalf("input=%q approved=%t err=%v",tc.input,ok,err)}
		if !strings.Contains(out.String(),"[y/N]"){t.Fatal("missing prompt")}
	}
}
