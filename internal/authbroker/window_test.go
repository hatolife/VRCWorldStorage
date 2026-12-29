package authbroker

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestWindowOnlyPeer(t *testing.T) {
	// Protocol 1 brokers from before native ownership still support login.
	c := &Client{Info: Response{Capabilities: []string{"ensure-window"}}}
	c.PreferWindow()
	if !c.window || c.Info.SupportsOwnedWindow() {
		t.Fatal("window-only capability lost")
	}
}

func TestOptionalWindowAndSessionReuse(t *testing.T) {
	for _, supported := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		client, server := net.Pipe()
		backend := &fixtureBackend{}
		srv := Server{Backend: backend, Build: "test"}
		calls := 0
		if supported {
			srv.EnsureWindow = func(ctx context.Context) (bool, bool, error) { calls++; return backend.Ensure(ctx) }
		}
		done := make(chan struct{})
		go func() { defer close(done); defer server.Close(); srv.serveConn(ctx, server) }()
		c, err := NewClient(ctx, client, "test-client")
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		c.PreferWindow()
		if c.window != supported || c.Info.SupportsOwnedWindow() != supported {
			cancel()
			t.Fatal("capability mismatch")
		}
		if first, err := c.Ensure(ctx); err != nil || first.Reused {
			cancel()
			t.Fatal("initial assurance", err)
		}
		if status, err := c.Status(ctx); err != nil || status.SupportsWindow() != supported || status.SupportsOwnedWindow() != supported {
			cancel()
			t.Fatal("status", err)
		}
		if again, err := c.Ensure(ctx); err != nil || !again.Reused {
			cancel()
			t.Fatal("reuse", err)
		}
		c.Close()
		<-done
		cancel()
		if backend.logins != 1 || (supported && calls != 2) || (!supported && calls != 0) {
			t.Fatal("unexpected prompts")
		}
	}
}
