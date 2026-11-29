package safepath

import (
	"fmt"
	"os"
	"path/filepath"
)

// Check は既存の全パス要素についてリンクと再解析ポイントを拒否する。
func Check(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil { return err }
	return check(abs)
}

func check(path string) error {
	parent := filepath.Dir(path)
	if parent != path {
		if err := check(parent); err != nil { return err }
	}
	info, err := os.Lstat(path)
	if err != nil { return err }
	if info.Mode()&os.ModeSymlink != 0 || isReparse(info) { return fmt.Errorf("unsafe path component: %q", path) }
	return nil
}

// EnsureDir は既存の親を検査し、必要なディレクトリのみを生成する。
func EnsureDir(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil { return err }
	return ensure(abs)
}

func ensure(path string) error {
	parent := filepath.Dir(path)
	if parent != path {
		if err := ensure(parent); err != nil { return err }
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		if err := os.Mkdir(path, 0700); err != nil && !os.IsExist(err) { return err }
		info, err = os.Lstat(path)
	}
	if err != nil { return err }
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || isReparse(info) { return fmt.Errorf("unsafe directory: %q", path) }
	return nil
}
