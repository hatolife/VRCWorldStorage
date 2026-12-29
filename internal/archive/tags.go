package archive

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/raw"
	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/safepath"
	"github.com/hatolife/VRCWorldStorage/internal/vrcx"
)

// Nil means unobserved. An empty array is a successful observation.
func NeedsTags(w World) bool {
	return w.Latest != nil && w.Latest.Info.ReleaseStatus != nil &&
		*w.Latest.Info.ReleaseStatus == "public" && w.Latest.Info.Tags == nil
}

// Check the on-disk record before any world ID is sent to the broker.
func CheckTagTarget(root, id string) error {
	if !remote.ValidWorld(id) {
		return fmt.Errorf("ワールド ID が不正です。")
	}
	w, err := read(filepath.Join(root, "data", "worlds", id, "world.json"), id)
	if err != nil || !NeedsTags(w) {
		return fmt.Errorf("公開状態またはタグが変更されました。一覧を再読み込みしてください。")
	}
	return nil
}

// FillTags stores only the selected tag field. A detail request does not
// establish a favorite, change its observation time, or replace other fields.
func FillTags(root, id, snapshot string, tags []string) error {
	if !remote.ValidWorld(id) || tags == nil || !(vrcx.World{Tags: &tags}).ValidTags() {
		return fmt.Errorf("ワールドタグの応答が不正です。")
	}
	dir := filepath.Join(root, "data", "worlds")
	if err := safepath.Check(dir); err != nil {
		return err
	}
	lock := filepath.Join(dir, ".import.lock")
	f, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("archive lock: %w", err)
	}
	defer os.Remove(lock)
	if err := f.Close(); err != nil {
		return err
	}
	file := filepath.Join(dir, id, "world.json")
	w, err := read(file, id)
	if err != nil {
		return err
	}
	if !NeedsTags(w) {
		return fmt.Errorf("タグの保存対象が変更されました。")
	}
	before, err := json.Marshal(w)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(struct {
		ID   string   `json:"id"`
		Tags []string `json:"tags"`
	}{id, tags})
	if err != nil {
		return err
	}
	m := raw.Manifest{SchemaVersion: 1, Source: "vrchat-tags", SnapshotID: snapshot, AcquiredAt: time.Now(), Scope: "world-tags", Complete: true, Files: []raw.File{raw.Entry("tags.json", payload)}}
	if _, err = raw.Save(root, m, map[string][]byte{"tags.json": payload}); err != nil {
		return err
	}
	w.Latest.Info.Tags = &tags
	w.LatestFieldSources["tags"] = Provenance{m.Source, m.SnapshotID, m.AcquiredAt}
	return write(file, w, before)
}
