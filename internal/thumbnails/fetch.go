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
	IDs      []string // nil selects every classified world. Empty selections fail closed.
	Log      func(diagnostic.Level, string, ...any)
	Progress func(Progress)
}

type Progress struct {
	Current    int    `json:"current"`
	Total      int    `json:"total"`
	Downloaded int    `json:"downloaded"`
	SavedID    string `json:"savedId,omitempty"`
	MissingID  string `json:"missingId,omitempty"`
}

// Source returns the approved thumbnail URL and whether the world is public.
// The UI receives only the availability flag, never a URL to request itself.
func Source(w archive.World) (string, bool) {
	if w.Latest == nil || w.Latest.Info.ReleaseStatus == nil || *w.Latest.Info.ReleaseStatus != "public" {
		return "", false
	}
	p := w.Latest.Info.ThumbnailImageURL
	if p == nil || !worldimage.PublicThumbnailURL(*p) {
		return "", true
	}
	return *p, true
}

// Preserve the selected view order and never widen a subset to the full library.
func selectEntries(entries []favorites.Entry, ids []string) ([]favorites.Entry, error) {
	if ids == nil {
		return entries, nil
	}
	if len(ids) == 0 || len(ids) > 400 {
		return nil, fmt.Errorf("invalid thumbnail selection size")
	}
	index := make(map[string]favorites.Entry, len(entries))
	for _, entry := range entries {
		index[entry.ID] = entry
	}
	out := make([]favorites.Entry, 0, len(ids))
	for _, id := range ids {
		entry, ok := index[id]
		if !ok || !favorites.ValidID(id) {
			return nil, fmt.Errorf("unknown or duplicate selected world")
		}
		out = append(out, entry)
		delete(index, id)
	}
	return out, nil
}

// 既存分類の正本だけを対象とする。プレビューでは外部通信も画像更新も行わない。
func Run(ctx context.Context, root string, options Options) (r Result, retErr error) {
	apply, limit := options.Apply, options.Limit
	if limit < 1 || limit > 400 {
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
	state.Entries, err = selectEntries(state.Entries, options.IDs)
	if err != nil {
		return r, err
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
	var existing []string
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
			existing = append(existing, w.ID)
			continue
		}
		url, public := Source(w)
		if !public {
			r.SkippedNonPublic++
			continue
		}
		if url == "" {
			r.UnsupportedURL++
			continue
		}
		list = append(list, candidate{w.ID, url})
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
		if options.IDs == nil {
			changes, err = favorites.RepairIcons(root, true)
		} else {
			changes, err = favorites.RepairSelectedIcons(root, options.IDs)
		}
		r.RepairedIcons = len(changes)
		if err != nil && retErr == nil {
			retErr = err
		}
	}()
	f := worldimage.NewPublicFetcher()
	defer f.Close()
	for _, id := range existing {
		if err := ctx.Err(); err != nil {
			return r, err
		}
		if _, err := worldimage.Generate(root, id); err != nil {
			return r, err
		}
	}
	report := func(saved, missing string) {
		if options.Progress != nil {
			options.Progress(Progress{Current: r.Requests, Total: min(limit, len(list)), Downloaded: r.Downloaded, SavedID: saved, MissingID: missing})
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
		report("", "")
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
			if err := rememberMissing(root, v.id, v.url); err != nil {
				log(diagnostic.Warn, "could not cache thumbnail 404 (%T)", err)
			}
			report("", v.id)
			continue
		}
		r.Downloaded++
		report(v.id, "")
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
