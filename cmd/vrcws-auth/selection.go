package main

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// API 内部の認証方式名を利用者向けの名称へ変換する。
func methodLabel(method string)string{
	switch method{
	case "totp":return "認証アプリ（TOTP）"
	case "emailOtp":return "メール認証"
	case "otp":return "リカバリーコード"
	default:return "未対応の認証方式"
	}
}

// 認証方式を番号で選ぶ。誤入力では通信せず、選択を繰り返す。
func chooseMethod(in *bufio.Reader,out io.Writer,methods []string)(string,error){
	if len(methods)==0{return "",fmt.Errorf("利用できる二段階認証方式がありません。")}
	fmt.Fprintln(out,"二段階認証の方式を選択してください。")
	for i,m:=range methods{fmt.Fprintf(out,"  %d. %s\n",i+1,methodLabel(m))}
	fmt.Fprintln(out,"  0. 中止")
	for{
		fmt.Fprint(out,"番号を入力してください: ")
		line,err:=in.ReadString('\n')
		if err!=nil{return "",fmt.Errorf("認証方式の選択を読み取れませんでした。")}
		choice:=strings.TrimSpace(line)
		if choice=="0"{return "",nil}
		if choice==""&&len(methods)==1{return methods[0],nil}
		n,err:=strconv.Atoi(choice)
		if err==nil&&n>=1&&n<=len(methods){return methods[n-1],nil}
		fmt.Fprintln(out,"選択できない番号です。もう一度入力してください。")
	}
}
