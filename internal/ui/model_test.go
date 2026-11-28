package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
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
		word       string
		head, note string
	}{
		{"table", `Previous word: table (7) \o/`, "rank up!"},
		{"table", "Previous word: table (0) (╯°□°）╯︵ ┻━┻", "already found"},
		{"bleat", "Previous word: bleat (0) (✖╭╮✖)", "not in the word list"},
	}
	for _, tc := range tests {
		typeWord(m, tc.word)
		m.Update(keyPress("enter"))
		checkPreviousWord(t, m, tc.head, tc.note)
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
	checkPreviousWord(t, m, "Previous word: tab (0) (・_・;)", "too short, needs at least 4 letters")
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

// checkPreviousWord checks the whole previous word description, so that a
// note can't be missing or added where it shouldn't be, and that the view
// shows it. wantNotes are the reason a word didn't score, or what a scoring
// word celebrates, if anything.
func checkPreviousWord(t *testing.T, m *Model, wantHead string, wantNotes ...string) {
	t.Helper()
	head, notes := m.previousWordParts()
	texts := make([]string, len(notes))
	for i, n := range notes {
		texts[i] = n.text
	}
	if head != wantHead || !slices.Equal(texts, wantNotes) {
		t.Errorf("previous word = %q, %q; want %q, %q", head, texts, wantHead, wantNotes)
	}
	view := m.View()
	for _, s := range append([]string{wantHead}, wantNotes...) {
		if !strings.Contains(view, s) {
			t.Errorf("view should contain %q", s)
		}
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
	if m.page != helpPage || !strings.Contains(m.View(), "at least 4 letters") {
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
	if rows := m.history.Rows(); len(rows) != 0 {
		t.Fatalf("history rows = %v after a new round, want none", rows)
	}
	// The table sorts the words, and the cursor follows the latest.
	for i, w := range []string{"able", "tablet"} {
		typeWord(m, w)
		m.Update(keyPress("enter"))
		if m.history.Cursor() != i {
			t.Errorf("cursor = %d after %q, want %d on the latest word", m.history.Cursor(), w, i)
		}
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
	// The box is a border around one line, so a word that wraps makes it
	// taller than the empty box.
	if got, want := lipgloss.Height(m.inputBox()), lipgloss.Height(newTestModel(t, "tablexyzio").inputBox()); got != want {
		t.Errorf("input box is %d lines tall, want %d: a word at the cap should fit on one line", got, want)
	}
}

func resize(m *Model, width, height int) {
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})
}

// checkFits checks that the view is no bigger than the window.
func checkFits(t *testing.T, m *Model, name string) {
	t.Helper()
	view := m.View()
	if got := lipgloss.Height(view); got > m.height {
		t.Errorf("%s at %dx%d: view is %d lines tall", name, m.width, m.height, got)
	}
	if got := lipgloss.Width(view); got > m.width {
		t.Errorf("%s at %dx%d: view is %d columns wide", name, m.width, m.height, got)
	}
}

func TestViewFitsTheWindow(t *testing.T) {
	t.Parallel()
	sizes := [][2]int{{minWidth, minHeight}, {80, 24}, {100, 30}, {defaultWidth, defaultHeight}, {250, 80}}
	for _, size := range sizes {
		m := New(func() (dictionary.Dictionary, error) { return dictionary.New("table"), nil }, "")
		resize(m, size[0], size[1])
		checkFits(t, m, "loading splash page")
		m.Update(m.Init()())
		checkFits(t, m, "splash page")

		m.Update(keyPress("a"))
		m.startRound([]rune("tablexyzio"))
		checkFits(t, m, "main page")
		if !ringShown(m) {
			t.Errorf("at %dx%d the main page should show the ring of letter tiles", size[0], size[1])
		}
		// The longest previous-word line, a long input and an answer file
		// error all at once.
		typeWord(m, "tab")
		m.Update(keyPress("enter"))
		typeWord(m, strings.Repeat("t", maxInputLength))
		m.answerErr = errors.New("writing the answer file: open /some/long/path/to/answers.txt: no such file or directory")
		checkFits(t, m, "busy main page")
		if !strings.Contains(m.View(), "too short") {
			t.Errorf("at %dx%d the main page should still show why the word was rejected", size[0], size[1])
		}

		m.Update(tea.KeyMsg{Type: tea.KeyCtrlH})
		checkFits(t, m, "help page")
		m.Update(keyPress("x"))
		m.Update(tea.KeyMsg{Type: tea.KeyCtrlN})
		checkFits(t, m, "confirmation page")
	}
}

// ringShown reports whether every line of the small or the big ring appears
// in the view.
func ringShown(m *Model) bool {
	view := m.View()
	for _, big := range []bool{false, true} {
		shown := true
		for _, line := range strings.Split(m.ring(big), "\n") {
			// A blank line would match any view, so it proves nothing.
			if strings.TrimSpace(line) != "" && !strings.Contains(view, line) {
				shown = false
			}
		}
		if shown {
			return true
		}
	}
	return false
}

func TestRingOrder(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "tablexyzio", "table")
	for _, big := range []bool{false, true} {
		// Keep only the letters, dropping the big tiles' borders.
		got := strings.Map(func(r rune) rune {
			if r >= 'A' && r <= 'Z' {
				return r
			}
			return -1
		}, m.ring(big))
		if got != "TABLEXYZIO" {
			t.Errorf("ring(%v) reads %q, want the letters in order", big, got)
		}
	}
}

func TestTooSmallWindow(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "tablexyzio", "table")
	if strings.Contains(m.View(), "enlarge") {
		t.Fatal("the default size should be big enough to play")
	}

	for _, size := range [][2]int{{minWidth - 1, minHeight}, {minWidth, minHeight - 1}} {
		resize(m, size[0], size[1])
		view := m.View()
		if !strings.Contains(view, "Please enlarge the terminal") || strings.Contains(view, "Total score") {
			t.Errorf("at %dx%d the view should ask for a bigger terminal instead of the game", size[0], size[1])
		}
	}

	// The game carries on once the window is big enough again.
	resize(m, minWidth, minHeight)
	typeWord(m, "table")
	m.Update(keyPress("enter"))
	if view := m.View(); strings.Contains(view, "enlarge") || !strings.Contains(view, `\o/`) {
		t.Error("the main page should come back once the window is big enough")
	}
}

