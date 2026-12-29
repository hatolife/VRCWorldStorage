package favorites

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/safepath"
)

// Slot identity is determined by group type and numeric VRChat key. Never
// derive it from a user-editable display name, API order or a localized sort.
func groupIndex(g remote.Group) int {
	prefix := "worlds"
	if g.Type == "vrcPlusWorld" {
		prefix = "vrcPlusWorlds"
	}
	if !strings.HasPrefix(g.Name, prefix) {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimPrefix(g.Name, prefix))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}
func orderedGroups(s remote.State) []remote.Group {
	groups := append([]remote.Group(nil), s.Groups...)
	sort.Slice(groups, func(i, j int) bool {
		a, b := groups[i], groups[j]
		if a.Type != b.Type {
			return a.Type == "world"
		}
		x, y := groupIndex(a), groupIndex(b)
		if x == y {
			return a.Name < b.Name
		}
		if x == 0 || y == 0 {
			return x > 0
		}
		return x < y
	})
	return groups
}

func numberedPath(slot int, g remote.Group, display string) string {
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune("<>:\"/\\|?*", r) || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
			return '_'
		}
		return r
	}, display)
	label := strings.Trim(clean, " .")
	if label == "" {
		label = g.Name
		if i := groupIndex(g); i > 0 {
			if g.Type == "world" {
				label = fmt.Sprintf("グループ %d", i)
			} else {
				label = fmt.Sprintf("VRC+ %d", i)
			}
		}
		label = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) || strings.ContainsRune("<>:\"/\\|?*", r) {
				return '_'
			}
			return r
		}, label)
	}
	if runes := []rune(label); len(runes) > 64 {
		label = string(runes[:64])
	}
	if label = strings.TrimRight(label, " ."); label == "" {
		label = "グループ"
	}
	return fmt.Sprintf("VRChat/%02d_%s", slot, label)
}

// GroupLabels describes the official slots even when Explorer has swapped
// their captions. Review screens must name the actual destination.
func GroupLabels(root string) (map[string]string, error) {
	list, err := groups(root)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(list))
	for _, g := range list {
		_, name, _ := strings.Cut(path.Base(g.Path), "_")
		out[g.RemoteType+":"+g.RemoteGroup] = name
	}
	return out, nil
}

func slotOf(p string) int {
	n, caption, found := strings.Cut(strings.TrimPrefix(p, "VRChat/"), "_")
	i, err := strconv.Atoi(n)
	if !found || strings.TrimSpace(caption) == "" || err != nil || i < 1 || fmt.Sprintf("%02d", i) != n {
		return 0
	}
	return i
}

func checkSlots(list []Group) error {
	s := remote.State{}
	for _, g := range list {
		s.Groups = append(s.Groups, remote.Group{Type: g.RemoteType, Name: g.RemoteGroup})
	}
	ordered := orderedGroups(s)
	for i, g := range list {
		if slotOf(g.Path) != i+1 || ordered[i].Key() != g.RemoteType+":"+g.RemoteGroup {
			return fmt.Errorf("VRChat のフォルダー番号とグループの対応が不正です。")
		}
	}
	return nil
}

