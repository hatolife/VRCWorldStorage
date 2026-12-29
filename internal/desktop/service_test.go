package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/app"
	"github.com/hatolife/VRCWorldStorage/internal/archive"
	"github.com/hatolife/VRCWorldStorage/internal/authbroker"
	"github.com/hatolife/VRCWorldStorage/internal/officialsync"
	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/thumbnails"
	"github.com/hatolife/VRCWorldStorage/internal/vrchatapi"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
)

const worldID = "wrld_00000000-0000-0000-0000-000000000001"

func succeeds(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}

func serviceForTest(t *testing.T) *Service {
	t.Helper()
	root := t.TempDir()
	s, e := New(app.Context{Root: root}, root, nil, true)
	succeeds(t, e)
	return s
}

func call(t *testing.T, s *Service, q Request) any {
	t.Helper()
	r, e := s.execute(context.Background(), q)
	succeeds(t, e)
	return r
}
func rejected(t *testing.T, s *Service, q Request) {
	t.Helper()
	if _, e := s.execute(context.Background(), q); e == nil {
		t.Fatal("accepted", q.Action)
	}
}

func TestPersonalFile(t *testing.T) {
	s := serviceForTest(t)
	v := call(t, s, Request{Action: "library"}).(Library)
	if len(v.Worlds) != 0 || v.Preferences.View != "grid" || v.PersonalRevision != "missing" || v.HasBaseline {
		t.Fatal(v)
	}
	q := Request{Action: "preferences", Revision: "missing", Preferences: &Preferences{"list", "light", "author"}}
	rev := call(t, s, q).(string)
	rejected(t, s, q)
	s.titles[worldID] = "saved"
	q = Request{Action: "annotate", ID: worldID, Revision: rev, Note: &Annotation{true, "冬の記録\n<text>", []string{"朝", "森"}}}
	call(t, s, q)
	rejected(t, s, q)
	b, rev, e := loadBook(s.root)
	succeeds(t, e)
	if !reflect.DeepEqual(*q.Note, b.Worlds[worldID]) || b.Preferences.Theme != "light" {
		t.Fatal("lost settings")
	}
	q.Revision = rev
	for _, invalid := range []Annotation{{Tags: []string{"a", "A"}}, {Tags: []string{" "}}, {Memo: strings.Repeat("字", 8001)}} {
		q.Note = &invalid
		rejected(t, s, q)
	}
	file := filepath.Join(s.root, "data", "personal.json")
	original := []byte(`{"schemaVersion":1,"unrecognized":true}`)
	succeeds(t, os.WriteFile(file, original, 0600))
	rejected(t, s, q)
	after, e := os.ReadFile(file)
	succeeds(t, e)
	if string(after) != string(original) {
		t.Fatal("overwrote unknown data")
	}
	v = call(t, s, Request{Action: "library"}).(Library)
	if len(v.Notices) == 0 || v.PersonalRevision != "" {
		t.Fatal("missing warning")
	}
}

func TestBridgeValidation(t *testing.T) {
	s := serviceForTest(t)
	for _, msg := range []string{`{}`, `{"seq":1,"action":"library","password":"bad"}`, `{"seq":1,"action":"library"}{}`, `{"seq":1,"action":"unknown"}`, `{"seq":1,"action":"sync"}`} {
		if s.Handle(context.Background(), msg).Error == "" {
			t.Fatal("accepted invalid request")
		}
	}
	r := s.Handle(context.Background(), `{"seq":20,"action":"library"}`)
	if r.Seq != 20 || r.Error != "" {
		t.Fatal(r)
	}
	v := r.Result.(Library)
	var opened []string
	s.Open = func(p string) error { opened = append(opened, p); return nil }
	rejected(t, s, Request{Action: "open", Source: "url", ID: "https://example.invalid/"})
	rejected(t, s, Request{Action: "open", Source: "folder", Destination: "../../", Revision: v.Revision})
	rejected(t, s, Request{Action: "import", Source: "..", Revision: v.Revision})
	rejected(t, s, Request{Action: "official", Revision: v.Revision})
	rejected(t, s, Request{Action: "login"})
	rejected(t, s, Request{Action: "thumbnails", Revision: v.Revision, Limit: 2})
	s.mu.Lock()
	if s.Handle(context.Background(), `{"seq":2,"action":"library"}`).Error == "" {
		t.Error("concurrent action")
	}
	s.mu.Unlock()
	if len(opened) != 0 {
		t.Fatal("opened unexpected target")
	}
	call(t, s, Request{Action: "open", Source: "favorites"})
	if opened[0] != filepath.Join(s.root, "favorites") {
		t.Fatal("wrong folder")
	}
}

