package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// hintRows is the hints page's lines, without colour or the pane around
// them, keyed by the first field of each.
func hintRows(m *Model) map[string]string {
	rows := map[string]string{}
	for _, line := range strings.Split(ansi.Strip(m.hintsView()), "\n") {
		if fields := strings.Fields(line); len(fields) > 0 {
			rows[fields[0]] = strings.Join(fields, " ")
		}
	}
	return rows
}

func TestHintsCountTheWordsLeft(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table", "tablet", "bite", "bleat", "exit", "tilt", "tabletable")
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	if m.page != hintPage || !strings.Contains(m.View(), hintsTitle) {
		t.Fatal("ctrl+t should show the hints page")
	}
	if !strings.Contains(m.View(), m.footerView(helpKeys)) {
		t.Error("the hints page should say how to get back")
	}
	// Lengths 4 to 10, then the totals. No word starts with most letters,
	// so they get no row.
	for first, want := range map[string]string{
		"4": "4 5 6 7 8 9 10 Σ",
		"B": "B 1 1 · · · · · 2",
		"E": "E 1 · · · · · · 1",
		"T": "T 1 1 1 · · · 1 4",
		"Σ": "Σ 3 2 1 · · · 1 7",
	} {
		if got := hintRows(m)[first]; got != want {
			t.Errorf("hints row %q = %q, want %q", first, got, want)
		}
	}
	if rows := hintRows(m); rows["A"] != "" || rows["X"] != "" {
		t.Errorf("letters that start no word should have no row, got %v", rows)
	}
	for _, w := range m.game.Answers() {
		if strings.Contains(m.View(), w) {
			t.Errorf("the hints should not spell out %q", w)
		}
	}

	// Any key goes back, and a word found is no longer counted.
	m.Update(keyPress("x"))
	if m.page != mainPage || m.input != "" {
		t.Fatal("any key should go back to the game without typing")
	}
	scoreWord(t, m, "bite")
	scoreWord(t, m, "bleat")
	if rows := hintRows(m); rows["B"] != "" || rows["Σ"] != "Σ 2 1 1 · · · 1 5" {
		t.Errorf("after finding both words that start with b, hints = %v", rows)
	}
}

func TestHintsFoldLongWordsInANarrowWindow(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table", "tabletabletable", "tabletabletablet")
	resize(m, minWidth, minHeight)
	m.page = hintPage
	checkFits(t, m, "hints page")
	rows := hintRows(m)
	head := strings.Fields(rows["4"])
	folded := head[len(head)-2]
	if !strings.HasSuffix(folded, "+") {
		t.Fatalf("hints heading = %q, want the last length to end in a plus", rows["4"])
	}
	if got := strings.Fields(rows["T"]); got[len(got)-2] != "2" || got[len(got)-1] != "3" {
		t.Errorf("hints row = %q, want both long words counted under %s and 3 in all", rows["T"], folded)
	}
}

func TestHintsCountPangramsLeft(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "nightmare", "nightmare", "mare")
	if !strings.Contains(m.hintsView(), "Pangrams left 1") {
		t.Error("the hints should count the pangrams left")
	}
	scoreWord(t, m, "nightmare")
	if strings.Contains(m.hintsView(), "Pangrams left") {
		t.Error("the hints should not mention pangrams once they are found")
	}
	scoreWord(t, m, "mare")
	m.page = hintPage
	if !strings.Contains(m.View(), "You found every word!") {
		t.Error("with nothing left, the hints should say so")
	}
	checkFits(t, m, "hints page with nothing left")
}

func TestHintsWithNoAnswers(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi")
	m.page = hintPage
	if !strings.Contains(m.View(), "No words were possible this round.") {
		t.Error("a round without answers should say so on the hints page")
	}
}
