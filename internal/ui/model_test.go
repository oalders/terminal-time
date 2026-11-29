package ui

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
	"github.com/oalders/terminal-time/internal/dictionary"
	"github.com/oalders/terminal-time/internal/game"
	"github.com/oalders/terminal-time/internal/scores"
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
	if !strings.Contains(m.View(), loadingPrompt) {
		t.Error("splash page should say the dictionary is loading")
	}

	m.Update(m.loadDictionary())
	if view := m.View(); !strings.Contains(view, startPrompt) || !strings.Contains(view, "any key start") {
		t.Error("splash page should prompt for any key once the dictionary has loaded")
	}

	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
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
	m := newTestModel(t, "xtableyzi", "table")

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
	if got := sidebarText(m); !strings.Contains(got, "Words 1 / 1") || !strings.Contains(got, "table") {
		t.Errorf("sidebar = %q, want table listed", got)
	}
	view := m.View()
	if !strings.Contains(view, `+7 table \o/`) {
		t.Error("view should show the scored word and its reaction")
	}
}

func TestCapitalLettersAreAccepted(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table")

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
	m := newTestModel(t, "xtablekyz")

	// strings.ToLower turns the Kelvin sign (U+212A) into an ASCII k.
	typeWord(m, "\u212a")
	if m.input != "" {
		t.Errorf("input = %q, a non-ASCII key should not type a letter", m.input)
	}
}

func paste(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s), Paste: true} }

func TestPastedLettersAreTyped(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtablekyz")

	m.Update(paste("TaB"))
	if m.input != "tab" {
		t.Fatalf("input = %q, want a paste typed letter by letter", m.input)
	}
	// q isn't in play, and neither the Kelvin sign nor a digit is a letter
	// that can be.
	_, cmd := m.Update(paste("lqK7e"))
	if m.input != "table" {
		t.Errorf("input = %q, want only the letters in play kept", m.input)
	}
	if cmd == nil {
		t.Error("a pasted letter that isn't in play should start a nudge's timer")
	}
	checkToast(t, m, "q is not one of the letters")
}

func TestNudgeForLetterNotInPlay(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table")

	typeWord(m, "ta")
	if _, cmd := m.Update(keyPress("Q")); cmd == nil {
		t.Error("a nudge should start its timer")
	}
	checkToast(t, m, "q is not one of the letters")
	if m.input != "ta" {
		t.Errorf("input = %q, a letter not in play should not be typed", m.input)
	}
	// Keys that aren't letters don't nudge.
	m.toast = nil
	for _, k := range []tea.KeyMsg{keyPress("7"), keyPress("K"), {Type: tea.KeyRunes, Runes: []rune("q"), Alt: true}} {
		m.Update(k)
	}
	if m.toast != nil {
		t.Errorf("toast = %q, want no nudge for a key that isn't a letter", m.toast.head)
	}
}

// TestToastFadesThenGoes walks a toast through its timers, which a test
// sends itself rather than waiting for.
func TestToastFadesThenGoes(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table")

	typeWord(m, "table")
	if _, cmd := m.Update(keyPress("enter")); cmd == nil {
		t.Fatal("a toast should start its timer")
	}
	first := m.toastGen
	typeWord(m, "tablet")
	m.Update(keyPress("enter"))

	// The first toast's timer must not fade or clear the second toast, nor
	// start another timer.
	if _, cmd := m.Update(toastFadeMsg{first}); cmd != nil {
		t.Error("a stale fade should start no timer")
	}
	m.Update(toastClearMsg{first})
	if m.toast == nil || m.toast.faded {
		t.Fatal("a stale timer should leave the newer toast alone")
	}

	if _, cmd := m.Update(toastFadeMsg{m.toastGen}); cmd == nil || m.toast == nil || !m.toast.faded {
		t.Fatal("the toast should fade, and start the timer that clears it")
	}
	checkToast(t, m, "tablet: not in the word list (✖╭╮✖)")
	m.Update(toastClearMsg{m.toastGen})
	if m.toast != nil || strings.Contains(m.View(), "tablet:") {
		t.Error("the toast should be gone once it has faded")
	}
}

func TestTilesFlashWhenAWordScores(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "hnigtmare", "nightmare", "migrate")

	tests := []struct {
		word string
		want flash
	}{
		{"migrate", wordFlash},
		{"nightmare", pangramFlash},
		// A repeat scores nothing, so it doesn't flash.
		{"nightmare", noFlash},
		{"mist", noFlash},
	}
	for _, tc := range tests {
		m.flash = noFlash
		typeWord(m, tc.word)
		m.Update(keyPress("enter"))
		if m.flash != tc.want {
			t.Errorf("after %q, flash = %d, want %d", tc.word, m.flash, tc.want)
		}
	}

	m.startFlash(wordFlash)
	stale := m.flashGen
	m.startFlash(pangramFlash)
	m.Update(flashDoneMsg{stale})
	if m.flash != pangramFlash {
		t.Error("a stale timer should leave the newer flash alone")
	}
	m.Update(flashDoneMsg{m.flashGen})
	if m.flash != noFlash {
		t.Error("the flash should end when its timer does")
	}
}

func TestPangramFlashesLonger(t *testing.T) {
	t.Parallel()
	if flashDuration(pangramFlash) <= flashDuration(wordFlash) {
		t.Errorf("pangram flash = %v, word flash = %v; want the pangram's longer",
			flashDuration(pangramFlash), flashDuration(wordFlash))
	}
}

