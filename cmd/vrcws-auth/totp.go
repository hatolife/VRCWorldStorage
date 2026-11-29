package main

import (
	"fmt"
	"io"

	"github.com/hatolife/VRCWorldStorage/internal/vrchatapi"
)

// TOTP の形式だけを検証し、誤入力では API に要求を送らない。
func readTOTP(input func()(string,error),out io.Writer)(string,error){
	for{
		code,err:=input()
		if err!=nil{return "",err}
		if code==""||vrchatapi.ValidTOTP(code){return code,nil}
		fmt.Fprintln(out,"6桁の半角数字を入力してください。")
	}
}
