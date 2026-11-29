package dispatcher

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/app"
	"github.com/hatolife/VRCWorldStorage/internal/buildinfo"
	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
	"github.com/hatolife/VRCWorldStorage/internal/safepath"
)

var commandPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func suffix() string {
	if runtime.GOOS == "windows" { return ".exe" }
	return ""
}

// 同じ配置先の通常ファイルだけをコマンド候補とする。
func Resolve(dir, name string) (string, error) {
	if !commandPattern.MatchString(name) { return "", fmt.Errorf("invalid command name") }
	path := filepath.Join(dir, "vrcws-"+name+suffix())
	if err:=safepath.Check(path);err!=nil{return "",err}
	info, err := os.Lstat(path)
	if err != nil { return "", err }
	if !info.Mode().IsRegular() { return "", fmt.Errorf("command is not a regular file") }
	return path, nil
}

func Commands(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil { return nil, err }
	var commands []string
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "vrcws-") || !strings.HasSuffix(name, suffix()) { continue }
		command := strings.TrimSuffix(strings.TrimPrefix(name, "vrcws-"), suffix())
		if _, err := Resolve(dir, command); err == nil { commands = append(commands, command) }
	}
	return commands, nil
}

// 製品処理を持たず独立ツールの起動と終了コードの伝達を行う。
func Run(args []string, executable string, stdin io.Reader, stdout, stderr io.Writer) (code int) {
	c, args, err := app.Parse(args, executable)
	if err != nil { fmt.Fprintln(stderr, "ERROR:", err); return 2 }
	dir := filepath.Dir(executable)
	if len(args) == 0 || args[0] == "--help" || args[0] == "help" {
		fmt.Fprintln(stdout, "Usage: vrcws [--root PATH] [--log-level LEVEL] [--file-log-level LEVEL] COMMAND [ARGS...]")
		commands, err := Commands(dir)
		if err != nil { fmt.Fprintln(stderr, "ERROR:", err); return 1 }
		for _, name := range commands { fmt.Fprintln(stdout, "  "+name) }
		return 0
	}
	if args[0] == "--version" || args[0] == "version" { fmt.Fprintln(stdout, buildinfo.String()); return 0 }
	if !commandPattern.MatchString(args[0]) { fmt.Fprintln(stderr, "ERROR: invalid command"); return 2 }
	logger, err := c.Logger("vrcws", stderr)
	if err != nil { fmt.Fprintln(stderr, "WARN: diagnostic log initialization failed:", err) }
	if logger == nil { return 1 }
	start := time.Now()
	defer func() {
		logger.Log(diagnostic.Info, "exit code=%d elapsed=%s", code, time.Since(start))
		if err := logger.Close(); err != nil { fmt.Fprintln(stderr, "WARN: diagnostic log close failed:", err) }
	}()
	logger.Log(diagnostic.Info, "start build=%s run=%s command=%s", buildinfo.String(), logger.RunID, args[0])
	logger.Log(diagnostic.Debug, "root=%q executable=%q pid=%d argument_count=%d", c.Root, executable, os.Getpid(), len(args)-1)
	if logger.Path != "" { logger.Log(diagnostic.Info, "log=%q", logger.Path) }
	target, err := Resolve(dir, args[0])
	if err != nil { logger.Log(diagnostic.Error, "command resolution failed: %v", err); return 127 }
	logger.Log(diagnostic.Debug, "resolved executable=%q", target)
	// シェルを使用せず引数をそのまま渡す。
	cmd := exec.Command(target, args[1:]...)
	cmd.Env = c.Environment(logger.RunID)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			if exit.ExitCode() < 0 { return 1 }
			return exit.ExitCode()
		}
		logger.Log(diagnostic.Error, "process start failed: %v", err)
		return 126
	}
	return 0
}