// TestLongToastFits checks a toast as long as the input allows, with notes
// below it, in the smallest window.
func TestLongToastFits(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("nightmare", maxInputLength/len("nightmare"))
	m := newTestModel(t, "hnigtmare", "nightmare")
	resize(m, minWidth, minHeight)

	typeWord(m, long)
	m.Update(keyPress("enter"))
	checkFits(t, m, "a long rejected word")
	if v := m.toastView(20); lipgloss.Height(v) != 2 || lipgloss.Width(v) > 20 {
		t.Errorf("toast =\n%s\nwant two lines at most 20 wide", v)
	}
	typeWord(m, "nightmare")
	m.Update(keyPress("enter"))
	checkFits(t, m, "a pangram with its notes")
}

func TestNewRoundClearsFeedback(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table")
	typeWord(m, "table")
	m.Update(keyPress("enter"))
	if m.toast == nil || m.flash != wordFlash {
		t.Fatal("a scored word should show a toast and flash the tiles")
	}

	m.startRound([]rune("xtableyzi"))
	if m.toast != nil || m.flash != noFlash {
		t.Error("a new round should start with no toast and no flash")
	}
}

func TestViewWithNoAnswers(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi")
	view := m.View()
	if !strings.Contains(view, "1UP 000000 / 000000") {
		t.Error("view should render when no word can be made")
	}
	// With no possible score the ladder must be empty, with no rank reached.
	bar := ladderBar(m, 30)
	if strings.ContainsAny(bar, "━◆") || strings.Count(bar, "◇") != len(game.Ranks()) {
		t.Errorf("ladder = %q, want it empty when the maximum score is 0", bar)
	}
}

func TestToastReactions(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table")

	tests := []struct {
		word  string
		head  string
		notes []string
	}{
		{"table", `+7 table \o/`, []string{"rank up!"}},
		{"table", "table: already found (╯°□°）╯︵ ┻━┻", nil},
		{"bleat", "bleat: not in the word list (✖╭╮✖)", nil},
	}
	for _, tc := range tests {
		typeWord(m, tc.word)
		m.Update(keyPress("enter"))
		checkToast(t, m, tc.head, tc.notes...)
		if m.input != "" {
			t.Errorf("after %q, input = %q, want it cleared", tc.word, m.input)
		}
	}
	if got := m.game.Found(); !slices.Equal(got, []string{"table"}) {
		t.Errorf("found = %v, want only table", got)
	}
}

func TestTooShortKeepsInput(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table")

	m.Update(keyPress("enter"))
	if m.last != nil {
		t.Errorf("enter with no input should do nothing, got %+v", m.last)
	}

	typeWord(m, "tab")
	m.Update(keyPress("enter"))
	checkToast(t, m, "tab: too short, needs at least 4 letters (・_・;)")
	if m.input != "tab" {
		t.Fatalf("input = %q, want a too-short word kept so it can be extended", m.input)
	}
	if got := m.game.FoundCount(); got != 0 {
		t.Errorf("found %d words, a too-short word should not score", got)
	}

	typeWord(m, "le")
	m.Update(keyPress("enter"))
	if m.input != "" || m.game.Points("table") != 7 {
		t.Errorf("input = %q, found = %v; want the extended word to score", m.input, m.game.Found())
	}
}

// checkToast checks the whole toast, so that a note can't be missing or
// added where it shouldn't be, and that the view shows it. wantNotes are
// what a scoring word celebrates, if anything.
func checkToast(t *testing.T, m *Model, wantHead string, wantNotes ...string) {
	t.Helper()
	if m.toast == nil {
		t.Errorf("no toast, want %q", wantHead)
		return
	}
	texts := make([]string, len(m.toast.notes))
	for i, n := range m.toast.notes {
		texts[i] = n.text
	}
	if m.toast.head != wantHead || !slices.Equal(texts, wantNotes) {
		t.Errorf("toast = %q, %q; want %q, %q", m.toast.head, texts, wantHead, wantNotes)
	}
	view := m.View()
	for _, s := range append([]string{wantHead}, wantNotes...) {
		if !strings.Contains(view, s) {
			t.Errorf("view should contain %q", s)
		}
	}
}

func TestHelpPage(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi")

	m.Update(tea.KeyMsg{Type: tea.KeyCtrlH})
	if m.page != helpPage || !strings.Contains(m.View(), "at least 4 letters") {
		t.Fatal("ctrl+h should show the help page")
	}
	if !strings.Contains(m.View(), "any key back to the game") {
		t.Error("the help page's footer should say any key goes back")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.page != mainPage {
		t.Error("any key, not just a letter, should leave the help page")
	}
}

func TestNewRoundClearsTheSidebar(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "able", "bait", "tablet")
	for _, w := range []string{"able", "bait", "tablet"} {
		typeWord(m, w)
		m.Update(keyPress("enter"))
	}
	m.startRound([]rune("xtableyzi"))
	got := sidebarText(m)
	if !strings.Contains(got, "Words 0 / 3") || strings.Contains(got, "able") || strings.Contains(got, "letters") {
		t.Errorf("sidebar = %q after a new round, want no words", got)
	}
}

// sidebarText is the sidebar's content with room for every word.
func sidebarText(m *Model) string {
	return strings.Join(m.foundLines(100, 100), "\n")
}

// ladderBar is the bar of a ladder width cells wide, without its label.
func ladderBar(m *Model, width int) string {
	return strings.Split(m.ladder(width), "\n")[0]
}

