package authbroker

import (
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"testing"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/vrchatapi"
)

// 不正なサイズや不完全な JSON が有効な要求として処理されないことを確認する。
func TestRejectMalformedFrame(t *testing.T) {
	frame := func(n uint32, body string) []byte {
		var header [4]byte
		binary.BigEndian.PutUint32(header[:], n)
		return append(header[:], []byte(body)...)
	}
	payload := func(body string) []byte { return frame(uint32(len(body)), body) }
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"partial header", []byte{0, 0, 0}},
		{"zero length", frame(0, "")},
		{"oversized", frame(maxFrame+1, "")},
		{"partial body", frame(20, "{}")},
		{"invalid JSON", payload("{")},
		{"unknown field", payload(`{"Version":1,"Operation":"hello","Unknown":true}`)},
		{"trailing value", payload(`{"Version":1,"Operation":"hello"} {}`)},
		{"trailing garbage", payload(`{"Version":1,"Operation":"hello"} x`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var req Request
			if err := readFrame(bytes.NewReader(tc.data), &req); err == nil {
				t.Fatal("invalid frame accepted")
			}
		})
	}
}

func TestFrameRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	want := Request{Version: Protocol, Operation: "hello", Build: "日本語ビルド"}
	if err := writeFrame(&buf, want); err != nil {
		t.Fatal(err)
	}
	var got Request
	if err := readFrame(&buf, &got); err != nil {
		t.Fatal(err)
	}
	if got != want || buf.Len() != 0 {
		t.Fatalf("unexpected decoded request: %+v", got)
	}
}

// hello 以前の要求は認証済みバックエンドが存在しても処理しない。
func TestBrokerRequiresHello(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	backend := &fixtureBackend{state: vrchatapi.AuthAuthenticated}
	server := Server{Backend: backend}
	done := make(chan bool, 1)
	go func() {
		stop := server.serveConn(ctx, a)
		a.Close()
		done <- stop
	}()
	if err := b.SetDeadline(time.Now().Add(5*time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := writeFrame(b, Request{Version: Protocol, Operation: "stop"}); err != nil {
		t.Fatal(err)
	}
	var response Response
	if err := readFrame(b, &response); err == nil {
		t.Fatal("request before hello was accepted")
	}
	select {
	case stop := <-done:
		if stop || backend.State() != vrchatapi.AuthAuthenticated {
			t.Fatal("request before hello stopped or logged out the broker")
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}
