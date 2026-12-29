package desktop

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/app"
	"github.com/hatolife/VRCWorldStorage/internal/config"
	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
	"github.com/hatolife/VRCWorldStorage/internal/favorites"
	"github.com/hatolife/VRCWorldStorage/internal/layout"
	"github.com/hatolife/VRCWorldStorage/internal/officialsync"
	"github.com/hatolife/VRCWorldStorage/internal/safepath"
	"github.com/hatolife/VRCWorldStorage/internal/syncplan"
	"github.com/hatolife/VRCWorldStorage/internal/thumbnails"
)

// Request is deliberately narrower than the local tool interfaces.
type Request struct {
	Seq         int            `json:"seq"`
	Action      string         `json:"action"`
	Revision    string         `json:"revision"`
	ID          string         `json:"id"`
	IDs         []string       `json:"ids"`
	Folder      string         `json:"folder"`
	Destination string         `json:"destination"`
	Generation  string         `json:"generation"`
	Token       string         `json:"token"`
	Source      string         `json:"source"`
	Limit       int            `json:"limit"`
	Note        *Annotation    `json:"note"`
	Preferences *Preferences   `json:"preferences"`
	Config      *config.Config `json:"config"`
}
type Response struct {
	Seq    int    `json:"seq"`
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}
type Preview struct {
	Token    string   `json:"token"`
	Changes  []Change `json:"changes"`
	Added    []string `json:"added"`
	Removed  []string `json:"removed"`
	Warning  bool     `json:"warning"`
	Official bool     `json:"official"`
}
type Service struct {
	root, bin     string
	logger        *diagnostic.Logger
	mu            sync.RWMutex
	titles        map[string]string
	edit          *favorites.EditPlan
	editToken     string
	plan          *syncplan.Plan
	planToken     string
	recovery      *syncplan.Journal
	recoveryToken string
	// Only the native shell supplies these capabilities.
	Open           func(string) error
	Progress       func(string)
	ImageProgress  func(thumbnails.Progress)
	TagProgress    func(TagProgress)
	run            toolRunner
	connect        connector
	start          connector
	fetch          func(context.Context, string, thumbnails.Options) (thumbnails.Result, error)
	downloadMu     sync.Mutex
	cancelDownload context.CancelFunc
	offline        bool
}

