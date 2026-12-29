// Test bridge for tools/test_desktop.py. Not distributed. Only runs on a
// newly created test root and never enables the real authentication broker.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/hatolife/VRCWorldStorage/internal/app"
	"github.com/hatolife/VRCWorldStorage/internal/desktop"
)

func main() {
	if len(os.Args) != 3 || os.Getenv("VRCWS_GUI_FIXTURE") != "1" {
		panic("test invocation only")
	}
	root, err := filepath.Abs(os.Args[1])
	if err != nil {
		panic(err)
	}
	if err = os.Mkdir(root, 0700); err != nil {
		panic(err)
	}
	s, err := desktop.New(app.Context{Root: root}, os.Args[2], nil, true)
	if err != nil {
		panic(err)
	}
	in, out := bufio.NewScanner(os.Stdin), json.NewEncoder(os.Stdout)
	in.Buffer(nil, 2<<20)
	fmt.Println("ready")
	for in.Scan() {
		if err := out.Encode(s.Handle(context.Background(), in.Text())); err != nil {
			panic(err)
		}
	}
	if err := in.Err(); err != nil {
		panic(err)
	}
}
