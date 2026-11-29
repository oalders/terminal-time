package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// cursorColumn is the column of the input box's cursor in the view.
func cursorColumn(t *testing.T, m *Model) int {
	t.Helper()
	for _, line := range strings.Split(ansi.Strip(m.View()), "\n") {
		if before, _, ok := strings.Cut(line, "▌"); ok {
			return lipgloss.Width(before)
		}
	}
	t.Fatal("the view should show the input box's cursor")
	return 0
}

func TestRejectedWordShakesTheInput(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, "xtableyzi", "table")
	still := cursorColumn(t, m)

	typeWord(m, "tablet")
	if _, cmd := m.Update(keyPress("enter")); cmd == nil || m.shake != shakeFrames || !m.fxRunning {
		t.Fatalf("shake = %d, want a word that is turned down to shake the input for %d frames", m.shake, shakeFrames)
	}
	seen := map[int]bool{}
	for m.shake > 0 {
		seen[cursorColumn(t, m)-still] = true
		checkFits(t, m, "main page while the input shakes")
		m.Update(fxTickMsg{})
	}
	if len(seen) != 2 || !seen[-1] || !seen[1] {
		t.Errorf("the input moved by %v, want a cell to each side", seen)
	}
	if m.fxRunning || cursorColumn(t, m) != still {
		t.Error("the input should come to rest where it was, and the timer stop")
	}

	// It shakes in the smallest window too, without pushing anything out.
	resize(m, minWidth, minHeight)
	typeWord(m, "tablet")
	m.Update(keyPress("enter"))
	checkFits(t, m, "smallest main page while the input shakes")
	if !hiveShown(m) {
		t.Error("the shake should not push the letters out of the smallest window")
	}

	// A word that scores doesn't shake it.
	settle(t, m)
	scoreWord(t, m, "table")
	if m.shake != 0 {
		t.Error("a word that scores should not shake the input")
	}
}

func TestRankUpBlinksTheMarker(t *testing.T) {
	t.Parallel()
	// MaxScore is 4 + 4 + 31 + 35 = 74, so tile ranks up and tilt doesn't.
	m := newTestModel(t, "xtableyzi", "tile", "tilt", "zizz", "zizzy")
	scoreWord(t, m, "tile")
	if m.rankGlow != rankGlowFrames {
		t.Fatalf("rankGlow = %d, want %d after a rank up", m.rankGlow, rankGlowFrames)
	}
	bar := ansi.Strip(ladderBar(m, maxLadderWidth))
	for m.rankGlow > 0 {
		m.Update(fxTickMsg{})
		if got := ansi.Strip(ladderBar(m, maxLadderWidth)); got != bar {
			t.Fatalf("ladder = %q while blinking, want only its colour to change from %q", got, bar)
		}
	}
	settle(t, m)

	scoreWord(t, m, "tilt")
	if m.rankGlow != 0 {
		t.Error("a word that doesn't change the rank should not blink the marker")
	}

	// A new round stops what is left of both effects.
	scoreWord(t, m, "zizzy")
	typeWord(m, "tablet")
	m.Update(keyPress("enter"))
	m.startRound([]rune("xtableyzi"))
	if m.rankGlow != 0 || m.shake != 0 {
		t.Error("a new round should start with nothing blinking or shaking")
	}
}
