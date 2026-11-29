package raw

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

var sourcePattern = regexp.MustCompile(`^(vrcx|vrcx0|vrchat)$`)
var idPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,95}$`)
var filePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,95}\.json$`)

type File struct {
	Name string `json:"name"`
	Size int64 `json:"size"`
	SHA256 string `json:"sha256"`
}

type Manifest struct {
	SchemaVersion int `json:"schemaVersion"`
	Source string `json:"source"`
	SnapshotID string `json:"snapshotId"`
	AcquiredAt time.Time `json:"acquiredAt"`
	Scope string `json:"scope"`
	Complete bool `json:"complete"`
	Files []File `json:"files"`
}

func hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// 原本の識別子と対象範囲を検証する。
func validate(m Manifest) error {
	if m.SchemaVersion != 1 || !sourcePattern.MatchString(m.Source) || !idPattern.MatchString(m.SnapshotID) || m.AcquiredAt.IsZero() || m.Scope != "favorites" || !m.Complete || len(m.Files) == 0 {
		return fmt.Errorf("invalid or incomplete manifest")
	}
	seen := map[string]bool{}
	for _, f := range m.Files {
		if !filePattern.MatchString(f.Name) || f.Name == "manifest.json" || seen[f.Name] || f.Size < 0 || len(f.SHA256) != 64 {
			return fmt.Errorf("invalid manifest file entry")
		}
		seen[f.Name] = true
	}
	return nil
}

func readRegular(path string) ([]byte,error) {
	info,err := os.Lstat(path)
	if err != nil { return nil,err }
	if !info.Mode().IsRegular() { return nil,fmt.Errorf("not a regular file") }
	return os.ReadFile(path)
}

// 完全な原本のみを検証済みの入力として返す。
func Verify(dir string) (Manifest,error) {
	var m Manifest
	info,err := os.Lstat(dir)
	if err != nil { return m,err }
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 { return m,fmt.Errorf("invalid snapshot directory") }
	data,err := readRegular(filepath.Join(dir,"manifest.json"))
	if err != nil { return m,err }
	if err := json.Unmarshal(data,&m); err != nil { return m,fmt.Errorf("invalid manifest JSON") }
	if err := validate(m); err != nil { return m,err }
	entries,err := os.ReadDir(dir)
	if err != nil { return m,err }
	if len(entries) != len(m.Files)+1 { return m,fmt.Errorf("unexpected snapshot files") }
	for _,f := range m.Files {
		b,err := readRegular(filepath.Join(dir,f.Name))
		if err != nil { return m,err }
		if int64(len(b)) != f.Size || hash(b) != f.SHA256 || !json.Valid(b) { return m,fmt.Errorf("invalid snapshot file: %s",f.Name) }
	}
	return m,nil
}

// 取得済みデータを一時領域で検証してから新規原本として保存する。
func Save(root string,m Manifest,payload map[string][]byte) (string,error) {
	if err := validate(m); err != nil { return "",err }
	if len(payload) != len(m.Files) { return "",fmt.Errorf("payload count mismatch") }
	parent := filepath.Join(root,"data","raw",m.Source)
	if err := os.MkdirAll(parent,0700); err != nil { return "",err }
	lock := filepath.Join(parent,"."+m.SnapshotID+".lock")
	l,err := os.OpenFile(lock,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600)
	if err != nil { return "",err }
	defer os.Remove(lock)
	if err := l.Close(); err != nil { return "",err }
	target := filepath.Join(parent,m.SnapshotID)
	if _,err := os.Lstat(target); !os.IsNotExist(err) { return "",fmt.Errorf("snapshot already exists or cannot be inspected") }
	stage,err := os.MkdirTemp(parent,".staging-")
	if err != nil { return "",err }
	defer os.RemoveAll(stage)
	for _,f := range m.Files {
		b,ok := payload[f.Name]
		if !ok || int64(len(b)) != f.Size || hash(b) != f.SHA256 || !json.Valid(b) { return "",fmt.Errorf("invalid payload") }
		if err := os.WriteFile(filepath.Join(stage,f.Name),b,0600); err != nil { return "",err }
	}
	b,err := json.MarshalIndent(m,"","\t")
	if err != nil { return "",err }
	if err := os.WriteFile(filepath.Join(stage,"manifest.json"),append(b,'\n'),0600); err != nil { return "",err }
	if _,err := Verify(stage); err != nil { return "",err }
	if _,err := os.Lstat(target); !os.IsNotExist(err) { return "",fmt.Errorf("snapshot target changed") }
	if err := os.Rename(stage,target); err != nil { return "",err }
	return target,nil
}

func Entry(name string,data []byte) File {
	return File{Name:name,Size:int64(len(data)),SHA256:hash(data)}
}
