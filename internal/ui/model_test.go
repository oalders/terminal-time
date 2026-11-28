package ui

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/oalders/terminal-time/internal/dictionary"
	"github.com/oalders/terminal-time/internal/game"
)

// newTestModel returns a model on the main page with a fixed set of letters
// and a small dictionary, so that tests don't depend on randomness or on the
// system dictionary.
func newTestModel(t *testing.T, letters string, words ...string) *Model {
	t.Helper()
	m := New(nil, "")
	m.dict = dictionary.New(words...)
	m.startRound([]rune(letters))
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

func typeWord(m *Model, word string) {
	for _, r := range word {
		m.Update(keyPress(string(r)))
	}
}

func TestSplashWaitsForDictionary(t *testing.T) {
	t.Parallel()
	m := New(func() (dictionary.Dictionary, error) { return dictionary.New("table"), nil }, "")

	// A key press before the dictionary loads must not start a round.
	m.Update(keyPress("a"))
	if m.page != splashPage {
		t.Fatalf("page = %d, want the splash page while the dictionary is loading", m.page)
	}
	if !strings.Contains(m.View(), "Loading dictionary") {
		t.Error("splash page should say the dictionary is loading")
	}

	m.Update(m.Init()())
	if !strings.Contains(m.View(), "Press any letter key to begin") {
		t.Error("splash page should prompt for a key once the dictionary has loaded")
	}

	m.Update(keyPress("a"))
	if m.page != mainPage {
		t.Fatalf("page = %d, want the main page after a key press", m.page)
	}
	if got := len(m.game.Letters()); got != game.LetterCount {
		t.Errorf("got %d letters, want %d", got, game.LetterCount)
	}
}

func TestDictionaryLoadErrorQuits(t *testing.T) {
	t.Parallel()
	m := New(nil, "")
	loadErr := errors.New("no dictionary")

	_, cmd := m.Update(dictionaryLoadedMsg{err: loadErr})
	if !errors.Is(m.Err(), loadErr) {
		t.Errorf("Err() = %v, want %v", m.Err(), loadErr)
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
	if m.input != "" || m.game.Points("table") != 7 {
		t.Errorf("input = %q, found = %v; want table to be scored", m.input, m.game.Found())
	}
	if rows := m.history.Rows(); len(rows) != 1 || rows[0][0] != "table" || rows[0][1] != "7" {
		t.Errorf("history rows = %v, want [[table 7]]", rows)
	}
	view := m.View()
	if !strings.Contains(view, `Previous word: table (7) \o/`) {
		t.Error("view should show the scored word and its reaction")
	}
}

func TestCapitalLettersAreAccepted(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "tablexyzio", "table")

	typeWord(m, "TaBlE")
	if m.input != "table" {
		t.Fatalf("input = %q, want capitals typed as lowercase", m.input)
	}
	typeWord(m, "Q") // not one of the letters in either case
	if m.input != "table" {
		t.Errorf("input = %q, a capital that isn't in play should be dropped", m.input)
	}
}

func TestNonASCIIKeysAreDropped(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "tablekxyzi")

	// strings.ToLower turns the Kelvin sign (U+212A) into an ASCII k.
	typeWord(m, "\u212a")
	if m.input != "" {
		t.Errorf("input = %q, a non-ASCII key should not type a letter", m.input)
	}
}

func TestViewWithNoAnswers(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "tablexyzio")
	view := m.View()
	if !strings.Contains(view, "Total score: 0 / 0") {
		t.Error("view should render when no word can be made")
	}
	// With no possible score the bar must render empty, not as NaN.
	if !strings.Contains(view, m.progress.ViewAs(0)) {
		t.Error("progress bar should be empty when the maximum score is 0")
	}
}

func TestRejectedWordReactions(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "tablexyzio", "table")

	tests := []struct {
		word string
		want string
	}{
		{"table", `Previous word: table (7) \o/`},
		{"table", "Previous word: table (0) (╯°□°）╯︵ ┻━┻ already found"},
		{"bleat", "Previous word: bleat (0) (✖╭╮✖) not in the word list"},
	}
	for _, tc := range tests {
		typeWord(m, tc.word)
		m.Update(keyPress("enter"))
		checkPreviousWord(t, m, tc.want)
		if m.input != "" {
			t.Errorf("after %q, input = %q, want it cleared", tc.word, m.input)
		}
	}
	if rows := m.history.Rows(); len(rows) != 1 {
		t.Errorf("history rows = %v, want only table", rows)
	}
}

func TestTooShortKeepsInput(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "tablexyzio", "table")

	m.Update(keyPress("enter"))
	if m.last != nil {
		t.Errorf("enter with no input should do nothing, got %+v", m.last)
	}

	typeWord(m, "tab")
	m.Update(keyPress("enter"))
	checkPreviousWord(t, m, "Previous word: tab (0) (・_・;) too short, needs at least 4 letters")
	if m.input != "tab" {
		t.Fatalf("input = %q, want a too-short word kept so it can be extended", m.input)
	}
	if rows := m.history.Rows(); len(rows) != 0 {
		t.Errorf("history rows = %v, a too-short word should not be listed", rows)
	}

	typeWord(m, "le")
	m.Update(keyPress("enter"))
	if m.input != "" || m.game.Points("table") != 7 {
		t.Errorf("input = %q, found = %v; want the extended word to score", m.input, m.game.Found())
	}
}

