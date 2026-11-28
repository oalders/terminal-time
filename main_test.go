package main

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// newTestModel returns a model on the main page with a fixed set of letters
// and a small dictionary, so that tests don't depend on randomness or on the
// system dictionary.
func newTestModel(t *testing.T, letters string, words ...string) *model {
	t.Helper()
	dictionary := make(map[string]struct{}, len(words))
	for _, w := range words {
		dictionary[w] = struct{}{}
	}
	m := &model{weight: letterWeights, dictionary: &dictionary}
	m.ResetGame()
	m.game.letters = []rune(letters)
	return m
}

func keyPress(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "backspace":
		return tea.KeyMsg{Type: tea.KeyBackspace}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func typeWord(m *model, word string) {
	for _, r := range word {
		m.Update(keyPress(string(r)))
	}
}

func TestCanFormWord(t *testing.T) {
	t.Parallel()
	letters := map[rune]any{'a': nil, 'b': nil, 'e': nil, 'l': nil, 't': nil}

	tests := []struct {
		word string
		want bool
	}{
		{"table", true},
		{"babble", true}, // letters can be reused
		{"bat", false},   // shorter than minWordSize
		{"tables", false},
		{"", false},
	}
	for _, tc := range tests {
		if got := canFormWord(tc.word, letters); got != tc.want {
			t.Errorf("canFormWord(%q) = %v, want %v", tc.word, got, tc.want)
		}
	}
}

func TestRandomLetters(t *testing.T) {
	t.Parallel()
	for range 500 {
		letters := randomLetters(letterGroupSize)
		if len(letters) != letterGroupSize {
			t.Fatalf("got %d letters, want %d", len(letters), letterGroupSize)
		}

		seen := make(map[rune]bool)
		vowels := 0
		for _, r := range letters {
			if seen[r] {
				t.Fatalf("letter %q repeated in %q", r, string(letters))
			}
			seen[r] = true
			if strings.ContainsRune("aeiou", r) {
				vowels++
			}
		}
		if want := letterGroupSize / lettersPerVowel; vowels != want {
			t.Fatalf("got %d vowels in %q, want %d", vowels, string(letters), want)
		}
		if seen['q'] && !seen['u'] {
			t.Fatalf("got q without u in %q", string(letters))
		}
	}
}

func TestScoreWord(t *testing.T) {
	t.Parallel()
	m := &model{weight: letterWeights}
	if got := m.scoreWord("quiz"); got != 10+1+1+10 {
		t.Errorf("scoreWord(quiz) = %d, want 22", got)
	}
}

func TestIsValidWord(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "tablexyzio", "table")

	if !m.isValidWord("table") {
		t.Fatal("table should be valid")
	}
	if m.game.score != 7 || m.game.latestScore != 7 {
		t.Errorf("score = %d, latestScore = %d, want 7 and 7", m.game.score, m.game.latestScore)
	}

	if m.isValidWord("table") {
		t.Error("a word that was already scored should not score again")
	}
	if m.game.score != 7 || m.game.latestScore != 0 {
		t.Errorf("after repeat: score = %d, latestScore = %d, want 7 and 0", m.game.score, m.game.latestScore)
	}

	if m.isValidWord("bleat") {
		t.Error("bleat is not in the dictionary")
	}
	if m.game.score != 7 || len(m.game.words) != 1 {
		t.Errorf("after miss: score = %d, words = %d, want 7 and 1", m.game.score, len(m.game.words))
	}
}

func TestSplashWaitsForDictionary(t *testing.T) {
	t.Parallel()
	m := &model{weight: letterWeights}
	m.ResetGame()
	m.page = splashPage

	// Before the fix, this key press dereferenced a nil dictionary.
	m.Update(keyPress("a"))
	if m.page != splashPage {
		t.Fatalf("page = %q, want %q while the dictionary is loading", m.page, splashPage)
	}
	if !strings.Contains(m.View(), "Loading dictionary") {
		t.Error("splash page should say the dictionary is loading")
	}

	dictionary := map[string]struct{}{"table": {}}
	m.Update(dictionaryLoadedMsg{dictionary: &dictionary})
	if m.dictionary == nil {
		t.Fatal("dictionary was not stored")
	}
	if !strings.Contains(m.View(), "Press any letter key to begin") {
		t.Error("splash page should prompt for a key once the dictionary has loaded")
	}

	m.Update(keyPress("a"))
	if m.page != mainPage {
		t.Fatalf("page = %q, want %q after a key press", m.page, mainPage)
	}
	if len(m.game.letters) != letterGroupSize {
		t.Errorf("got %d letters, want %d", len(m.game.letters), letterGroupSize)
	}
}

