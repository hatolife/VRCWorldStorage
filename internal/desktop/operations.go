package desktop

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/authbroker"
	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
	"github.com/hatolife/VRCWorldStorage/internal/officialsync"
	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/thumbnails"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
)

type broker interface {
	remote.Client
	ReadWorld(context.Context, string) (vrcx.World, bool, error)
	Bind(context.Context, string, bool) error
	Status(context.Context) (authbroker.Response, error)
	Ensure(context.Context) (authbroker.Response, error)
	Stop(context.Context) error
	Close()
}
type connector func(context.Context) (broker, error)

func connectBroker(ctx context.Context) (broker, error) { return authbroker.Connect(ctx) }
func (s *Service) startBroker(ctx context.Context) (broker, error) {
	return authbroker.ConnectOrStartFrom(ctx, s.bin, true)
}

type LoginStatus struct {
	State       string `json:"state"`
	Window      bool   `json:"window"`
	OwnedWindow bool   `json:"ownedWindow"`
}

type ImportSummary struct {
	Worlds                            int
	Shortcuts                         struct{ Added, AlreadyClassified int }
	Icons, MissingImages, ImageErrors int
}
type ImageSummary struct {
	thumbnails.Result
	Cancelled bool
}
type officialResult struct {
	Authenticated, Cancelled, SessionReused      bool
	Groups, Favorites, WorldDetails, Unavailable int
	Sync                                         officialsync.Result
	Stopped                                      string
}
type SyncReview struct {
	Changes     []Change `json:"changes"`
	Warning     bool     `json:"warning"`
	Count       int      `json:"count"`
	Token       string   `json:"token"`
	Favorites   int      `json:"favorites"`
	Groups      int      `json:"groups"`
	Unavailable int      `json:"unavailable"`
	Reused      bool     `json:"reused"`
}
type RecoveryReview struct {
	Recovery
	Token       string   `json:"token"`
	Rollback    []Change `json:"rollback"`
	Unconfirmed *Change  `json:"unconfirmed,omitempty"`
	Original    string   `json:"original,omitempty"`
}

func (s *Service) operations(ctx context.Context, q Request) (any, error) {
	if s.offline && q.Action != "import" && q.Action != "recovery" {
		return nil, fmt.Errorf("オフライン試験では通信しません。")
	}
	switch q.Action {
	case "login":
		s.clear()
		c, err := s.start(ctx)
		if err != nil {
			return nil, err
		}
		defer c.Close()
		s.progress("VRChat のログイン状態を確認しています")
		r, err := c.Ensure(ctx)
		if err != nil {
			return nil, err
		}
		if r.Cancelled {
			return nil, fmt.Errorf("認証を中止しました。")
		}
		if r.State != "authenticated" {
			return nil, fmt.Errorf("認証を完了できませんでした。")
		}
		return true, nil
	case "session", "logout":
		timeout := 4 * time.Second
		if q.Action == "logout" {
			timeout = 45 * time.Second
		}
		call, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		c, err := s.connect(call)
		if err != nil {
			if q.Action == "session" {
				return LoginStatus{State: "disconnected"}, nil
			}
			return nil, fmt.Errorf("常駐認証に接続できません。別の処理が終わってから再確認してください。")
		}
		defer c.Close()
		if q.Action == "logout" {
			s.clear()
			if err = c.Stop(call); err != nil {
				return nil, fmt.Errorf("ログアウトの結果を確認できません。認証状態を確認してください。")
			}
			return true, nil
		}
		status, err := c.Status(call)
		if err != nil {
			return LoginStatus{State: "disconnected"}, nil
		}
		return LoginStatus{State: status.State, Window: status.SupportsWindow(), OwnedWindow: status.SupportsOwnedWindow()}, nil
	case "import", "thumbnails", "worldTags", "official":
		if q.Action == "thumbnails" || q.Action == "worldTags" {
			if q.Limit < 1 || q.Limit > 400 || q.Limit != len(q.IDs) {
				return nil, fmt.Errorf("取得対象は1〜400件です。")
			}
			seen := map[string]bool{}
			for _, id := range q.IDs {
				if _, ok := s.titles[id]; !ok || seen[id] {
					return nil, fmt.Errorf("取得するワールドをもう一度選んでください。")
				}
				seen[id] = true
			}
			s.downloadMu.Lock()
			if s.cancelDownload != nil {
				s.downloadMu.Unlock()
				return nil, fmt.Errorf("すでに画像かタグを取得中です。")
			}
			var cancel context.CancelFunc
			ctx, cancel = context.WithCancel(ctx)
			s.cancelDownload = cancel
			s.downloadMu.Unlock()
			defer func() {
				s.downloadMu.Lock()
				s.cancelDownload = nil
				s.downloadMu.Unlock()
				cancel()
			}()
		} else {
			s.clear()
		}
		if err := s.checkPending(); err != nil {
			return nil, err
		}
		state, err := s.unchanged(q.Revision)
		if err != nil {
			return nil, err
		}
		switch q.Action {
		case "worldTags":
			return s.fetchTags(ctx, q.IDs, state)
		case "import":
			if q.Source != "vrcx" && q.Source != "vrcx0" {
				return nil, fmt.Errorf("取り込み元を選んでください。")
			}
			var r ImportSummary
			err := s.run(ctx, "prepare-local", []string{"--source", q.Source}, &r)
			if err != nil && r.ImageErrors == 0 {
				return nil, fmt.Errorf("取り込みに失敗しました。設定の DB パスとデータの状態を確認してください。%w", err)
			}
			if err != nil {
				return nil, fmt.Errorf("一部の画像を読み込めませんでした。再読み込みで分類を確認してください。")
			}
			return r, nil
		case "thumbnails":
			r, err := s.fetch(ctx, s.root, thumbnails.Options{
				IDs: q.IDs, Apply: true, Limit: q.Limit, Log: s.log, Progress: s.ImageProgress,
			})
			if err != nil && !errors.Is(err, context.Canceled) {
				s.log(diagnostic.Error, "thumbnail error: %v", err)
				return nil, fmt.Errorf("画像の処理が停止しました。保存済み %d 件。詳細はログを確認してください。", r.Downloaded)
			}
			return ImageSummary{Result: r, Cancelled: errors.Is(err, context.Canceled)}, nil
		case "official":
			if q.Source != "" && q.Source != "apply" {
				return nil, fmt.Errorf("読み取りの目的を確認してください。")
			}
			var r officialResult
			// This process is never allowed to apply changes. Confirmation of a fresh
			// review happens separately, and does not rely on control of the child stdin.
			args := []string{"--apply", "--read-only", "--window"}
			if q.Source == "" {
				args = append(args, "--compare-only")
			}
			err := s.run(ctx, "auth-session", args, &r)
			if r.Cancelled {
				return nil, fmt.Errorf("認証が中止されました。")
			}
			if err != nil || !r.Authenticated {
				if r.Stopped != "" {
					return nil, fmt.Errorf("公式の読み取りまたは比較を中止しました。%s", r.Stopped)
				}
				return nil, fmt.Errorf("VRChat の読み取りに失敗しました。常駐認証とログを確認してください。")
			}
			if q.Source == "" {
				return SyncReview{Changes: r.Sync.Comparison, Count: len(r.Sync.Comparison), Favorites: r.Favorites, Groups: r.Groups, Unavailable: r.Unavailable, Reused: r.SessionReused}, nil
			}
			return s.review(r)
		}
	case "recovery":
		s.clear()
		j, err := officialsync.Pending(s.root)
		if err != nil || j == nil {
			return nil, fmt.Errorf("未完了の記録を確認できません。再読み込みしてください。")
		}
		token, err := nonce()
		if err != nil {
			return nil, err
		}
		s.recovery = j
		s.recoveryToken = token
		original := remote.Membership(j.Original)
		review := RecoveryReview{
			Recovery: Recovery{j.Next, len(j.Plan.Operations), j.Pending, j.Recovering, groupChanges(j.Plan.Remote, j.Plan.Desired)},
			Token:    token, Rollback: groupChanges(j.Expected, original),
		}
		if j.Pending {
			op := j.Plan.Operations[j.Next]
			next := ""
			if op.Kind == "add" {
				next = op.Group
			}
			review.Unconfirmed = &Change{ID: op.World, From: remote.Membership(j.Expected)[op.World], To: next}
			review.Original = original[op.World]
		}
		return review, nil
	case "sync", "resume", "rollback":
		return s.applyOfficial(ctx, q)
	}
	return nil, fmt.Errorf("この操作は利用できません。")
}

