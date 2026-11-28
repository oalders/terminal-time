package dictionary

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	t.Parallel()
	input := "table\nParis\nNASA\ndon't\ncafé\n  babble  \n\nx2\n"

	got, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if words, want := slices.Sorted(maps.Keys(got)), []string{"babble", "table"}; !slices.Equal(words, want) {
		t.Errorf("Parse kept %v, want %v", words, want)
	}
}

func TestLoadFile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "words")
	if err := os.WriteFile(path, []byte("table\nZebra\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if words := slices.Sorted(maps.Keys(got)); !slices.Equal(words, []string{"table"}) {
		t.Errorf("loaded %v, want [table]", words)
	}

	if _, err := LoadFile(filepath.Join(t.TempDir(), "missing")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing file: err = %v, want fs.ErrNotExist", err)
	}
}

func TestContains(t *testing.T) {
	t.Parallel()
	d := New("table")
	if !d.Contains("table") || d.Contains("bleat") {
		t.Error("Contains should find only the words the dictionary holds")
	}
}
