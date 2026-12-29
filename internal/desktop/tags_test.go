package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/archive"
	"github.com/hatolife/VRCWorldStorage/internal/favorites"
	"github.com/hatolife/VRCWorldStorage/internal/officialsync"
	"github.com/hatolife/VRCWorldStorage/internal/raw"
	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/vrchatapi"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
)

func tagFixture(t *testing.T) (*Service, *fakeBroker, Request, []string) {
	t.Helper()
	s, b := fakeService(t)
	const n = 6
	export := vrcx.Export{SchemaVersion: 1, Source: "VRCX", FavoriteCount: n, WorldCount: n, Groups: map[string][]vrcx.Membership{}, Worlds: map[string]vrcx.World{}}
	ids := []string{}
	for i := 1; i <= n; i++ {
		id := fmt.Sprintf("wrld_00000000-0000-0000-0000-%012d", i)
		name := fmt.Sprintf("景観%d", i)
		status := "public"
		if i == 5 {
			status = "private"
		}
		export.Groups["景観"] = append(export.Groups["景観"], vrcx.Membership{WorldID: id})
		export.Worlds[id] = vrcx.World{CacheFound: true, Name: &name, ReleaseStatus: &status}
		ids = append(ids, id)
	}
	data, err := json.Marshal(export)
	succeeds(t, err)
	m := raw.Manifest{SchemaVersion: 1, Source: "vrcx", SnapshotID: "first", AcquiredAt: time.Now(), Scope: "favorites", Complete: true, Files: []raw.File{raw.Entry("favorites.json", data)}}
	dir, err := raw.Save(s.root, m, map[string][]byte{"favorites.json": data})
	succeeds(t, err)
	_, err = archive.Import(context.Background(), s.root, dir, nil)
	succeeds(t, err)
	for i, id := range ids[:5] {
		_, err = favorites.Add(s.root, "景観", id, fmt.Sprintf("景観%d", i+1))
		succeeds(t, err)
	}
	v := call(t, s, Request{Action: "library"}).(Library)
	for _, item := range v.Worlds {
		if item.NeedsTags != (item.ID != ids[4] && item.ID != ids[5]) {
			t.Fatal("incorrect eligibility")
		}
	}
	q := Request{Action: "worldTags", Revision: v.Revision, IDs: ids[:4], Limit: 4}
	return s, b, q, ids
}

func TestTagDownloadScopeAndStorage(t *testing.T) {
	s, b, q, ids := tagFixture(t)
	var events []TagProgress
	var requested []string
	s.TagProgress = func(p TagProgress) { events = append(events, p) }
	b.detail = func(ctx context.Context, id string) (vrcx.World, bool, error) {
		requested = append(requested, id)
		status := "public"
		title := "do not store"
		tags := []string{"author_tag_深海", "author_tag_深海", "author_tag_Sky"}
		switch id {
		case ids[1]:
			tags = []string{}
		case ids[2]:
			status = "private"
		case ids[3]:
			return vrcx.World{}, false, nil
		}
		return vrcx.World{Name: &title, ReleaseStatus: &status, Tags: &tags}, true, nil
	}
	for _, bad := range [][]string{{ids[4]}, {ids[5]}, {ids[0], ids[4]}, {ids[0], ids[0]}, {"../bad"}, {}} {
		r := q
		r.IDs = bad
		r.Limit = len(bad)
		rejected(t, s, r)
	}
	s.offline = true
	rejected(t, s, q)
	s.offline = false
	if len(requested) != 0 {
		t.Fatal("invalid selection contacted broker")
	}
	before, err := archive.List(s.root)
	succeeds(t, err)
	summary := call(t, s, q).(TagSummary)
	if summary != (TagSummary{Saved: 2, Skipped: 2}) || !reflect.DeepEqual(requested, q.IDs) || b.writes != 0 || b.allowed {
		t.Fatal(summary)
	}
	if len(events) != 4 || events[0].SavedID != ids[0] || !reflect.DeepEqual(events[0].Tags, []string{"深海", "Sky"}) || events[1].SavedID != ids[1] || events[2].SavedID != "" || events[3].SavedID != "" {
		t.Fatal(events)
	}
	after, err := archive.List(s.root)
	succeeds(t, err)
	for i := 0; i < 2; i++ {
		w := &after[i]
		src := w.LatestFieldSources["tags"]
		manifest, files, err := raw.Load(filepath.Join(s.root, "data", "raw", "vrchat-tags", src.SnapshotID))
		succeeds(t, err)
		if src.Source != "vrchat-tags" || manifest.Scope != "world-tags" || len(files) != 1 || strings.Contains(string(files["tags.json"]), "do not store") || w.Latest.Info.Tags == nil {
			t.Fatal("wrong raw data")
		}
		w.Latest.Info.Tags = nil
		delete(w.LatestFieldSources, "tags")
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatal("tags changed unrelated fields or favorites")
	}
	rejected(t, s, q)
	if len(requested) != 4 {
		t.Fatal("already read world was fetched again")
	}
	v := call(t, s, Request{Action: "library"}).(Library)
	for _, w := range v.Worlds {
		if w.NeedsTags != (w.ID == ids[2] || w.ID == ids[3]) {
			t.Fatal("empty array or unavailable tags treated incorrectly")
		}
	}
}