func New(c app.Context, bin string, l *diagnostic.Logger, offline bool) (*Service, error) {
	if err := layout.Init(c.Root); err != nil {
		return nil, err
	}
	s := &Service{root: c.Root, bin: bin, logger: l, offline: offline, connect: connectBroker}
	s.run = s.invoke
	s.start = s.startBroker
	s.fetch = thumbnails.Run
	return s, nil
}
func (s *Service) progress(msg string) {
	if s.Progress != nil {
		s.Progress(msg)
	}
}
func (s *Service) log(level diagnostic.Level, msg string, args ...any) {
	if s.logger != nil {
		s.logger.Log(level, msg, args...)
	}
}
func nonce() (string, error) {
	var b [24]byte
	_, err := rand.Read(b[:])
	return hex.EncodeToString(b[:]), err
}
func (s *Service) clear() {
	s.edit = nil
	s.editToken = ""
	s.plan = nil
	s.planToken = ""
	s.recovery = nil
	s.recoveryToken = ""
}
func (s *Service) Handle(ctx context.Context, input string) (out Response) {
	if len(input) > 2<<20 {
		return Response{Error: "一度に処理できるデータ量を超えました。"}
	}
	d := json.NewDecoder(bytes.NewBufferString(input))
	d.DisallowUnknownFields()
	var q Request
	if d.Decode(&q) != nil || d.Decode(new(any)) != io.EOF || q.Seq <= 0 || len(q.Action) > 32 {
		return Response{Seq: q.Seq, Error: "画面からの要求を確認できません。"}
	}
	out.Seq = q.Seq
	// A stop request can only cancel the active image or world tag download.
	if q.Action == "cancelDownload" {
		s.downloadMu.Lock()
		defer s.downloadMu.Unlock()
		if s.cancelDownload != nil {
			s.cancelDownload()
			out.Result = true
		} else {
			out.Result = false
		}
		return
	}
	// A download may last minutes. Navigation and personal notes do
	// not change classification or a download selection. Serialize edits
	// to the personal file using updateBook's own lock and revision check.
	shared := q.Action == "thumbnails" || q.Action == "worldTags" || q.Action == "preferences" || q.Action == "annotate" || q.Action == "open"
	if shared && s.mu.TryRLock() {
		defer s.mu.RUnlock()
	} else if !shared && s.mu.TryLock() {
		defer s.mu.Unlock()
	} else {
		out.Error = "別の操作が進行中です。完了をお待ちください。"
		return
	}
	started := time.Now()
	defer func() {
		if recover() != nil {
			if !shared {
				s.clear()
			}
			out.Error = "処理を中断しました。再読み込みして保存状態を確認してください。"
		}
		s.log(diagnostic.Info, "desktop op=%q ok=%t elapsed=%s", q.Action, out.Error == "", time.Since(started))
	}()
	result, err := s.execute(ctx, q)
	if err != nil {
		out.Error = err.Error()
		return
	}
	out.Result = result
	return
}
func (s *Service) execute(ctx context.Context, q Request) (any, error) {
	switch q.Action {
	case "library":
		s.clear()
		return s.library()
	case "annotate", "preferences":
		return updateBook(s.root, q.Revision, func(b *notebook) error {
			if q.Action == "preferences" {
				if q.Preferences == nil || !q.Preferences.valid() {
					return fmt.Errorf("表示設定を確認してください。")
				}
				b.Preferences = *q.Preferences
				return nil
			}
			if _, ok := s.titles[q.ID]; !ok || q.Note == nil || !q.Note.valid() {
				return fmt.Errorf("メモは8,000文字、タグは各40文字・20個までです。ワールドの保存状態も確認してください。")
			}
			if !q.Note.Pinned && q.Note.Memo == "" && len(q.Note.Tags) == 0 {
				delete(b.Worlds, q.ID)
			} else {
				b.Worlds[q.ID] = *q.Note
			}
			return nil
		})
	case "config":
		if q.Config == nil {
			return nil, fmt.Errorf("設定がありません。")
		}
		if err := config.Save(s.root, *q.Config, q.Revision); err != nil {
			return nil, fmt.Errorf("設定を保存できません。絶対パスと、ほかの画面での変更を確認してください。%w", err)
		}
		return true, nil
	case "move", "restore", "removeFolder":
		return s.preview(ctx, q)
	case "applyEdit":
		if s.edit == nil || q.Token == "" || q.Token != s.editToken {
			return nil, fmt.Errorf("もう一度変更内容を確認してください。")
		}
		p := *s.edit
		s.clear()
		if err := s.checkPending(); err != nil {
			return nil, err
		}
		if err := limitCheck(s.root, p.After); err != nil {
			return nil, err
		}
		result, err := favorites.ApplyReviewed(s.root, p)
		if err != nil {
			return nil, fmt.Errorf("分類を更新できません。再読み込みして、復元ポイントを確認してください。%w", err)
		}
		return len(result.RetainedDirectories), nil
	case "backup":
		s.clear()
		saved, err := favorites.SaveBackup(ctx, s.root, q.Source)
		if err != nil {
			return nil, fmt.Errorf("ZIP を保存できません。%w", err)
		}
		s.log(diagnostic.Info, "backup scope=%s worlds=%d bytes=%d", saved.Scope, saved.Count, saved.Bytes)
		return saved, nil
	case "listBackups":
		return favorites.ListBackups(s.root)
	case "open":
		return true, s.open(q)
	case "import", "thumbnails", "worldTags", "official", "sync", "recovery", "resume", "rollback", "session", "login", "logout":
		return s.operations(ctx, q)
	default:
		return nil, fmt.Errorf("未対応の操作です。")
	}
}
func (s *Service) unchanged(rev string) (favorites.State, error) {
	state, err := favorites.Scan(s.root)
	if err != nil || rev == "" || stateID(state) != rev {
		return state, fmt.Errorf("フォルダーが変更されています。再読み込みして確認してください。")
	}
	return state, nil
}
func (s *Service) checkPending() error {
	j, err := officialsync.Pending(s.root)
	if err != nil || j != nil {
		return fmt.Errorf("反映が途中です。「VRChat に反映」で処理状況を確認してください。")
	}
	return nil
}
func (s *Service) preview(ctx context.Context, q Request) (Preview, error) {
	s.clear()
	var v Preview
	if err := s.checkPending(); err != nil {
		return v, err
	}
	current, err := s.unchanged(q.Revision)
	if err != nil {
		return v, err
	}
	var p favorites.EditPlan
	switch q.Action {
	case "restore":
		if strings.HasSuffix(q.Generation, ".zip") {
			p, err = favorites.PlanZIPRestore(ctx, s.root, q.Generation, current)
		} else {
			p, err = favorites.PlanRestore(s.root, q.Generation)
		}
	case "removeFolder":
		p, err = favorites.PlanEmptyFolderRemoval(s.root, current, q.Destination)
	default:
		p, err = favorites.PlanEdit(current, s.titles, q.IDs, q.Destination, q.Folder)
	}
	if err != nil {
		return v, err
	}
	if stateID(p.Before) != q.Revision {
		return v, fmt.Errorf("分類が変わりました。もう一度確認してください。")
	}
	if err = limitCheck(s.root, p.After); err != nil {
		return v, err
	}
	v.Token, err = nonce()
	if err != nil {
		return v, err
	}
	v.Warning = p.Diff.Warning
	v.Changes = []Change{}
	for _, c := range p.Diff.Changes {
		from, to := "", ""
		if c.Before != "" {
			from = path.Dir(c.Before)
		}
		if c.After != "" {
			to = path.Dir(c.After)
		}
		if strings.HasPrefix(from, "VRChat/") || strings.HasPrefix(to, "VRChat/") {
			v.Official = true
		}
		v.Changes = append(v.Changes, Change{ID: c.ID, From: from, To: to})
	}
	old := map[string]bool{}
	for _, f := range current.Directories {
		old[f] = true
	}
	for _, f := range p.After.Directories {
		if !old[f] {
			v.Added = append(v.Added, f)
		}
	}
	v.Removed = p.Diff.RemovedDirectories
	s.edit = &p
	s.editToken = v.Token
	return v, nil
}
func (s *Service) open(q Request) error {
	if s.Open == nil {
		return fmt.Errorf("この環境では外部ウィンドウを開けません。")
	}
	target := ""
	switch q.Source {
	case "root":
		target = s.root
	case "favorites":
		target = filepath.Join(s.root, "favorites")
	case "backups":
		target = favorites.BackupDir(s.root)
		if err := safepath.EnsureDir(target); err != nil {
			return fmt.Errorf("ZIP の保存先を準備できません。")
		}
	case "logs":
		target = filepath.Join(s.root, "data", "logs")
	case "folder":
		st, err := s.unchanged(q.Revision)
		if err != nil {
			return err
		}
		for _, d := range st.Directories {
			if d == q.Destination {
				target = filepath.Join(s.root, "favorites", filepath.FromSlash(d))
				break
			}
		}
	case "record", "url":
		if _, ok := s.titles[q.ID]; ok && favorites.ValidID(q.ID) {
			if q.Source == "url" {
				return s.Open("https://vrchat.com/home/world/" + q.ID)
			}
			target = filepath.Join(s.root, "data", "worlds", q.ID)
		}
	}
	if target == "" || safepath.Check(target) != nil {
		return fmt.Errorf("フォルダーを開けません。保存場所を確認してください。")
	}
	return s.Open(target)
}