func TestSelectedThumbnail(t *testing.T) {
	s := serviceForTest(t)
	v := call(t, s, Request{Action: "library"}).(Library)
	s.titles[worldID] = "保存済み"
	var calls []bool
	var events []thumbnails.Progress
	s.ImageProgress = func(p thumbnails.Progress) { events = append(events, p) }
	saved := thumbnails.Progress{Current: 1, Total: 1, Downloaded: 1, SavedID: worldID}
	s.fetch = func(_ context.Context, root string, options thumbnails.Options) (thumbnails.Result, error) {
		if !reflect.DeepEqual(options.IDs, []string{worldID}) || options.Limit != 1 || root != s.root {
			t.Fatal("incorrect download scope")
		}
		calls = append(calls, options.Apply)
		options.Progress(saved)
		return thumbnails.Result{Requests: 1, Downloaded: 1}, nil
	}
	q := Request{Action: "thumbnails", Revision: v.Revision, IDs: []string{worldID}, Limit: 1}
	rejected(t, s, q)
	s.offline = false
	call(t, s, q)
	q.Limit = 2
	rejected(t, s, q)
	q.IDs = []string{worldID, worldID}
	rejected(t, s, q)
	q.IDs = []string{"../invalid"}
	q.Limit = 1
	rejected(t, s, q)
	q.IDs = nil
	rejected(t, s, q)
	if !reflect.DeepEqual(calls, []bool{true}) || !reflect.DeepEqual(events, []thumbnails.Progress{saved}) {
		t.Fatalf("incorrect download scope %v", calls)
	}
}

func TestStopActiveImageRequest(t *testing.T) {
	s := serviceForTest(t)
	s.offline = false
	v := call(t, s, Request{Action: "library"}).(Library)
	s.titles[worldID] = "写真"
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	started := make(chan struct{})
	s.fetch = func(ctx context.Context, _ string, _ thumbnails.Options) (thumbnails.Result, error) {
		close(started)
		<-ctx.Done()
		return thumbnails.Result{Downloaded: 1}, ctx.Err()
	}
	response := make(chan Response, 1)
	go func() {
		response <- s.Handle(ctx, fmt.Sprintf(`{"seq":1,"action":"thumbnails","limit":1,"ids":[%q],"revision":%q}`, worldID, v.Revision))
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("image request never started")
	}
	if r := s.Handle(ctx, fmt.Sprintf(`{"seq":4,"action":"annotate","id":%q,"revision":"missing","note":{"memo":"写真"}}`, worldID)); r.Error != "" {
		t.Fatal("blocked memo", r)
	}
	for _, msg := range []string{`{"seq":5,"action":"official"}`, fmt.Sprintf(`{"seq":6,"action":"thumbnails","limit":1,"ids":[%q],"revision":%q}`, worldID, v.Revision)} {
		if r := s.Handle(ctx, msg); r.Error == "" {
			t.Fatal("concurrent operation allowed", r)
		}
	}
	const stop = `{"seq":2,"action":"cancelDownload"}`
	if s.Handle(ctx, stop).Result != true {
		t.Fatal("stop request ignored")
	}
	r := <-response
	summary, ok := r.Result.(ImageSummary)
	if !ok || r.Error != "" || !summary.Cancelled || summary.Downloaded != 1 || s.Handle(ctx, stop).Result != false {
		t.Fatal("bad cancellation", r)
	}
}

type fakeBroker struct {
	detail  func(context.Context, string) (vrcx.World, bool, error)
	state   remote.State
	writes  int
	allowed bool
	fail    bool
}

