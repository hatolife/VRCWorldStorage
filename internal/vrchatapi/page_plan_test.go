package vrchatapi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
)

func TestBuildPagePlan(t *testing.T) {
	const account = "usr_00000000-0000-0000-0000-000000000001"
	const first = "wrld_00000000-0000-0000-0000-000000000001"
	const second = "wrld_00000000-0000-0000-0000-000000000002"
	name := "合成ワールド"
	s := Snapshot{
		State: remote.State{
			Account: account, Complete: true,
			Groups: []remote.Group{{Type: "world", Name: "worlds1", Capacity: 32}},
			Favorites: []remote.Favorite{
				{ID: "fvrt_00000000-0000-0000-0000-000000000002", World: second, Group: "world:worlds1"},
				{ID: "fvrt_00000000-0000-0000-0000-000000000001", World: first, Group: "world:worlds1"},
			},
		},
		Worlds: map[string]vrcx.World{first: {Name: &name, CacheFound: true}},
		Unavailable: []string{second},
	}
	dir, err := SaveSnapshot(t.TempDir(), "page-plan", s)
	if err != nil { t.Fatal(err) }
	p, err := BuildPagePlan(dir)
	if err != nil { t.Fatal(err) }
	if p.SnapshotID != "page-plan" || p.AcquiredAt.IsZero() || p.SchemaVersion != 1 || !p.PageCaptureImplemented || p.DetailAvailable != 1 || p.DetailUnavailable != 1 || len(p.Targets) != 2 { t.Fatalf("unexpected plan: %+v", p) }
	if p.Targets[0] != (PageTarget{WorldID: first, URL: "https://vrchat.com/home/world/" + first, DetailStatus: "available"}) || p.Targets[1] != (PageTarget{WorldID: second, URL: "https://vrchat.com/home/world/" + second, DetailStatus: "unavailable"}) { t.Fatalf("unexpected targets: %+v", p.Targets) }
	b, err := json.Marshal(p)
	if err != nil { t.Fatal(err) }
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(b, &fields); err != nil { t.Fatal(err) }
	if _, exists := fields["account"]; exists { t.Fatal("account exposed") }
	if err := os.WriteFile(filepath.Join(dir, "worlds.json"), []byte("{}"), 0600); err != nil { t.Fatal(err) }
	if _, err := BuildPagePlan(dir); err == nil { t.Fatal("corrupt snapshot accepted") }
}

func TestBuildEmptyPagePlan(t *testing.T) {
	s := Snapshot{State: remote.State{Account: "usr_00000000-0000-0000-0000-000000000001", Complete: true, Groups: []remote.Group{}, Favorites: []remote.Favorite{}}, Worlds: map[string]vrcx.World{}, Unavailable: []string{}}
	dir, err := SaveSnapshot(t.TempDir(), "empty", s)
	if err != nil { t.Fatal(err) }
	p, err := BuildPagePlan(dir)
	if err != nil || p.Targets == nil || len(p.Targets) != 0 || p.DetailAvailable != 0 || p.DetailUnavailable != 0 { t.Fatalf("unexpected empty plan: %+v %v", p, err) }
}
