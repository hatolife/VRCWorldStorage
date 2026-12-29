package main

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"sync/atomic"
	"unicode/utf16"
	"unsafe"

	"github.com/hatolife/VRCWorldStorage/internal/vrchatapi"
	"golang.org/x/sys/windows"
)

// Only the broker owns these native controls. There is no browser, file,
// command-line argument or IPC field for any of the user's input.
var (
	authUser32     = windows.NewLazySystemDLL("user32.dll")
	showDialog     = authUser32.NewProc("DialogBoxIndirectParamW")
	finishDialog   = authUser32.NewProc("EndDialog")
	readControl    = authUser32.NewProc("GetDlgItemTextW")
	setControl     = authUser32.NewProc("SetDlgItemTextW")
	controlMessage = authUser32.NewProc("SendDlgItemMessageW")
	authPost       = authUser32.NewProc("PostMessageW")
	authForeground = authUser32.NewProc("SetForegroundWindow")
	authDPI        = authUser32.NewProc("SetThreadDpiAwarenessContext")
	authProc       = windows.NewCallback(dialogProc)
	activeDialog   atomic.Pointer[windowPrompt]
)

const (
	authOK          = 1
	authCancel      = 2
	accountEdit     = 101
	passwordEdit    = 102
	totpEdit        = 103
	validationLabel = 104
	userStatic      = 0x82
	userEdit        = 0x81
	userButton      = 0x80
	passwordStyle   = 0x0020
	tabStop         = 0x00010000
)

type windowPrompt struct {
	totp         bool
	user, secret string
	hwnd         atomic.Uintptr
	ready        func(uintptr)
	ctx          context.Context
}
type dialogTemplate []uint16

func (d *dialogTemplate) text(s string) {
	*d = append(*d, utf16.Encode([]rune(s))...)
	*d = append(*d, 0)
}
func (d *dialogTemplate) word32(n uint32) { *d = append(*d, uint16(n), uint16(n>>16)) }

// Standard DLGTEMPLATE in font-relative dialog units. The system provides
// keyboard navigation, password masking, IME and per-monitor text scaling.
func authTemplate(totp bool) dialogTemplate {
	d := make(dialogTemplate, 0, 900)
	d.word32(0x80000000 | 0x00c00000 | 0x00080000 | 0x80 | 0x40 | 0x800)
	d.word32(0)
	height := uint16(192)
	if totp {
		height = 152
	}
	d = append(d, 0, 0, 0, 292, height, 0, 0)
	d.text("VRCWorldStorage  |  VRChat ログイン")
	d = append(d, 10)
	d.text("Yu Gothic UI")
	add := func(kind, id, x, y, w, h uint16, style uint32, title string) {
		if len(d)%2 != 0 {
			d = append(d, 0)
		}
		d.word32(0x50000000 | style)
		if kind == userEdit {
			d.word32(0x200)
		} else {
			d.word32(0)
		}
		d = append(d, x, y, w, h, id, 0xffff, kind)
		d.text(title)
		d = append(d, 0)
		d[4]++
	}
	label := func(y, h uint16, text string) { add(userStatic, 0xffff, 14, y, 264, h, 0x80, text) }
	entry := func(id, y uint16) { add(userEdit, id, 14, y, 264, 18, tabStop|passwordStyle|0x80, "") }
	action := "ログイン"
	if totp {
		label(12, 14, "二段階認証")
		label(31, 22, "認証アプリに表示される6桁のコードを入力してください。")
		label(56, 12, "認証コード（入力は非表示）")
		entry(totpEdit, 70)
		action = "認証する"
	} else {
		label(10, 25, "利用条件を確認のうえ、ご本人のアカウントでログインしてください。入力内容はこの認証プロセス内だけで扱います。")
		label(42, 12, "ユーザー名またはメールアドレス（入力は非表示）")
		entry(accountEdit, 56)
		label(84, 12, "パスワード（入力は非表示）")
		entry(passwordEdit, 98)
		label(121, 12, "ログイン情報はディスクに保存しません。")
	}
	add(userStatic, validationLabel, 14, height-54, 264, 19, 0x80, "")
	add(userButton, authCancel, 121, height-30, 73, 19, tabStop, "キャンセル")
	add(userButton, authOK, 201, height-30, 77, 19, tabStop|1, action)
	return d
}

