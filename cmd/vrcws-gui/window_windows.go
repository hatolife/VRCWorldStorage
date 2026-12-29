package main

import (
	"fmt"
	"runtime"
	"strings"
	"unsafe"

	"github.com/hatolife/VRCWorldStorage/internal/authbroker"
	"golang.org/x/sys/windows"
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	registerClass    = user32.NewProc("RegisterClassExW")
	createWindow     = user32.NewProc("CreateWindowExW")
	defaultProc      = user32.NewProc("DefWindowProcW")
	postQuit         = user32.NewProc("PostQuitMessage")
	destroyWindow    = user32.NewProc("DestroyWindow")
	showWindow       = user32.NewProc("ShowWindow")
	postMessage      = user32.NewProc("PostMessageW")
	getMessage       = user32.NewProc("GetMessageW")
	dispatchMessage  = user32.NewProc("DispatchMessageW")
	translateMessage = user32.NewProc("TranslateMessage")
)

const (
	wmClose        = 0x10
	wmResult       = 0x8001
	wmSmokeTimeout = 0x8002
	wmNativeModal  = 0x8003
)

type point struct{ X, Y int32 }
type rect struct{ Left, Top, Right, Bottom int32 }
type minMax struct{ Reserved, MaxSize, MaxPosition, MinTrack, MaxTrack point }
type message struct {
	Window  uintptr
	ID      uint32
	W, L    uintptr
	Time    uint32
	Point   point
	Private uint32
}
type windowClass struct {
	Size, Style              uint32
	Procedure                uintptr
	ClassExtra, WindowExtra  int32
	Instance                 windows.Handle
	Icon, Cursor, Background uintptr
	Menu, Name               *uint16
	SmallIcon                uintptr
}

