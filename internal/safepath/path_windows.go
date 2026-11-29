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

// PublishNew は既存の移動先を置き換えずに確定する。
func PublishNew(from,to string) error {
	a,err:=syscall.UTF16PtrFromString(from)
	if err!=nil{return err}
	b,err:=syscall.UTF16PtrFromString(to)
	if err!=nil{return err}
	return syscall.MoveFile(a,b)
}
