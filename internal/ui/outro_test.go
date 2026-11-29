package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// isQuit reports whether cmd is the one that ends the program.
func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestQuitFromAnyPage(t *testing.T) {
	t.Parallel()
	pages := []page{mainPage, helpPage, hintPage, confirmationPage, summaryPage}
	for _, p := range pages {
		// ctrl+c quits at once, and main prints the summary.
		m := newTestModel(t, "xtableyzi", "table")
		m.page = p
		if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC}); !isQuit(cmd) || m.QuitSummary() == "" {
			t.Errorf("page %d: ctrl+c should quit at once and leave the summary to main", p)
		}

		// ctrl+q shows the outro first, and any key there quits.
		m = newTestModel(t, "xtableyzi", "table")
		m.page = p
		_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlQ})
		if cmd == nil || isQuit(cmd) || m.page != quitPage {
			t.Fatalf("page %d: ctrl+q should show the outro and start it, not quit", p)
		}
		if _, cmd = m.Update(keyPress("x")); !isQuit(cmd) {
			t.Errorf("page %d: a key on the outro should quit", p)
		}
	}
	// A second ctrl+q quits too, and so does ctrl+c.
	for _, key := range []tea.KeyType{tea.KeyCtrlQ, tea.KeyCtrlC, tea.KeyEnter} {
		m := newTestModel(t, "xtableyzi", "table")
		m.Update(tea.KeyMsg{Type: tea.KeyCtrlQ})
		if _, cmd := m.Update(tea.KeyMsg{Type: key}); !isQuit(cmd) {
			t.Errorf("%s on the outro should quit", key)
		}
	}
}

func TestOutro(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table", "tablet", "bite")
	resize(m, 100, 30)
	scoreWord(t, m, "table")
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlQ})

	// It opens on the whole banner, with the prompt and nothing typed.
	view := ansi.Strip(m.View())
	if !strings.Contains(view, exitPrompt) || strings.Contains(view, "SEE") {
		t.Fatalf("the outro should open with its prompt and no farewell, got\n%s", view)
	}
	if !strings.Contains(view, m.footerView(quitKeys)) {
		t.Error("the outro's footer should say that any key exits")
	}
	if strings.Contains(view, "Score") {
		t.Error("the summary should not be there on the first frame")
	}
	top := ansi.Strip(outroStage(100, 0).String())
	if want := ansi.Strip(introStage(100, settledFrame+1).String()); letters(top) != letters(want) {
		t.Errorf("the outro should open on the banner at rest, got\n%s\nwant\n%s", top, want)
	}

	// Every frame fits, and the summary's lines never move once shown.
	for range outroSettled + outroLoop {
		if _, cmd := m.Update(outroTickMsg{}); cmd == nil {
			t.Fatal("the outro should keep going until a key is pressed")
		}
		checkFits(t, m, "outro")
	}
	view = ansi.Strip(m.View())
	for _, want := range []string{
		farewell, "Score 7 /", "Words 1 / 3", "5 letters · 1", "table", "Missed 2", "1ST  ???", exitPrompt,
	} {
		if !strings.Contains(view, want) {
			t.Errorf("the outro should show %q, got\n%s", want, view)
		}
	}
	// TERMINAL has left and TIME has stayed: fewer letters than at first.
	if now := letters(ansi.Strip(outroStage(100, m.outro).String())); len(now) >= len(letters(top)) || now == "" {
		t.Error("TERMINAL should have left the stage and TIME stayed")
	}

	// The key that quits leaves a last frame at rest, with no prompt, and
	// nothing for main to print below it.
	if _, cmd := m.Update(keyPress("x")); !isQuit(cmd) {
		t.Fatal("a key should quit")
	}
	last := ansi.Strip(m.View())
	if strings.Contains(last, exitPrompt) || strings.Contains(last, "any key") {
		t.Errorf("the last frame should not ask for a key, got\n%s", last)
	}
	if !strings.Contains(last, farewell) || !strings.Contains(last, "Missed 2") {
		t.Errorf("the last frame should keep the farewell and the summary, got\n%s", last)
	}
	if m.QuitSummary() != "" {
		t.Error("main should print no summary below the outro's")
	}
	if _, cmd := m.Update(outroTickMsg{}); cmd != nil || m.outro != outroSettled {
		t.Error("the outro should stop once the player has left")
	}
	checkFits(t, m, "last frame of the outro")
}

// letters is the block characters of a stage, which make up its banner.
func letters(stage string) string {
	return strings.Map(func(r rune) rune {
		if r >= '▀' && r <= '▟' {
			return r
		}
		return -1
	}, stage)
}

func TestOutroInASmallWindow(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table", "tablet", "bite")
	resize(m, minWidth, minHeight)
	scoreWord(t, m, "table")
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlQ})
	for range outroSettled {
		m.Update(outroTickMsg{})
		checkFits(t, m, "smallest outro")
	}
	view := ansi.Strip(m.View())
	for _, want := range []string{title, "Score 7 /", "Missed 2", exitPrompt} {
		if !strings.Contains(view, want) {
			t.Errorf("the smallest outro should show %q, got\n%s", want, view)
		}
	}
}

func TestOutroStopsTheClock(t *testing.T) {
	t.Parallel()
	m := newTimedModel(t, 3*time.Second)
	m.Update(keyPress("x"))
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlQ})
	tick(m, 5)
	if m.page != quitPage || m.timeUp {
		t.Error("the clock should not end a round that the player is leaving")
	}
}

func TestQuitBeforeARoundSkipsTheOutro(t *testing.T) {
	t.Parallel()
	m := New(nil, "")
	if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlQ}); !isQuit(cmd) || m.page != splashPage {
		t.Error("with no round to sum up, ctrl+q should quit at once")
	}
}
