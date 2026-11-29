//go:build !windows

package safepath

import (
	"os"
	"fmt"
)

func isReparse(info os.FileInfo) bool { return false }

// PublishNew は既存ファイルを置き換えずに確定する。
func PublishNew(from,to string) error {
	info,err:=os.Lstat(from)
	if err!=nil{return err}
	if info.Mode().IsRegular(){return os.Link(from,to)}
	if !info.IsDir(){return fmt.Errorf("invalid staging path")}
	if _,err:=os.Lstat(to);!os.IsNotExist(err){return fmt.Errorf("target already exists or cannot be inspected")}
	// ディレクトリの確定は呼び出し側の排他下で行う。
	return os.Rename(from,to)
}
