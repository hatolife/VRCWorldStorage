package desktop

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/hatolife/VRCWorldStorage/internal/favorites"
	"github.com/hatolife/VRCWorldStorage/internal/safepath"
)

// Personal data is user-owned and deliberately separate from both sources and world.json.
type Annotation struct {
	Pinned bool     `json:"pinned"`
	Memo   string   `json:"memo"`
	Tags   []string `json:"tags"`
}
type Preferences struct {
	View  string `json:"view"`
	Theme string `json:"theme"`
	Sort  string `json:"sort"`
}
type notebook struct {
	Schema      int                   `json:"schemaVersion"`
	Worlds      map[string]Annotation `json:"worlds"`
	Preferences Preferences           `json:"preferences"`
}

const maxBook = 16 << 20

func (p Preferences) valid() bool {
	return (p.View == "grid" || p.View == "list") && (p.Theme == "dark" || p.Theme == "light" || p.Theme == "system") &&
		(p.Sort == "name" || p.Sort == "author" || p.Sort == "recent" || p.Sort == "updated" || p.Sort == "pinned" || p.Sort == "oldest" || p.Sort == "tag" || p.Sort == "folder")
}
func (a Annotation) valid() bool {
	if utf8.RuneCountInString(a.Memo) > 8000 || len(a.Tags) > 20 || strings.ContainsRune(a.Memo, 0) {
		return false
	}
	seen := map[string]bool{}
	for _, tag := range a.Tags {
		lower := strings.ToLower(tag)
		if tag == "" || strings.TrimSpace(tag) != tag || strings.ContainsAny(tag, "\x00\r\n,、") || utf8.RuneCountInString(tag) > 40 || seen[lower] {
			return false
		}
		seen[lower] = true
	}
	return true
}
func hash(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func loadBook(root string) (notebook, string, error) {
	path := filepath.Join(root, "data", "personal.json")
	var b notebook
	if err := safepath.Check(path); os.IsNotExist(err) {
		return notebook{1, map[string]Annotation{}, Preferences{"grid", "dark", "recent"}}, "missing", nil
	} else if err != nil {
		return b, "", err
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxBook {
		return b, "", fmt.Errorf("個人設定ファイルのサイズか種別が不正です。")
	}
	f, err := os.Open(path)
	if err != nil {
		return b, "", err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxBook+1))
	if err != nil || len(raw) > maxBook || !utf8.Valid(raw) {
		return b, "", fmt.Errorf("個人設定ファイルを読み込めません。")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&b) != nil || d.Decode(new(any)) != io.EOF || b.Schema != 1 || b.Worlds == nil || !b.Preferences.valid() {
		return b, "", fmt.Errorf("data/personal.json の形式を確認してください。上書きしていません。")
	}
	for id, a := range b.Worlds {
		if !favorites.ValidID(id) || !a.valid() {
			return b, "", fmt.Errorf("個人メモ、タグ、ワールド ID を確認してください。")
		}
	}
	return b, hash(raw), nil
}

func updateBook(root, expected string, mutate func(*notebook) error) (string, error) {
	dir := filepath.Join(root, "data")
	if err := safepath.Check(dir); err != nil {
		return "", err
	}
	file := filepath.Join(dir, "personal.json")
	lock, err := os.OpenFile(file+".lock", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", fmt.Errorf("個人設定を別の画面で保存中です。")
	}
	defer os.Remove(lock.Name())
	if err = lock.Close(); err != nil {
		return "", err
	}
	book, rev, err := loadBook(root)
	if err != nil {
		return "", err
	}
	if rev != expected {
		return "", fmt.Errorf("ほかの画面でメモや表示設定が変わりました。再読み込みしてください。")
	}
	if err = mutate(&book); err != nil {
		return "", err
	}
	b, err := json.MarshalIndent(book, "", "  ")
	if err != nil {
		return "", err
	}
	b = append(b, '\n')
	if len(b) > maxBook {
		return "", fmt.Errorf("個人設定は合計16 MBまで保存できます。")
	}
	tmp, err := os.CreateTemp(dir, ".personal-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(b); err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	if _, current, err := loadBook(root); err != nil || current != expected {
		return "", fmt.Errorf("保存直前に個人設定が変更されました。")
	}
	if expected == "missing" {
		err = safepath.PublishNew(tmp.Name(), file)
	} else {
		err = os.Rename(tmp.Name(), file)
	}
	return hash(b), err
}
