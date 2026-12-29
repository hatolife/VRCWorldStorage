package main

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"sync/atomic"
	"unicode/utf16"
	"unsafe"

	"github.com/hatolife/VRCWorldStorage/internal/authbroker"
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
	owner        authbroker.WindowOwner
	theme        *dialogPalette
	invalid      bool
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
func authTemplate(totp, owned, themed bool) dialogTemplate {
	d := make(dialogTemplate, 0, 900)
	d.word32(0x80000000 | 0x00c00000 | 0x00080000 | 0x80 | 0x40 | 0x800)
	d.word32(0)
	height := uint16(160)
	if totp {
		height = 121
	}
	d = append(d, 0, 0, 0, 272, height, 0, 0)
	title := "VRChat にログイン"
	if totp {
		title = "VRChat の二段階認証"
	}
	if !owned {
		title = "VRCWorldStorage  |  " + title
	}
	d.text(title)
	d = append(d, 10)
	d.text("Yu Gothic UI")
	add := func(kind, id, x, y, w, h uint16, style uint32, title string) {
		if len(d)%2 != 0 {
			d = append(d, 0)
		}
		d.word32(0x50000000 | style)
		if kind == userEdit && !themed {
			d.word32(0x200)
		} else {
			d.word32(0)
		}
		d = append(d, x, y, w, h, id, 0xffff, kind)
		d.text(title)
		d = append(d, 0)
		d[4]++
	}
	const width = 244
	label := func(id, y, h uint16, text string) { add(userStatic, id, 14, y, width, h, 0x80, text) }
	entry := func(id, y uint16) {
		if !themed {
			add(userEdit, id, 14, y, width, 18, tabStop|passwordStyle|0x80, "")
			return
		}
		// The frame behind each native edit is not a second input control.
		add(userEdit, id, 20, y+4, width-12, 11, tabStop|passwordStyle|0x80, "")
		add(userStatic, id+frameOffset, 14, y, width, 19, 0x0400010d, "") // CLIPSIBLINGS, NOTIFY, OWNERDRAW
	}
	action := "ログイン"
	note := "ログイン情報はディスクに保存しません。"
	if totp {
		label(introLabel, 10, 18, "認証アプリに表示される6桁のコードを入力してください。")
		label(0xffff, 29, 12, "認証コード（入力は非表示）")
		entry(totpEdit, 43)
		action = "認証する"
		note = ""
	} else {
		label(introLabel, 10, 18, "利用条件を確認のうえ、ご本人のアカウントをお使いください。")
		label(0xffff, 29, 12, "ユーザー名またはメールアドレス（入力は非表示）")
		entry(accountEdit, 43)
		label(0xffff, 68, 12, "パスワード（入力は非表示）")
		entry(passwordEdit, 82)
	}
	label(validationLabel, height-52, 18, note)
	var cancelStyle, okStyle uint32 = 0, 1
	if themed {
		cancelStyle, okStyle = 0xb, 0xb // BS_OWNERDRAW
	}
	add(userButton, authCancel, 120, height-30, 65, 19, tabStop|cancelStyle, "キャンセル")
	add(userButton, authOK, 192, height-30, 66, 19, tabStop|okStyle, action)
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

func focusEntry(hwnd, id uintptr) {
	edit, _, _ := getItem.Call(hwnd, id)
	if edit != 0 {
		sendControl.Call(hwnd, 0x28, edit, 1) // WM_NEXTDLGCTL
	}
}

func dialogProc(hwnd, msg, w uintptr, l unsafe.Pointer) uintptr {
	p := activeDialog.Load()
	if p == nil {
		return 0
	}
	switch msg {
	case 0x133, 0x136, 0x138: // WM_CTLCOLOREDIT, WM_CTLCOLORDLG, WM_CTLCOLORSTATIC
		if p.theme != nil {
			return p.colors(msg, w, uintptr(l))
		}
	case 0x2b: // WM_DRAWITEM
		if p.theme != nil {
			return p.draw(hwnd, (*drawItem)(l))
		}
	case 0x110: // WM_INITDIALOG
		p.hwnd.Store(hwnd)
		p.theme.caption(hwnd)
		if p.totp {
			controlMessage.Call(hwnd, totpEdit, 0xc5, 32, 0)
		} else {
			controlMessage.Call(hwnd, accountEdit, 0xc5, 1024, 0)
			controlMessage.Call(hwnd, passwordEdit, 0xc5, 1024, 0)
		}
		if p.ctx.Err() != nil {
			return dialogProc(hwnd, 0x111, authCancel, nil)
		}
		centerOnOwner(hwnd, p.owner.Handle)
		if p.ready != nil {
			p.ready(hwnd)
		} else if p.owner.Handle == 0 || uintptr(windows.GetForegroundWindow()) == p.owner.Handle {
			authForeground.Call(hwnd)
		}
		return 1
	case 0x111: // WM_COMMAND
		if p.hwnd.Load() != hwnd {
			return 0
		}
		id := w & 0xffff
		if p.theme != nil && p.fieldEvent(hwnd, id, w>>16) {
			return 1
		}
		if id != authOK && id != authCancel {
			return 0
		}
		if id == authOK {
			if p.totp {
				code := controlValue(hwnd, totpEdit)
				if !vrchatapi.ValidTOTP(code) {
					p.invalid = true
					setDialogText(hwnd, validationLabel, "6桁の半角数字を入力してください。")
					focusEntry(hwnd, totpEdit)
					return 1
				}
				p.secret = code
			} else {
				u, pw := controlValue(hwnd, accountEdit), controlValue(hwnd, passwordEdit)
				if strings.TrimSpace(u) == "" || pw == "" {
					p.invalid = true
					setDialogText(hwnd, validationLabel, "ユーザー名とパスワードを両方入力してください。")
					if strings.TrimSpace(u) == "" {
						focusEntry(hwnd, accountEdit)
					} else {
						focusEntry(hwnd, passwordEdit)
					}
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
		return dialogProc(hwnd, 0x111, authCancel, nil)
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
	// Revalidate after the network wait, including between password and TOTP.
	// A stale window must never turn into another application's modal owner.
	owner := p.owner.Handle
	if owner != 0 && !p.owner.Valid() {
		return true, fmt.Errorf("ログイン元の画面が閉じられました。")
	}
	p.theme = dialogTheme(owner)
	p.invalid = false
	dialog := authTemplate(p.totp, owner != 0, p.theme != nil)
	result, _, _ := showDialog.Call(uintptr(instance), uintptr(unsafe.Pointer(&dialog[0])), owner, authProc, 0)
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
	owner := authbroker.DialogOwner(ctx)
	p := &windowPrompt{owner: owner}
	if stopped, err := p.ask(ctx); stopped || err != nil {
		return stopped, err
	}
	err := s.Login(ctx, p.user, p.secret)
	p.user, p.secret = "", ""
	if err != nil {
		return false, err
	}
	if s.State() == vrchatapi.AuthTwoFactor {
		second := &windowPrompt{owner: owner, totp: true}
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
