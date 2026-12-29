// Package thumbnails coordinates public image downloads for both entry points.
package thumbnails

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/hatolife/VRCWorldStorage/internal/archive"
	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
	"github.com/hatolife/VRCWorldStorage/internal/favorites"
	"github.com/hatolife/VRCWorldStorage/internal/safepath"
	"github.com/hatolife/VRCWorldStorage/internal/worldimage"
)

type Result struct {
	Classified       int
	Existing         int
	Eligible         int
	SkippedNonPublic int
	UnsupportedURL   int
	Requests         int
	Downloaded       int
	NotFound         int
	Deferred         int
	RepairedIcons    int
	Stopped          string
}

type Options struct {
	Apply    bool
	Limit    int
	Only     string
	Log      func(diagnostic.Level, string, ...any)
	Progress func(int, int)
}

// 既存分類の正本だけを対象とする。プレビューでは外部通信も画像更新も行わない。
func Run(ctx context.Context, root string, options Options) (r Result, retErr error) {
	apply, limit, only := options.Apply, options.Limit, options.Only
	if limit < 1 || limit > 400 || only != "" && !favorites.ValidID(only) {
		return r, fmt.Errorf("invalid image selection")
	}
	log := options.Log
	if log == nil {
		log = func(diagnostic.Level, string, ...any) {}
	}
	if err := ctx.Err(); err != nil {
		return r, err
	}
	if err := checkPrepared(root); err != nil {
		return r, err
	}
	if apply {
		dir := filepath.Join(root, "data")
		if err := safepath.Check(dir); err != nil {
			return r, err
		}
		lock := filepath.Join(dir, ".fetch-thumbnails.lock")
		f, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return r, err
		}
		defer os.Remove(lock)
		if err := f.Close(); err != nil {
			return r, err
		}
	}
	state, err := favorites.Scan(root)
	if err != nil {
		return r, err
	}
	if only != "" {
		found := false
		for _, entry := range state.Entries {
			if entry.ID == only {
				state.Entries = []favorites.Entry{entry}
				found = true
				break
			}
		}
		if !found {
			return r, fmt.Errorf("selected world not classified")
		}
	}
	worlds, err := archive.List(root)
	if err != nil {
		return r, err
	}
	byID := map[string]archive.World{}
	for _, w := range worlds {
		byID[w.ID] = w
	}
	r.Classified = len(state.Entries)
	if r.Classified == 0 {
		log(diagnostic.Warn, "no classified worlds; run 12 - prepare-local.bat if this library is not prepared")
	}
	type candidate struct{ id, url string }
	list := []candidate{}
	for _, e := range state.Entries {
		if err := ctx.Err(); err != nil {
			return r, err
		}
		w, ok := byID[e.ID]
		if !ok {
			return r, fmt.Errorf("classified world has no archive record")
		}
		thumb, err := worldimage.Has(root, w.ID, "thumbnail")
		if err != nil {
			return r, err
		}
		full, err := worldimage.Has(root, w.ID, "image")
		if err != nil {
			return r, err
		}
		if thumb || full {
			r.Existing++
			continue
		}
		if w.Latest == nil || w.Latest.Info.ReleaseStatus == nil || *w.Latest.Info.ReleaseStatus != "public" {
			r.SkippedNonPublic++
			continue
		}
		p := w.Latest.Info.ThumbnailImageURL
		if p == nil || !worldimage.PublicThumbnailURL(*p) {
			r.UnsupportedURL++
			continue
		}
		list = append(list, candidate{w.ID, *p})
	}
	r.Eligible = len(list)
	r.Deferred = len(list)
	log(diagnostic.Info, "classified=%d existing=%d eligible=%d nonpublic_or_unknown=%d unsupported_url=%d apply=%t limit=%d", r.Classified, r.Existing, r.Eligible, r.SkippedNonPublic, r.UnsupportedURL, apply, limit)
	if !apply {
		return r, nil
	}
	// 中断時も取得済みの画像から作成した ICO を既存ショートカットに反映する。
	defer func() {
		var changes []favorites.IconRepair
		var err error
		if only == "" {
			changes, err = favorites.RepairIcons(root, true)
		} else {
			changes, err = favorites.RepairWorldIcon(root, only)
		}
		r.RepairedIcons = len(changes)
		if err != nil && retErr == nil {
			retErr = err
		}
	}()
	f := worldimage.NewPublicFetcher()
	defer f.Close()
	for _, e := range state.Entries {
		if err := ctx.Err(); err != nil {
			return r, err
		}
		w := byID[e.ID]
		thumb, err := worldimage.Has(root, w.ID, "thumbnail")
		if err != nil {
			return r, err
		}
		full, err := worldimage.Has(root, w.ID, "image")
		if err != nil {
			return r, err
		}
		if thumb || full {
			if _, err := worldimage.Generate(root, w.ID); err != nil {
				return r, err
			}
		}
	}
	for _, v := range list {
		if r.Requests >= limit {
			break
		}
		if err := ctx.Err(); err != nil {
			return r, err
		}
		r.Requests++
		if options.Progress != nil {
			options.Progress(r.Requests, min(limit, len(list)))
		}
		log(diagnostic.Info, "public thumbnail request %d/%d world=%s", r.Requests, min(limit, len(list)), v.id)
		ok, err := f.Fetch(ctx, root, v.id, v.url)
		if err != nil {
			if ctx.Err() != nil {
				return r, ctx.Err()
			}
			return r, err
		}
		r.Deferred--
		if !ok {
			r.NotFound++
			continue
		}
		r.Downloaded++
		if _, err := worldimage.Generate(root, v.id); err != nil {
			return r, err
		}
	}
	return r, nil
}

// 未準備の新規展開先では処理を開始せず、実行すべき BAT を案内する。
func checkPrepared(root string) error {
	for _, rel := range []string{"favorites", "favorites/Local", "favorites/VRChat", "data/worlds"} {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := safepath.Check(path); err != nil {
			if os.IsNotExist(err) {
				return fmt.Errorf("library not prepared in this build; run 12 - prepare-local.bat first (missing %s)", rel)
			}
			return err
		}
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("not a directory: %q", path)
		}
	}
	return nil
}
