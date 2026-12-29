// Package desktop connects the embedded user interface to the same file formats
// and operations as the command line tools.
package desktop

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/archive"
	"github.com/hatolife/VRCWorldStorage/internal/buildinfo"
	"github.com/hatolife/VRCWorldStorage/internal/config"
	"github.com/hatolife/VRCWorldStorage/internal/favorites"
	"github.com/hatolife/VRCWorldStorage/internal/officialsync"
	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/safepath"
	"github.com/hatolife/VRCWorldStorage/internal/syncplan"
	"github.com/hatolife/VRCWorldStorage/internal/thumbnails"
)

type World struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Author       string   `json:"author"`
	Description  string   `json:"description"`
	Status       string   `json:"status"`
	Updated      string   `json:"updated"`
	Created      string   `json:"created"`
	Added        string   `json:"added"`
	FirstSeen    string   `json:"firstSeen"`
	Source       string   `json:"source"`
	Folder       string   `json:"folder"`
	Image        bool     `json:"image"`
	CanFetch     bool     `json:"canFetch"`
	ImageMissing bool     `json:"imageMissing"`
	WorldTags    []string `json:"worldTags"`
	Annotation
}
type Folder struct {
	Path         string `json:"path"`
	Group        string `json:"group,omitempty"`
	Capacity     int    `json:"capacity,omitempty"`
	OfficialName string `json:"officialName,omitempty"`
}
type Point struct {
	Key   string    `json:"key"`
	At    time.Time `json:"at"`
	Count int       `json:"count"`
}
type Change = officialsync.MembershipChange
type Library struct {
	Build            string          `json:"build"`
	Root             string          `json:"root"`
	Worlds           []World         `json:"worlds"`
	Folders          []Folder        `json:"folders"`
	Points           []Point         `json:"points"`
	Preferences      Preferences     `json:"preferences"`
	Revision         string          `json:"revision"`
	PersonalRevision string          `json:"personalRevision"`
	Config           config.Config   `json:"config"`
	ConfigRevision   string          `json:"configRevision"`
	Sources          map[string]bool `json:"sources"`
	HasBaseline      bool            `json:"hasBaseline"`
	Changes          []Change        `json:"changes"`
	Pending          *Recovery       `json:"pending,omitempty"`
	Notices          []string        `json:"notices"`
}
type Recovery struct {
	Done      int      `json:"done"`
	Count     int      `json:"count"`
	Unknown   bool     `json:"unknown"`
	Restoring bool     `json:"restoring"`
	Changes   []Change `json:"changes"`
}

func str(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
func nonempty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}
func stateID(s favorites.State) string { b, _ := json.Marshal(s); return hash(b) }
func hasPicture(root, id string) bool {
	base := filepath.Join(root, "data", "worlds", id, "images")
	if _, err := os.Lstat(base); err != nil {
		return false
	}
	for _, kind := range []string{"thumbnail", "image"} {
		if safepath.Check(filepath.Join(base, kind, "record.json")) == nil {
			return true
		}
	}
	return false
}
func displayWorld(root string, w archive.World, folder string, a Annotation) World {
	v := World{ID: w.ID, Folder: folder, Annotation: a, Name: w.ID, Source: w.FavoriteSource.Source, Image: hasPicture(root, w.ID)}
	if !v.Image && folder != "" {
		url, _ := thumbnails.Source(w)
		v.CanFetch = url != ""
		v.ImageMissing = thumbnails.PreviouslyMissing(root, w.ID, url)
	}
	v.WorldTags = []string{}
	v.FirstSeen = w.FirstSeen.Format(time.RFC3339)
	v.Added = nonempty(str(w.FavoritedAt), str(w.LastKnownFavoritedAt))
	if w.Latest != nil {
		i := w.Latest.Info
		if i.Tags != nil {
			seen := map[string]bool{}
			for _, raw := range *i.Tags {
				tag := strings.TrimSpace(strings.TrimPrefix(raw, "author_tag_"))
				key := strings.ToLower(tag)
				if tag != "" && !seen[key] {
					v.WorldTags = append(v.WorldTags, tag)
					seen[key] = true
				}
			}
		}
		v.Name = nonempty(str(i.Name), w.ID)
		v.Author = str(i.AuthorName)
		v.Description = str(i.Description)
		v.Status = str(i.ReleaseStatus)
		v.Created = str(i.CreatedAt)
		v.Updated = str(i.UpdatedAt)
	}
	return v
}
func groupChanges(base remote.State, desired map[string]string) []Change {
	list := []Change{}
	current := remote.Membership(base)
	for _, id := range syncplan.Affected(base, desired) {
		list = append(list, Change{ID: id, From: current[id], To: desired[id]})
	}
	return list
}
func limitCheck(root string, s favorites.State) error {
	if len(s.Groups) == 0 {
		return nil
	}
	base, err := syncplan.LoadBaseline(officialsync.BaselinePath(root))
	if err != nil {
		return fmt.Errorf("公式グループの同期基準を確認できません。")
	}
	desired, err := syncplan.Desired(s, base)
	if err != nil {
		return fmt.Errorf("公式グループの対応を確認してください。")
	}
	seats := map[string]int{}
	for _, g := range base.Groups {
		seats[g.Key()] = g.Capacity
	}
	for _, group := range desired {
		seats[group]--
		if seats[group] < 0 {
			return fmt.Errorf("公式グループの空きが足りません。別の移動先を選んでください。")
		}
	}
	return nil
}

