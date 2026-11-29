//go:build !windows

package main

import (
	"bufio"
	"fmt"
)

func requireConsole()error{return fmt.Errorf("実認証は Windows の対話コンソールで実行してください。")}
func secret(*bufio.Reader,string)(string,error){return "",requireConsole()}

func attachConsole()error{return requireConsole()}
