package main

import (
	"context"
	"testing"
	"time"
)

// Exercise actual native controls during WM_INITDIALOG, before the OS
// displays them. These credentials are synthetic. No API or broker runs.
func TestNativeLoginControls(t *testing.T) {
	for _, mode := range []string{"account", "totp", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			p := &windowPrompt{totp: mode == "totp"}
			ran, masked, rejected := false, false, false
			p.ready = func(hwnd uintptr) {
				ran = true
				if mode == "cancel" {
					dialogProc(hwnd, 0x10, 0, nil)
					return
				}
				focused := func(id uintptr) bool {
					edit, _, _ := getItem.Call(hwnd, id)
					focus, _, _ := getFocus.Call()
					return edit != 0 && edit == focus
				}
				check := func(id uintptr) bool { ch, _, _ := controlMessage.Call(hwnd, id, 0xd2, 0, 0); return ch != 0 }
				if p.totp {
					masked = check(totpEdit)
					setDialogText(hwnd, totpEdit, "12345X")
					dialogProc(hwnd, 0x111, authOK, nil)
					rejected = controlValue(hwnd, validationLabel) == "6桁の半角数字を入力してください。" && p.secret == "" && focused(totpEdit)
					setDialogText(hwnd, totpEdit, "123456")
				} else {
					masked = check(accountEdit) && check(passwordEdit)
					setDialogText(hwnd, accountEdit, "架空テスト")
					dialogProc(hwnd, 0x111, authOK, nil)
					rejected = controlValue(hwnd, validationLabel) == "ユーザー名とパスワードを両方入力してください。" && p.user == "" && p.secret == "" && focused(passwordEdit)
					setDialogText(hwnd, passwordEdit, "synthetic")
				}
				dialogProc(hwnd, 0x111, authOK, nil)
			}
			stopped, err := p.ask(ctx)
			if !ran || err != nil || stopped != (mode == "cancel") || activeDialog.Load() != nil {
				t.Fatal("unexpected dialog state", err)
			}
			if stopped {
				if p.user != "" || p.secret != "" {
					t.Fatal("cancel retained input")
				}
				return
			}
			if !masked || !rejected {
				t.Fatal("mask or validation", masked, rejected)
			}
			if mode == "account" && (p.user != "架空テスト" || p.secret != "synthetic") {
				t.Fatal("account entry failed")
			}
			if mode == "totp" && p.secret != "123456" {
				t.Fatal("TOTP entry failed")
			}
		})
	}
}
