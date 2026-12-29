//go:build !windows

package main

import (
	"context"
	"fmt"
	"github.com/hatolife/VRCWorldStorage/internal/vrchatapi"
)

func loginWindow(context.Context, *vrchatapi.Session) (bool, error) {
	return false, fmt.Errorf("ログイン画面は Windows 専用です。")
}