func TestTagDownloadStopsWithoutLosingCompletedWork(t *testing.T) {
	for _, reason := range []string{"cancel", "limit", "invalid"} {
		t.Run(reason, func(t *testing.T) {
			s, b, q, _ := tagFixture(t)
			count := 0
			b.detail = func(ctx context.Context, id string) (vrcx.World, bool, error) {
				count++
				status := "public"
				tags := []string{"author_tag_Sky"}
				if count == 2 {
					if reason == "limit" {
						return vrcx.World{}, false, remote.StatusError{Code: 429}
					}
					tags = []string{strings.Repeat("a", 513)}
				}
				return vrcx.World{ReleaseStatus: &status, Tags: &tags}, true, nil
			}
			s.TagProgress = func(p TagProgress) {
				if reason == "cancel" && s.Handle(context.Background(), `{"seq":5,"action":"cancelDownload"}`).Result != true {
					t.Fatal("stop ignored")
				}
			}
			result, err := s.execute(context.Background(), q)
			if reason == "cancel" {
				if err != nil || count != 1 || !result.(TagSummary).Cancelled {
					t.Fatal(err, result)
				}
			} else if err == nil || count != 2 {
				t.Fatal("did not stop at first error")
			}
			data, err := archive.List(s.root)
			succeeds(t, err)
			if data[0].Latest.Info.Tags == nil || data[1].Latest.Info.Tags != nil || b.writes != 0 {
				t.Fatal("incorrect partial save")
			}
		})
	}
}

func TestTagAccountMismatch(t *testing.T) {
	s, b := fakeService(t)
	name, status := "空", "public"
	snap := vrchatapi.Snapshot{State: b.state, Worlds: map[string]vrcx.World{worldID: {CacheFound: true, Name: &name, ReleaseStatus: &status}}, Unavailable: []string{}}
	dir, err := vrchatapi.SaveSnapshot(s.root, "base", snap)
	succeeds(t, err)
	_, err = archive.Import(context.Background(), s.root, dir, nil)
	succeeds(t, err)
	_, err = officialsync.Compare(context.Background(), s.root, dir)
	succeeds(t, err)
	v := call(t, s, Request{Action: "library"}).(Library)
	b.state.Account = "usr_00000000-0000-0000-0000-000000000002"
	b.detail = func(context.Context, string) (vrcx.World, bool, error) {
		t.Fatal("wrong account received world ID")
		return vrcx.World{}, false, nil
	}
	rejected(t, s, Request{Action: "worldTags", Revision: v.Revision, IDs: []string{worldID}, Limit: 1})
	if _, err = os.Stat(filepath.Join(s.root, "data", "raw", "vrchat-tags")); !os.IsNotExist(err) {
		t.Fatal("unexpected save")
	}
}
