// VRCWorldStorage.exe hosts only the embedded desktop library. No HTTP server is started.
package main

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/hatolife/VRCWorldStorage/internal/app"
	"github.com/hatolife/VRCWorldStorage/internal/desktop"
	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
	"github.com/hatolife/VRCWorldStorage/internal/safepath"
	"github.com/hatolife/VRCWorldStorage/internal/thumbnails"
	"github.com/hatolife/VRCWorldStorage/internal/worldimage"
	"github.com/wailsapp/go-webview2/pkg/edge"
	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

//go:embed ui
var assets embed.FS

const origin = "https://vrcws.invalid/"
const title = "VRCWorldStorage"
const webHeaders = "Cache-Control: no-store\r\nX-Content-Type-Options: nosniff\r\nReferrer-Policy: no-referrer\r\nContent-Security-Policy: default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'none'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'\r\n"

type host struct {
	hwnd                uintptr
	web                 *edge.Chromium
	app                 *desktop.Service
	log                 *diagnostic.Logger
	root                string
	messages            chan string
	previews            map[string][]byte
	previewBytes        int
	busy                atomic.Int32
	smoke, ready, dirty bool
	dpi                 uint32
}

func main() {
	runtime.LockOSThread()
	smoke := len(os.Args) > 1 && os.Args[len(os.Args)-1] == "--smoke"
	if err := start(smoke); err != nil {
		if smoke {
			fmt.Fprintln(os.Stderr, err)
		} else {
			showError(err)
		}
		os.Exit(1)
	}
}
func start(smoke bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	c, args, err := app.Parse(os.Args[1:], exe)
	if err != nil {
		return fmt.Errorf("設定を読み取れません。data/config.json を確認してください。\n%w", err)
	}
	if (smoke && len(args) != 1) || (!smoke && len(args) != 0) {
		return fmt.Errorf("起動引数を確認してください。")
	}
	log, err := c.Logger("vrcws-gui", io.Discard)
	if log == nil {
		return fmt.Errorf("ログの初期化に失敗しました。%w", err)
	}
	defer log.Close()
	bin := filepath.Join(filepath.Dir(exe), "_app")
	if strings.EqualFold(filepath.Base(filepath.Dir(exe)), "_app") {
		bin = filepath.Dir(exe)
	}
	api, err := desktop.New(c, bin, log, smoke)
	if err != nil {
		return fmt.Errorf("保存先を開けません。書き込み権限とフォルダーの構成を確認してください。\n%w", err)
	}
	if _, err = webviewloader.GetAvailableCoreWebView2BrowserVersionString(""); err != nil {
		return fmt.Errorf("Microsoft Edge WebView2 ランタイムが必要です。Windows にインストールしてから再度起動してください。")
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	profile := fmt.Sprintf("%x", sha256.Sum256([]byte(strings.ToLower(c.Root))))[:16]
	if smoke {
		profile = "smoke"
	}
	wd := filepath.Join(cache, title, "WebView2", profile)
	if err = safepath.EnsureDir(wd); err != nil {
		return fmt.Errorf("画面のキャッシュを準備できません。%w", err)
	}
	h := &host{app: api, root: c.Root, log: log, smoke: smoke, messages: make(chan string, 64)}
	if err = h.createWindow(); err != nil {
		return err
	}
	h.web = edge.NewChromium()
	w := h.web
	w.DataPath = wd
	w.AdditionalBrowserArgs = []string{"--disable-background-networking", "--disable-features=msEdgeSidebarV2"}
	w.SetErrorCallback(func(err error) {
		log.Log(diagnostic.Error, "WebView2: %v", err)
		if !smoke {
			showError(fmt.Errorf("画面の表示に失敗しました。%w", err))
		}
	})
	w.SetGlobalPermission(edge.CoreWebView2PermissionStateDeny)
	w.WebResourceRequestedCallback = h.resource
	w.MessageCallback = h.message
	w.NavigationCompletedCallback = func(_ *edge.ICoreWebView2, _ *edge.ICoreWebView2NavigationCompletedEventArgs) {
		log.Log(diagnostic.Debug, "WebView2 navigation completed")
	}
	api.Open = func(target string) error {
		if smoke {
			return fmt.Errorf("起動試験中は外部画面を開きません。")
		}
		if err := windows.ShellExecute(windows.Handle(h.hwnd), nil, windows.StringToUTF16Ptr(target), nil, nil, windows.SW_SHOWNORMAL); err != nil {
			return fmt.Errorf("既定のアプリで開けませんでした。")
		}
		return nil
	}
	api.Progress = func(text string) { h.send(map[string]string{"progress": text}) }
	api.ImageProgress = func(p thumbnails.Progress) { h.send(map[string]thumbnails.Progress{"imageProgress": p}) }
	api.TagProgress = func(p desktop.TagProgress) { h.send(map[string]desktop.TagProgress{"tagProgress": p}) }
	w.Embed(h.hwnd)
	if smoke {
		w.Init("window.vrcwsSmoke=true")
	}
	w.AddWebResourceRequestedFilter("*", edge.COREWEBVIEW2_WEB_RESOURCE_CONTEXT_ALL)
	opts, err := w.GetSettings()
	if err != nil {
		return err
	}
	defer opts.Release()
	for _, set := range []func(bool) error{opts.PutAreDevToolsEnabled, opts.PutAreDefaultContextMenusEnabled, opts.PutIsStatusBarEnabled, opts.PutAreHostObjectsAllowed, opts.PutAreBrowserAcceleratorKeysEnabled} {
		if err = set(false); err != nil {
			return err
		}
	}
	_ = w.AllowExternalDrag(false)
	_ = w.PutIsGeneralAutofillEnabled(false)
	_ = w.PutIsPasswordAutosaveEnabled(false)
	w.SetBackgroundColour(15, 20, 30, 255)
	w.Resize()
	if err = w.Show(); err != nil {
		return err
	}
	w.Navigate(origin)
	if !smoke {
		showWindow.Call(h.hwnd, windows.SW_SHOWNORMAL)
	}
	log.Log(diagnostic.Info, "WebView2 started smoke=%t", smoke)
	if smoke {
		time.AfterFunc(75*time.Second, func() { postMessage.Call(h.hwnd, wmSmokeTimeout, 0, 0) })
	}
	if err = h.loop(); err != nil {
		return err
	}
	w.ShuttingDown()
	if smoke && !h.ready {
		return fmt.Errorf("画面の起動を確認できませんでした。")
	}
	log.Log(diagnostic.Info, "desktop exit ready=%t", h.ready)
	return nil
}

func (h *host) resource(req *edge.ICoreWebView2WebResourceRequest, args *edge.ICoreWebView2WebResourceRequestedEventArgs) {
	uri, err := req.GetUri()
	method, e := req.GetMethod()
	var data []byte
	var mime string
	if err == nil && e == nil && method == "GET" && strings.HasPrefix(uri, origin) {
		p := strings.TrimPrefix(uri, origin)
		if p == "" {
			p = "index.html"
		}
		switch p {
		case "index.html", "app.css", "app.js", "icons.js", "mark.svg":
			mime = map[string]string{"index.html": "text/html; charset=utf-8", "app.css": "text/css; charset=utf-8", "app.js": "text/javascript; charset=utf-8", "icons.js": "text/javascript; charset=utf-8", "mark.svg": "image/svg+xml"}[p]
			data, err = assets.ReadFile("ui/" + p)
		default:
			if strings.HasPrefix(p, "image/") {
				id, _, _ := strings.Cut(strings.TrimPrefix(p, "image/"), "?")
				data, err = h.preview(p, id)
				mime = "image/jpeg"
			}
		}
	}
	status, reason := 200, "OK"
	if err != nil || len(data) == 0 {
		status, reason, mime, data = 404, "Not Found", "text/plain", []byte("Not found")
	}
	h.log.Log(diagnostic.Trace, "resource type=%s code=%d size=%d", mime, status, len(data))
	// In go-webview2 v1.0.22 the constructor shadows its input stream.
	// Set the content explicitly or the rendered document is empty.
	r, err := h.web.Environment().CreateWebResourceResponse(nil, status, reason, fmt.Sprintf("Content-Type: %s\r\nContent-Length: %d\r\n%s", mime, len(data), webHeaders))
	if err != nil {
		h.log.Log(diagnostic.Error, "WebView2 response: %v", err)
		return
	}
	defer r.Release()
	if err = r.PutByteContent(data); err != nil {
		h.log.Log(diagnostic.Error, "WebView2 content: %v", err)
		return
	}
	if err = args.PutResponse(r); err != nil {
		h.log.Log(diagnostic.Error, "WebView2 headers: %v", err)
	}
}

// Filtering and sorting rebuild the card grid. Keep a bounded, in-memory copy
// of the encoded previews so redraws do not decode every original again.
// The renderer changes the key on F5. Only the window thread uses this map.
func (h *host) preview(key, id string) ([]byte, error) {
	if data := h.previews[key]; data != nil {
		return data, nil
	}
	data, err := worldimage.Preview(h.root, id)
	if err != nil {
		return nil, err
	}
	const limit = 16 << 20
	if h.previews == nil || h.previewBytes+len(data) > limit {
		h.previews = make(map[string][]byte)
		h.previewBytes = 0
	}
	if len(data) <= limit {
		h.previews[key] = data
		h.previewBytes += len(data)
	}
	return data, nil
}

func (h *host) message(msg string, _ *edge.ICoreWebView2, args *edge.ICoreWebView2WebMessageReceivedEventArgs) {
	src, err := args.GetSource()
	if err != nil || src != origin {
		h.log.Log(diagnostic.Warn, "ignored message outside UI origin")
		return
	}
	switch msg {
	case "theme-dark", "theme-light":
		h.setTheme(msg == "theme-dark")
		return
	case "image-ready":
		if h.smoke {
			h.log.Log(diagnostic.Info, "WebView2 local image decoded")
		}
		return
	case "ui-error":
		h.log.Log(diagnostic.Error, "UI rendering failed")
		if h.smoke {
			postMessage.Call(h.hwnd, wmSmokeTimeout, 0, 0)
		}
		return
	case "ready":
		h.ready = true
		h.log.Log(diagnostic.Info, "UI ready")
		if h.smoke {
			postMessage.Call(h.hwnd, wmClose, 0, 0)
		}
		return
	case "dirty", "clean":
		h.dirty = msg == "dirty"
		return
	}
	if h.busy.Load() > 4 {
		return
	}
	h.busy.Add(1)
	go func() {
		defer h.busy.Add(-1)
		response := h.app.Handle(context.Background(), msg)
		h.send(response)
	}()
}

// All WebView2 calls are dispatched back to the window's owning STA thread.
func (h *host) send(v any) {
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	h.messages <- string(data)
	postMessage.Call(h.hwnd, wmResult, 0, 0)
}

func (h *host) loop() error {
	var m message
	for {
		r, _, err := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) == -1 {
			return err
		}
		if r == 0 {
			return nil
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&m)))
		dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}
