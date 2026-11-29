package configui

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"strings"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/config"
	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
)

var page = template.Must(template.New("config").Parse(`<!doctype html>
<html lang="ja"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>VRCWorldStorage 設定</title><style>body{font:16px system-ui;max-width:750px;margin:32px auto;padding:0 16px}label{display:block;margin:12px 0}textarea{width:100%;font:14px monospace;min-height:240px}button{padding:8px 14px;margin:4px}</style>
<h1>VRCWorldStorage 設定</h1><p>作業ルート: {{.Root}}</p><p>ログレベルの既定値は info / trace、ファイルログは有効です。取得元 DB の初期値は現在のユーザーの標準配置です。空欄で保存すると標準配置に戻ります。DB の場所を変更している場合は実際の絶対パスを指定してください。</p>
<form method="post" action="save"><input type="hidden" name="token" value="{{.Token}}"><input type="hidden" name="revision" value="{{.Revision}}">
<label>コンソールログ <select name="consoleLevel">{{range .Levels}}<option value="{{.}}" {{if eq . $.ConsoleLevel}}selected{{end}}>{{.}}</option>{{end}}</select></label>
<label>ファイルログ <select name="fileLevel">{{range .Levels}}<option value="{{.}}" {{if eq . $.FileLevel}}selected{{end}}>{{.}}</option>{{end}}</select></label>
<label><input type="checkbox" name="fileEnabled" value="true" {{if .FileEnabled}}checked{{end}}> ファイルログを有効にする</label><label>VRCX DB の絶対パス <input type="text" name="vrcxPath" value="{{.VRCXPath}}" size="80"><small> 標準: %APPDATA%\VRCX\VRCX.sqlite3</small></label>
<label>VRCX-0 DB の絶対パス <input type="text" name="vrcx0Path" value="{{.VRCX0Path}}" size="80"><small> 標準: %APPDATA%\VRCX-0\VRCX-0.sqlite3</small></label><button>保存</button></form>
<details><summary>現在の設定 JSON</summary><pre>{{.JSON}}</pre></details>
<form method="post" action="reset"><input type="hidden" name="token" value="{{.Token}}"><input type="hidden" name="revision" value="{{.Revision}}"><button>既定値に戻して保存</button></form>
<p><a href="./">再読み込み</a></p><form method="post" action="stop"><input type="hidden" name="token" value="{{.Token}}"><button>終了</button></form></html>`))

type UI struct {
	Root string
	Token string
	Host string
	Stop func()
	Log *diagnostic.Logger
}

// ループバック上で短時間だけ設定 UI を提供する。
func Serve(ctx context.Context, root string, log *diagnostic.Logger, output io.Writer) error {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil { return err }
	defer listener.Close()
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil { return err }
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	u := &UI{Root: root, Token: hex.EncodeToString(b[:]), Host: listener.Addr().String(), Stop: cancel, Log: log}
	server := &http.Server{Handler: u, ReadHeaderTimeout: 5*time.Second, ReadTimeout: 10*time.Second, WriteTimeout: 10*time.Second, IdleTimeout: 15*time.Second}
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			shutdown, stop := context.WithTimeout(context.Background(), 3*time.Second)
			defer stop()
			_ = server.Shutdown(shutdown)
		case <-done:
		}
	}()
	defer close(done)
	address := "http://"+u.Host+"/"+u.Token+"/"
	fmt.Fprintln(output, address)
	log.Log(diagnostic.Info, "configuration UI listening on loopback; open URL printed to stdout")
	err = server.Serve(listener)
	if err == http.ErrServerClosed { return nil }
	return err
}

func (u *UI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	// no-referrer は HTML フォームの POST で Origin を null にするため使用しない。
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
	if r.Host != u.Host { http.Error(w, "invalid host", 403); return }
	base := "/"+u.Token+"/"
	if r.Method == "GET" && r.URL.Path == base {
		s, err := config.Load(u.Root)
		if err != nil { http.Error(w, "invalid configuration; edit file manually", 409); return }
		b,err:=json.MarshalIndent(s.Config,"","\t")
		if err!=nil{http.Error(w,"encoding failed",500);return}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = page.Execute(w, map[string]any{"Root":u.Root,"Token":u.Token,"Revision":s.Revision,"Levels":[]string{"trace","debug","info","warn","error","off"},"ConsoleLevel":strings.ToLower(s.Config.Log.ConsoleLevel),"FileLevel":strings.ToLower(s.Config.Log.FileLevel),"FileEnabled":s.Config.Log.FileEnabled,"VRCXPath":s.Config.Import.VRCXPath,"VRCX0Path":s.Config.Import.VRCX0Path,"JSON":string(b)})
		return
	}
	if r.Method != "POST" { http.NotFound(w,r); return }
	// 同一オリジンだけを許可し、null・欠落・外部オリジンを拒否する。
	origins := r.Header.Values("Origin")
	if len(origins) != 1 || origins[0] != "http://"+u.Host {
		if u.Log != nil { u.Log.Log(diagnostic.Warn,"configuration UI POST rejected: origin mismatch") }
		http.Error(w,"invalid origin",403)
		return
	}
	r.Body = http.MaxBytesReader(w,r.Body,64*1024)
	if err := r.ParseForm(); err != nil || r.PostForm.Get("token") != u.Token { http.Error(w,"invalid form",403); return }
	switch r.URL.Path {
	case base+"stop":
		fmt.Fprintln(w,"Stopped")
		u.Stop()
		return
	case base+"save",base+"reset":
		c := config.Default()
		if r.URL.Path == base+"save" {
			c.Log.ConsoleLevel = r.PostForm.Get("consoleLevel")
			c.Log.FileLevel = r.PostForm.Get("fileLevel")
			if v:=r.PostForm.Get("fileEnabled");v!=""&&v!="true"{http.Error(w,"invalid checkbox",400);return}
			c.Log.FileEnabled = r.PostForm.Get("fileEnabled") == "true"
			c.Import.VRCXPath=r.PostForm.Get("vrcxPath")
			c.Import.VRCX0Path=r.PostForm.Get("vrcx0Path")
			if err := config.Validate(c); err != nil { http.Error(w,"invalid configuration",400); return }
		}
		if err := config.Save(u.Root,c,r.PostForm.Get("revision")); err != nil { http.Error(w,"save failed; reload configuration",409); return }
		if u.Log != nil { u.Log.Log(diagnostic.Info,"configuration saved via UI") }
		http.Redirect(w,r,base,http.StatusSeeOther)
	default:
		http.NotFound(w,r)
	}
}
