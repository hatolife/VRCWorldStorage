package config

import (
	"os"
	"testing"
)

func TestSaveAndConflict(t *testing.T) {
	root := t.TempDir()
	s, err := Load(root)
	if err != nil || s.Revision != "missing" { t.Fatalf("%+v %v", s, err) }
	if _, err := os.Stat(Path(root)); !os.IsNotExist(err) { t.Fatal("load wrote file") }
	if err := Save(root, s.Config, s.Revision); err != nil { t.Fatal(err) }
	next, err := Load(root)
	if err != nil { t.Fatal(err) }
	next.Config.Log.ConsoleLevel = "debug"
	if err := Save(root, next.Config, next.Revision); err != nil { t.Fatal(err) }
	if err := Save(root, s.Config, s.Revision); err == nil { t.Fatal("accepted stale revision") }
	got, err := Load(root)
	if err != nil || got.Config.Log.ConsoleLevel != "debug" { t.Fatalf("%+v %v", got, err) }
}

func TestDecode(t *testing.T) {
	for _, input := range []string{`{}`, `{"schemaVersion":2}`, `{"schemaVersion":1,"secret":"x"}`, `{"schemaVersion":1,"log":{"consoleLevel":"bad"}}`, `{"schemaVersion":1} {}`} {
		if _, err := Decode([]byte(input)); err == nil { t.Fatalf("accepted %s", input) }
	}
}
