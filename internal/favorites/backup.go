package favorites

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/safepath"
)

// ZIPs are independent, immutable exports. Saving one never advances a
// checkpoint, reads a network resource or changes an official baseline.
type Backup struct {
	Name  string    `json:"name"`
	Scope string    `json:"scope"`
	At    time.Time `json:"at"`
	Bytes int64     `json:"bytes"`
	Count int       `json:"count"`
}
type backupManifest struct {
	Version  int               `json:"schemaVersion"`
	Scope    string            `json:"scope"`
	Account  string            `json:"account,omitempty"`
	Snapshot Snapshot          `json:"snapshot"`
	Files    map[string]string `json:"files"`
}

var archiveName = regexp.MustCompile(`^(VRChat|Library)-[0-9]{8}-[0-9]{6}-[0-9]{9}\.zip$`)

const maxManifest = 32 << 20
const maxPart = 64 << 20
const maxArchive = 16 << 30

func BackupDir(root string) string { return filepath.Join(root, "data", "backups") }

func ListBackups(root string) ([]Backup, error) {
	out := []Backup{}
	dir := BackupDir(root)
	if err := safepath.Check(dir); os.IsNotExist(err) {
		return out, nil
	} else if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, de := range entries {
		file := de.Name()
		if !archiveName.MatchString(file) || safepath.Check(filepath.Join(dir, file)) != nil {
			continue
		}
		st, err := de.Info()
		if err != nil || !st.Mode().IsRegular() {
			continue
		}
		scope, _, _ := strings.Cut(file, "-")
		out = append(out, Backup{Name: file, Scope: scope, At: st.ModTime(), Bytes: st.Size()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	return out, nil
}

func scopedState(s State, scope string) State {
	if scope == "Library" {
		return s
	}
	target := State{Directories: []string{}, Entries: []Entry{}, Groups: s.Groups}
	for _, d := range s.Directories {
		if !strings.HasPrefix(d, "Local/") {
			target.Directories = append(target.Directories, d)
		}
	}
	for _, e := range s.Entries {
		if strings.HasPrefix(e.Path, "VRChat/") {
			target.Entries = append(target.Entries, e)
		}
	}
	return target
}

func SaveBackup(ctx context.Context, root, scope string) (Backup, error) {
	var b Backup
	if scope != "Library" && scope != "VRChat" {
		return b, fmt.Errorf("バックアップの対象を選んでください。")
	}
	unlock, err := lockEdit(root)
	if err != nil {
		return b, err
	}
	defer unlock()
	state, err := Scan(root)
	if err != nil {
		return b, fmt.Errorf("フォルダーの構成を確認してください。%w", err)
	}
	if scope == "VRChat" && len(state.Groups) == 0 {
		return b, fmt.Errorf("VRChat の読み取り後に保存できます。")
	}
	dir := BackupDir(root)
	if err := safepath.EnsureDir(dir); err != nil {
		return b, err
	}
	tmp, err := os.CreateTemp(dir, ".saving-")
	if err != nil {
		return b, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	at := time.Now()
	name := scope + "-" + at.Format("20060102-150405-") + fmt.Sprintf("%09d", at.Nanosecond()) + ".zip"
	account, err := backupAccount(root)
	if err != nil {
		return b, err
	}
	manifest := backupManifest{Version: 1, Scope: scope, Account: account, Snapshot: Snapshot{at, scopedState(state, scope)}, Files: map[string]string{}}
	zw := zip.NewWriter(tmp)
	stamps := map[string]os.FileInfo{}
	total := int64(0)
	add := func(rel string, required bool) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if err := safepath.Check(abs); err != nil {
			if !required && os.IsNotExist(err) {
				return nil
			}
			return err
		}
		info, err := os.Lstat(abs)
		if err != nil || !info.Mode().IsRegular() || info.Size() > maxPart {
			return fmt.Errorf("バックアップ対象のファイルを確認してください。")
		}
		total += info.Size()
		if total > maxArchive {
			return fmt.Errorf("バックアップの容量上限を超えました。")
		}
		file, err := os.Open(abs)
		if err != nil {
			return err
		}
		defer file.Close()
		method := uint16(zip.Deflate)
		if strings.HasSuffix(rel, ".png") || strings.HasSuffix(rel, ".jpeg") || strings.HasSuffix(rel, ".ico") {
			method = zip.Store
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: rel, Method: method, Modified: info.ModTime()})
		if err != nil {
			return err
		}
		h := sha256.New()
		n, err := io.Copy(io.MultiWriter(w, h), io.LimitReader(file, info.Size()+1))
		if err != nil || n != info.Size() {
			return fmt.Errorf("バックアップ中にファイルが変化しました。")
		}
		stamps[abs] = info
		manifest.Files[rel] = fmt.Sprintf("%x", h.Sum(nil))
		return nil
	}
	// Allowlist only application data. Never include logs, arbitrary neighboring
	// files, a WebView profile, raw API exchanges or previous ZIP archives.
	for _, d := range manifest.Snapshot.State.Directories {
		if d == "Local" && scope == "VRChat" {
			continue
		}
		if _, err := zw.Create("favorites/" + d + "/"); err != nil {
			return b, err
		}
	}
	ids := map[string]bool{}
	for _, e := range manifest.Snapshot.State.Entries {
		if err := add("favorites/"+e.Path, true); err != nil {
			return b, err
		}
		ids[e.ID] = true
	}
	for _, rel := range []string{"data/groups.json", "data/sync/verified-baseline.json"} {
		if err := add(rel, false); err != nil {
			return b, err
		}
	}
	if scope == "Library" {
		for _, rel := range []string{"data/personal.json", "data/config.json", "data/recovery/favorites/generations.json"} {
			if err := add(rel, false); err != nil {
				return b, err
			}
		}
		worlds := filepath.Join(root, "data", "worlds")
		if err := safepath.Check(worlds); err != nil {
			return b, err
		}
		dirs, err := os.ReadDir(worlds)
		if err != nil {
			return b, err
		}
		for _, d := range dirs {
			if ValidID(d.Name()) {
				ids[d.Name()] = true
			}
		}
	}
	for id := range ids {
		base := "data/worlds/" + id + "/"
		if err := add(base+"world.json", true); err != nil {
			return b, err
		}
		for _, kind := range []string{"thumbnail", "image"} {
			path := base + "images/" + kind + "/"
			if err := add(path+"record.json", false); err != nil {
				return b, err
			}
			if _, ok := manifest.Files[path+"record.json"]; ok {
				for _, ext := range []string{"png", "jpeg"} {
					if err := add(path+"original."+ext, false); err != nil {
						return b, err
					}
				}
				if manifest.Files[path+"original.png"] == "" && manifest.Files[path+"original.jpeg"] == "" {
					return b, fmt.Errorf("保存画像の原本が見つかりません。")
				}
			}
		}
		if err := add("data/cache/icons/"+id+".ico", false); err != nil {
			return b, err
		}
	}
	index, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil || len(index) > maxManifest {
		return b, fmt.Errorf("バックアップの目録を作成できません。")
	}
	writer, err := zw.Create("manifest.json")
	if err != nil {
		return b, err
	}
	if _, err := writer.Write(index); err != nil {
		return b, err
	}
	if err := zw.Close(); err != nil {
		return b, err
	}
	if err := tmp.Sync(); err != nil {
		return b, err
	}
	if err := tmp.Close(); err != nil {
		return b, err
	}
	if _, err := readBackup(ctx, tmp.Name(), scope); err != nil {
		return b, err
	}
	for p, prev := range stamps {
		now, err := os.Lstat(p)
		if err != nil || !os.SameFile(prev, now) || now.Size() != prev.Size() || !prev.ModTime().Equal(now.ModTime()) {
			return b, fmt.Errorf("保存中にファイルが変わりました。やり直してください。")
		}
	}
	if latest, err := Scan(root); err != nil || !reflect.DeepEqual(latest, state) {
		return b, fmt.Errorf("バックアップ中に分類が変わりました。")
	}
	if err := ctx.Err(); err != nil {
		return b, err
	}
	info, err := os.Stat(tmp.Name())
	if err != nil {
		return b, err
	}
	if err := safepath.Check(dir); err != nil {
		return b, err
	}
	if err := safepath.PublishNew(tmp.Name(), filepath.Join(dir, name)); err != nil {
		return b, err
	}
	return Backup{Name: name, Scope: scope, At: at, Bytes: info.Size(), Count: len(manifest.Snapshot.State.Entries)}, nil
}

// Inspect ZIP entries in memory. No member is extracted or used as a destination.
// The reviewed edit plan is the only thing that can subsequently change folders.
func readBackup(ctx context.Context, file, scope string) (backupManifest, error) {
	var m backupManifest
	invalid := fmt.Errorf("ZIP の形式、内容またはハッシュが正しくありません。")
	if err := safepath.Check(file); err != nil {
		return m, err
	}
	st, err := os.Lstat(file)
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxArchive+maxManifest+(256<<20) {
		return m, invalid
	}
	z, err := zip.OpenReader(file)
	if err != nil {
		return m, invalid
	}
	defer z.Close()
	entries := map[string]*zip.File{}
	total := int64(0)
	for _, f := range z.File {
		rel := strings.TrimSuffix(f.Name, "/")
		for _, part := range strings.Split(rel, "/") {
			if !validName(part) {
				return m, invalid
			}
		}
		if entries[rel] != nil || f.UncompressedSize64 > maxPart {
			return m, invalid
		}
		total += int64(f.UncompressedSize64)
		if total > maxArchive+maxManifest {
			return m, invalid
		}
		entries[rel] = f
	}
	index := entries["manifest.json"]
	if index == nil || index.UncompressedSize64 > maxManifest {
		return m, invalid
	}
	stream, err := index.Open()
	if err != nil {
		return m, invalid
	}
	raw, err := io.ReadAll(io.LimitReader(stream, maxManifest+1))
	stream.Close()
	if err != nil || len(raw) > maxManifest {
		return m, invalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&m) != nil || d.Decode(new(any)) != io.EOF || m.Version != 1 || m.Scope != scope || m.Files == nil || m.Snapshot.At.IsZero() || validateState(m.Snapshot.State) != nil {
		return m, invalid
	}
	if scope == "VRChat" && !reflect.DeepEqual(m.Snapshot.State, scopedState(m.Snapshot.State, scope)) {
		return m, invalid
	}
	delete(entries, "manifest.json")
	for _, dir := range m.Snapshot.State.Directories {
		if dir == "Local" && scope == "VRChat" {
			continue
		}
		key := "favorites/" + dir
		f := entries[key]
		if f == nil || !f.FileInfo().IsDir() || f.UncompressedSize64 != 0 {
			return m, invalid
		}
		delete(entries, key)
	}
	if len(m.Files) != len(entries) {
		return m, invalid
	}
	links := map[string]string{}
	for _, e := range m.Snapshot.State.Entries {
		rel := "favorites/" + e.Path
		if m.Files[rel] == "" || m.Files["data/worlds/"+e.ID+"/world.json"] == "" {
			return m, invalid
		}
		links[rel] = e.ID
	}
	for name, f := range entries {
		if err := ctx.Err(); err != nil {
			return m, err
		}
		if !f.Mode().IsRegular() || len(m.Files[name]) != 64 {
			return m, invalid
		}
		in, err := f.Open()
		if err != nil {
			return m, invalid
		}
		var link bytes.Buffer
		h := sha256.New()
		var dest io.Writer = h
		if _, ok := links[name]; ok {
			if f.UncompressedSize64 > 64<<10 {
				in.Close()
				return m, invalid
			}
			dest = io.MultiWriter(h, &link)
		}
		n, err := io.Copy(dest, io.LimitReader(in, int64(f.UncompressedSize64)+1))
		in.Close()
		if err != nil || n != int64(f.UncompressedSize64) || fmt.Sprintf("%x", h.Sum(nil)) != m.Files[name] {
			return m, invalid
		}
		if id, ok := links[name]; ok {
			if found, err := Parse(link.Bytes()); err != nil || found != id {
				return m, invalid
			}
		}
	}
	return m, nil
}

func backupAccount(root string) (string, error) {
	b, err := readSmall(filepath.Join(root, "data", "sync", "verified-baseline.json"), 32<<20)
	if os.IsNotExist(err) {
		return "", nil
	}
	var base struct{ Remote struct{ Account string } }
	if err != nil || json.Unmarshal(b, &base) != nil || base.Remote.Account == "" {
		return "", fmt.Errorf("公式アカウントの同期基準を確認できません。")
	}
	return base.Remote.Account, nil
}

func PlanZIPRestore(ctx context.Context, root, name string, cur State) (EditPlan, error) {
	if !archiveName.MatchString(name) {
		return EditPlan{}, fmt.Errorf("バックアップを選んでください。")
	}
	scope, _, _ := strings.Cut(name, "-")
	m, err := readBackup(ctx, filepath.Join(BackupDir(root), name), scope)
	if err != nil {
		return EditPlan{}, err
	}
	account, err := backupAccount(root)
	if err != nil || m.Account != account {
		return EditPlan{}, fmt.Errorf("現在の同期対象とバックアップのアカウントが一致しません。")
	}
	desired, err := alignGroups(m.Snapshot.State, cur.Groups)
	if err != nil {
		return EditPlan{}, err
	}
	for _, e := range desired.Entries {
		if err := safepath.Check(filepath.Join(root, "data", "worlds", e.ID, "world.json")); err != nil {
			return EditPlan{}, fmt.Errorf("ワールド情報が不足しているため分類を復元できません。")
		}
	}
	if scope == "VRChat" {
		// Preserve all existing Local folders and all unrelated local worlds.
		desired.Directories = append([]string{}, cur.Directories...)
		ids := map[string]bool{}
		for _, e := range desired.Entries {
			ids[e.ID] = true
		}
		for _, e := range cur.Entries {
			if strings.HasPrefix(e.Path, "Local/") && !ids[e.ID] {
				desired.Entries = append(desired.Entries, e)
			}
		}
		sort.Slice(desired.Entries, func(i, j int) bool { return desired.Entries[i].ID < desired.Entries[j].ID })
	}
	if err := validateState(desired); err != nil {
		return EditPlan{}, err
	}
	if reflect.DeepEqual(desired, cur) {
		return EditPlan{}, fmt.Errorf("現在と同じ分類です。")
	}
	return EditPlan{cur, desired, Compare(cur, desired)}, nil
}
