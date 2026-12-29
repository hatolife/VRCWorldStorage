package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/Microsoft/go-winio"
	"github.com/hatolife/VRCWorldStorage/internal/authbroker"
	"github.com/hatolife/VRCWorldStorage/internal/vrchatapi"
	"golang.org/x/sys/windows"
)

func TestCenterOnWorkArea(t *testing.T) {
	for _, tc := range []struct {
		owner, work windows.Rect
		x, y        int32
	}{
		{windows.Rect{Left: 120, Top: 60, Right: 1120, Bottom: 860}, windows.Rect{Right: 1920, Bottom: 1040}, 420, 310},
		{windows.Rect{Left: -1780, Top: -160, Right: -780, Bottom: 640}, windows.Rect{Left: -1920, Top: -300, Right: 0, Bottom: 740}, -1480, 90},
		{windows.Rect{Left: -500, Top: 870, Right: 350, Bottom: 1470}, windows.Rect{Left: 50, Right: 1920, Bottom: 1040}, 50, 740},
		{windows.Rect{Left: 1600, Top: -800, Right: 2400, Bottom: 300}, windows.Rect{Top: 40, Right: 1920, Bottom: 1080}, 1520, 40},
		{windows.Rect{Right: 200, Bottom: 100}, windows.Rect{Left: 10, Top: 15, Right: 210, Bottom: 115}, 10, 15},
	} {
		if x, y := centeredPosition(tc.owner, windows.Rect{Right: 400, Bottom: 300}, tc.work); x != tc.x || y != tc.y {
			t.Fatalf("got (%d,%d), want (%d,%d)", x, y, tc.x, tc.y)
		}
	}
}

// Use a fresh pipe and a second process. No credentials, production pipe,
// visible windows or HTTP calls are involved. The hidden library is in
// another process and has a real message pump for native modal ownership.
const ownerTestEnv = "VRCWS_TEST_OWNER_PIPE"
const testPipePrefix = `\\.\pipe\VRCWorldStorage.OwnerTest.`

