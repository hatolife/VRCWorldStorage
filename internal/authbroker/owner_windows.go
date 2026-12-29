package authbroker

import (
	"context"
	"net"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// A desktop process owns a single top-level library window. Resolve it from
// Windows' pipe peer, never from a title, a foreground window or a UI message.
const LibraryWindowClass = "VRCWorldStorage.Library"

// Only this display preference crosses the window boundary. The property
// contains a small number, never a pointer or account data.
const (
	LibraryTheme = "VRCWorldStorage.DialogTheme"
	LightTheme   = 1
	DarkTheme    = 2
)

var (
	pipeClientPID = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetNamedPipeClientProcessId")
	ownerUser32   = windows.NewLazySystemDLL("user32.dll")
	findWindowEx  = ownerUser32.NewProc("FindWindowExW")
	className     = ownerUser32.NewProc("GetClassNameW")
)

type ownerKey struct{}

type WindowOwner struct {
	Handle uintptr
	PID    uint32
}

// DialogOwner is request-scoped. A resident broker can outlive the calling
// window and must never reuse its handle for a different desktop instance.
func DialogOwner(ctx context.Context) WindowOwner {
	owner, _ := ctx.Value(ownerKey{}).(WindowOwner)
	return owner
}

func (owner WindowOwner) Valid() bool {
	if owner.Handle == 0 || owner.PID == 0 {
		return false
	}
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(windows.HWND(owner.Handle), &pid); err != nil || pid != owner.PID {
		return false
	}
	var buf [64]uint16
	n, _, _ := className.Call(owner.Handle, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return n != 0 && windows.UTF16ToString(buf[:n]) == LibraryWindowClass
}

func libraryWindow(pid uint32) WindowOwner {
	if pid == 0 {
		return WindowOwner{}
	}
	name := windows.StringToUTF16Ptr(LibraryWindowClass)
	var previous uintptr
	for {
		hwnd, _, _ := findWindowEx.Call(0, previous, uintptr(unsafe.Pointer(name)), 0)
		if hwnd == 0 || hwnd == previous {
			return WindowOwner{}
		}
		owner := WindowOwner{Handle: hwnd, PID: pid}
		if owner.Valid() {
			return owner
		}
		previous = hwnd
	}
}

// Only the desktop's read helper may delegate a login to its immediate
// parent. Ordinary console tools have no owner, even if a GUI is open.
func sessionParent(pid uint32) uint32 {
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(process)
	buf := make([]uint16, 32768)
	size := uint32(len(buf))
	if err = windows.QueryFullProcessImageName(process, 0, &buf[0], &size); err != nil || !strings.EqualFold(filepath.Base(windows.UTF16ToString(buf[:size])), "vrcws-auth-session.exe") {
		return 0
	}
	var info windows.PROCESS_BASIC_INFORMATION
	if err = windows.NtQueryInformationProcess(process, windows.ProcessBasicInformation, unsafe.Pointer(&info), uint32(unsafe.Sizeof(info)), nil); err != nil || info.UniqueProcessId != uintptr(pid) {
		return 0
	}
	return uint32(info.InheritedFromUniqueProcessId)
}

func withWindowOwner(ctx context.Context, c net.Conn) context.Context {
	pipe, ok := c.(interface{ Fd() uintptr })
	if !ok {
		return ctx
	}
	var pid uint32
	okPID, _, _ := pipeClientPID.Call(pipe.Fd(), uintptr(unsafe.Pointer(&pid)))
	if okPID == 0 || pid == 0 {
		return ctx
	}
	owner := libraryWindow(pid)
	if owner.Handle == 0 {
		owner = libraryWindow(sessionParent(pid))
	}
	if owner.Handle == 0 {
		return ctx
	}
	return context.WithValue(ctx, ownerKey{}, owner)
}
