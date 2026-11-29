package ui

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/oalders/terminal-time/internal/scores"
)

// scoreWord scores word in a round that has it as an answer.
func scoreWord(t *testing.T, m *Model, word string) {
	t.Helper()
	typeWord(m, word)
	m.Update(keyPress("enter"))
	if m.last == nil || m.last.Points == 0 {
		t.Fatalf("%q should score", word)
	}
}

func TestInitialsAreAskedForAndSaved(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "scores.json")
	m := newTestModel(t, "xtableyzi", "table", "tablet", "bite")
	m.UseScoreFile(file)
	scoreWord(t, m, "table")

	view := endRound(m)
	if !m.entering || !strings.Contains(view, initialsPrompt+"  _ _ _") {
		t.Fatalf("the summary should ask for initials, got\n%s", view)
	}
	if footer := m.footerView(initialsKeys); !strings.Contains(view, footer) || !strings.Contains(footer, "enter save") {
		t.Errorf("the footer should say enter saves the initials, got %q", footer)
	}

	// Enter does nothing without an initial. Only letters count, a fourth
	// is ignored, and backspace takes one back.
	m.Update(keyPress("enter"))
	typeWord(m, "o1la!x")
	if !m.entering || m.initials != "OLA" {
		t.Fatalf("initials = %q, entering = %v; want OLA while still entering", m.initials, m.entering)
	}
	m.Update(keyPress("backspace"))
	typeWord(m, "é")
	if !strings.Contains(m.View(), initialsPrompt+"  O L _") {
		t.Errorf("the summary should show the initials typed so far, got\n%s", m.View())
	}
	typeWord(m, "f")
	m.Update(keyPress("enter"))
	view = m.View()
	if m.entering || m.page != summaryPage || !strings.Contains(view, "1ST  OLF  000007") {
		t.Fatalf("the summary should show the round's place in the table, got\n%s", view)
	}
	if !strings.Contains(view, m.footerView(summaryKeys)) {
		t.Error("with the initials saved, the footer should offer the next round")
	}
	want := scores.Scores{
		High: 7, Last: 7, Initials: "OLF",
		Stats: scores.Stats{Rounds: 1, Words: 1, Longest: "table"},
		Table: []scores.Entry{{Name: "OLF", Score: 7}},
	}
	if got, err := scores.Load(file); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("saved scores = %+v, %v; want %+v", got, err, want)
	}

	// The next round offers the same initials, and a better score goes
	// above the first.
	m.Update(keyPress("enter"))
	m.startRound([]rune("xtableyzi"))
	scoreWord(t, m, "tablet")
	if view = endRound(m); !strings.Contains(view, initialsPrompt+"  O L F") {
		t.Fatalf("the summary should offer the initials entered last, got\n%s", view)
	}
	m.Update(keyPress("enter"))
	want.Table = []scores.Entry{{Name: "OLF", Score: 8}, {Name: "OLF", Score: 7}}
	if !reflect.DeepEqual(m.scores.Table, want.Table) {
		t.Errorf("table = %+v, want %+v", m.scores.Table, want.Table)
	}
}

func TestRoundOutsideTheTableAsksForNothing(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table", "bite")
	if view := endRound(m); m.entering || strings.Contains(view, initialsPrompt) {
		t.Error("a round that scored nothing should not ask for initials")
	}
	m.Update(keyPress("enter"))
	if m.page != mainPage {
		t.Fatal("enter should start the next round")
	}

	for range scores.TableSize {
		m.scores.Add("TOP", 100)
	}
	m.startRound([]rune("xtableyzi"))
	scoreWord(t, m, "bite")
	if view := endRound(m); m.entering || strings.Contains(view, initialsPrompt) {
		t.Error("a round below the table should not ask for initials")
	}
}

func TestQuittingPutsTheRoundInTheTable(t *testing.T) {
	t.Parallel()
	quit := tea.KeyMsg{Type: tea.KeyCtrlQ}
	for name, tc := range map[string]struct {
		last, typed string
		summary     bool
		want        string
	}{
		"mid-round, never entered":   {want: noInitials},
		"mid-round":                  {last: "OLA", want: "OLA"},
		"while entering":             {last: "OLA", typed: "bob", summary: true, want: "BOB"},
		"while entering, none typed": {summary: true, want: noInitials},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			file := filepath.Join(t.TempDir(), "scores.json")
			m := newTestModel(t, "xtableyzi", "table")
			m.UseScoreFile(file)
			m.scores.Initials = tc.last
			scoreWord(t, m, "table")
			if tc.summary {
				endRound(m)
				for range initialsLength {
					m.Update(keyPress("backspace"))
				}
				typeWord(m, tc.typed)
			}
			m.Update(quit)
			// A second quit, as from pressing it twice, adds nothing.
			m.Update(quit)
			want := []scores.Entry{{Name: tc.want, Score: 7}}
			if got, err := scores.Load(file); err != nil || !reflect.DeepEqual(got.Table, want) {
				t.Errorf("saved table = %+v, %v; want %+v", got.Table, err, want)
			}
		})
	}
}

func TestQuittingBeforeARoundIsSafe(t *testing.T) {
	t.Parallel()
	m := New(nil, "")
	if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlQ}); cmd == nil || len(m.scores.Table) != 0 {
		t.Error("quitting from the splash page should quit and table nothing")
	}
}

func TestSplashTakesTurnsWithTheTable(t *testing.T) {
	t.Parallel()
	m := newSplashModel(t)
	resize(m, defaultWidth, defaultHeight)
	m.intro = helpLoops * loopFrames
	if view := m.View(); strings.Contains(view, tableTitle) || !strings.Contains(view, "submit a word") {
		t.Error("without a table, the splash page should keep showing the help")
	}

	m.scores.Add("OLA", 73)
	m.scores.Table = append(m.scores.Table, scores.Entry{Score: 30})
	m.intro = 0
	withHelp := m.View()
	if strings.Contains(withHelp, tableTitle) || !strings.Contains(withHelp, "submit a word") {
		t.Error("the splash page should start with the help")
	}
	m.intro = helpLoops * loopFrames
	withTable := m.View()
	for _, want := range []string{tableTitle, "1ST  OLA  000073", "2ND  " + oldInitials + "  000030"} {
		if !strings.Contains(withTable, want) {
			t.Errorf("the splash page should show %q in the table's turn, got\n%s", want, withTable)
		}
	}
	if strings.Contains(withTable, "submit a word") {
		t.Error("the table should take the help's place")
	}
	if !strings.Contains(withTable, startPrompt) && !strings.Contains(withTable, loadingPrompt) {
		t.Error("the prompt should stay below the table")
	}
	if a, b := strings.Count(withHelp, "\n"), strings.Count(withTable, "\n"); a != b {
		t.Errorf("the view has %d lines with the help and %d with the table, want the same", a, b)
	}
	checkFits(t, m, "splash page with the table")
	m.intro = (helpLoops + 1) * loopFrames
	if strings.Contains(m.View(), tableTitle) {
		t.Error("the help should come back after the table's turn")
	}
}
