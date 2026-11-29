package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"syscall"
)

var setConsoleMode=syscall.NewLazyDLL("kernel32.dll").NewProc("SetConsoleMode")

func requireConsole()error{
	var mode uint32
	if err:=syscall.GetConsoleMode(syscall.Handle(os.Stdin.Fd()),&mode);err!=nil{return fmt.Errorf("interactive Windows console required")}
	return nil
}

// 認証情報を入力している間だけコンソールのエコーを停止する。
func secret(in *bufio.Reader,prompt string)(string,error){
	h:=syscall.Handle(os.Stdin.Fd())
	var mode uint32
	if err:=syscall.GetConsoleMode(h,&mode);err!=nil{return "",fmt.Errorf("interactive console required")}
	if r,_,_:=setConsoleMode.Call(uintptr(h),uintptr(mode &^ 4));r==0{return "",fmt.Errorf("cannot disable console echo")}
	defer setConsoleMode.Call(uintptr(h),uintptr(mode))
	fmt.Fprint(os.Stderr,prompt)
	line,err:=in.ReadString('\n')
	fmt.Fprintln(os.Stderr)
	if err!=nil{return "",fmt.Errorf("secret input failed")}
	return strings.TrimRight(line,"\r\n"),nil
}
