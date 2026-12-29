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
	if err:=syscall.GetConsoleMode(syscall.Handle(os.Stdin.Fd()),&mode);err!=nil{return fmt.Errorf("Windows の対話コンソールで実行してください。")}
	return nil
}

// 認証情報を入力している間だけコンソールのエコーを停止する。
func secret(in *bufio.Reader,prompt string)(string,error){
	h:=syscall.Handle(os.Stdin.Fd())
	var mode uint32
	if err:=syscall.GetConsoleMode(h,&mode);err!=nil{return "",fmt.Errorf("対話コンソールが必要です。")}
	if r,_,_:=setConsoleMode.Call(uintptr(h),uintptr(mode &^ 4));r==0{return "",fmt.Errorf("コンソールの入力表示を無効化できませんでした。")}
	defer setConsoleMode.Call(uintptr(h),uintptr(mode))
	fmt.Fprint(os.Stderr,prompt)
	line,err:=in.ReadString('\n')
	fmt.Fprintln(os.Stderr)
	if err!=nil{return "",fmt.Errorf("認証情報の入力を読み取れませんでした。")}
	return strings.TrimRight(line,"\r\n"),nil
}

// 新しいコンソールを持つ子プロセスでも、親の標準入出力を継承しない。
func attachConsole()error{
	in,err:=os.OpenFile("CONIN$",os.O_RDWR,0)
	if err!=nil{return fmt.Errorf("認証用コンソールを開けません: %w",err)}
	// Go が GetConsoleMode でコンソールを判定し Unicode 出力するには読み取り権限も必要。
	out,err:=os.OpenFile("CONOUT$",os.O_RDWR,0)
	if err!=nil{in.Close();return fmt.Errorf("認証用コンソールを開けません: %w",err)}
	os.Stdin,os.Stdout,os.Stderr=in,out,out
	return requireConsole()
}
