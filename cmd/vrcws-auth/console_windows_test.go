package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

// Use a private console so the test never changes the caller's code page or opens a login session.
func TestJapaneseConsole(t *testing.T) {
	if os.Getenv("VRCWS_TEST_PRIVATE_CONSOLE") != "1" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestJapaneseConsole$")
		cmd.Env = append(os.Environ(), "VRCWS_TEST_PRIVATE_CONSOLE=1")
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x10, HideWindow: true}
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, output)
		}
		return
	}
	dll := syscall.NewLazyDLL("kernel32.dll")
	if ok, _, err := dll.NewProc("SetConsoleOutputCP").Call(932); ok == 0 {
		t.Fatal(err)
	}
	if err := attachConsole(); err != nil {
		t.Fatal(err)
	}
	const want = "常駐認証を開始しますか？ [y/N]:"
	if _, err := fmt.Fprint(os.Stderr, want); err != nil {
		t.Fatal(err)
	}
	screen, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer screen.Close()
	var buf [64]uint16
	var n uint32
	ok, _, err := dll.NewProc("ReadConsoleOutputCharacterW").Call(screen.Fd(), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, uintptr(unsafe.Pointer(&n)))
	if ok == 0 {
		t.Fatal(err)
	}
	if got := strings.TrimRight(syscall.UTF16ToString(buf[:n]), " "); got != want {
		t.Fatalf("console text %q, want %q", got, want)
	}
}
