package safepath

import (
	"os"
	"syscall"
)

// Windows ではシンボリックリンク以外の再解析ポイントも拒否する。
func isReparse(info os.FileInfo) bool {
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return !ok || data.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
}
