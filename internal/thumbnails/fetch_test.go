package thumbnails

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hatolife/VRCWorldStorage/internal/archive"
	"github.com/hatolife/VRCWorldStorage/internal/favorites"
	"github.com/hatolife/VRCWorldStorage/internal/layout"
)

func TestSelectionPreservesViewAndRejectsInvalidSubset(t *testing.T) {
	const a = "wrld_00000000-0000-0000-0000-000000000001"
	const b = "wrld_00000000-0000-0000-0000-000000000002"
	const c = "wrld_00000000-0000-0000-0000-000000000003"
	entries := []favorites.Entry{{ID: a, Path: "Local/a.url"}, {ID: b, Path: "VRChat/b.url"}, {ID: c, Path: "Local/c.url"}}
	ordered, err := selectEntries(entries, []string{c, a})
	if err != nil || len(ordered) != 2 || ordered[0] != entries[2] || ordered[1] != entries[0] {
		t.Fatal(ordered, err)
	}
	all, err := selectEntries(entries, nil)
	if err != nil || len(all) != 3 || all[0].ID != a {
		t.Fatal("CLI selection changed")
	}
	for _, ids := range [][]string{{}, {a, a}, {a, "wrld_00000000-0000-0000-0000-000000000004"}, make([]string, 401)} {
		if _, err := selectEntries(entries, ids); err == nil {
			t.Fatal("invalid selection allowed")
		}
	}
}

func TestSourceAndMissingCacheAreSpecificToPublicImage(t *testing.T) {
	root := t.TempDir()
	w := archive.World{}
	if url, public := Source(w); url != "" || public {
		t.Fatal("no observation")
	}
	w.Latest = &archive.Observation{}
	valid := "https://api.vrchat.cloud/api/1/image/file_00000000-0000-0000-0000-000000000001/1/256"
	w.Latest.Info.ThumbnailImageURL = &valid
	status := "private"
	w.Latest.Info.ReleaseStatus = &status
	if url, public := Source(w); url != "" || public {
		t.Fatal("private")
	}
	status = "public"
	invalid := valid + "?token=x"
	w.Latest.Info.ThumbnailImageURL = &invalid
	if url, public := Source(w); url != "" || !public {
		t.Fatal("unapproved URL")
	}
	w.Latest.Info.ThumbnailImageURL = &valid
	if url, public := Source(w); url != valid || !public {
		t.Fatal("approved URL")
	}
	for range 2 {
		if err := rememberMissing(root, "world", valid); err != nil {
			t.Fatal(err)
		}
	}
	if !PreviouslyMissing(root, "world", valid) || PreviouslyMissing(root, "world", strings.Replace(valid, "/1/256", "/2/256", 1)) || PreviouslyMissing(root, "other", valid) {
		t.Fatal("404 cache scope")
	}
	p := missingPath(root, "other", valid)
	if err := os.WriteFile(p, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := rememberMissing(root, "other", valid); err == nil {
		t.Fatal("foreign file reused")
	}
	if b, err := os.ReadFile(p); err != nil || string(b) != "keep" {
		t.Fatal("foreign file changed")
	}
}

func TestInvalidOrCancelledSelectionDoesNotApply(t *testing.T) {
	root := t.TempDir()
	if err := layout.Init(root); err != nil {
		t.Fatal(err)
	}
	for _, opt := range []Options{
		{Apply: true, Limit: 401},
		{Apply: true, Limit: 3, IDs: []string{"../bad"}},
		{Apply: true, Limit: 3, IDs: []string{}},
		{Apply: true, Limit: 1, IDs: []string{"wrld_00000000-0000-0000-0000-000000000001"}},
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
