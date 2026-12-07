package authbroker

import (
	"context"
	"errors"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/vrchatapi"
)

// 下位クライアントが書き込み許可を強制しない場合も IPC で拒否することを確認する。
type permissiveBackend struct {
	fixtureBackend
}

func (b *permissiveBackend) Bind(account string, write bool) (remote.Client, error) {
	if account != fixtureAccount {
		return permissiveRemote{}, fmt.Errorf("fixture account mismatch")
	}
	return permissiveRemote{}, nil
}

type permissiveRemote struct {
	fixtureRemote
}

func (permissiveRemote) Add(context.Context, string, string) (remote.Favorite, error) {
	return remote.Favorite{}, nil
}

func (permissiveRemote) Delete(context.Context, string) error { return nil }

func TestBrokerWriteAuthorization(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	server := Server{Backend: &permissiveBackend{fixtureBackend: fixtureBackend{state: vrchatapi.AuthAuthenticated}}, Build: "fixture-broker"}
	done := make(chan struct{})
	go func() {
		defer close(done)
		server.serveConn(ctx, a)
		a.Close()
	}()
	c, err := NewClient(ctx, b, "fixture-client")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	denied := func(err error) {
		t.Helper()
		var status remote.StatusError
		if !errors.As(err, &status) || status.Code != 403 {
			t.Fatalf("expected HTTP 403, got %v", err)
		}
	}
	if err := c.Bind(ctx, fixtureAccount, false); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Read(ctx); err != nil {
		t.Fatal(err)
	}
	_, err = c.Add(ctx, "synthetic", "group")
	denied(err)
	denied(c.Delete(ctx, "synthetic"))
	if err := c.Bind(ctx, fixtureAccount, true); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Add(ctx, "synthetic", "group"); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(ctx, "synthetic"); err != nil {
		t.Fatal(err)
	}
	if err := c.Bind(ctx, "wrong-account", true); err == nil {
		t.Fatal("invalid account was accepted")
	}
	if err := c.Delete(ctx, "synthetic"); err == nil {
		t.Fatal("failed bind retained write authorization")
	}
	if _, err := c.Read(ctx); err == nil {
		t.Fatal("failed bind retained remote client")
	}
	if err := c.Bind(ctx, fixtureAccount, true); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(ctx, "synthetic"); err == nil {
		t.Fatal("ensure retained write authorization")
	}
	c.Close()
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}