func (f *fakeBroker) ReadWorld(ctx context.Context, id string) (vrcx.World, bool, error) {
	if f.detail == nil {
		return vrcx.World{}, false, fmt.Errorf("unexpected detail")
	}
	return f.detail(ctx, id)
}
func (f *fakeBroker) Read(context.Context) (remote.State, error) {
	return remote.Normalize(f.state), nil
}
func (f *fakeBroker) World(_ context.Context, id string) (remote.World, error) {
	return remote.World{ID: id, Name: "saved"}, nil
}
func (f *fakeBroker) Bind(_ context.Context, a string, w bool) error {
	if a != f.state.Account {
		return errors.New("account")
	}
	f.allowed = w
	return nil
}
func (f *fakeBroker) Status(context.Context) (authbroker.Response, error) {
	return authbroker.Response{State: "authenticated", Capabilities: []string{"world-tags"}}, nil
}
func (f *fakeBroker) Ensure(ctx context.Context) (authbroker.Response, error) { return f.Status(ctx) }
func (f *fakeBroker) Stop(context.Context) error                              { return fmt.Errorf("unexpected logout") }
func (f *fakeBroker) Close()                                                  {}
func (f *fakeBroker) Add(_ context.Context, id, g string) (remote.Favorite, error) {
	if !f.allowed || id != worldID || len(f.state.Favorites) != 0 {
		return remote.Favorite{}, fmt.Errorf("invalid add")
	}
	if f.fail {
		return remote.Favorite{}, remote.StatusError{Code: 429}
	}
	f.writes++
	r := remote.Favorite{ID: "fvrt_00000000-0000-0000-0000-000000000009", World: id, Group: g}
	f.state.Favorites = append(f.state.Favorites, r)
	return r, nil
}
func (f *fakeBroker) Delete(_ context.Context, id string) error {
	if !f.allowed || len(f.state.Favorites) != 1 || f.state.Favorites[0].ID != id {
		return fmt.Errorf("invalid delete")
	}
	f.writes++
	f.state.Favorites = []remote.Favorite{}
	return nil
}

func fakeService(t *testing.T) (*Service, *fakeBroker) {
	s := serviceForTest(t)
	s.offline = false
	b := &fakeBroker{state: remote.State{
		Account: "usr_00000000-0000-0000-0000-000000000001", Complete: true,
		Groups:    []remote.Group{{Type: "world", Name: "worlds1", Capacity: 100}, {Type: "world", Name: "worlds2", Capacity: 100}},
		Favorites: []remote.Favorite{{ID: "fvrt_00000000-0000-0000-0000-000000000001", World: worldID, Group: "world:worlds1"}},
	}}
	s.connect = func(context.Context) (broker, error) { return b, nil }
	s.start = s.connect
	count := 0
	s.run = func(ctx context.Context, tool string, args []string, dest any) error {
		compare := reflect.DeepEqual(args, []string{"--apply", "--read-only", "--window", "--compare-only"})
		if tool != "auth-session" || (!compare && !reflect.DeepEqual(args, []string{"--apply", "--read-only", "--window"})) {
			t.Fatalf("unapproved tool %s %v", tool, args)
		}
		count++
		name := "星と海"
		tags := []string{"author_tag_夜空", "author_tag_夜空", "author_tag_Ocean"}
		snap := vrchatapi.Snapshot{State: b.state, Worlds: map[string]vrcx.World{worldID: {CacheFound: true, Name: &name, Tags: &tags}}, Unavailable: []string{}, GroupNames: map[string]string{"world:worlds1": "星空"}}
		dir, e := vrchatapi.SaveSnapshot(s.root, fmt.Sprintf("f%d", count), snap)
		succeeds(t, e)
		_, e = archive.Import(ctx, s.root, dir, nil)
		succeeds(t, e)
		var plan officialsync.Result
		if compare {
			plan, e = officialsync.Compare(ctx, s.root, dir)
		} else {
			plan, e = officialsync.Prepare(ctx, s.root, dir, nil)
		}
		if e != nil {
			return e
		}
		*dest.(*officialResult) = officialResult{Authenticated: true, Groups: 2, Favorites: 1, Sync: plan}
		return nil
	}
	return s, b
}

func TestLoginOnly(t *testing.T) {
	s, b := fakeService(t)
	call(t, s, Request{Action: "login"})
	if call(t, s, Request{Action: "session"}).(LoginStatus).State != "authenticated" || b.writes != 0 || b.allowed || call(t, s, Request{Action: "library"}).(Library).HasBaseline {
		t.Fatal("authentication must not import or request write access")
	}
}

func TestComparisonShowsRemoteChangesWithoutCreatingPlan(t *testing.T) {
	s, b := fakeService(t)
	reload := func() Library { return call(t, s, Request{Action: "library"}).(Library) }
	v := reload()
	call(t, s, Request{Action: "official", Revision: v.Revision})
	v = reload()
	before, err := os.ReadFile(officialsync.BaselinePath(s.root))
	succeeds(t, err)
	b.state.Favorites[0].Group = "world:worlds2"
	view := call(t, s, Request{Action: "official", Revision: v.Revision}).(SyncReview)
	if len(view.Changes) != 1 || view.Changes[0].From != "world:worlds2" || view.Changes[0].To != "world:worlds1" || view.Token != "" || b.writes != 0 {
		t.Fatal(view)
	}
	after, err := os.ReadFile(officialsync.BaselinePath(s.root))
	succeeds(t, err)
	plans, err := filepath.Glob(filepath.Join(s.root, "data", "sync", "plan-*.json"))
	succeeds(t, err)
	if string(before) != string(after) || len(plans) != 0 {
		t.Fatal("comparison changed baseline or planned a write")
	}
	rejected(t, s, Request{Action: "official", Revision: v.Revision, Source: "apply"})
	if b.writes != 0 || s.plan != nil {
		t.Fatal("drift permitted a write")
	}
}