func TestResizeSizesTheFoundWordsTable(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "tablexyzio", "table")

	resize(m, 100, 24)
	short := m.history.Height()
	resize(m, 100, 30)
	if got := m.history.Height(); got != short+6 {
		t.Errorf("table height = %d after growing the window 6 lines, want %d", got, short+6)
	}
	// Past maxHeight the layout stops growing.
	resize(m, 100, maxHeight+20)
	tallest := m.history.Height()
	resize(m, 100, maxHeight)
	if m.history.Height() != tallest {
		t.Errorf("table height = %d, want it capped at %d", m.history.Height(), tallest)
	}

	// A new round builds a new table, which must keep the window's size.
	m.startRound([]rune("tablexyzio"))
	if m.history.Height() != tallest {
		t.Errorf("table height = %d after a new round, want %d", m.history.Height(), tallest)
	}
}

func TestResizeSizesTheProgressBar(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "tablexyzio", "table")
	resize(m, minWidth, minHeight)
	narrow := lipgloss.Width(m.progress.ViewAs(0))
	resize(m, minWidth+10, minHeight)
	if got := lipgloss.Width(m.progress.ViewAs(0)); got != narrow+10 {
		t.Errorf("progress bar is %d wide after widening the window by 10, want %d", got, narrow+10)
	}
	resize(m, 250, 80)
	if got := lipgloss.Width(m.progress.ViewAs(0)); got > maxProgressWidth {
		t.Errorf("progress bar is %d wide in a big window, want at most %d", got, maxProgressWidth)
	}
}

func TestLongAnswerErrorStillFits(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "tablexyzio", "table")
	resize(m, minWidth, minHeight)
	m.answerErr = errors.New(strings.Repeat("a very long error ", 100))
	checkFits(t, m, "main page with a long error")
	// The error is cut, not the game.
	view := m.View()
	if !ringShown(m) || !strings.Contains(view, "Words found") || !strings.Contains(view, "Total score") {
		t.Error("a long error should not push the letters or the stats out of the pane")
	}
	if !strings.Contains(view, "a very long error") {
		t.Error("the start of the error should still be shown")
	}
}

func TestCentreKeepsABlockAligned(t *testing.T) {
	t.Parallel()
	// The short last line must start where the long one does.
	lines := strings.Split(centre(20, block("abcdef\nab")), "\n")
	if len(lines) != 2 || strings.Index(lines[0], "a") <= 0 ||
		strings.Index(lines[0], "a") != strings.Index(lines[1], "a") {
		t.Errorf("centred block = %q, want its lines aligned", lines)
	}
}

