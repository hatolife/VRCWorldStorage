package main

import (
	"runtime"
	"unsafe"

	"github.com/hatolife/VRCWorldStorage/internal/authbroker"
	"golang.org/x/sys/windows"
)

var (
	authGDI         = windows.NewLazySystemDLL("gdi32.dll")
	stockObject     = authGDI.NewProc("GetStockObject")
	selectObject    = authGDI.NewProc("SelectObject")
	brushColor      = authGDI.NewProc("SetDCBrushColor")
	penColor        = authGDI.NewProc("SetDCPenColor")
	textColor       = authGDI.NewProc("SetTextColor")
	backgroundColor = authGDI.NewProc("SetBkColor")
	saveDC          = authGDI.NewProc("SaveDC")
	restoreDC       = authGDI.NewProc("RestoreDC")
	roundRect       = authGDI.NewProc("RoundRect")
	fillRect        = authUser32.NewProc("FillRect")
	drawText        = authUser32.NewProc("DrawTextW")
	sendControl     = authUser32.NewProc("SendMessageW")
	getItem         = authUser32.NewProc("GetDlgItem")
	getControlID    = authUser32.NewProc("GetDlgCtrlID")
	getFocus        = authUser32.NewProc("GetFocus")

	invalidate = authUser32.NewProc("InvalidateRect")
)

const (
	frameOffset = 200
	introLabel  = 105
)

// Use native masked edit controls and their standard accessibility and IME
// behavior. Only the surrounding frames and buttons are custom painted.
type dialogPalette struct {
	dark                                                       bool
	panel, field, border, text, subtle, accent, onAccent, warn uintptr
}

var darkDialog = dialogPalette{true, 0x1b2231, 0x10141e, 0x445168, 0xedf2fa, 0xc2ccda, 0x65e5cc, 0x092923, 0xffadac}
var lightDialog = dialogPalette{false, 0xffffff, 0xf4f6f9, 0xcbd5e2, 0x192638, 0x38485c, 0x007968, 0xffffff, 0xb82431}

func systemContrast() bool {
	var hc struct {
		Size, Flags uint32
		Scheme      *uint16
	}
	hc.Size = uint32(unsafe.Sizeof(hc))
	ok, _, _ := authUser32.NewProc("SystemParametersInfoW").Call(0x42, uintptr(hc.Size), uintptr(unsafe.Pointer(&hc)), 0)
	return ok == 0 || hc.Flags&1 != 0
}

func dialogTheme(owner uintptr) *dialogPalette {
	// Respect Windows high contrast and fall back to the standard controls.
	if owner == 0 || systemContrast() {
		return nil
	}
	key := windows.StringToUTF16Ptr(authbroker.LibraryTheme)
	value, _, _ := authUser32.NewProc("GetPropW").Call(owner, uintptr(unsafe.Pointer(key)))
	switch value {
	case authbroker.DarkTheme:
		return &darkDialog
	case authbroker.LightTheme:
		return &lightDialog
	}
	return nil
}

func (p *dialogPalette) caption(hwnd uintptr) {
	if p == nil {
		return
	}
	proc := windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	if proc.Find() != nil {
		return
	}
	var dark int32
	if p.dark {
		dark = 1
	}
	proc.Call(hwnd, 20, uintptr(unsafe.Pointer(&dark)), unsafe.Sizeof(dark))
}

func colorRef(rgb uintptr) uintptr { return (rgb&0xff)<<16 | rgb&0xff00 | rgb>>16 }
func (p *windowPrompt) colors(msg, dc, control uintptr) uintptr {
	bg, fg := p.theme.panel, p.theme.text
	if msg == 0x133 { // WM_CTLCOLOREDIT
		bg = p.theme.field
	}
	if msg == 0x138 {
		id, _, _ := getControlID.Call(control)
		if id == introLabel || id == validationLabel {
			fg = p.theme.subtle
		}
		if id == validationLabel && p.invalid {
			fg = p.theme.warn
		}
	}
	textColor.Call(dc, colorRef(fg))
	backgroundColor.Call(dc, colorRef(bg))
	brushColor.Call(dc, colorRef(bg))
	brush, _, _ := stockObject.Call(18) // DC_BRUSH
	return brush
}

type drawItem struct {
	Kind, ID, Index, Action, State uint32
	Control, DC                    uintptr
	Rect                           windows.Rect
	Data                           uintptr
}

func (p *windowPrompt) draw(hwnd uintptr, item *drawItem) uintptr {
	if item == nil {
		return 0
	}
	id, dc := uintptr(item.ID), item.DC
	palette := p.theme
	edge, fill, fg := palette.border, palette.panel, palette.text
	frame := id >= frameOffset+accountEdit && id <= frameOffset+totpEdit
	if frame {
		fill = palette.field
		edit, _, _ := getItem.Call(hwnd, id-frameOffset)
		focused, _, _ := getFocus.Call()
		if edit == focused {
			edge = palette.accent
		}
	} else if id == authOK {
		fill, edge, fg = palette.accent, palette.accent, palette.onAccent
	} else if id != authCancel {
		return 0
	}
	saved, _, _ := saveDC.Call(dc)
	if saved == 0 {
		return 0
	}
	defer restoreDC.Call(dc, saved)
	brush, _, _ := stockObject.Call(18)
	pen, _, _ := stockObject.Call(19)
	selectObject.Call(dc, brush)
	selectObject.Call(dc, pen)
	// Owner-drawn buttons otherwise leave square system-colored corners.
	brushColor.Call(dc, colorRef(palette.panel))
	fillRect.Call(dc, uintptr(unsafe.Pointer(&item.Rect)), brush)
	brushColor.Call(dc, colorRef(fill))
	penColor.Call(dc, colorRef(edge))
	r := item.Rect
	radius := uintptr(max(6, (r.Bottom-r.Top)/3))
	roundRect.Call(dc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right), uintptr(r.Bottom), radius, radius)
	if frame {
		return 1
	}
	font, _, _ := sendControl.Call(item.Control, 0x31, 0, 0) // WM_GETFONT
	if font != 0 {
		selectObject.Call(dc, font)
	}
	textColor.Call(dc, colorRef(fg))
	backgroundColor.Call(dc, colorRef(fill))
	if item.State&1 != 0 { // ODS_SELECTED
		r.Top += 2
	}
	text := windows.StringToUTF16Ptr(controlValue(hwnd, id))
	drawText.Call(dc, uintptr(unsafe.Pointer(text)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x25) // center, vcenter, single line
	runtime.KeepAlive(text)
	if item.State&0x10 != 0 { // ODS_FOCUS
		r.Left += 4
		r.Right -= 4
		r.Top += 4
		r.Bottom -= 4
		authUser32.NewProc("DrawFocusRect").Call(dc, uintptr(unsafe.Pointer(&r)))
	}
	return 1
}

func (p *windowPrompt) fieldEvent(hwnd, id, code uintptr) bool {
	if id >= accountEdit && id <= totpEdit && (code == 0x100 || code == 0x200) { // EN_SETFOCUS / EN_KILLFOCUS
		frame, _, _ := getItem.Call(hwnd, id+frameOffset)
		if frame != 0 {
			invalidate.Call(frame, 0, 0)
		}
		return true
	}
	if id >= frameOffset+accountEdit && id <= frameOffset+totpEdit && code == 0 {
		focusEntry(hwnd, id-frameOffset)
		return true
	}
	return false
}
