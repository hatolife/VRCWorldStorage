package app

import (
	"path/filepath"
	"testing"
)

func TestParse(t *testing.T) {
	root := t.TempDir()
	t.Setenv("VRCWS_ROOT", "")
	c, args, err := Parse([]string{"--root", root, "--log-level", "debug", "doctor", "--other", "a b"}, filepath.Join(root, "_app", "vrcws.exe"))
	if err != nil { t.Fatal(err) }
	if c.Root != root || c.ConsoleLevel != "debug" || len(args) != 3 || args[2] != "a b" { t.Fatalf("%+v %q", c, args) }
}
