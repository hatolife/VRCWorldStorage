package thumbnails

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hatolife/VRCWorldStorage/internal/layout"
)

func TestInvalidOrCancelledSelectionDoesNotApply(t *testing.T) {
	root := t.TempDir()
	if err := layout.Init(root); err != nil {
		t.Fatal(err)
	}
	for _, opt := range []Options{
		{Apply: true, Limit: 401},
		{Apply: true, Limit: 3, Only: "../bad"},
		{Apply: true, Limit: 1, Only: "wrld_00000000-0000-0000-0000-000000000001"},
	} {
		r, err := Run(context.Background(), root, opt)
		if err == nil || r.Requests != 0 {
			t.Fatal("invalid selection", r)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r, err := Run(ctx, root, Options{Apply: true, Limit: 3})
	if !errors.Is(err, context.Canceled) || r.Requests != 0 {
		t.Fatal("cancel ignored", r, err)
	}
	if _, err := os.Stat(filepath.Join(root, "data", ".fetch-thumbnails.lock")); !os.IsNotExist(err) {
		t.Fatal("left a lock behind", err)
	}
}

func TestCheckPrepared(t *testing.T) {
	root := t.TempDir()
	if err := checkPrepared(root); err == nil || !strings.Contains(err.Error(), "12 - prepare-local.bat") {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "favorites")); !os.IsNotExist(err) {
		t.Fatal("preflight changed root", err)
	}
	if err := layout.Init(root); err != nil {
		t.Fatal(err)
	}
	if err := checkPrepared(root); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "favorites", "Local")); err != nil {
		t.Fatal(err)
	}
	if err := checkPrepared(root); err == nil || !strings.Contains(err.Error(), "favorites/Local") {
		t.Fatal(err)
	}
}
