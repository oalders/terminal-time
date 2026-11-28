package dictionary

import (
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

func TestParse(t *testing.T) {
	t.Parallel()
	input := "table\nParis\nNASA\ndon't\ncafé\n  babble  \n\nx2\nxiii\nlxiv\nmcmxcix\ncivic\nmild\n"

	got, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	// Roman numerals are dropped; words made of numeral letters are kept.
	want := []string{"babble", "civic", "mild", "table"}
	if words := slices.Sorted(maps.Keys(got)); !slices.Equal(words, want) {
		t.Errorf("Parse kept %v, want %v", words, want)
	}
}

func TestParseSkipsOverLongLines(t *testing.T) {
	t.Parallel()
	// Longer than bufio.Scanner's 64 KiB limit, which used to lose the list.
	long := strings.Repeat("a", 100*1024)
	input := "table\n" + long + "\nzebra\r\n" + long + "\nbleat"

	got, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if words, want := slices.Sorted(maps.Keys(got)), []string{"bleat", "table", "zebra"}; !slices.Equal(words, want) {
		t.Errorf("Parse kept %v, want %v", words, want)
	}
}

func TestParseReadError(t *testing.T) {
	t.Parallel()
	want := errors.New("boom")
	if _, err := Parse(io.MultiReader(strings.NewReader("table\n"), iotest.ErrReader(want))); !errors.Is(err, want) {
		t.Errorf("err = %v, want %v", err, want)
	}
}

func TestLoad(t *testing.T) {
	t.Parallel()
	fallback := filepath.Join(t.TempDir(), "words")
	if err := os.WriteFile(fallback, []byte("bleat\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		args []string
		want []string
	}{
		{"command output", []string{"echo", "table"}, []string{"table"}},
		{"command missing", []string{filepath.Join(t.TempDir(), "missing")}, []string{"bleat"}},
		{"command fails", []string{"false"}, []string{"bleat"}},
		{"no output", []string{"true"}, []string{"bleat"}},
		{"no usable words", []string{"echo", "Paris"}, []string{"bleat"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := load(exec.Command(tc.args[0], tc.args[1:]...), fallback)
			if err != nil {
				t.Fatal(err)
			}
			if words := slices.Sorted(maps.Keys(got)); !slices.Equal(words, tc.want) {
				t.Errorf("loaded %v, want %v", words, tc.want)
			}
		})
	}

	missing := filepath.Join(t.TempDir(), "missing")
	if _, err := load(exec.Command("false"), missing); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("no fallback: err = %v, want fs.ErrNotExist", err)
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
	d := New("table", "tablet")
	for word, want := range map[string]bool{
		"table":  true,
		"tablet": true,
		"bleat":  false, // same letters, different word
		"tab":    false, // a prefix of a held word
		"Table":  false, // lookups are case sensitive
		"":       false,
	} {
		if got := d.Contains(word); got != want {
			t.Errorf("Contains(%q) = %v, want %v", word, got, want)
		}
	}
	if New().Contains("table") {
		t.Error("an empty dictionary should hold nothing")
	}
}
