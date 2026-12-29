package desktop

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/hatolife/VRCWorldStorage/internal/archive"
	"github.com/hatolife/VRCWorldStorage/internal/favorites"
	"github.com/hatolife/VRCWorldStorage/internal/officialsync"
	"github.com/hatolife/VRCWorldStorage/internal/syncplan"
)

func displayTags(raw *[]string) []string {
	tags := []string{}
	if raw == nil {
		return tags
	}
	seen := map[string]bool{}
	for _, value := range *raw {
		tag := strings.TrimSpace(strings.TrimPrefix(value, "author_tag_"))
		key := strings.ToLower(tag)
		if tag != "" && !seen[key] {
			tags = append(tags, tag)
			seen[key] = true
		}
	}
	return tags
}

type TagProgress struct {
	Current int      `json:"current"`
	Total   int      `json:"total"`
	Saved   int      `json:"saved"`
	SavedID string   `json:"savedId,omitempty"`
	Tags    []string `json:"tags,omitempty"`
}
type TagSummary struct {
	Saved     int  `json:"saved"`
	Skipped   int  `json:"skipped"`
	Cancelled bool `json:"cancelled"`
}

func (s *Service) fetchTags(ctx context.Context, ids []string, state favorites.State) (TagSummary, error) {
	var result TagSummary
	stop := func(message string) (TagSummary, error) {
		if ctx.Err() != nil {
			result.Cancelled = true
			return result, nil
		}
		return result, fmt.Errorf("%s 保存済み %d 件。", message, result.Saved)
	}
	classified := make(map[string]bool, len(state.Entries))
	for _, e := range state.Entries {
		classified[e.ID] = true
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			return stop("")
		}
		if !classified[id] || archive.CheckTagTarget(s.root, id) != nil {
			return stop("タグの取得対象を再確認してください。")
		}
	}
	base, err := syncplan.LoadBaseline(officialsync.BaselinePath(s.root))
	if err != nil && (!os.IsNotExist(err) || len(state.Groups) > 0) {
		return stop("保存済みのアカウントを確認できません。")
	}
	c, err := s.start(ctx)
	if err != nil {
		return stop("常駐認証に接続できません。")
	}
	defer c.Close()
	status, err := c.Status(ctx)
	if err != nil {
		return stop("認証状態を確認できません。")
	}
	if !slices.Contains(status.Capabilities, "world-tags") {
		return stop("以前の常駐認証です。「ログイン管理」で終了し、このアプリで再度ログインしてください。")
	}
	if status.State != "authenticated" {
		r, err := c.Ensure(ctx)
		if err != nil || r.Cancelled || r.State != "authenticated" {
			return stop("ログインが完了しませんでした。")
		}
	}
	if base.Account != "" {
		// Account check only. This connection cannot add or remove favorites.
		if err := c.Bind(ctx, base.Account, false); err != nil {
			return stop("保存済みのアカウントとログイン状態が一致しません。")
		}
	}
	for i, id := range ids {
		if ctx.Err() != nil {
			return stop("")
		}
		if err := archive.CheckTagTarget(s.root, id); err != nil {
			return stop("保存状態が変わったため取得を停止しました。")
		}
		w, ok, err := c.ReadWorld(ctx, id)
		if err != nil {
			return stop("VRChat との通信を停止しました。ログイン状態と通信制限を確認してください。")
		}
		if ctx.Err() != nil {
			return stop("")
		}
		progress := TagProgress{Current: i + 1, Total: len(ids)}
		if !ok || w.ReleaseStatus == nil || *w.ReleaseStatus != "public" || w.Tags == nil {
			result.Skipped++
		} else {
			key, err := nonce()
			if err != nil || archive.FillTags(s.root, id, key, *w.Tags) != nil {
				return stop("タグの検証または保存に失敗しました。")
			}
			result.Saved++
			progress.SavedID = id
			progress.Tags = displayTags(w.Tags)
		}
		progress.Saved = result.Saved
		if s.TagProgress != nil {
			s.TagProgress(progress)
		}
	}
	return result, nil
}