func (s *Service) review(r officialResult) (SyncReview, error) {
	var v SyncReview
	p := r.Sync.PlanPath
	if filepath.Dir(p) != filepath.Dir(officialsync.BaselinePath(s.root)) {
		return v, fmt.Errorf("計画の保存先を確認できません。")
	}
	plan, err := officialsync.LoadPlan(p)
	if err != nil {
		return v, fmt.Errorf("保存された同期計画を読み取れません。")
	}
	if err = officialsync.VerifyLocalPlan(s.root, plan); err != nil {
		return v, err
	}
	v = SyncReview{groupChanges(plan.Remote, plan.Desired), plan.Warning, len(plan.Operations), "", r.Favorites, r.Groups, r.Unavailable, r.SessionReused}
	if officialsync.SmallPlan(plan) {
		v.Token, err = nonce()
		if err != nil {
			return v, err
		}
		s.plan = &plan
		s.planToken = v.Token
	}
	return v, nil
}

func (s *Service) applyOfficial(ctx context.Context, q Request) (any, error) {
	plan, j := s.plan, s.recovery
	account := ""
	if q.Action == "sync" && q.Token != "" && s.planToken == q.Token && plan != nil {
		account = plan.Remote.Account
	} else if (q.Action == "resume" || q.Action == "rollback") && q.Token != "" && s.recoveryToken == q.Token && j != nil {
		account = j.Original.Account
	} else {
		return nil, fmt.Errorf("確認済みの計画がありません。もう一度差分を確認してください。")
	}
	s.clear()
	c, err := s.connect(ctx)
	if err != nil {
		return nil, fmt.Errorf("常駐認証が必要です。認証の管理から接続してください。")
	}
	defer c.Close()
	if err = c.Bind(ctx, account, true); err != nil {
		return nil, fmt.Errorf("同期対象と同じアカウントで認証し直してください。")
	}
	report := func(msg string) {
		s.log(diagnostic.Info, "sync: %s", msg)
		s.progress("公式の所属と処理結果を照合しています")
	}
	var result officialsync.Execution
	if q.Action == "sync" {
		result, err = officialsync.Apply(ctx, s.root, c, *plan, true, report)
	} else {
		result, err = officialsync.Continue(ctx, s.root, c, *j, q.Action == "rollback", true, report)
	}
	if err != nil {
		return nil, fmt.Errorf("同期を停止しました。再読み込みして未完了の記録を確認してください。%w", err)
	}
	return result.Operations, nil
}