func TestOfficialReviewAndRecovery(t *testing.T) {
	for _, mode := range []string{"complete", "interrupted", "stale"} {
		t.Run(mode, func(t *testing.T) {
			s, b := fakeService(t)
			refresh := func() Library { return call(t, s, Request{Action: "library"}).(Library) }
			v := refresh()
			first := call(t, s, Request{Action: "official", Revision: v.Revision}).(SyncReview)
			if first.Token != "" || len(first.Changes) != 0 {
				t.Fatal(first)
			}
			v = refresh()
			raw, _ := json.Marshal(v)
			if strings.Contains(string(raw), "usr_") || strings.Contains(string(raw), "fvrt_") || len(v.Worlds) != 1 || !v.HasBaseline {
				t.Fatal("bad library")
			}
			dest := ""
			if !reflect.DeepEqual(v.Worlds[0].WorldTags, []string{"夜空", "Ocean"}) {
				t.Fatal("world tags not retained")
			}
			for _, f := range v.Folders {
				if f.Group == "world:worlds1" && (f.OfficialName != "星空" || f.Path != "VRChat/01_星空") {
					t.Fatal("group display label lost")
				}
				if f.Group == "world:worlds2" {
					dest = f.Path
				}
			}
			if dest == "" {
				t.Fatal("missing group")
			}
			q := Request{Action: "move", Revision: v.Revision, Destination: dest, IDs: []string{worldID}}
			preview := call(t, s, q).(Preview)
			if len(preview.Changes) != 1 || !preview.Official {
				t.Fatal(preview)
			}
			rejected(t, s, Request{Action: "applyEdit", Token: "invalid"})
			call(t, s, Request{Action: "applyEdit", Token: preview.Token})
			rejected(t, s, Request{Action: "applyEdit", Token: preview.Token})
			rejected(t, s, q)
			v = refresh()
			if len(v.Changes) != 1 || v.Changes[0].To != "world:worlds2" {
				t.Fatal(v.Changes)
			}
			read := call(t, s, Request{Action: "official", Revision: v.Revision}).(SyncReview)
			if read.Token != "" || len(read.Changes) != 1 || s.plan != nil {
				t.Fatal("comparison authorized writes")
			}
			plan := call(t, s, Request{Action: "official", Revision: v.Revision, Source: "apply"}).(SyncReview)
			if plan.Count != 2 || plan.Token == "" || len(plan.Changes) != 1 || b.writes != 0 {
				t.Fatal("preview wrote data")
			}
			rejected(t, s, Request{Action: "sync", Token: preview.Token})
			apply := Request{Action: "sync", Token: plan.Token}
			if mode == "stale" {
				refresh()
				rejected(t, s, apply)
				if b.writes != 0 {
					t.Fatal("unexpected write")
				}
				return
			}
			if mode == "interrupted" {
				b.fail = true
				rejected(t, s, apply)
				v = refresh()
				if v.Pending == nil {
					t.Fatal("no pending journal")
				}
				rejected(t, s, Request{Action: "move", IDs: []string{worldID}, Destination: "Local", Revision: v.Revision})
				b.fail = false
				review := call(t, s, Request{Action: "recovery"}).(RecoveryReview)
				if review.Unconfirmed == nil || *review.Unconfirmed != (Change{ID: worldID, From: "", To: "world:worlds2"}) || review.Original != "world:worlds1" {
					t.Fatal("missing pending operation and original destination", review)
				}
				call(t, s, Request{Action: "rollback", Token: review.Token})
				if refresh().Pending != nil || remote.Membership(b.state)[worldID] != "world:worlds1" {
					t.Fatal("rollback failed")
				}
				return
			}
			call(t, s, apply)
			rejected(t, s, apply)
			if b.writes != 2 || len(refresh().Changes) != 0 || remote.Membership(b.state)[worldID] != "world:worlds2" {
				t.Fatal("sync was not applied exactly once")
			}
		})
	}
}
