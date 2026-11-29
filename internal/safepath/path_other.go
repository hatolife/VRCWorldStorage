//go:build !windows

package safepath

import "os"

func isReparse(info os.FileInfo) bool { return false }