func TestOwnedNativeLogin(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	name := fmt.Sprintf("%s%d-%d", testPipePrefix, os.Getpid(), time.Now().UnixNano())
	l, err := winio.ListenPipe(name, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	helper := filepath.Join(t.TempDir(), "vrcws-auth-session.exe")
	contents, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(helper, contents, 0700); err != nil {
		t.Fatal(err)
	}
	session := vrchatapi.NewSession()
	defer session.Close()
	owners := make(chan authbroker.WindowOwner, 3)
	server := authbroker.Server{Backend: authbroker.SessionBackend{Session: session}, Build: "test", EnsureWindow: func(ctx context.Context) (bool, bool, error) {
		o := authbroker.DialogOwner(ctx)
		owners <- o
		if o.Handle == 0 {
			return true, false, nil
		}
		want := &darkDialog
		if len(owners) == 2 {
			want = &lightDialog
		}
		if systemContrast() {
			want = nil
		}
		err := checkModal(ctx, o, want)
		if err != nil {
			t.Errorf("native modal: %v", err)
		}
		return true, false, err
	}}
	done := make(chan error, 1)
	go func() { done <- server.Serve(ctx, l) }()
	peer := ownerPeer(ctx, exe, name, helper)
	output, err := peer.CombinedOutput()
	if err != nil {
		t.Fatalf("owner peer: %v %s", err, output)
	}
	cancel()
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	if len(owners) != 3 {
		t.Fatalf("missing prompt: %d", len(owners))
	}
	direct, child, unrelated := <-owners, <-owners, <-owners
	if direct.PID != uint32(peer.Process.Pid) || direct.Handle == 0 || direct != child || unrelated.Handle != 0 {
		t.Fatal("dialog did not follow its own caller", direct, child, unrelated)
	}
	if direct.Valid() {
		t.Fatal("retained closed owner")
	}
	stale := &windowPrompt{owner: direct, ready: func(hwnd uintptr) { dialogProc(hwnd, 0x10, 0, nil) }}
	if _, err = stale.ask(context.Background()); err == nil {
		t.Fatal("accepted stale owner")
	}
}

type testMessage struct {
	Window  uintptr
	ID      uint32
	W, L    uintptr
	Time    uint32
	X, Y    int32
	Private uint32
}

// Exercise the native dialog manager, not a synthetic WM_COMMAND. This
// catches changes in default-button and tab behavior in the themed layout.
func dialogKey(hwnd, field, key uintptr) bool {
	edit, _, _ := getItem.Call(hwnd, field)
	focusEntry(hwnd, field)
	msg := testMessage{Window: edit, ID: 0x100, W: key, L: 1}
	ok, _, _ := authUser32.NewProc("IsDialogMessageW").Call(hwnd, uintptr(unsafe.Pointer(&msg)))
	return ok != 0
}

func checkModal(ctx context.Context, o authbroker.WindowOwner, want *dialogPalette) error {
	enabled := func() bool { v, _, _ := authUser32.NewProc("IsWindowEnabled").Call(o.Handle); return v != 0 }
	if !o.Valid() || !enabled() {
		return fmt.Errorf("inactive owner")
	}
	for _, mode := range []string{"account", "totp", "escape", "close"} {
		p := &windowPrompt{owner: o, totp: mode == "totp"}
		var verified bool
		p.ready = func(hwnd uintptr) {
			parent, _, _ := authUser32.NewProc("GetWindow").Call(hwnd, 4) // GW_OWNER
			ex, _, _ := authUser32.NewProc("GetWindowLongW").Call(hwnd, ^uintptr(19))
			var outer, inner windows.Rect
			dialogRect.Call(parent, uintptr(unsafe.Pointer(&outer)))
			dialogRect.Call(hwnd, uintptr(unsafe.Pointer(&inner)))
			mon, _, _ := dialogMonitor.Call(parent, 2)
			var info monitorInfo
			info.Size = uint32(unsafe.Sizeof(info))
			dialogMonitorInfo.Call(mon, uintptr(unsafe.Pointer(&info)))
			x, y := centeredPosition(outer, inner, info.Work)
			verified = p.theme == want && parent == o.Handle && !enabled() && ex&(0x40000|0x8) == 0 && inner.Left == x && inner.Top == y
			// Complete the synthetic controls before Windows displays the dialog.
			if mode == "close" {
				dialogProc(hwnd, 0x10, 0, nil)
				return
			}
			defer func() {
				if p.hwnd.Load() != 0 {
					verified = false
					dialogProc(hwnd, 0x10, 0, nil)
				}
			}()
			if mode == "escape" {
				verified = dialogKey(hwnd, accountEdit, 27) && verified
				return
			}
			if p.totp {
				setDialogText(hwnd, totpEdit, "012345")
				controlMessage.Call(hwnd, authOK, 0xf5, 0, 0) // BM_CLICK
			} else {
				setDialogText(hwnd, accountEdit, "synthetic")
				setDialogText(hwnd, passwordEdit, "test")
				if !dialogKey(hwnd, accountEdit, 9) {
					verified = false
				}
				target, _, _ := getItem.Call(hwnd, passwordEdit)
				focused, _, _ := getFocus.Call()
				verified = dialogKey(hwnd, passwordEdit, 13) && verified && target == focused
			}
		}
		cancelled, err := p.ask(ctx)
		if err != nil || !verified || !enabled() || cancelled != (mode == "close" || mode == "escape") {
			return fmt.Errorf("%s modal state verified=%t enabled=%t cancel=%t: %v", mode, verified, enabled(), cancelled, err)
		}
	}
	return nil
}

func ownerPeer(ctx context.Context, exe, pipe, helper string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestOwnerPeerProcess$")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.Env = append(os.Environ(), ownerTestEnv+"="+pipe, "VRCWS_TEST_SESSION_EXE="+helper)
	return cmd
}

func testDialogRequest(ctx context.Context, name string) error {
	conn, err := winio.DialPipeContext(ctx, name)
	if err != nil {
		return err
	}
	c, err := authbroker.NewClient(ctx, conn, "test-owner")
	if err != nil {
		return err
	}
	defer c.Close()
	if !c.Info.SupportsOwnedWindow() {
		return fmt.Errorf("missing capability")
	}
	c.PreferWindow()
	_, err = c.Ensure(ctx)
	return err
}

func TestOwnerPeerProcess(t *testing.T) {
	name := os.Getenv(ownerTestEnv)
	if !strings.HasPrefix(name, testPipePrefix) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	helper := os.Getenv("VRCWS_TEST_SESSION_EXE")
	if helper == "" {
		if err := testDialogRequest(ctx, name); err != nil {
			t.Fatal(err)
		}
		return
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	type windowClass struct {
		Size, Style              uint32
		Proc                     uintptr
		ClassExtra, WindowExtra  int32
		Instance                 windows.Handle
		Icon, Cursor, Background uintptr
		Menu, Name               *uint16
		SmallIcon                uintptr
	}
	var instance windows.Handle
	if err := windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &instance); err != nil {
		t.Fatal(err)
	}
	class := windowClass{Proc: authUser32.NewProc("DefWindowProcW").Addr(), Instance: instance, Name: windows.StringToUTF16Ptr(authbroker.LibraryWindowClass)}
	class.Size = uint32(unsafe.Sizeof(class))
	atom, _, err := authUser32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&class)))
	if atom == 0 {
		t.Fatal(err)
	}
	hwnd, _, err := authUser32.NewProc("CreateWindowExW").Call(0, atom, 0, 0x00cf0000, 50, 45, 790, 570, 0, 0, uintptr(instance), 0)
	if hwnd == 0 {
		t.Fatal(err)
	}
	defer authUser32.NewProc("DestroyWindow").Call(hwnd)
	key := windows.StringToUTF16Ptr(authbroker.LibraryTheme)
	setTheme := func(theme uintptr) error {
		ok, _, err := authUser32.NewProc("SetPropW").Call(hwnd, uintptr(unsafe.Pointer(key)), theme)
		if ok == 0 {
			return err
		}
		return nil
	}
	if err := setTheme(authbroker.DarkTheme); err != nil {
		t.Fatal(err)
	}
	defer authUser32.NewProc("RemovePropW").Call(hwnd, uintptr(unsafe.Pointer(key)))
	result := make(chan error, 1)
	go func() {
		defer authPost.Call(hwnd, 0x8003, 0, 0)
		if err := testDialogRequest(ctx, name); err != nil {
			result <- err
			return
		}
		exe, err := os.Executable()
		if err != nil {
			result <- err
			return
		}
		if err := setTheme(authbroker.LightTheme); err != nil {
			result <- err
			return
		}
		for _, path := range []string{helper, exe} {
			if out, err := ownerPeer(ctx, path, name, "").CombinedOutput(); err != nil {
				result <- fmt.Errorf("helper: %v %s", err, out)
				return
			}
		}
		result <- nil
	}()
	var msg testMessage
	for {
		r, _, err := authUser32.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			t.Fatal(err)
		}
		if msg.ID == 0x8003 {
			break
		}
		authUser32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&msg)))
	}
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}