func (s *Service) library() (Library, error) {
	root := s.root
	v := Library{Build: buildinfo.String(), Root: root, Worlds: []World{}, Folders: []Folder{}, Points: []Point{}, Notices: []string{}, Changes: []Change{}}
	// Both scans validate every path component. Overlap the independent reads
	// without caching path checks across filesystem changes.
	var state favorites.State
	scanned := make(chan error, 1)
	go func() {
		var scanErr error
		state, scanErr = favorites.Scan(root)
		scanned <- scanErr
	}()
	records, err := archive.List(root)
	scanErr := <-scanned
	if err != nil {
		return v, fmt.Errorf("保存済みのワールド情報を読み取れません。data/worlds を確認してください。%w", err)
	}
	cfg, err := config.Load(root)
	if err != nil {
		return v, err
	}
	v.Config = cfg.Config
	v.ConfigRevision = cfg.Revision
	v.Sources = map[string]bool{}
	for k, p := range map[string]string{"vrcx": cfg.Config.Import.VRCXPath, "vrcx0": cfg.Config.Import.VRCX0Path} {
		if p != "" && filepath.IsLocal(filepath.Base(p)) && !strings.HasPrefix(p, `\\`) {
			if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
				v.Sources[k] = true
			}
		}
	}
	book, rev, err := loadBook(root)
	if err != nil {
		v.Notices = append(v.Notices, "個人設定を読み取れません。data/personal.json を確認してください。メモと表示設定の保存を停止しました。")
		book = notebook{1, map[string]Annotation{}, Preferences{"grid", "dark", "recent"}}
	}
	v.Preferences = book.Preferences
	v.PersonalRevision = rev
	if scanErr != nil {
		v.Notices = append(v.Notices, "分類の読み込みに失敗しました。重複や移動したフォルダーを確認してください。"+scanErr.Error())
		state = favorites.State{}
	} else {
		v.Revision = stateID(state)
	}
	if g, _, err := favorites.LoadGenerations(root); err == nil {
		for _, pair := range []struct {
			k string
			p *favorites.Snapshot
		}{{"current", g.Current}, {"previous", g.Previous}, {"daily", g.Daily}} {
			if pair.p != nil {
				v.Points = append(v.Points, Point{pair.k, pair.p.At, len(pair.p.State.Entries)})
			}
		}
	} else {
		v.Notices = append(v.Notices, "復元ポイントが読み取れません。分類の変更を中止してください。")
		v.Revision = ""
	}
	caps := map[string]int{}
	base, err := syncplan.LoadBaseline(officialsync.BaselinePath(root))
	if err == nil {
		v.HasBaseline = true
		for _, g := range base.Groups {
			caps[g.Key()] = g.Capacity
		}
		if v.Revision != "" {
			if desired, e := syncplan.Desired(state, base); e == nil {
				v.Changes = groupChanges(base, desired)
			} else {
				v.Notices = append(v.Notices, "公式グループと保存済みの同期基準が一致しません。")
				v.Revision = ""
			}
		}
	} else if !os.IsNotExist(err) || len(state.Groups) > 0 {
		v.Notices = append(v.Notices, "同期基準を読み取れません。data/sync 内の記録を確認してください。")
		v.Revision = ""
	}
	if j, e := officialsync.Pending(root); e != nil {
		v.Notices = append(v.Notices, "未完了の同期記録が壊れています。記録を保全し、同期を中止してください。")
		v.Revision = ""
	} else if j != nil {
		v.Pending = &Recovery{j.Next, len(j.Plan.Operations), j.Pending, j.Recovering, groupChanges(j.Plan.Remote, j.Plan.Desired)}
	}
	groups := map[string]string{}
	labels, labelErr := favorites.GroupLabels(root)
	if labelErr != nil && scanErr == nil {
		return v, fmt.Errorf("公式グループ名を取得できません。再読み込みしてください。")
	}
	for _, g := range state.Groups {
		groups[g.Path] = g.RemoteType + ":" + g.RemoteGroup
	}
	for _, dir := range state.Directories {
		if dir == "VRChat" {
			continue
		}
		key := groups[dir]
		v.Folders = append(v.Folders, Folder{dir, key, caps[key], labels[key]})
	}
	entries := map[string]string{}
	for _, e := range state.Entries {
		entries[e.ID] = e.Path
	}
	titles := map[string]string{}
	for _, record := range records {
		id := record.ID
		folder := ""
		if p := entries[id]; p != "" {
			folder = path.Dir(p)
		}
		w := displayWorld(root, record, folder, book.Worlds[id])
		v.Worlds = append(v.Worlds, w)
		titles[id] = w.Name
		delete(entries, id)
	}
	// Unknown shortcuts are visible, but detaching them would lose their sole reference.
	for id, p := range entries {
		v.Worlds = append(v.Worlds, World{ID: id, Name: strings.TrimSuffix(path.Base(p), path.Ext(p)), Folder: path.Dir(p), Annotation: book.Worlds[id]})
	}
	if len(entries) > 0 {
		v.Notices = append(v.Notices, "保存情報のないショートカットがあります。先に取得元からワールドを取り込んでください。")
	}
	sort.Slice(v.Worlds, func(i, j int) bool { return v.Worlds[i].ID < v.Worlds[j].ID })
	s.titles = titles
	return v, nil
}
