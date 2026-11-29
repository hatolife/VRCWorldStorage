package app

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
	"github.com/hatolife/VRCWorldStorage/internal/config"
	"github.com/hatolife/VRCWorldStorage/internal/buildinfo"
)

type Context struct {
	Root string
	RunID string
	ConsoleLevel string
	FileLevel string
	FileEnabled bool
	Import config.Import
}

// 配布 EXE の配置を基準に作業ルートを解決する。
func DefaultRoot(executable string) string {
	dir := filepath.Dir(executable)
	if strings.EqualFold(filepath.Base(dir), "_app") { return filepath.Dir(dir) }
	return dir
}

// 共通オプションを先頭から読み取る。
func Parse(args []string, executable string) (Context, []string, error) {
	root := os.Getenv("VRCWS_ROOT")
	if root == "" { root = DefaultRoot(executable) }
	console := os.Getenv("VRCWS_CONSOLE_LEVEL")
	if console == "" { console = "info" }
	file := os.Getenv("VRCWS_FILE_LEVEL")
	if file == "" { file = "trace" }
	c := Context{Root: root, RunID: os.Getenv("VRCWS_RUN_ID"), ConsoleLevel: console, FileLevel: file, FileEnabled: os.Getenv("VRCWS_FILE_ENABLED") != "false"}
	flags := flag.NewFlagSet("common", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&c.Root, "root", c.Root, "data root")
	flags.StringVar(&c.ConsoleLevel, "log-level", c.ConsoleLevel, "console log level")
	flags.StringVar(&c.FileLevel, "file-log-level", c.FileLevel, "file log level")
	flags.BoolVar(&c.FileEnabled, "file-log", c.FileEnabled, "enable file log")
	// ヘルプと版表示は各実行ファイルに委ねる。
	i := 0
	for i < len(args) {
		a := args[i]
		if a == "--" { break }
		if !strings.HasPrefix(a, "--") { break }
		key, _, assigned := strings.Cut(a, "=")
		switch key {
		case "--root", "--log-level", "--file-log-level":
			if assigned { i++; continue }
			if i+1 >= len(args) { return c, nil, fmt.Errorf("missing value for %s", key) }
			i += 2
		case "--file-log":
			i++
		default:
			goto parsed
		}
	}
parsed:
	if err := flags.Parse(args[:i]); err != nil { return c, nil, fmt.Errorf("invalid common options") }
	if c.Root == "" { return c, nil, fmt.Errorf("empty root") }
	abs, err := filepath.Abs(c.Root)
	if err != nil { return c, nil, err }
	c.Root = abs
	snapshot, err := config.Load(c.Root)
	if err != nil { return c, nil, fmt.Errorf("load config: %w", err) }
	c.Import = snapshot.Config.Import
	// 明示 CLI、親プロセスの設定、保存済み設定、既定値の順で優先する。
	seen := map[string]bool{}
	flags.Visit(func(f *flag.Flag) { seen[f.Name] = true })
	if !seen["log-level"] && os.Getenv("VRCWS_CONSOLE_LEVEL") == "" { c.ConsoleLevel = snapshot.Config.Log.ConsoleLevel }
	if !seen["file-log-level"] && os.Getenv("VRCWS_FILE_LEVEL") == "" { c.FileLevel = snapshot.Config.Log.FileLevel }
	if !seen["file-log"] && os.Getenv("VRCWS_FILE_ENABLED") == "" { c.FileEnabled = snapshot.Config.Log.FileEnabled }
	if _, err := diagnostic.ParseLevel(c.ConsoleLevel); err != nil { return c, nil, err }
	if _, err := diagnostic.ParseLevel(c.FileLevel); err != nil { return c, nil, err }
	return c, args[i:], nil
}

func (c Context) Logger(tool string, stderr io.Writer) (*diagnostic.Logger, error) {
	console, _ := diagnostic.ParseLevel(c.ConsoleLevel)
	file, _ := diagnostic.ParseLevel(c.FileLevel)
	l,err:=diagnostic.Open(c.Root, tool, c.RunID, stderr, console, file, c.FileEnabled)
	if l!=nil {
		l.Log(diagnostic.Debug,"build=%s root=%q console=%s file=%s file_enabled=%t",buildinfo.String(),c.Root,c.ConsoleLevel,c.FileLevel,c.FileEnabled)
		if l.Path!=""&&err==nil{l.Log(diagnostic.Info,"log=%q",l.Path)}
	}
	return l,err
}

// 親の共通実行情報を子プロセスへ引き継ぐ。
func (c Context) Environment(runID string) []string {
	return append(os.Environ(), "VRCWS_ROOT="+c.Root, "VRCWS_RUN_ID="+runID, "VRCWS_CONSOLE_LEVEL="+c.ConsoleLevel, "VRCWS_FILE_LEVEL="+c.FileLevel, fmt.Sprintf("VRCWS_FILE_ENABLED=%t", c.FileEnabled))
}
