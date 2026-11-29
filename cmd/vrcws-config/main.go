package main

import (
	"encoding/json"
	"context"
	"os/signal"
	"fmt"
	"os"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/app"
	"github.com/hatolife/VRCWorldStorage/internal/config"
	"github.com/hatolife/VRCWorldStorage/internal/configui"
	"github.com/hatolife/VRCWorldStorage/internal/layout"
	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
)

func main() { os.Exit(run()) }

// 設定の読み取り、検証、初回作成を独立したツールとして提供する。
func run() (code int) {
	exe, err := os.Executable()
	if err != nil { fmt.Fprintln(os.Stderr, err); return 1 }
	c, args, err := app.Parse(os.Args[1:], exe)
	if err != nil { fmt.Fprintln(os.Stderr, "ERROR:", err); return 2 }
	if len(args) != 1 { fmt.Fprintln(os.Stderr, "Usage: vrcws-config [common options] show|validate|init|ui"); return 2 }
	l, err := c.Logger("vrcws-config", os.Stderr)
	if err != nil { fmt.Fprintln(os.Stderr, "WARN:", err) }
	if l == nil { return 1 }
	start := time.Now()
	defer func() { l.Log(diagnostic.Info, "exit=%d elapsed=%s", code, time.Since(start)); if err := l.Close(); err != nil { fmt.Fprintln(os.Stderr, err) } }()
	s, err := config.Load(c.Root)
	if err != nil { l.Log(diagnostic.Error, "load failed: %v", err); return 1 }
	l.Log(diagnostic.Debug, "config revision=%s", s.Revision)
	switch args[0] {
	case "show":
		err = json.NewEncoder(os.Stdout).Encode(s.Config)
	case "validate":
		err = config.Validate(s.Config)
		if err == nil { l.Log(diagnostic.Info, "config valid") }
	case "ui":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		err = configui.Serve(ctx,c.Root,l,os.Stdout)
	case "init":
		if err := layout.Init(c.Root); err != nil { l.Log(diagnostic.Error, "layout init failed: %v",err); return 1 }
		if s.Revision != "missing" { l.Log(diagnostic.Info, "existing config preserved"); return 0 }
		err = config.Save(c.Root, s.Config, s.Revision)
		if err == nil { l.Log(diagnostic.Info, "config created") }
	default:
		l.Log(diagnostic.Error, "unknown config command")
		return 2
	}
	if err != nil { l.Log(diagnostic.Error, "config operation failed: %v", err); return 1 }
	return 0
}