// checkPreviousWord checks the whole previous word line, so that a reason
// can't be missing or added where it shouldn't be, and that the view shows it.
func checkPreviousWord(t *testing.T, m *Model, want string) {
	t.Helper()
	if got := m.previousWord(); got != want {
		t.Errorf("previous word = %q, want %q", got, want)
	}
	if !strings.Contains(m.View(), want) {
		t.Errorf("view should contain %q", want)
	}
}

func TestQuitFromAnyPage(t *testing.T) {
	t.Parallel()
	for _, p := range []page{splashPage, mainPage, helpPage, confirmationPage} {
		for _, key := range []tea.KeyType{tea.KeyCtrlC, tea.KeyCtrlQ} {
			m := newTestModel(t, "tablexyzio")
			m.page = p
			_, cmd := m.Update(tea.KeyMsg{Type: key})
			if cmd == nil {
				t.Fatalf("page %d, %s: expected a quit command", p, key)
			}
			if _, ok := cmd().(tea.QuitMsg); !ok {
				t.Errorf("page %d, %s: command did not quit", p, key)
			}
		}
	}
}

func TestHelpPage(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "tablexyzio")

	m.Update(tea.KeyMsg{Type: tea.KeyCtrlH})
	if m.page != helpPage || !strings.Contains(m.View(), "at least 4 characters") {
		t.Fatal("ctrl+h should show the help page")
	}
	m.Update(keyPress("x"))
	if m.page != mainPage {
		t.Error("any key should leave the help page")
	}
}

func TestNewRoundResetsHistoryCursor(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "tablexyzio", "able", "bait", "bale", "tablet")
	for _, w := range []string{"able", "bait", "bale", "tablet"} {
		typeWord(m, w)
		m.Update(keyPress("enter"))
	}
	if m.history.Cursor() != 3 {
		t.Fatalf("cursor = %d, want 3 on the latest word", m.history.Cursor())
	}

	m.startRound([]rune("tablexyzio"))
	if m.history.Cursor() != 0 {
		t.Errorf("cursor = %d after a new round, want 0", m.history.Cursor())
	}
}

func TestNewGameConfirmation(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "tablexyzio", "table")
	typeWord(m, "table")
	m.Update(keyPress("enter"))

	m.Update(tea.KeyMsg{Type: tea.KeyCtrlN})
	if m.page != confirmationPage {
		t.Fatalf("page = %d, want the confirmation page", m.page)
	}
	m.Update(keyPress("n"))
	if m.page != mainPage || len(m.game.Found()) != 1 {
		t.Fatal("declining should keep the current round")
	}

	m.Update(tea.KeyMsg{Type: tea.KeyCtrlN})
	m.Update(keyPress("y"))
	if m.page != mainPage || len(m.game.Found()) != 0 || len(m.history.Rows()) != 0 || m.last != nil {
		t.Error("confirming should start a fresh round")
	}
}

func TestAnswerFile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "answers.txt")
	m := New(nil, path)
	m.dict = dictionary.New("table", "babble", "bat", "zebra")
	m.startRound([]rune("tablexyzio"))

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading the answer file: %v", err)
	}
	if got, want := strings.Fields(string(content)), []string{"babble", "table"}; !slices.Equal(got, want) {
		t.Errorf("answer file = %v, want %v", got, want)
	}
	if strings.Contains(m.View(), "Error writing") {
		t.Error("view should not report an error after a successful write")
	}
}

func TestAnswerFileWriteFailure(t *testing.T) {
	t.Parallel()
	m := New(nil, filepath.Join(t.TempDir(), "missing-dir", "answers.txt"))
	m.dict = dictionary.New("table")
	m.startRound([]rune("tablexyzio"))

	if m.page != mainPage || m.game.AnswerCount() != 1 {
		t.Fatal("the round should start even when the answer file can't be written")
	}
	if !strings.Contains(m.View(), "Error writing the answer file: open ") {
		t.Error("view should report the failed write")
	}
}

func TestNoAnswerFileByDefault(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "tablexyzio", "table")
	// Without the flag there is no path, so an unconditional write would fail
	// and set the error.
	if m.answerErr != nil || strings.Contains(m.View(), "Error writing") {
		t.Errorf("nothing should be written without -answers, got %v", m.answerErr)
	}
}

func TestAnswerFileRecoversAndOverwrites(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "later")
	path := filepath.Join(dir, "answers.txt")
	m := New(nil, path)
	m.dict = dictionary.New("table", "tablet", "joke")

	m.startRound([]rune("tablexyzio"))
	if m.answerErr == nil {
		t.Fatal("expected a write error while the directory is missing")
	}

	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	m.startRound([]rune("tablexyzio"))
	m.startRound([]rune("jokeabcdfg"))
	if m.answerErr != nil || strings.Contains(m.View(), "Error writing") {
		t.Errorf("error should clear once a later round writes the file: %v", m.answerErr)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Fields(string(content)); !slices.Equal(got, []string{"joke"}) {
		t.Errorf("answer file = %v, want only this round's [joke]", got)
	}
}

func TestInputLengthIsCapped(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "tablexyzio")
	typeWord(m, strings.Repeat("a", maxInputLength+5))
	if len(m.input) != maxInputLength {
		t.Fatalf("input length = %d, want it capped at %d", len(m.input), maxInputLength)
	}
	// Deleting a letter at the cap makes room for one more.
	m.Update(keyPress("backspace"))
	typeWord(m, "bb")
	if want := strings.Repeat("a", maxInputLength-1) + "b"; m.input != want {
		t.Errorf("input = %q, want %q", m.input, want)
	}
	if strings.Contains(inputStyle.Render(m.input), "\n") {
		t.Error("a word at the cap should fit the input box on one line")
	}
}