func TestPangramIsCelebrated(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "nightmares", "nightmares", "smearing")
	if !strings.Contains(m.View(), "Pangrams: 0 / 1") {
		t.Error("view should count the round's pangrams")
	}

	typeWord(m, "smearing")
	m.Update(keyPress("enter"))
	checkPreviousWord(t, m, `Previous word: smearing (11) \o/`, "rank up!")
	if strings.Contains(m.View(), "PANGRAM") {
		t.Error("an ordinary word should not be celebrated as a pangram")
	}

	typeWord(m, "nightmares")
	m.Update(keyPress("enter"))
	checkPreviousWord(t, m, `Previous word: nightmares (26) \o/`, "★ PANGRAM! +10 bonus ★", "rank up!")
	if !strings.Contains(m.View(), "Pangrams: 1 / 1") {
		t.Error("view should count the found pangram")
	}
	want := []table.Row{{"★ nightmares", "26"}, {"smearing", "11"}}
	if rows := m.history.Rows(); !slices.EqualFunc(rows, want, slices.Equal) {
		t.Errorf("history rows = %v, want %v with the pangram marked", rows, want)
	}
	if m.history.Cursor() != 0 {
		t.Errorf("cursor = %d, want it on the marked pangram", m.history.Cursor())
	}

	resize(m, minWidth, minHeight)
	checkFits(t, m, "main page after a pangram")
	if view := m.View(); !strings.Contains(view, "PANGRAM") || !strings.Contains(view, "rank up!") ||
		!strings.Contains(view, "Rank: ") || !ringShown(m) {
		t.Error("a small window should still show the pangram banner, the rank up, the rank and the letters")
	}

	// A repeat scores nothing, so it isn't celebrated again.
	resize(m, defaultWidth, defaultHeight)
	typeWord(m, "nightmares")
	m.Update(keyPress("enter"))
	checkPreviousWord(t, m, "Previous word: nightmares (0) (╯°□°）╯︵ ┻━┻", "already found")
	if strings.Contains(m.View(), "PANGRAM") || !strings.Contains(m.View(), "Pangrams: 1 / 1") {
		t.Error("a repeated pangram should not be celebrated or counted again")
	}
}

func TestRoundWithoutPangrams(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "tablexyzio", "table")
	typeWord(m, "table")
	m.Update(keyPress("enter"))
	view := m.View()
	if strings.Contains(view, "Pangrams") || strings.Contains(view, "★") {
		t.Error("a round with no pangram should not mention pangrams")
	}
}

func TestHelpMentionsPangramBonus(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "tablexyzio")
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlH})
	want := fmt.Sprintf("A pangram uses all %d letters and scores %d bonus points.", game.LetterCount, game.PangramBonus)
	if !strings.Contains(m.View(), want) {
		t.Error("help should explain the pangram bonus")
	}
}

func TestRankIsShown(t *testing.T) {
	t.Parallel()
	// MaxScore is 4 + 4 + 31 + 35 = 74.
	m := newTestModel(t, "tablexyzio", "tile", "toil", "zizz", "zizzy")
	ladder := game.Ranks()
	view := m.View()
	if !strings.Contains(view, "Rank: "+ladder[0].Name) || !strings.Contains(view, "Next: "+ladder[1].Name+" in 4") {
		t.Errorf("view should show the first rank and the 4 points to the next")
	}

	typeWord(m, "tile")
	m.Update(keyPress("enter"))
	checkPreviousWord(t, m, `Previous word: tile (4) \o/`, "rank up!")
	if !strings.Contains(m.View(), "Rank: "+ladder[1].Name) {
		t.Errorf("view should show the new rank %q", ladder[1].Name)
	}

	// 8 points is one short of the next rank, so no rank up.
	typeWord(m, "toil")
	m.Update(keyPress("enter"))
	checkPreviousWord(t, m, `Previous word: toil (4) \o/`)
	if view := m.View(); strings.Contains(view, "rank up!") || !strings.Contains(view, "Next: "+ladder[2].Name+" in 1") {
		t.Error("view should say the next rank is 1 point away, without a rank up")
	}

	for _, w := range []string{"zizz", "zizzy"} {
		typeWord(m, w)
		m.Update(keyPress("enter"))
	}
	top := ladder[len(ladder)-1].Name
	if view := m.View(); !strings.Contains(view, "Rank: "+top) || strings.Contains(view, "Next:") {
		t.Errorf("with every point scored the view should show %q and no next rank", top)
	}
}

func TestRankWithNothingToScore(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "tablexyzio")
	view := m.View()
	if !strings.Contains(view, "Rank: "+game.Ranks()[0].Name) || strings.Contains(view, "Next:") {
		t.Error("a round with nothing to score should show the first rank and no next rank")
	}
}
