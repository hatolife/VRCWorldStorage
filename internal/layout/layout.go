package layout

import (

	"github.com/hatolife/VRCWorldStorage/internal/safepath"
	"fmt"
	"path/filepath"
)

// 現行機能が必要とするディレクトリだけを生成する。
func Init(root string) error {
	for _, rel := range []string{"data", "data/raw", "data/worlds", "data/cache", "data/logs", "favorites", "favorites/VRChat", "favorites/Local"} {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := safepath.EnsureDir(path); err != nil { return fmt.Errorf("data directory %q: %w", rel, err) }
	}
	return nil
}
