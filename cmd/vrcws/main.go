package main

import (
	"fmt"
	"os"

	"github.com/hatolife/VRCWorldStorage/internal/dispatcher"
)

func main() {
	executable, err := os.Executable()
	if err != nil { fmt.Fprintln(os.Stderr, err); os.Exit(1) }
	os.Exit(dispatcher.Run(os.Args[1:], executable, os.Stdin, os.Stdout, os.Stderr))
}