// Resolve the current Explorer spelling without writing the table. While a
// swap is incomplete no two directories may ever resolve to the same group.
func resolveSlots(root string, groups []Group, allowMissing bool) error {
	dir := filepath.Join(root, "favorites", "VRChat")
	if err := safepath.Check(dir); err != nil {
		if os.IsNotExist(err) && allowMissing {
			return nil
		}
		return err
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	seen := make(map[int]bool)
	for _, f := range files {
		if !f.IsDir() {
			continue
		}
		slot := slotOf(f.Name())
		if slot == 0 || slot > len(groups) || seen[slot] {
			return fmt.Errorf("VRChat のフォルダー番号が不正または重複しています。01_名前 の形式で番号を一つずつ割り当ててください。")
		}
		seen[slot] = true
		groups[slot-1].Path = "VRChat/" + f.Name()
	}
	if !allowMissing && len(seen) != len(groups) {
		return fmt.Errorf("VRChat のフォルダー番号が不足しています。番号の入れ替えを完了してください。")
	}
	return nil
}

// A fresh official read can change a label. Keep any manual suffixes and
// never overwrite a destination. A rename cannot change the slot.
func RefreshGroupNames(root string, s remote.State, labels map[string]string) error {
	if len(labels) == 0 {
		return nil
	}
	if err := remote.Validate(s); err != nil {
		return err
	}
	unlock, err := lockEdit(root)
	if err != nil {
		return err
	}
	defer unlock()
	file := filepath.Join(root, "data", "groups.json")
	old, err := readSmall(file, 1<<20)
	if err != nil {
		return err
	}
	original, err := groups(root)
	if err != nil {
		return err
	}
	current, err := Scan(root)
	if err != nil {
		return err
	}
	ordered := orderedGroups(s)
	if len(original) != len(ordered) || len(current.Groups) != len(original) {
		return fmt.Errorf("VRChat のグループ構成が変わりました。")
	}
	var changed []int
	next := append([]Group(nil), original...)
	for i, g := range ordered {
		if g.Key() != original[i].RemoteType+":"+original[i].RemoteGroup {
			return fmt.Errorf("VRChat のグループが一致しません。")
		}
		label, ok := labels[g.Key()]
		if !ok {
			continue
		}
		target := numberedPath(i+1, g, label)
		if !strings.EqualFold(original[i].Path, target) {
			next[i].Path = target
			// Show the official destination in reviews, but retain any manual caption.
			if current.Groups[i].Path == original[i].Path {
				changed = append(changed, i)
			}
		}
	}
	if slices.Equal(next, original) {
		return nil
	}
	bytes, err := marshal(Groups{1, next})
	if err != nil {
		return err
	}
	full := func(g Group) string { return filepath.Join(root, "favorites", filepath.FromSlash(g.Path)) }
	var moved []int
	for _, i := range changed {
		if err = safepath.Check(full(original[i])); err != nil {
			break
		}
		if err = safepath.PublishNew(full(original[i]), full(next[i])); err != nil {
			break
		}
		moved = append(moved, i)
	}
	if err == nil {
		err = writeAtomic(file, bytes, old)
	}
	if err != nil {
		for _, i := range moved {
			if safepath.Check(full(next[i])) != nil || safepath.PublishNew(full(next[i]), full(original[i])) != nil {
				return fmt.Errorf("表示名の復旧が未完了です。フォルダーの番号を確認してください。")
			}
		}
		return fmt.Errorf("VRChat のフォルダー名を更新できません。開いているファイルを確認してください。")
	}
	return nil
}

// Recovery restores memberships, not historical label spellings.
func alignGroups(snapshot State, current []Group) (State, error) {
	if len(snapshot.Groups) != len(current) {
		return State{}, fmt.Errorf("VRChat のグループ構成が異なります。")
	}
	paths := map[string]string{}
	for i, g := range snapshot.Groups {
		if g.RemoteType != current[i].RemoteType || g.RemoteGroup != current[i].RemoteGroup {
			return State{}, fmt.Errorf("VRChat のグループが一致しません。")
		}
		paths[g.Path] = current[i].Path
	}
	out := State{Directories: append([]string{}, snapshot.Directories...), Groups: append([]Group{}, current...), Entries: append([]Entry{}, snapshot.Entries...)}
	for i, d := range out.Directories {
		if p, ok := paths[d]; ok {
			out.Directories[i] = p
		}
	}
	for i, e := range out.Entries {
		if p, ok := paths[path.Dir(e.Path)]; ok {
			out.Entries[i].Path = p + "/" + path.Base(e.Path)
		}
	}
	sort.Strings(out.Directories)
	return out, validateState(out)
}
