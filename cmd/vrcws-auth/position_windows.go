package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	dialogRect        = authUser32.NewProc("GetWindowRect")
	dialogPosition    = authUser32.NewProc("SetWindowPos")
	dialogMonitor     = authUser32.NewProc("MonitorFromWindow")
	dialogMonitorInfo = authUser32.NewProc("GetMonitorInfoW")
	dialogMinimized   = authUser32.NewProc("IsIconic")
)

type monitorInfo struct {
	Size          uint32
	Monitor, Work windows.Rect
	Flags         uint32
}

// The monitor containing the owner can have negative coordinates or a
// taskbar along any edge. Keep the title and controls in its working area.
func centeredPosition(owner, box, work windows.Rect) (int32, int32) {
	axis := func(start, end, size, lo, hi int32) int32 {
		return max(lo, min(start+(end-start-size)/2, hi-size))
	}
	return axis(owner.Left, owner.Right, box.Right-box.Left, work.Left, work.Right),
		axis(owner.Top, owner.Bottom, box.Bottom-box.Top, work.Top, work.Bottom)
}

func centerOnOwner(hwnd, owner uintptr) {
	if owner == 0 {
		return
	}
	if minimized, _, _ := dialogMinimized.Call(owner); minimized != 0 {
		return
	}
	var parent, box windows.Rect
	if ok, _, _ := dialogRect.Call(owner, uintptr(unsafe.Pointer(&parent))); ok == 0 {
		return
	}
	if ok, _, _ := dialogRect.Call(hwnd, uintptr(unsafe.Pointer(&box))); ok == 0 {
		return
	}
	monitor, _, _ := dialogMonitor.Call(owner, 2) // MONITOR_DEFAULTTONEAREST
	var info monitorInfo
	info.Size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := dialogMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return
	}
	x, y := centeredPosition(parent, box, info.Work)
	// Preserve native sizing, focus and ownership. Never make the popup topmost.
	const flags = 0x1 | 0x4 | 0x10 | 0x200 // NOSIZE | NOZORDER | NOACTIVATE | NOOWNERZORDER
	dialogPosition.Call(hwnd, 0, uintptr(x), uintptr(y), 0, 0, flags)
}