func TestDictionaryLoadErrorQuits(t *testing.T) {
	t.Parallel()
	m := &model{}
	loadErr := errors.New("no dictionary")

	_, cmd := m.Update(dictionaryLoadedMsg{err: loadErr})
	if !errors.Is(m.err, loadErr) {
		t.Errorf("err = %v, want %v", m.err, loadErr)
	}
	if cmd == nil {
		t.Fatal("expected a quit command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("expected the command to quit the program")
	}
}

func TestTypingAndSubmitting(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "tablexyzio", "table")

	typeWord(m, "tabqle") // q isn't one of the letters, so it's dropped
	if m.input != "table" {
		t.Fatalf("input = %q, want %q", m.input, "table")
	}

	m.Update(keyPress("backspace"))
	if m.input != "tabl" {
		t.Fatalf("input after backspace = %q, want %q", m.input, "tabl")
	}
	typeWord(m, "e")
	m.Update(keyPress("enter"))
	if m.input != "" || m.game.words["table"] != 7 {
		t.Errorf("input = %q, words = %v; want table to be scored", m.input, m.game.words)
	}

	typeWord(m, "tab")
	m.Update(keyPress("enter"))
	if m.input != "tab" || len(m.game.words) != 1 {
		t.Errorf("a word shorter than %d letters should not be submitted", minWordSize)
	}
}

func TestCountDictionaryMatchesIgnoresWriteFailure(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "does-not-exist"))

	m := newTestModel(t, "tablexyzio", "table", "babble")
	m.countDictionaryMatches()

	if m.game.maximumMatches != 2 {
		t.Errorf("maximumMatches = %d, want 2 even when words.txt can't be written", m.game.maximumMatches)
	}
}

func TestCountDictionaryMatchesWritesToTempDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)

	m := newTestModel(t, "tablexyzio", "table", "babble", "bat", "zebra")
	m.countDictionaryMatches()

	// zebra needs an r and bat is too short.
	if m.game.maximumMatches != 2 {
		t.Errorf("maximumMatches = %d, want 2", m.game.maximumMatches)
	}
	if want := m.scoreWord("table") + m.scoreWord("babble"); m.game.maximumScore != want {
		t.Errorf("maximumScore = %d, want %d", m.game.maximumScore, want)
	}

	content, err := os.ReadFile(filepath.Join(dir, "words.txt"))
	if err != nil {
		t.Fatalf("reading words.txt from TMPDIR: %v", err)
	}
	got := strings.Fields(string(content))
	sort.Strings(got)
	if want := []string{"babble", "table"}; !slices.Equal(got, want) {
		t.Errorf("words.txt = %v, want %v", got, want)
	}
}

func TestSortedKeys(t *testing.T) {
	t.Parallel()
	got := sortedKeys(map[string]int{"pear": 1, "apple": 2, "fig": 3})
	if want := []string{"apple", "fig", "pear"}; !slices.Equal(got, want) {
		t.Errorf("sortedKeys = %v, want %v", got, want)
	}
}

func TestParseWords(t *testing.T) {
	t.Parallel()
	input := "table\nParis\nNASA\ndon't\ncafé\n  babble  \n\nx2\n"

	got, err := parseWords(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"babble", "table"}; !slices.Equal(slices.Sorted(maps.Keys(*got)), want) {
		t.Errorf("parseWords kept %v, want %v", slices.Sorted(maps.Keys(*got)), want)
	}
}

func TestLoadWordFile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "words")
	if err := os.WriteFile(path, []byte("table\nZebra\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := loadWordFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if words := slices.Sorted(maps.Keys(*got)); !slices.Equal(words, []string{"table"}) {
		t.Errorf("loaded %v, want [table]", words)
	}

	if _, err := loadWordFile(filepath.Join(t.TempDir(), "missing")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing file: err = %v, want fs.ErrNotExist", err)
	}
}
