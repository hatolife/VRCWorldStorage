package config

import (

	"github.com/hatolife/VRCWorldStorage/internal/safepath"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
)

type Log struct {
	ConsoleLevel string `json:"consoleLevel"`
	FileLevel string `json:"fileLevel"`
	FileEnabled bool `json:"fileEnabled"`
}

type Import struct {
	VRCXPath string `json:"vrcxPath"`
	VRCX0Path string `json:"vrcx0Path"`
}

type Config struct {
	SchemaVersion int `json:"schemaVersion"`
	Log Log `json:"log"`
	Import Import `json:"import"`
}

type Snapshot struct {
	Config Config
	Revision string
}

// 現在のユーザーの設定ディレクトリから標準 DB パスを解決する。
func defaultImport() Import {
	base, err := os.UserConfigDir()
	if err != nil || !filepath.IsAbs(base) { return Import{} }
	return Import{
		VRCXPath: filepath.Join(base, "VRCX", "VRCX.sqlite3"),
		VRCX0Path: filepath.Join(base, "VRCX-0", "VRCX-0.sqlite3"),
	}
}

// 空欄は標準配置を指定する。利用者が指定した絶対パスは変更しない。
func (i Import) withDefaults() Import {
	d := defaultImport()
	if i.VRCXPath == "" { i.VRCXPath = d.VRCXPath }
	if i.VRCX0Path == "" { i.VRCX0Path = d.VRCX0Path }
	return i
}

func Default() Config {
	return Config{SchemaVersion: 1, Log: Log{ConsoleLevel: "info", FileLevel: "trace", FileEnabled: true}, Import: defaultImport()}
}

func Path(root string) string { return filepath.Join(root, "data", "config.json") }

// 未知のキーや非対応スキーマを黙って読み飛ばさない。
func Decode(data []byte) (Config, error) {
	c := Default()
	var required struct { SchemaVersion int `json:"schemaVersion"` }
	if err := json.Unmarshal(data, &required); err != nil { return c, fmt.Errorf("invalid config JSON") }
	if required.SchemaVersion != 1 { return c, fmt.Errorf("unsupported config schema") }
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&c); err != nil { return c, fmt.Errorf("invalid config fields") }
	if err := d.Decode(new(any)); err != io.EOF { return c, fmt.Errorf("trailing config data") }
	c.Import = c.Import.withDefaults()
	return c, Validate(c)
}

func Validate(c Config) error {
	if c.SchemaVersion != 1 { return fmt.Errorf("unsupported config schema") }
	if _, err := diagnostic.ParseLevel(c.Log.ConsoleLevel); err != nil { return fmt.Errorf("invalid console level") }
	if _, err := diagnostic.ParseLevel(c.Log.FileLevel); err != nil { return fmt.Errorf("invalid file level") }
	for _,path:=range []string{c.Import.VRCXPath,c.Import.VRCX0Path}{
		if path!=""&&!filepath.IsAbs(path){return fmt.Errorf("database setting requires an absolute path")}
	}
	return nil
}

func revision(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// 設定が存在しない場合は書き込まず既定値を返す。
func Load(root string) (Snapshot, error) {
	if err := safepath.Check(Path(root)); err != nil {
		if errors.Is(err, os.ErrNotExist) { return Snapshot{Default(), "missing"}, nil }
		return Snapshot{}, err
	}
	info,err:=os.Lstat(Path(root))
	if err!=nil{return Snapshot{},err}
	if !info.Mode().IsRegular(){return Snapshot{},fmt.Errorf("config is not a regular file")}
	data, err := os.ReadFile(Path(root))
	if errors.Is(err, os.ErrNotExist) { return Snapshot{Default(), "missing"}, nil }
	if err != nil { return Snapshot{}, err }
	c, err := Decode(data)
	return Snapshot{c, revision(data)}, err
}

// 同時実行する本ツールの保存を排他し、既存の編集内容を検査してから置換する。
func Save(root string, c Config, expected string) error {
	c.Import = c.Import.withDefaults()
	if err := Validate(c); err != nil { return err }
	path := Path(root)
	dir := filepath.Dir(path)
	if err := safepath.EnsureDir(dir); err != nil { return err }
	lock := path + ".lock"
	handle, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil { return fmt.Errorf("config lock: %w", err) }
	defer os.Remove(lock)
	if err := handle.Close(); err != nil { return err }
	current, err := Load(root)
	if err != nil { return err }
	if current.Revision != expected { return fmt.Errorf("config changed; reload before saving") }
	data, err := json.MarshalIndent(c, "", "\t")
	if err != nil { return err }
	data = append(data, '\n')
	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil { return err }
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(data); err != nil { tmp.Close(); return err }
	if err = tmp.Sync(); err != nil { tmp.Close(); return err }
	if err = tmp.Close(); err != nil { return err }
	// 外部エディターによる変更も置換直前に再確認する。
	current, err = Load(root)
	if err != nil { return err }
	if current.Revision != expected { return fmt.Errorf("config changed before replacement") }
	if expected=="missing"{return safepath.PublishNew(tmp.Name(),path)}
	return os.Rename(tmp.Name(), path)
}
