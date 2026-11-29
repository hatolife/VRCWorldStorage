package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestReadTOTP(t *testing.T){
	inputs:=[]string{"12345","１２３４５６","abcdef","012345"}
	var out bytes.Buffer
	n:=0
	code,err:=readTOTP(func()(string,error){v:=inputs[n];n++;return v,nil},&out)
	if err!=nil||code!="012345"||n!=4||strings.Count(out.String(),"6桁の半角数字")!=3{t.Fatal("invalid format retry failed",n,err)}
	if code,err:=readTOTP(func()(string,error){return "",nil},&out);code!=""||err!=nil{t.Fatal("cancel failed",err)}
	if _,err:=readTOTP(func()(string,error){return "",errors.New("input failed")},&out);err==nil{t.Fatal("input error ignored")}
}
