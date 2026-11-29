package dispatcher

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolve(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "vrcws-doctor"+suffix())
	if err := os.WriteFile(target, []byte("test"), 0700); err != nil { t.Fatal(err) }
	got, err := Resolve(dir, "doctor")
	if err != nil || got != target { t.Fatalf("resolve=%q err=%v", got, err) }
	for _, name := range []string{"../doctor", "a/b", "a\\b", "a.exe", "", "missing"} {
		if _, err := Resolve(dir, name); err == nil { t.Fatalf("accepted %q", name) }
	}
}
