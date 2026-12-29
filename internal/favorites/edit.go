package favorites

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hatolife/VRCWorldStorage/internal/safepath"
)

// EditPlan stays in the Go process. The UI receives a summary, never a writable State.
type EditPlan struct {
	Before, After State
	Diff          Diff
}

// PlanEdit moves existing references or reclassifies previously saved worlds.
// An empty destination removes membership, never a world record. A new folder
// is always one child of a known Local directory.
func PlanEdit(current State, titles map[string]string, ids []string, destination, folder string) (EditPlan, error) {
	var p EditPlan
	if err := validateState(current); err != nil {
		return p, err
	}
	directories := append([]string{}, current.Directories...)
	if destination != "" {
		found := false
		for _, d := range directories {
			if d == destination {
				found = true
				break
			}
		}
		if !found || destination == "VRChat" {
			return p, fmt.Errorf("移動先のフォルダーが見つかりません。")
		}
	}
	if folder != "" {
		if !(destination == "Local" || strings.HasPrefix(destination, "Local/")) || !validName(folder) || strings.TrimSpace(folder) == "" || utf8.RuneCountInString(folder) > 64 {
			return p, fmt.Errorf("ローカルのフォルダー名は Windows で使用できる64文字以内の名前にしてください。")
		}
		destination += "/" + folder
		for _, dir := range directories {
			if strings.EqualFold(dir, destination) {
				return p, fmt.Errorf("同じ名前のフォルダーがあります。")
			}
		}
		directories = append(directories, destination)
		sort.Strings(directories)
	} else if len(ids) == 0 {
		return p, fmt.Errorf("ワールドを選んでください。")
	}
	byID := make(map[string]Entry, len(current.Entries))
	for _, e := range current.Entries {
		byID[e.ID] = e
	}
	seen := map[string]bool{}
	for _, id := range ids {
		title, known := titles[id]
		if !ValidID(id) || !known || seen[id] {
			return p, fmt.Errorf("選択したワールドを確認できません。再読み込みしてください。")
		}
		seen[id] = true
		entry, exists := byID[id]
		if destination == "" {
			delete(byID, id)
			continue
		}
		name := path.Base(entry.Path)
		if !exists {
			var err error
			name, err = Name(title, id)
			if err != nil {
				return p, err
			}
		}
		byID[id] = Entry{ID: id, Path: destination + "/" + name}
	}
	entries := make([]Entry, 0, len(byID))
	for _, e := range byID {
		entries = append(entries, e)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].ID < entries[j].ID })
	target := State{Directories: directories, Entries: entries, Groups: current.Groups}
	if err := validateState(target); err != nil {
		return p, fmt.Errorf("移動後の名前や所属が重複します。ファイル名を確認してください。")
	}
	if reflect.DeepEqual(current, target) {
		return p, fmt.Errorf("すでに同じ分類です。")
	}
	return EditPlan{current, target, Compare(current, target)}, nil
}

// PlanEmptyFolderRemoval never recursively deletes a directory.
func PlanEmptyFolderRemoval(root string, current State, dir string) (EditPlan, error) {
	var p EditPlan
	if !strings.HasPrefix(dir, "Local/") || !validRelative(dir) {
		return p, fmt.Errorf("ローカルの空フォルダーを選んでください。")
	}
	after := current
	after.Directories = []string{}
	for _, d := range current.Directories {
		if d != dir {
			after.Directories = append(after.Directories, d)
		}
	}
	if len(after.Directories) == len(current.Directories) {
		return p, fmt.Errorf("フォルダーが見つかりません。")
	}
	full := filepath.Join(root, "favorites", filepath.FromSlash(dir))
	if err := safepath.Check(full); err != nil {
		return p, err
	}
	if files, err := os.ReadDir(full); err != nil || len(files) != 0 {
		return p, fmt.Errorf("中身のあるフォルダーは削除できません。")
	}
	if err := validateState(after); err != nil {
		return p, err
	}
	return EditPlan{current, after, Compare(current, after)}, nil
}

func PlanRestore(root, which string) (EditPlan, error) {
	var p EditPlan
	current, err := Scan(root)
	if err != nil {
		return p, err
	}
	g, _, err := LoadGenerations(root)
	if err != nil {
		return p, err
	}
	snapshot := map[string]*Snapshot{"current": g.Current, "previous": g.Previous, "daily": g.Daily}[which]
	if snapshot == nil {
		return p, fmt.Errorf("選択した復元ポイントがありません。")
	}
	if !reflect.DeepEqual(current.Groups, snapshot.State.Groups) {
		return p, fmt.Errorf("公式グループの構成が変わったため復元を中止しました。")
	}
	if reflect.DeepEqual(current, snapshot.State) {
		return p, fmt.Errorf("現在と同じ分類です。")
	}
	return EditPlan{current, snapshot.State, Compare(current, snapshot.State)}, nil
}

// ApplyReviewed serializes the comparison, checkpoints and changes under the
// same edit lock. An unrelated concurrent Explorer edit invalidates the preview.
func ApplyReviewed(root string, p EditPlan) (RestoreResult, error) {
	var out RestoreResult
	unlock, err := lockEdit(root)
	if err != nil {
		return out, err
	}
	defer unlock()
	current, err := Scan(root)
	if err != nil {
		return out, err
	}
	if !reflect.DeepEqual(current, p.Before) || !reflect.DeepEqual(current.Groups, p.After.Groups) || !reflect.DeepEqual(Compare(current, p.After), p.Diff) {
		return out, fmt.Errorf("確認後に分類が変わりました。再読み込みしてやり直してください。")
	}
	if err := validateState(p.After); err != nil {
		return out, err
	}
	if _, err = checkpoint(root, time.Now(), true); err != nil {
		return out, err
	}
	out, err = applyStateKeepingShortcuts(root, current, p.After, true, nil, true)
	if err != nil {
		return out, err
	}
	if _, err = checkpoint(root, time.Now(), true); err != nil {
		return out, fmt.Errorf("分類は変更されましたが、復元ポイントの更新に失敗しました。%w", err)
	}
	return out, nil
}
