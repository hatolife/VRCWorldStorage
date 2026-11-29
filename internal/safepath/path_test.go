package safepath

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRejectLinkedParent(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	link := filepath.Join(root, "redirect")
	if runtime.GOOS == "windows" {
		if output, err := exec.Command("cmd", "/c", "mklink", "/J", link, outside).CombinedOutput(); err != nil { t.Fatalf("junction: %v %s", err, output) }
	} else if err := os.Symlink(outside, link); err != nil { t.Fatal(err) }
	defer os.Remove(link)
	if err := Check(link); err == nil { t.Fatal("accepted link") }
	if err := EnsureDir(filepath.Join(link, "new")); err == nil { t.Fatal("accepted linked parent") }
	if _, err := os.Stat(filepath.Join(outside, "new")); !os.IsNotExist(err) { t.Fatal("wrote outside root") }
	if err := EnsureDir(filepath.Join(root, "normal", "new")); err != nil { t.Fatal(err) }
}
