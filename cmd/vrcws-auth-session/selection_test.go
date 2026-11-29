package main

import (
	"bufio"
	"bytes"
	"strings"
	"testing"
)

func TestChooseMethod(t *testing.T){
	for _,tc:=range []struct{input string;methods []string;want string;wantError bool}{
		{"2\n",[]string{"totp","emailOtp"},"emailOtp",false},
		{"間違い\n99\n1\n",[]string{"totp","emailOtp"},"totp",false},
		{"0\n",[]string{"otp","totp"},"",false},
		{"\n",[]string{"emailOtp"},"emailOtp",false},
		{"",[]string{"totp"},"",true},
		{"1\n",nil,"",true},
	}{
		var out bytes.Buffer
		got,err:=chooseMethod(bufio.NewReader(strings.NewReader(tc.input)),&out,tc.methods)
		if got!=tc.want||(err!=nil)!=tc.wantError{t.Fatal(got,err)}
		if strings.Contains(tc.input,"間違い")&&!strings.Contains(out.String(),"もう一度入力"){t.Fatal("retry guidance missing")}
	}
}