func setDialogText(hwnd, id uintptr, s string) {
	p, err := windows.UTF16PtrFromString(s)
	if err == nil {
		setControl.Call(hwnd, id, uintptr(unsafe.Pointer(p)))
		runtime.KeepAlive(p)
	}
}
func controlValue(hwnd, id uintptr) string {
	var buf [1025]uint16
	n, _, _ := readControl.Call(hwnd, id, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	s := string(utf16.Decode(buf[:n]))
	clear(buf[:])
	return s
}

func dialogProc(hwnd, msg, w, l uintptr) uintptr {
	p := activeDialog.Load()
	if p == nil {
		return 0
	}
	switch msg {
	case 0x110: // WM_INITDIALOG
		p.hwnd.Store(hwnd)
		if p.totp {
			controlMessage.Call(hwnd, totpEdit, 0xc5, 32, 0)
		} else {
			controlMessage.Call(hwnd, accountEdit, 0xc5, 1024, 0)
			controlMessage.Call(hwnd, passwordEdit, 0xc5, 1024, 0)
		}
		if p.ctx.Err() != nil {
			return dialogProc(hwnd, 0x111, authCancel, 0)
		}
		if p.ready != nil {
			p.ready(hwnd)
		} else {
			authForeground.Call(hwnd)
		}
		return 1
	case 0x111: // WM_COMMAND
		id := w & 0xffff
		if id != authOK && id != authCancel {
			return 0
		}
		if id == authOK {
			if p.totp {
				code := controlValue(hwnd, totpEdit)
				if !vrchatapi.ValidTOTP(code) {
					setDialogText(hwnd, validationLabel, "6桁の半角数字を入力してください。")
					return 1
				}
				p.secret = code
			} else {
				u, pw := controlValue(hwnd, accountEdit), controlValue(hwnd, passwordEdit)
				if strings.TrimSpace(u) == "" || pw == "" {
					setDialogText(hwnd, validationLabel, "ユーザー名とパスワードを両方入力してください。")
					return 1
				}
				p.user, p.secret = u, pw
			}
		}
		p.hwnd.Store(0)
		if p.totp {
			setDialogText(hwnd, totpEdit, "")
		} else {
			setDialogText(hwnd, accountEdit, "")
			setDialogText(hwnd, passwordEdit, "")
		}
		finishDialog.Call(hwnd, id)
		return 1
	case 0x10: // WM_CLOSE
		return dialogProc(hwnd, 0x111, authCancel, 0)
	}
	return 0
}

func (p *windowPrompt) ask(ctx context.Context) (bool, error) {
	if ctx.Err() != nil {
		return true, ctx.Err()
	}
	p.ctx = ctx
	if !activeDialog.CompareAndSwap(nil, p) {
		return false, fmt.Errorf("ログイン画面はすでに開いています。")
	}
	defer activeDialog.Store(nil)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if authDPI.Find() == nil {
		prev, _, _ := authDPI.Call(^uintptr(3))
		if prev != 0 {
			defer authDPI.Call(prev)
		}
	}
	stop := context.AfterFunc(ctx, func() {
		if hwnd := p.hwnd.Load(); hwnd != 0 {
			authPost.Call(hwnd, 0x10, 0, 0)
		}
	})
	defer stop()
	var instance windows.Handle
	if err := windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &instance); err != nil {
		return false, fmt.Errorf("認証画面の準備に失敗しました。")
	}
	dialog := authTemplate(p.totp)
	result, _, _ := showDialog.Call(uintptr(instance), uintptr(unsafe.Pointer(&dialog[0])), 0, authProc, 0)
	runtime.KeepAlive(dialog)
	p.hwnd.Store(0)
	if ctx.Err() != nil {
		p.user, p.secret = "", ""
		return true, ctx.Err()
	}
	if result == authCancel {
		return true, nil
	}
	if result != authOK {
		return false, fmt.Errorf("ログイン画面を開けませんでした。")
	}
	return false, nil
}
func loginWindow(ctx context.Context, s *vrchatapi.Session) (bool, error) {
	p := &windowPrompt{}
	if stopped, err := p.ask(ctx); stopped || err != nil {
		return stopped, err
	}
	err := s.Login(ctx, p.user, p.secret)
	p.user, p.secret = "", ""
	if err != nil {
		return false, err
	}
	if s.State() == vrchatapi.AuthTwoFactor {
		second := &windowPrompt{totp: true}
		if stopped, err := second.ask(ctx); stopped || err != nil {
			return stopped, err
		}
		err = s.Verify(ctx, "totp", second.secret)
		second.secret = ""
		if err != nil {
			return false, err
		}
	}
	if s.State() != vrchatapi.AuthAuthenticated {
		return false, fmt.Errorf("認証が完了しませんでした。")
	}
	return false, nil
}