func TestFoundWordsAreGroupedByLength(t *testing.T) {
	t.Parallel()
	words := []string{"able", "bait", "bale", "belt", "tablet", "table", "bleat", "bite"}
	m := newTestModel(t, "xtableyzi", words...)
	for _, w := range words {
		typeWord(m, w)
		m.Update(keyPress("enter"))
	}
	// 4-letter words are 4 wide, so 13 cells fit two columns and a gap of 2.
	// Each column is read top to bottom.
	want := []string{
		"Words 8 / 8",
		"",
		"6 letters · 1",
		"tablet",
		"",
		"5 letters · 2",
		"bleat  table",
		"",
		"4 letters · 5",
		"able  belt",
		"bait  bite",
		"bale",
	}
	if got := m.foundLines(13, 50); !slices.Equal(got, want) {
		t.Errorf("sidebar =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestFoundWordsThatDontFitAreCounted(t *testing.T) {
	t.Parallel()
	words := []string{"able", "bait", "bale", "belt", "tablet", "table", "bleat", "bite"}
	m := newTestModel(t, "xtableyzi", words...)
	for _, w := range words {
		typeWord(m, w)
		m.Update(keyPress("enter"))
	}
	// The same layout as TestFoundWordsAreGroupedByLength, cut short.
	want := []string{"Words 8 / 8", "", "6 letters · 1", "tablet", "", "5 letters · 2", "bleat  table", "+5 more"}
	if got := m.foundLines(13, 8); !slices.Equal(got, want) {
		t.Errorf("sidebar = %q, want %q", got, want)
	}
	// One line fewer would end on the 5-letter heading, so that goes too.
	want = []string{"Words 8 / 8", "", "6 letters · 1", "tablet", "+7 more"}
	if got := m.foundLines(13, 7); !slices.Equal(got, want) {
		t.Errorf("sidebar = %q, want %q without a heading over no words", got, want)
	}
}

func TestBigCountsFitTheSidebar(t *testing.T) {
	t.Parallel()
	// Two pangrams and 2000 made-up 4-letter words, so the counts need four
	// digits: word i spells i's base-9 digits with the round's letters.
	const letters = "nightmare"
	words := []string{"nightmare", "earthming"}
	for i := range 2000 {
		w := make([]byte, 4)
		for j, n := len(w)-1, i; j >= 0; j, n = j-1, n/len(letters) {
			w[j] = letters[n%len(letters)]
		}
		words = append(words, string(w))
	}
	m := newTestModel(t, letters, words...)
	// One pangram and every made-up word, so the sidebar is full.
	for _, w := range words[1:] {
		typeWord(m, w)
		m.Update(keyPress("enter"))
	}
	for _, size := range [][2]int{{wideWidth, minHeight}, {maxWidth, maxHeight}, {minWidth, minHeight}} {
		resize(m, size[0], size[1])
		checkFits(t, m, "main page with big counts")
		if !strings.Contains(m.View(), "Pangrams 1 / 2") {
			t.Errorf("at %dx%d the sidebar should still count the pangrams", size[0], size[1])
		}
	}
}

func TestFooterKeepsQuit(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table")
	for width, want := range map[int]string{
		maxWidth: "enter submit • ctrl+s shuffle • ctrl+n new • ctrl+t hints • ctrl+h help • ctrl+q quit",
		60:       "enter submit • ctrl+s shuffle • ctrl+n new • ctrl+q quit",
		minWidth: "enter submit • ctrl+s shuffle • ctrl+q quit",
	} {
		resize(m, width, minHeight)
		if got := m.footerView(mainKeys); got != want {
			t.Errorf("footer at width %d = %q, want %q", width, got, want)
		}
	}
}

func TestNarrowLadderKeepsEveryMarker(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table")
	bar := ladderBar(m, 3)
	if got := strings.Count(bar, "◇") + strings.Count(bar, "◆"); got != len(game.Ranks()) {
		t.Errorf("ladder = %q, want a marker for each of the %d ranks", bar, len(game.Ranks()))
	}
}

func TestPangramColumnsLineUp(t *testing.T) {
	t.Parallel()
	// The dictionary is in memory, so made-up words will do: two pangrams and
	// two other words, all 9 letters long.
	words := []string{"earthming", "gartering", "nightmare", "terminate"}
	m := newTestModel(t, "hnigtmare", words...)
	for _, w := range words {
		typeWord(m, w)
		m.Update(keyPress("enter"))
	}
	// Two columns, read top to bottom, so the first holds a pangram over a
	// plain word. The second column must start at the same cell on both rows,
	// though ★ is one cell wide and three bytes long. The marked words are 11
	// cells wide, so 24 cells fit two columns and a gap of 2.
	want := []string{
		"★ earthming  ★ nightmare",
		"gartering    terminate",
	}
	if got := m.foundLines(24, 50); !slices.Equal(got[len(got)-2:], want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
}

func TestLadder(t *testing.T) {
	t.Parallel()
	// MaxScore is 4 + 4 + 31 + 35 = 74.
	m := newTestModel(t, "xtableyzi", "tile", "tilt", "zizz", "zizzy")
	ranks := game.Ranks()
	for _, tc := range []struct {
		word    string
		reached int
	}{{"", 1}, {"tile", 2}, {"zizzy", 6}, {"zizz", 7}, {"tilt", len(ranks)}} {
		if tc.word != "" {
			typeWord(m, tc.word)
			m.Update(keyPress("enter"))
		}
		for _, width := range []int{20, maxLadderWidth} {
			bar := ladderBar(m, width)
			if got := lipgloss.Width(bar); got != width {
				t.Errorf("ladder is %d wide, want %d", got, width)
			}
			if got := strings.Count(bar, "◆"); got != tc.reached {
				t.Errorf("after %q the ladder has %d ranks reached, want %d: %q", tc.word, got, tc.reached, bar)
			}
			if got := strings.Count(bar, "◆") + strings.Count(bar, "◇"); got != len(ranks) {
				t.Errorf("ladder has %d markers, want one per rank: %q", got, bar)
			}
		}
	}
	if bar := ladderBar(m, 20); strings.Contains(bar, "─") {
		t.Errorf("ladder = %q, want it full with every point scored", bar)
	}
}

func TestNewGameConfirmation(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table")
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
	if m.page != summaryPage || len(m.game.Found()) != 1 {
		t.Fatal("confirming should sum up the round before starting another")
	}
	// A second y, as from pressing it twice quickly, or any other key but
	// enter, keeps the summary up.
	for _, k := range []tea.KeyMsg{keyPress("y"), keyPress("x"), {Type: tea.KeySpace}, {Type: tea.KeyEsc}} {
		m.Update(k)
		if m.page != summaryPage {
			t.Fatalf("%q should not leave the summary", k)
		}
	}
	// The footer is the only place that says so, even in the smallest window.
	for _, size := range [][2]int{{defaultWidth, defaultHeight}, {minWidth, minHeight}} {
		resize(m, size[0], size[1])
		if !strings.Contains(m.footerView(summaryKeys), "enter next round") {
			t.Errorf("at %dx%d the summary's footer should say enter starts the next round", size[0], size[1])
		}
	}
	// The round is the first in the table, so the first enter saves the
	// initials, which the stray keys typed.
	m.Update(keyPress("enter"))
	if m.page != summaryPage || m.entering || !strings.Contains(m.View(), "1ST  YX ") {
		t.Fatalf("the first enter should save the initials and keep the summary up, got\n%s", m.View())
	}
	m.Update(keyPress("enter"))
	if m.page != mainPage || len(m.game.Found()) != 0 || m.last != nil ||
		!strings.HasPrefix(sidebarText(m), "Words 0 / ") {
		t.Error("leaving the summary should start a fresh round")
	}
}

// endRound confirms a new game, which shows the summary of this one.
func endRound(m *Model) string {
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlN})
	m.Update(keyPress("y"))
	return m.View()
}

func TestSummaryShowsScoreRankAndMissedWords(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table", "tablet", "bleat", "bite")
	typeWord(m, "bleat")
	m.Update(keyPress("enter"))

	view := endRound(m)
	for _, want := range []string{
		gameOverTitle,
		fmt.Sprintf("Score %d / %d · Rank %s", m.game.Score(), m.game.MaxScore(), m.game.Rank().Name),
		"Words 1 / 4",
		"Missed 3",
		"6 letters · 1", "tablet",
		"5 letters · 1", "table",
		"4 letters · 1", "bite",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("summary should contain %q, got\n%s", want, view)
		}
	}
	// It is the longest word found so far, and only that line may name it.
	if strings.Count(view, "bleat") != strings.Count(view, "longest bleat") {
		t.Error("summary should not list a word that was found as missed")
	}
}

