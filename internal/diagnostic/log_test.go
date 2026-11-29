package diagnostic

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestIndependentLevels(t *testing.T) {
	var console bytes.Buffer
	l, err := Open(t.TempDir(), "vrcws", "", &console, Info, Trace, true)
	if err != nil { t.Fatal(err) }
	l.Log(Trace, "trace detail")
	l.Log(Info, "summary")
	if err := l.Close(); err != nil { t.Fatal(err) }
	data, err := os.ReadFile(l.Path)
	if err != nil { t.Fatal(err) }
	if strings.Contains(console.String(), "trace detail") || !strings.Contains(console.String(), "summary") { t.Fatal(console.String()) }
	if !strings.Contains(string(data), "trace detail") || !strings.Contains(string(data), "summary") { t.Fatal(string(data)) }
}

func TestInvalidRunID(t *testing.T) {
	if _, err := Open(t.TempDir(), "vrcws", "../bad", &bytes.Buffer{}, Info, Trace, true); err == nil { t.Fatal("accepted invalid ID") }
}
