package vrchatapi

import (
	"fmt"
	"sort"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/raw"
)

type PageTarget struct {
	WorldID string `json:"worldId"`
	URL string `json:"url"`
	DetailStatus string `json:"detailStatus"`
}

type PagePlan struct {
	SchemaVersion int `json:"schemaVersion"`
	SnapshotID string `json:"snapshotId"`
	AcquiredAt time.Time `json:"acquiredAt"`
	Targets []PageTarget `json:"targets"`
	DetailAvailable int `json:"detailAvailable"`
	DetailUnavailable int `json:"detailUnavailable"`
	PageCaptureImplemented bool `json:"pageCaptureImplemented"`
}

// 検証済み所属原本からページ取得対象を列挙する。ネットワーク通信は行わない。
func BuildPagePlan(dir string) (PagePlan, error) {
	m, payload, err := raw.Load(dir)
	if err != nil { return PagePlan{}, err }
	if m.Scope != "favorites" { return PagePlan{}, fmt.Errorf("対象範囲が不正です。") }
	s, err := DecodeSnapshot(m, payload)
	if err != nil { return PagePlan{}, err }
	p := PagePlan{SchemaVersion: 1, SnapshotID: m.SnapshotID, AcquiredAt: m.AcquiredAt, Targets: []PageTarget{}, PageCaptureImplemented:true}
	for _, f := range s.State.Favorites {
		t := PageTarget{WorldID: f.World, URL: "https://vrchat.com/home/world/" + f.World, DetailStatus: "unavailable"}
		if _, ok := s.Worlds[f.World]; ok {
			t.DetailStatus = "available"
			p.DetailAvailable++
		} else {
			p.DetailUnavailable++
		}
		p.Targets = append(p.Targets, t)
	}
	sort.Slice(p.Targets, func(i, j int) bool { return p.Targets[i].WorldID < p.Targets[j].WorldID })
	return p, nil
}
