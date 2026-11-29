//go:build !windows

package main

import (
	"bufio"
	"fmt"
)

func requireConsole()error{return fmt.Errorf("live interactive authentication requires Windows console")}
func secret(*bufio.Reader,string)(string,error){return "",requireConsole()}