func TestSummaryWhenEveryWordIsFound(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table")
	typeWord(m, "table")
	m.Update(keyPress("enter"))
	if view := endRound(m); !strings.Contains(view, "You found every word!") || strings.Contains(view, "Missed") {
		t.Errorf("summary =\n%s\nwant it to say every word was found", view)
	}
}

func TestSummaryWhenNoWordsWerePossible(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi") // an empty dictionary, so no answers
	if view := endRound(m); !strings.Contains(view, "No words were possible") || strings.Contains(view, "every word") {
		t.Errorf("summary =\n%s\nwant it to say no words were possible", view)
	}
}

func TestSummaryOfManyMissedWordsFits(t *testing.T) {
	t.Parallel()
	// 81 four-letter and 81 five-letter words over the round's letters.
	const letters = "xtableyzi"
	words := make([]string, 0, 2*len(letters)*len(letters))
	for _, a := range letters {
		for _, b := range letters {
			words = append(words, fmt.Sprintf("ta%c%c", a, b), fmt.Sprintf("tab%c%c", a, b))
		}
	}
	m := newTestModel(t, letters, words...)
	m.page = summaryPage
	for _, size := range [][2]int{{minWidth, minHeight}, {80, 24}, {250, 80}} {
		resize(m, size[0], size[1])
		checkFits(t, m, "summary of many missed words")
		// Only the biggest window has room for them all.
		if got, want := moreLine.MatchString(m.View()), size[1] < 80; got != want {
			t.Errorf("at %dx%d, counting the missed words that don't fit = %v, want %v", size[0], size[1], got, want)
		}
	}
}

func TestAnswerFile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "answers.txt")
	m := New(nil, path)
	m.dict = dictionary.New("table", "babble", "bat", "zebra")
	m.startRound([]rune("xtableyzi"))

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
	m.startRound([]rune("xtableyzi"))

	if m.page != mainPage || m.game.AnswerCount() != 1 {
		t.Fatal("the round should start even when the answer file can't be written")
	}
	if !strings.Contains(m.View(), "Error writing the answer file: open ") {
		t.Error("view should report the failed write")
	}
}

