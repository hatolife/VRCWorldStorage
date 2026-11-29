package layout

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInit(t *testing.T) {
	root := t.TempDir()
	if err := Init(root); err != nil { t.Fatal(err) }
	p := filepath.Join(root, "favorites", "Local", "memo.txt")
	if err := os.WriteFile(p, []byte("keep"), 0600); err != nil { t.Fatal(err) }
	if err := Init(root); err != nil { t.Fatal(err) }
	b, err := os.ReadFile(p)
	if err != nil || string(b) != "keep" { t.Fatalf("%q %v", b, err) }
}

func TestConflict(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "data"), []byte("keep"), 0600); err != nil { t.Fatal(err) }
	if err := Init(root); err == nil { t.Fatal("accepted file as directory") }
}
