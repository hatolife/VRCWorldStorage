package raw

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/hatolife/VRCWorldStorage/internal/safepath"
)

// LatestLocal は現在の作業ルートの各取得元から最新の原本を選ぶ。
// 確定済み原本の破損を隠して古い原本にフォールバックしない。
func LatestLocal(root string, accept func(Manifest, map[string][]byte) error) ([]Candidate, error) {
	out := []Candidate{}
	for _, source := range []string{"vrcx", "vrcx0"} {
		dir := filepath.Join(root, "data", "raw", source)
		if err := safepath.Check(dir); err != nil {
			if os.IsNotExist(err) { continue }
			return nil, err
		}
		entries, err := os.ReadDir(dir)
		if err != nil { return nil, err }
		var latest *Candidate
		for _, e := range entries {
			if !idPattern.MatchString(e.Name()) { continue }
			path := filepath.Join(dir, e.Name())
			m, p, err := Load(path)
			if err == nil && (m.Source != source || m.SnapshotID != e.Name()) { err = fmt.Errorf("snapshot identity mismatch") }
			if err == nil { err = accept(m, p) }
			if err != nil { return nil, fmt.Errorf("snapshot %q: %w", path, err) }
			if latest == nil || m.AcquiredAt.After(latest.Manifest.AcquiredAt) || (m.AcquiredAt.Equal(latest.Manifest.AcquiredAt) && path < latest.Dir) {
				latest = &Candidate{Dir: path, Manifest: m}
			}
		}
		if latest != nil { out = append(out, *latest) }
	}
	if len(out) == 0 { return nil, fmt.Errorf("no local snapshots; run 04 or 05 first") }
	sort.Slice(out, func(i, j int) bool {
		if out[i].Manifest.AcquiredAt.Equal(out[j].Manifest.AcquiredAt) { return out[i].Dir < out[j].Dir }
		return out[i].Manifest.AcquiredAt.Before(out[j].Manifest.AcquiredAt)
	})
	return out, nil
}