func TestNoAnswerFileByDefault(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table")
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

	m.startRound([]rune("xtableyzi"))
	if m.answerErr == nil {
		t.Fatal("expected a write error while the directory is missing")
	}

	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	m.startRound([]rune("xtableyzi"))
	m.startRound([]rune("jokeabcdf"))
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
	m := newTestModel(t, "xtableyzi")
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
	if got, want := lipgloss.Height(m.inputBox()), lipgloss.Height(newTestModel(t, "xtableyzi").inputBox()); got != want {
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
	sizes := [][2]int{
		{minWidth, minHeight},
		{60, 30},
		{wideWidth - 1, 24},
		{wideWidth, 24},
		{100, 30},
		{defaultWidth, defaultHeight},
		{250, 80},
	}
	for _, size := range sizes {
		m := New(func() (dictionary.Dictionary, error) { return dictionary.New("table"), nil }, "")
		resize(m, size[0], size[1])
		checkFits(t, m, "loading splash page")
		m.Update(m.loadDictionary())
		checkFits(t, m, "splash page")

		m.Update(keyPress("a"))
		m.startRound([]rune("xtableyzi"))
		checkFits(t, m, "main page")
		if !hiveShown(m) {
			t.Errorf("at %dx%d the main page should show the hive of letter tiles", size[0], size[1])
		}
		// The longest toast, a long input and an answer file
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
		m.Update(keyPress("y"))
		checkFits(t, m, "summary page")
	}
}

// hiveShown reports whether every line of the small or the big hive appears
// in the view.
func hiveShown(m *Model) bool {
	view := m.View()
	for _, big := range []bool{false, true} {
		shown := true
		for _, line := range strings.Split(m.hive(big), "\n") {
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

func TestHiveOrder(t *testing.T) {
	t.Parallel()
	// Every letter has exactly one tile.
	var seen []int
	for _, row := range hiveRows {
		seen = append(seen, row...)
	}
	slices.Sort(seen)
	if len(seen) != game.LetterCount {
		t.Fatalf("hiveRows = %v, want each of the %d letters once", hiveRows, game.LetterCount)
	}
	for i, k := range seen {
		if i != k {
			t.Fatalf("hiveRows = %v, want each of the %d letters once", hiveRows, game.LetterCount)
		}
	}

	m := newTestModel(t, "xtableyzi", "table")
	for _, big := range []bool{false, true} {
		// Keep only the letters, dropping the big tiles' borders. The centre
		// letter x is in the middle of the middle row.
		got := strings.Map(func(r rune) rune {
			if r >= 'A' && r <= 'Z' {
				return r
			}
			return -1
		}, m.hive(big))
		if got != "TABLXEYZI" {
			t.Errorf("hive(%v) reads %q, want the letters row by row around the centre", big, got)
		}
	}
	// Only the centre's big tile has a thick border, so it stands out even
	// without colour, and while the tiles flash.
	for _, f := range []flash{noFlash, wordFlash, pangramFlash} {
		m.flash = f
		lines := strings.Split(m.hive(true), "\n")
		if !strings.Contains(lines[4], "│ L │ ┃ X ┃ │ E │") || strings.Count(m.hive(true), "┃") != 2 {
			t.Errorf("with flash %d the big hive is\n%s\nwant only the centre X marked", f, m.hive(true))
		}
	}
}

func TestHiveIsTight(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table")
	// Each row is three tiles and two gaps.
	for big, want := range map[bool]int{false: 3*3 + 2, true: 3*5 + 2} {
		if got := lipgloss.Width(m.hive(big)); got != want {
			t.Errorf("hive(%v) is %d cells wide, want %d", big, got, want)
		}
	}
	// The rows line up in columns, with no stagger.
	lines := strings.Split(m.hive(false), "\n")
	for _, column := range []string{"TLY", "AXZ", "BEI"} {
		col := strings.Index(lines[0], column[:1])
		if strings.Index(lines[1], column[1:2]) != col || strings.Index(lines[2], column[2:]) != col {
			t.Errorf("the small hive should be an even block, got\n%s", m.hive(false))
		}
	}
}

func TestInputIsBelowTheHive(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table")
	bottomRow := regexp.MustCompile(`Y\W+Z\W+I`)
	for _, size := range [][2]int{{defaultWidth, defaultHeight}, {60, 30}, {minWidth, minHeight}} {
		resize(m, size[0], size[1])
		lines := strings.Split(m.View(), "\n")
		input, bottom := -1, -1
		for i, l := range lines {
			if strings.Contains(l, "type a word") {
				input = i
			}
			if bottomRow.MatchString(l) && bottom < 0 {
				bottom = i
			}
		}
		if input < 0 || bottom < 0 || input <= bottom {
			t.Errorf("at %dx%d the input (line %d) should be below the letters (line %d)", size[0], size[1], input, bottom)
		}
	}
}

func TestTooSmallWindow(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table")
	if strings.Contains(m.View(), "enlarge") {
		t.Fatal("the default size should be big enough to play")
	}

	for _, size := range [][2]int{{minWidth - 1, minHeight}, {minWidth, minHeight - 1}} {
		resize(m, size[0], size[1])
		view := m.View()
		if !strings.Contains(view, "Please enlarge the terminal") || strings.Contains(view, onePlayer+" ") {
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

// moreLine matches the sidebar's count of the words it can't show.
var moreLine = regexp.MustCompile(`\+\d+ more`)

func TestTallerWindowShowsMoreWords(t *testing.T) {
	t.Parallel()
	// Every 4-letter string of a, b and t: 81 words, 5 columns of 17 rows in
	// the wide sidebar.
	var words []string
	for i := range 81 {
		w := []byte{'a', 'a', 'a', 'a'}
		for j, n := 0, i; j < 4; j, n = j+1, n/3 {
			w[j] = "abt"[n%3]
		}
		words = append(words, string(w))
	}
	m := newTestModel(t, "xtableyzi", words...)
	for _, w := range words {
		typeWord(m, w)
		m.Update(keyPress("enter"))
	}
	resize(m, maxWidth, minHeight)
	if !moreLine.MatchString(m.View()) {
		t.Error("a short window should count the words it can't show")
	}
	resize(m, maxWidth, maxHeight)
	if moreLine.MatchString(m.View()) {
		t.Error("a tall window should show every word")
	}
}

func TestLongAnswerErrorStillFits(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table")
	resize(m, minWidth, minHeight)
	m.answerErr = errors.New(strings.Repeat("a very long error ", 100))
	checkFits(t, m, "main page with a long error")
	// The error is cut, not the game.
	view := m.View()
	if !hiveShown(m) || !strings.Contains(view, "Words ") || !strings.Contains(view, onePlayer+" ") {
		t.Error("a long error should not push the letters or the stats out of the pane")
	}
	if !strings.Contains(view, "a very long error") {
		t.Error("the start of the error should still be shown")
	}
	if !strings.Contains(view, "…") {
		t.Error("a cut error should end with an ellipsis")
	}

	// A short error is shown whole, with no ellipsis.
	m.answerErr = errors.New("disk full")
	if view := m.View(); !strings.Contains(view, "Error disk full") || strings.Contains(view, "…") {
		t.Error("a short error should be shown whole")
	}
}

func TestClip(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		in, want string
	}{
		{"short", "short"},
		{"one two three", "one two three"}, // two lines once wrapped
		{"one two three four", "one two\nthree…"},
		{"one two abcdefghijklm", "one two\nabcdefgh…"},
	} {
		if got := clip(tc.in, 9, 2); got != tc.want {
			t.Errorf("clip(%q, 9, 2) = %q, want %q", tc.in, got, tc.want)
		}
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
	m := newTestModel(t, "hnigtmare", "nightmare", "migrate")
	if !strings.Contains(m.View(), "Pangrams 0 / 1") {
		t.Error("view should count the round's pangrams")
	}

	typeWord(m, "migrate")
	m.Update(keyPress("enter"))
	checkToast(t, m, `+10 migrate \o/`, "rank up!")
	if strings.Contains(m.View(), "PANGRAM") {
		t.Error("an ordinary word should not be celebrated as a pangram")
	}

	typeWord(m, "nightmare")
	m.Update(keyPress("enter"))
	checkToast(t, m, `+27 nightmare \o/`, "★ PANGRAM! +10 bonus ★", "rank up!")
	if !strings.Contains(m.View(), "Pangrams 1 / 1") {
		t.Error("view should count the found pangram")
	}
	if got := sidebarText(m); !strings.Contains(got, "★ nightmare") || strings.Contains(got, "★ migrate") {
		t.Errorf("sidebar =\n%s\nwant only the pangram marked", got)
	}

	// Every word is found, so the round is on the top rank.
	ranks := game.Ranks()
	top := ranks[len(ranks)-1].Name
	resize(m, minWidth, minHeight)
	checkFits(t, m, "main page after a pangram")
	if view := m.View(); !strings.Contains(view, "PANGRAM") || !strings.Contains(view, "rank up!") ||
		!strings.Contains(header(m), top) || !hiveShown(m) {
		t.Errorf("a small window should still show the pangram banner, the rank up, the rank %q and the letters", top)
	}

	// A repeat scores nothing, so it isn't celebrated again.
	resize(m, defaultWidth, defaultHeight)
	typeWord(m, "nightmare")
	m.Update(keyPress("enter"))
	checkToast(t, m, "nightmare: already found (╯°□°）╯︵ ┻━┻")
	if strings.Contains(m.View(), "PANGRAM") || !strings.Contains(m.View(), "Pangrams 1 / 1") {
		t.Error("a repeated pangram should not be celebrated or counted again")
	}
}

func TestRoundWithoutPangrams(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table")
	typeWord(m, "table")
	m.Update(keyPress("enter"))
	view := m.View()
	if strings.Contains(view, "Pangrams") || strings.Contains(view, "★") {
		t.Error("a round with no pangram should not mention pangrams")
	}
}

func TestHelpMentionsPangramBonus(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi")
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlH})
	want := fmt.Sprintf("A pangram uses all %d letters and scores %d bonus points.", game.LetterCount, game.PangramBonus)
	if !strings.Contains(m.View(), want) {
		t.Error("help should explain the pangram bonus")
	}
}

// header is the line of the view with the header bar on it.
func header(m *Model) string {
	for _, line := range strings.Split(m.View(), "\n") {
		if strings.Contains(line, onePlayer+" ") {
			return line
		}
	}
	return ""
}

// settle ends the flash and runs the effects' timer until it stops, so the
// header shows the score in full.
func settle(t *testing.T, m *Model) {
	t.Helper()
	m.Update(flashDoneMsg{m.flashGen})
	for range 100 {
		if !m.fxRunning {
			return
		}
		m.Update(fxTickMsg{})
	}
	t.Fatal("the effects' timer should stop once the score has arrived")
}

// ladderLabel is the line below the ladder, without its padding.
func ladderLabel(m *Model) string {
	return strings.TrimSpace(strings.Split(m.ladder(maxLadderWidth), "\n")[1])
}

func TestRankIsShown(t *testing.T) {
	t.Parallel()
	// MaxScore is 4 + 4 + 31 + 35 = 74.
	m := newTestModel(t, "xtableyzi", "tile", "tilt", "zizz", "zizzy")
	ladder := game.Ranks()
	if !strings.Contains(header(m), ladder[0].Name) {
		t.Errorf("header = %q, want the first rank", header(m))
	}
	if want := ladder[0].Name + " · 4 to " + ladder[1].Name; ladderLabel(m) != want {
		t.Errorf("ladder label = %q, want %q", ladderLabel(m), want)
	}

	typeWord(m, "tile")
	m.Update(keyPress("enter"))
	checkToast(t, m, `+4 tile \o/`, "rank up!")
	if !strings.Contains(header(m), ladder[1].Name) {
		t.Errorf("header = %q, want the new rank %q", header(m), ladder[1].Name)
	}

	// 8 points is one short of the next rank, so no rank up.
	typeWord(m, "tilt")
	m.Update(keyPress("enter"))
	checkToast(t, m, `+4 tilt \o/`)
	if want := ladder[1].Name + " · 1 to " + ladder[2].Name; ladderLabel(m) != want {
		t.Errorf("ladder label = %q, want %q", ladderLabel(m), want)
	}

	for _, w := range []string{"zizz", "zizzy"} {
		typeWord(m, w)
		m.Update(keyPress("enter"))
	}
	top := ladder[len(ladder)-1].Name
	if !strings.Contains(header(m), top) || ladderLabel(m) != top {
		t.Errorf("with every point scored, header = %q and ladder label = %q, want %q and no next rank",
			header(m), ladderLabel(m), top)
	}
}

func TestRankWithNothingToScore(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi")
	first := game.Ranks()[0].Name
	if !strings.Contains(header(m), first) || ladderLabel(m) != first {
		t.Error("a round with nothing to score should show the first rank and no next rank")
	}
}

func TestHeader(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table", "tablet")
	typeWord(m, "table")
	m.Update(keyPress("enter"))
	settle(t, m)
	for _, width := range []int{minWidth, wideWidth, maxWidth} {
		resize(m, width, minHeight)
		h := header(m)
		if !strings.Contains(h, m.game.Rank().Name) {
			t.Errorf("at width %d, header = %q, want the rank", width, h)
		}
		if !strings.Contains(h, "1UP 000007 / 000015") {
			t.Errorf("at width %d, header = %q, want the score", width, h)
		}
		if got := lipgloss.Width(h); got != min(width, maxWidth) {
			t.Errorf("at width %d, header is %d wide, want the frame's width", width, got)
		}
	}
	resize(m, wideWidth, minHeight)
	if !strings.Contains(header(m), "HI-SCORE 000007") {
		t.Errorf("header = %q, want the high score when there is room", header(m))
	}
}

func TestScoreCountsUp(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table", "tablet")
	typeWord(m, "tablet")
	_, cmd := m.Update(keyPress("enter"))
	if cmd == nil || !m.fxRunning || !strings.Contains(header(m), "1UP 000000") {
		t.Fatalf("header = %q, want the score to start counting from 0", header(m))
	}
	last := 0
	for m.fxRunning {
		m.Update(fxTickMsg{})
		if m.shownScore < last || m.shownScore > m.game.Score() {
			t.Fatalf("shown score went from %d to %d, want it to climb to %d", last, m.shownScore, m.game.Score())
		}
		last = m.shownScore
		if m.fxFrame > 100 {
			t.Fatal("the score should arrive")
		}
	}
	if last != m.game.Score() {
		t.Errorf("shown score = %d, want %d", last, m.game.Score())
	}
	// A tick left over from the round before must not restart the timer.
	if _, cmd := m.Update(fxTickMsg{}); cmd != nil || m.fxRunning {
		t.Error("the effects' timer should stay stopped")
	}
}

func TestHighScore(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "state", "scores.json")
	m := newTestModel(t, "xtableyzi", "table", "tablet", "bite")
	m.UseScoreFile(file)
	if m.ScoreErr() != nil {
		t.Fatalf("a missing score file should not be an error, got %v", m.ScoreErr())
	}

	// The first high score ever is not news.
	typeWord(m, "bite")
	m.Update(keyPress("enter"))
	checkToast(t, m, `+6 bite \o/`, "rank up!")
	if view := endRound(m); strings.Contains(view, hiScoreNote) {
		t.Error("the first high score should not be announced")
	}
	if got, err := scores.Load(file); err != nil || got.High != 6 || got.Last != 6 {
		t.Fatalf("saved scores = %+v, %v, want 6 and 6", got, err)
	}

	// The next round starts with the record to beat, and says so once.
	m.startRound([]rune("xtableyzi"))
	m.page = mainPage
	if !strings.Contains(header(m), "HI-SCORE 000006") {
		t.Errorf("header = %q, want the high score", header(m))
	}
	typeWord(m, "table")
	m.Update(keyPress("enter"))
	checkToast(t, m, `+7 table \o/`, "rank up!", hiScoreNote)
	typeWord(m, "tablet")
	m.Update(keyPress("enter"))
	if m.toast == nil || slices.ContainsFunc(m.toast.notes, func(n note) bool { return n.text == hiScoreNote }) {
		t.Error("a high score should be announced only once a round")
	}
	settle(t, m)
	if !strings.Contains(header(m), "HI-SCORE 000015") {
		t.Errorf("header = %q, want the high score to follow the score", header(m))
	}
	if view := endRound(m); !strings.Contains(view, hiScoreNote) {
		t.Error("the summary should announce the new high score")
	}

	// A new model reads the scores back, for the intro.
	fresh := New(nil, "")
	fresh.UseScoreFile(file)
	resize(fresh, defaultWidth, defaultHeight)
	if line := fresh.arcadeLine(bannerWidth); !strings.Contains(line, "1UP 000015") ||
		!strings.Contains(line, "HI-SCORE 000015") {
		t.Errorf("intro score line = %q, want the saved scores", line)
	}
}

func TestScoreFileFailureDoesNotStopTheRound(t *testing.T) {
	t.Parallel()
	// A file can't be made below a file.
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	m := newTestModel(t, "xtableyzi", "table")
	m.UseScoreFile(filepath.Join(blocker, "scores.json"))
	typeWord(m, "table")
	m.Update(keyPress("enter"))
	checkToast(t, m, `+7 table \o/`, "rank up!")
	if m.ScoreErr() == nil {
		t.Error("a failed save should be kept to report")
	}
	if m.scores.High != m.game.Score() {
		t.Errorf("high score = %d, want %d kept in memory", m.scores.High, m.game.Score())
	}
}

// boardAndSidebarRows returns the rows of the view holding the top of the
// hive and the sidebar's word count.
func boardAndSidebarRows(t *testing.T, m *Model) (int, int) {
	t.Helper()
	ringTop := strings.Split(m.hive(true), "\n")[0]
	board, sidebar := -1, -1
	for i, line := range strings.Split(m.View(), "\n") {
		if board < 0 && strings.Contains(line, ringTop) {
			board = i
		}
		if sidebar < 0 && strings.Contains(line, "Words ") {
			sidebar = i
		}
	}
	if board < 0 || sidebar < 0 {
		t.Fatalf("at %dx%d the view should show the hive and the sidebar", m.width, m.height)
	}
	return board, sidebar
}

func TestWideAndNarrowLayouts(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table")
	resize(m, wideWidth, 30)
	if board, sidebar := boardAndSidebarRows(t, m); sidebar > board {
		t.Error("a wide window should put the sidebar beside the board")
	}
	resize(m, wideWidth-1, 30)
	if board, sidebar := boardAndSidebarRows(t, m); sidebar < board+lipgloss.Height(m.hive(true)) {
		t.Error("a narrow window should put the sidebar below the board")
	}
}

// TestApplyTheme isn't parallel because ApplyTheme changes lipgloss's global
// background setting. Go runs it before any paused parallel test resumes.
//
//nolint:paralleltest
func TestApplyTheme(t *testing.T) {
	was := lipgloss.HasDarkBackground()
	t.Cleanup(func() { lipgloss.SetHasDarkBackground(was) })
	// Auto keeps whichever background came before it.
	for _, c := range []struct {
		name string
		dark bool
	}{{ThemeDark, true}, {ThemeAuto, true}, {ThemeLight, false}, {ThemeAuto, false}} {
		if err := ApplyTheme(c.name); err != nil || lipgloss.HasDarkBackground() != c.dark {
			t.Errorf("ApplyTheme(%q) = %v with a dark background %v, want nil and %v",
				c.name, err, lipgloss.HasDarkBackground(), c.dark)
		}
	}
	if err := ApplyTheme("blue"); err == nil || !strings.Contains(err.Error(), `unknown theme "blue"`) {
		t.Errorf("ApplyTheme(blue) = %v, want an unknown theme error", err)
	}
}

func TestCentreBonusIsShown(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "tablexyzi", "table", "able")
	typeWord(m, "able")
	m.Update(keyPress("enter"))
	checkToast(t, m, fmt.Sprintf(`+%d able \o/`, game.Score("able")), "rank up!")
	typeWord(m, "table")
	m.Update(keyPress("enter"))
	checkToast(t, m, fmt.Sprintf(`+%d table \o/`, game.Score("table")+game.CentreBonus), "centre letter +2", "rank up!")
}

func TestHelpMentionsCentreBonus(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi")
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlH})
	want := fmt.Sprintf("A word that uses the centre letter scores %d bonus points.", game.CentreBonus)
	if !strings.Contains(m.View(), want) {
		t.Error("help should explain the centre letter bonus")
	}
}

func TestMarkCentre(t *testing.T) {
	t.Parallel()
	// Tests have no colour, so render in colour on a renderer of their own.
	r := lipgloss.NewRenderer(io.Discard)
	r.SetColorProfile(termenv.ANSI256)
	style := r.NewStyle().Bold(true)
	for _, word := range []string{"table", "tablet", "bale", "tt"} {
		got := markCentre(word, 't', style)
		if ansi.Strip(got) != word || lipgloss.Width(got) != len(word) {
			t.Errorf("markCentre(%q) = %q, want the word with no extra cells", word, got)
		}
		underlined := strings.Count(got, style.Underline(true).Foreground(centreBg).Render("t"))
		if want := strings.Count(word, "t"); underlined != want {
			t.Errorf("markCentre(%q) marks %d letters, want %d", word, underlined, want)
		}
	}
	if got := markCentre("bale", 't', style); got != style.Render("bale") {
		t.Errorf("a word without the centre letter is rendered %q, want it unmarked", got)
	}
}

func TestQuitSummary(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table", "tablet", "bleat", "bite", "able")
	for _, w := range []string{"bleat", "able"} {
		typeWord(m, w)
		m.Update(keyPress("enter"))
	}
	resize(m, minWidth, minHeight)
	got := m.QuitSummary()
	want := strings.Join([]string{
		"terminal time",
		fmt.Sprintf("Score %d / %d · Rank %s", m.game.Score(), m.game.MaxScore(), m.game.Rank().Name),
		"Words 2 / 5",
		"All time: rounds 1 · words 2 · ★ 0",
		"",
		"5 letters · 1",
		"bleat",
		"",
		"4 letters · 1",
		"able",
		"",
		"Missed 3",
	}, "\n")
	if got != want {
		t.Errorf("QuitSummary() =\n%s\nwant\n%s", got, want)
	}
}

func TestQuitSummaryListsEveryFoundWord(t *testing.T) {
	t.Parallel()
	const letters = "xtableyzi"
	words := make([]string, 0, 2*len(letters)*len(letters))
	for _, a := range letters {
		for _, b := range letters {
			words = append(words, fmt.Sprintf("ta%c%c", a, b), fmt.Sprintf("tab%c%c", a, b))
		}
	}
	m := newTestModel(t, letters, words...)
	for _, w := range words {
		typeWord(m, w)
		m.Update(keyPress("enter"))
	}
	resize(m, minWidth, minHeight)
	got := m.QuitSummary()
	// More lines than the window has: the summary is printed, not drawn.
	if lipgloss.Height(got) <= lipgloss.Height(m.View()) || moreLine.MatchString(got) ||
		!strings.Contains(got, fmt.Sprintf("Words %d / %d", len(words), len(words))) {
		t.Errorf("QuitSummary() should list all %d words, got\n%s", len(words), got)
	}
	for _, w := range words {
		if !strings.Contains(got, w) {
			t.Errorf("QuitSummary() should list %q", w)
		}
	}
	if w := lipgloss.Width(got); w > minWidth {
		t.Errorf("QuitSummary() is %d columns wide, want at most %d", w, minWidth)
	}
	if !strings.HasSuffix(got, "You found every word!") {
		t.Errorf("QuitSummary() should end by saying every word was found, got\n%s", got)
	}
}

func TestQuitSummaryBeforeARound(t *testing.T) {
	t.Parallel()
	m := New(func() (dictionary.Dictionary, error) { return dictionary.New("table"), nil }, "")
	if got := m.QuitSummary(); got != "" {
		t.Errorf("QuitSummary() while loading = %q, want nothing", got)
	}
	m.Update(m.loadDictionary())
	if got := m.QuitSummary(); got != "" {
		t.Errorf("QuitSummary() on the splash page = %q, want nothing", got)
	}
}
