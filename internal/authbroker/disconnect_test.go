package authbroker

import (
	"context"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/vrchatapi"
)

const disconnectWorld = "wrld_00000000-0000-0000-0000-000000000002"
const disconnectFavorite = "fvrt_00000000-0000-0000-0000-000000000003"

type disconnectBackend struct {
	fixtureBackend
	applied chan struct{}
	release chan struct{}
	mutations int
}

func (b *disconnectBackend) Bind(account string, write bool) (remote.Client, error) {
	if account != fixtureAccount {
		return nil, fmt.Errorf("fixture account mismatch")
	}
	return disconnectRemote{fixtureRemote: fixtureRemote{}, backend: b}, nil
}

type disconnectRemote struct {
	fixtureRemote
	backend *disconnectBackend
}

func (r disconnectRemote) Read(context.Context) (remote.State, error) {
	s := remote.State{Account: fixtureAccount, Complete: true, Groups: []remote.Group{{Type: "world", Name: "worlds1", Capacity: 32}}, Favorites: []remote.Favorite{}}
	if r.backend.mutations == 0 {
		s.Favorites = append(s.Favorites, remote.Favorite{ID: disconnectFavorite, World: disconnectWorld, Group: "world:worlds1"})
	}
	return s, nil
}

func (r disconnectRemote) Delete(ctx context.Context, id string) error {
	if id != disconnectFavorite {
		return fmt.Errorf("unexpected favorite ID")
	}
	r.backend.mutations++
	if r.backend.mutations != 1 {
		return fmt.Errorf("duplicate mutation")
	}
	close(r.backend.applied)
	select {
	case <-r.backend.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// 変更の実行後に応答が失われても再送せず、新しい接続から状態を照合できることを確認する。
func TestBrokerDisconnectAfterMutation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	l, dial, err := fixtureTransport()
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	backend := &disconnectBackend{fixtureBackend: fixtureBackend{state: vrchatapi.AuthUnknown}, applied: make(chan struct{}), release: make(chan struct{})}
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(backend.release) }) }
	defer release()
	server := Server{Backend: backend, Build: "fixture-broker"}
	done := make(chan error, 1)
	go func() { done <- server.Serve(ctx, l) }()
	connect := func(build string) *Client {
		t.Helper()
		conn, err := dial(ctx)
		if err != nil {
			t.Fatal(err)
		}
		c, err := NewClient(ctx, conn, build)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	c := connect("fixture-before")
	defer c.Close()
	first, err := c.Ensure(ctx)
	if err != nil || first.Reused {
		t.Fatalf("initial ensure: %+v, %v", first, err)
	}
	if err := c.Bind(ctx, fixtureAccount, true); err != nil {
		t.Fatal(err)
	}
	before, err := c.Read(ctx)
	if err != nil || len(before.Favorites) != 1 {
		t.Fatalf("unexpected initial state: %+v, %v", before, err)
	}
	call, stop := context.WithCancel(ctx)
	defer stop()
	result := make(chan error, 1)
	go func() { result <- c.Delete(call, disconnectFavorite) }()
	select {
	case <-backend.applied:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	stop()
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("lost response was reported as success")
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if _, err := c.Status(ctx); err == nil {
		t.Fatal("cancelled connection remained usable")
	}
	release()
	c.Close()
	next := connect("fixture-after")
	defer next.Close()
	state, err := next.Status(ctx)
	if err != nil || state.PID != first.PID || state.Build != first.Build || state.State != "authenticated" {
		t.Fatalf("broker state lost after disconnect: %+v, %v", state, err)
	}
	if err := next.Delete(ctx, disconnectFavorite); err == nil {
		t.Fatal("write authorization leaked across connections")
	}
	reused, err := next.Ensure(ctx)
	if err != nil || !reused.Reused {
		t.Fatalf("authentication not reused: %+v, %v", reused, err)
	}
	if err := next.Bind(ctx, fixtureAccount, false); err != nil {
		t.Fatal(err)
	}
	after, err := next.Read(ctx)
	if err != nil || len(after.Favorites) != 0 || remote.Validate(after) != nil {
		t.Fatalf("unexpected state after reconnect: %+v, %v", after, err)
	}
	if err := next.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
		if backend.mutations != 1 || backend.logins != 1 {
			t.Fatalf("unexpected mutation/login counts: %d/%d", backend.mutations, backend.logins)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

// 常駐側の終了時に待機中のクライアント接続も閉じることを確認する。
func TestBrokerShutdownClosesIdleConnection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	l, dial, err := fixtureTransport()
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	serve, stop := context.WithCancel(ctx)
	defer stop()
	server := Server{Backend: &fixtureBackend{state: vrchatapi.AuthUnknown}}
	done := make(chan error, 1)
	go func() { done <- server.Serve(serve, l) }()
	conn, err := dial(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewClient(ctx, conn, "fixture-client")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	stop()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if _, err := c.Status(ctx); err == nil {
		t.Fatal("client remained connected after broker shutdown")
	}
}

// 正常なフレーム内の不正なデータ形式でも接続を破棄する。
func TestClientRejectsInvalidResponseData(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	done := make(chan error, 1)
	go func() {
		defer a.Close()
		_ = a.SetDeadline(time.Now().Add(5*time.Second))
		var req Request
		if err := readFrame(a, &req); err != nil {
			done <- err
			return
		}
		if err := writeFrame(a, Response{Version: Protocol}); err != nil {
			done <- err
			return
		}
		if err := readFrame(a, &req); err != nil {
			done <- err
			return
		}
		if err := writeFrame(a, Response{Version: Protocol, Data: []byte(`"invalid-state"`)}); err != nil {
			done <- err
			return
		}
		if err := readFrame(a, &req); err == nil {
			done <- fmt.Errorf("client sent another request after invalid data")
			return
		}
		done <- nil
	}()
	c, err := NewClient(ctx, b, "fixture-client")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Read(ctx); err == nil {
		t.Fatal("invalid response data was accepted")
	}
	if _, err := c.Status(ctx); err == nil {
		t.Fatal("connection remained usable after invalid data")
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}
