package ui

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/oalders/terminal-time/internal/dictionary"
	"github.com/oalders/terminal-time/internal/game"
	"github.com/oalders/terminal-time/internal/scores"
)

// newDailyModel is a model on the splash page that will start with the
// daily puzzle of day and keeps its scores in file.
func newDailyModel(t *testing.T, day time.Time, file string) *Model {
	t.Helper()
	m := New(nil, "")
	m.dict = dictionary.New("nightmare", "copyright", "dangerous", "mare", "right", "sand")
	m.UseScoreFile(file)
	m.PlayDaily(day)
	return m
}

func TestDailyPuzzle(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, time.November, 28, 9, 0, 0, 0, time.UTC)
	file := filepath.Join(t.TempDir(), "scores.json")
	m := newDailyModel(t, day, file)

	_, cmd := m.Update(keyPress("x"))
	if cmd == nil || m.page != mainPage || !m.dailyRound {
		t.Fatal("the first key should start the daily puzzle and its toast")
	}
	const label = "DAILY PUZZLE · 28 NOV 2026"
	if !strings.Contains(ansi.Strip(m.View()), label) {
		t.Errorf("the board should say it is the daily puzzle with %q", label)
	}
	checkFits(t, m, "main page with the daily toast")
	want := string(game.DealDaily(m.dict, game.LetterCount, day))
	if got := string(m.game.Letters()); got != want {
		t.Errorf("letters = %q, want the day's %q", got, want)
	}

	// The best score on the day's puzzle is kept, and the summaries show it.
	word := m.game.Answers()[0]
	scoreWord(t, m, word)
	best := m.game.Score()
	if got := ansi.Strip(m.QuitSummary()); !strings.Contains(got, label+" · best "+strconv.Itoa(best)) {
		t.Errorf("quit summary = %q, want the daily puzzle's best score, %d", got, best)
	}
	m.openSummary()
	checkFits(t, m, "summary of the daily puzzle")
	if got := ansi.Strip(m.View()); !strings.Contains(got, label+" · best "+strconv.Itoa(best)) {
		t.Errorf("summary = %q, want the daily puzzle's best score, %d", got, best)
	}
	saved, err := scores.Load(file)
	if err != nil || saved.DailyDate != "2026-11-28" || saved.DailyBest != best {
		t.Fatalf("saved %+v, %v, want the day and its best score, %d", saved, err, best)
	}

	// The next round is an ordinary one.
	m.newRound()
	if m.dailyRound || strings.Contains(ansi.Strip(m.View()), dailyTitle) {
		t.Error("only the first round should be the daily puzzle")
	}
	scoreWord(t, m, m.game.Answers()[0])
	if m.scores.DailyBest != best {
		t.Error("an ordinary round should not change the daily puzzle's best score")
	}

	// Playing the same day again keeps the better score; another day starts
	// from nothing.
	again := newDailyModel(t, day.Add(time.Hour), file)
	again.Update(keyPress("x"))
	if got := string(again.game.Letters()); got != want {
		t.Errorf("letters later that day = %q, want %q again", got, want)
	}
	scoreWord(t, again, word)
	if again.scores.DailyBest != best {
		t.Errorf("daily best = %d, want it still %d", again.scores.DailyBest, best)
	}
	next := newDailyModel(t, day.AddDate(0, 0, 1), file)
	next.Update(keyPress("x"))
	scoreWord(t, next, next.game.Answers()[0])
	if next.scores.DailyDate != "2026-11-29" || next.scores.DailyBest != next.game.Score() {
		t.Errorf("scores = %+v, want the next day's best to start again", next.scores)
	}
}

func TestNoDailyPuzzleUnlessAsked(t *testing.T) {
	t.Parallel()
	m := New(nil, "")
	m.dict = dictionary.New("nightmare", "mare")
	if _, cmd := m.Update(keyPress("x")); cmd != nil || m.dailyRound || m.toast != nil {
		t.Error("without PlayDaily, the first round should be an ordinary one")
	}
	scoreWord(t, m, "mare")
	if m.scores.DailyDate != "" || strings.Contains(m.QuitSummary(), dailyTitle) {
		t.Error("an ordinary round should not be kept as a daily puzzle")
	}
}

func TestAllTimeStats(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "scores.json")
	m := newTestModel(t, "nightmare", "nightmare", "mare", "tame")
	m.UseScoreFile(file)
	if strings.Contains(m.QuitSummary(), careerTitle) {
		t.Error("before any word scores there is nothing to sum up")
	}
	scoreWord(t, m, "mare")
	scoreWord(t, m, "nightmare")
	// A word that is turned down counts for nothing.
	typeWord(m, "mare")
	m.Update(keyPress("enter"))
	m.startRound([]rune("nightmare"))
	scoreWord(t, m, "tame")

	want := scores.Stats{Rounds: 2, Words: 3, Pangrams: 1, Longest: "nightmare"}
	saved, err := scores.Load(file)
	if err != nil || saved.Stats != want {
		t.Fatalf("saved stats = %+v, %v; want %+v", saved.Stats, err, want)
	}
	const line = "All time: rounds 2 · words 3 · ★ 1"
	m.openSummary()
	if got := ansi.Strip(m.View()); !strings.Contains(got, line+" · longest nightmare") {
		t.Errorf("summary = %q, want the totals and the longest word", got)
	}
	// A narrow window has no room for the longest word.
	resize(m, minWidth, minHeight)
	checkFits(t, m, "smallest summary with the totals")
	got := ansi.Strip(m.View())
	if !strings.Contains(got, line) || strings.Contains(got, "longest") {
		t.Errorf("narrow summary = %q, want the totals without the longest word", got)
	}
}
