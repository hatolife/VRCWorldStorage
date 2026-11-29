package layout

import (
	"fmt"
	"os"
	"path/filepath"
)

// 現行機能が必要とするディレクトリだけを生成する。
func Init(root string) error {
	for _, rel := range []string{"data", "data/raw", "data/worlds", "data/cache", "data/logs", "favorites", "favorites/VRChat", "favorites/Local"} {
		path := filepath.Join(root, filepath.FromSlash(rel))
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			if err := os.MkdirAll(path, 0700); err != nil { return err }
			info, err = os.Lstat(path)
		}
		if err != nil { return err }
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 { return fmt.Errorf("invalid data directory: %q", rel) }
	}
	return nil
}
