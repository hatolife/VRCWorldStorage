package main

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/app"
	"github.com/hatolife/VRCWorldStorage/internal/buildinfo"
	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
)

func main() {
	os.Exit(run())
}

// 実行環境を診断し機械可読な結果を返す。
func run() (code int) {
	executable, err := os.Executable()
	if err != nil { fmt.Fprintln(os.Stderr, err); return 1 }
	c, args, err := app.Parse(os.Args[1:], executable)
	if err != nil { fmt.Fprintln(os.Stderr, err); return 2 }
	if len(args) == 1 && args[0] == "--help" { fmt.Println("Usage: vrcws-doctor [--root PATH] [--log-level LEVEL] [--file-log-level LEVEL]"); return 0 }
	if len(args) == 1 && args[0] == "--version" { fmt.Println(buildinfo.String()); return 0 }
	if len(args) != 0 { fmt.Fprintln(os.Stderr, "ERROR: unexpected argument"); return 2 }
	l, err := c.Logger("vrcws-doctor", os.Stderr)
	if err != nil { fmt.Fprintln(os.Stderr, "WARN: diagnostic log initialization failed:", err) }
	if l == nil { return 1 }
	start := time.Now()
	defer func() {
		l.Log(diagnostic.Info, "exit code=%d elapsed=%s", code, time.Since(start))
		if err := l.Close(); err != nil { fmt.Fprintln(os.Stderr, err) }
	}()
	l.Log(diagnostic.Info, "doctor start run=%s build=%s", l.RunID, buildinfo.String())
	l.Log(diagnostic.Debug, "root=%q executable=%q pid=%d", c.Root, executable, os.Getpid())
	l.Log(diagnostic.Trace, "environment os=%s arch=%s go=%s", runtime.GOOS, runtime.GOARCH, runtime.Version())
	if l.Path != "" { l.Log(diagnostic.Info, "log=%q", l.Path) }
	result := map[string]any{"version": buildinfo.Version, "build": buildinfo.String(), "root": c.Root, "runId": l.RunID, "os": runtime.GOOS, "arch": runtime.GOARCH, "logPath": l.Path, "logAvailable": err == nil && l.Path != ""}
	if err := json.NewEncoder(os.Stdout).Encode(result); err != nil { l.Log(diagnostic.Error, "output failed: %v", err); return 1 }
	return 0
}