func u16(s string) *uint16 { return windows.StringToUTF16Ptr(strings.ReplaceAll(s, "\x00", "�")) }
func showError(err error) {
	_, _ = windows.MessageBox(0, u16(err.Error()), u16(title), windows.MB_ICONERROR)
}
func (h *host) createWindow() error {
	// PER_MONITOR_AWARE_V2; fall back to the process default on older systems.
	awareness := user32.NewProc("SetProcessDpiAwarenessContext")
	if awareness.Find() == nil {
		awareness.Call(^uintptr(3))
	}
	h.dpi = 96
	dpi := user32.NewProc("GetDpiForSystem")
	if dpi.Find() == nil {
		if x, _, _ := dpi.Call(); x > 0 {
			h.dpi = uint32(x)
		}
	}
	var module windows.Handle
	if err := windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &module); err != nil {
		return err
	}
	wc := windowClass{Name: u16(authbroker.LibraryWindowClass), Instance: module, Procedure: windows.NewCallback(h.wndProc)}
	wc.Size = uint32(unsafe.Sizeof(wc))
	wc.Cursor, _, _ = user32.NewProc("LoadCursorW").Call(0, 32512)
	wc.Icon, _, _ = user32.NewProc("LoadIconW").Call(uintptr(module), 1)
	class, _, err := registerClass.Call(uintptr(unsafe.Pointer(&wc)))
	if class == 0 {
		return fmt.Errorf("ウィンドウを登録できません。%w", err)
	}
	var area rect
	user32.NewProc("SystemParametersInfoW").Call(0x30, 0, uintptr(unsafe.Pointer(&area)), 0)
	w, hgt := area.Right-area.Left, area.Bottom-area.Top
	if w <= 0 || hgt <= 0 {
		w = 1280
		hgt = 800
	}
	width, height := min(h.dip(1460), w*94/100), min(h.dip(960), hgt*93/100)
	x, y := area.Left+(w-width)/2, area.Top+(hgt-height)/2
	hwnd, _, err := createWindow.Call(0, class, uintptr(unsafe.Pointer(u16(title))), 0x00CF0000|0x02000000, uintptr(x), uintptr(y), uintptr(width), uintptr(height), 0, 0, uintptr(module), 0)
	runtime.KeepAlive(wc)
	if hwnd == 0 {
		return fmt.Errorf("ウィンドウを作成できません。%w", err)
	}
	h.hwnd = hwnd
	h.setTheme(true)
	return nil
}
func (h *host) setTheme(darkMode bool) {
	dark := int32(0)
	theme := uintptr(authbroker.LightTheme)
	if darkMode {
		dark = 1
		theme = authbroker.DarkTheme
	}
	user32.NewProc("SetPropW").Call(h.hwnd, uintptr(unsafe.Pointer(u16(authbroker.LibraryTheme))), theme)
	dwm := windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	if dwm.Find() == nil {
		dwm.Call(h.hwnd, 20, uintptr(unsafe.Pointer(&dark)), unsafe.Sizeof(dark))
	}
}
func (h *host) dip(n int32) int32 { return n * int32(h.dpi) / 96 }
func (h *host) wndProc(hwnd uintptr, msg uint32, w uintptr, l unsafe.Pointer) uintptr {
	switch msg {
	case 0x24: // WM_GETMINMAXINFO
		(*minMax)(l).MinTrack = point{h.dip(820), h.dip(560)}
		return 0
	case 0x02E0: // WM_DPICHANGED
		h.dpi = uint32(w & 0xffff)
		bounds := *(*rect)(l)
		user32.NewProc("SetWindowPos").Call(hwnd, 0, uintptr(bounds.Left), uintptr(bounds.Top), uintptr(bounds.Right-bounds.Left), uintptr(bounds.Bottom-bounds.Top), 0x14)
		return 0
	case 5: // WM_SIZE
		if h.web != nil && h.web.GetController() != nil {
			h.web.Resize()
		}
	case 7: // WM_SETFOCUS
		if h.web != nil && h.web.GetController() != nil {
			h.web.Focus()
		}
	case 3: // WM_MOVE
		if h.web != nil && h.web.GetController() != nil {
			_ = h.web.NotifyParentWindowPositionChanged()
		}
	case 0x0a: // WM_ENABLE
		// Do not call into WebView2 during a synchronous cross-process
		// window notification. Let the UI thread handle the change later.
		if h.ready {
			postMessage.Call(hwnd, wmNativeModal, w, 0)
		}
	case wmNativeModal:
		if h.ready && h.web != nil {
			if w == 0 {
				h.web.Eval("window.receiveDesktop({nativeModal:true})")
			} else {
				h.web.Eval("window.receiveDesktop({nativeModal:false})")
			}
		}
		return 0
	case wmResult:
		select {
		case result := <-h.messages:
			h.web.Eval("window.receiveDesktop(" + result + ")")
		default:
		}
		return 0
	case wmSmokeTimeout:
		destroyWindow.Call(hwnd)
		return 0
	case wmClose:
		if !h.smoke && h.busy.Load() != 0 {
			_, _ = windows.MessageBox(windows.HWND(hwnd), u16("処理が終わるまでお待ちください。"), u16(title), windows.MB_ICONINFORMATION)
			return 0
		}
		if h.dirty && !h.smoke {
			answer, _ := windows.MessageBox(windows.HWND(hwnd), u16("保存していない内容があります。破棄して終了しますか？"), u16(title), windows.MB_YESNO|windows.MB_DEFBUTTON2|windows.MB_ICONWARNING)
			if answer != 6 {
				return 0
			}
		}
		destroyWindow.Call(hwnd)
		return 0
	case 2:
		user32.NewProc("RemovePropW").Call(hwnd, uintptr(unsafe.Pointer(u16(authbroker.LibraryTheme))))
		postQuit.Call(0)
		return 0 // WM_DESTROY
	}
	r, _, _ := defaultProc.Call(hwnd, uintptr(msg), w, uintptr(l))
	return r
}
