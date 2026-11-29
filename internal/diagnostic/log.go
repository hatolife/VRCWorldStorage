package diagnostic

import (

	"github.com/hatolife/VRCWorldStorage/internal/safepath"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Level int

const (
	Trace Level = iota
	Debug
	Info
	Warn
	Error
	Off
)

var names = []string{"TRACE", "DEBUG", "INFO", "WARN", "ERROR", "OFF"}
var runPattern = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}-[0-9a-f]{16}$`)
var toolPattern = regexp.MustCompile(`^vrcws(-[a-z0-9]+)*$`)

type Logger struct {
	console *log.Logger
	file *log.Logger
	handle *os.File
	consoleLevel Level
	fileLevel Level
	RunID string
	Path string
	tool string
}

// ログレベルの文字列を検証する。
func ParseLevel(value string) (Level, error) {
	for i, name := range names {
		if strings.EqualFold(value, name) { return Level(i), nil }
	}
	return Off, fmt.Errorf("invalid log level")
}

// 実行単位の識別子を生成する。
func NewRunID() (string, error) {
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil { return "", err }
	return time.Now().In(time.FixedZone("JST", 9*3600)).Format("20060102-150405") + "-" + hex.EncodeToString(random[:]), nil
}

// 各プロセスの診断出力を初期化する。
func Open(root, tool, runID string, console io.Writer, consoleLevel, fileLevel Level, enabled bool) (*Logger, error) {
	if !toolPattern.MatchString(tool) { return nil, fmt.Errorf("invalid tool name") }
	if runID == "" {
		var err error
		runID, err = NewRunID()
		if err != nil { return nil, err }
	}
	if !runPattern.MatchString(runID) { return nil, fmt.Errorf("invalid run ID") }
	if consoleLevel < Trace || consoleLevel > Off || fileLevel < Trace || fileLevel > Off { return nil, fmt.Errorf("invalid log level") }
	l := &Logger{console: log.New(console, "", 0), consoleLevel: consoleLevel, fileLevel: fileLevel, RunID: runID, tool:tool}
	if !enabled || fileLevel == Off { return l, nil }
	dir := filepath.Join(root, "data", "logs", runID)
	if err := safepath.EnsureDir(dir); err != nil { return l, err }
	l.Path = filepath.Join(dir, fmt.Sprintf("%s.%d.log", tool, os.Getpid()))
	f, err := os.OpenFile(l.Path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil { return l, err }
	l.handle = f
	l.file = log.New(f, "", log.Lshortfile)
	return l, nil
}

// 改行や制御文字をエスケープして一行のログを出力する。
func (l *Logger) Log(level Level, format string, args ...any) {
	if level < Trace || level >= Off { return }
	msg := fmt.Sprintf(format, args...)
	msg = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 { return ' ' }
		return r
	}, msg)
	now := time.Now().In(time.FixedZone("JST", 9*3600)).Format(time.RFC3339Nano)
	line := fmt.Sprintf("%s [%s] tool=%s run=%s pid=%d %s", now, names[level], l.tool, l.RunID, os.Getpid(), msg)
	if level >= l.consoleLevel { _ = l.console.Output(2, line) }
	if l.file != nil && level >= l.fileLevel {
		if err := l.file.Output(2, line); err != nil { _ = l.console.Output(2, "ERROR: diagnostic log write failed") }
	}
}

func (l *Logger) Close() error {
	if l.handle == nil { return nil }
	return l.handle.Close()
}
