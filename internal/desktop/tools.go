package desktop

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
	"github.com/hatolife/VRCWorldStorage/internal/safepath"
)

type toolRunner func(context.Context, string, []string, any) error

var counts = regexp.MustCompile(`(images|public thumbnail request) ([0-9]+/[0-9]+)`)

// No shell or arbitrary executable path is exposed to JavaScript.
func (s *Service) invoke(ctx context.Context, tool string, args []string, dest any) error {
	switch tool {
	case "prepare-local", "fetch-thumbnails", "auth-session":
	default:
		return fmt.Errorf("未対応のツールです。")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	target := filepath.Join(s.bin, "vrcws-"+tool+".exe")
	if err := safepath.Check(target); err != nil {
		return fmt.Errorf("同梱の _app フォルダーを確認してください。")
	}
	cmd := exec.Command(target, append([]string{"--root", s.root}, args...)...)
	cmd.Dir = s.root
	hideConsole(cmd)
	if s.logger != nil {
		cmd.Env = append(os.Environ(), "VRCWS_RUN_ID="+s.logger.RunID)
	}
	if tool == "auth-session" {
		cmd.Stdin = strings.NewReader("y\n")
	}
	var result bytes.Buffer
	cmd.Stdout = &result
	pipe, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	s.log(diagnostic.Info, "starting %s", tool)
	if err = cmd.Start(); err != nil {
		return err
	}
	scanner := bufio.NewScanner(pipe)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	for scanner.Scan() {
		line := scanner.Text()
		if m := counts.FindStringSubmatch(line); m != nil {
			s.progress("画像の処理　" + m[2])
		}
		if strings.Contains(line, "常駐認証プロセスに接続") {
			s.progress("必要に応じて別の認証ウィンドウでログインしてください")
		}
		if strings.Contains(line, "お気に入りグループと所属を取得") {
			s.progress("公式グループとワールド情報を取得しています")
		}
	}
	if scanner.Err() != nil {
		_ = pipe.Close()
	}
	err = cmd.Wait()
	s.log(diagnostic.Info, "finished %s ok=%t", tool, err == nil)
	if e := json.Unmarshal(result.Bytes(), dest); e != nil {
		return fmt.Errorf("ツールの結果を読み込めませんでした。")
	}
	return err
}
